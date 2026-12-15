package stats

import (
	"context"
	"encoding/json"
	"time"

	"yourspotify-extended/internal/db"
)

// Best is /spotify/top/songs|artists|albums (getBest). Groups the plays by
// item: duration_ms, count, trackIds (distinct tracks), differents; sorted by
// the user's metric desc, id asc; total_count/total_duration_ms over all
// items of the range; light track/album/artist documents.
//
// trackId/albumId/primaryArtistId are $first without sort in your_spotify
// (= the order Mongo reads the plays, usually by played_at). Here: the
// values of the earliest play in the range (deterministic).
func (s *Service) Best(ctx context.Context, kind ItemKind, u *db.User, start, end time.Time, nb, offset int) (json.RawMessage, error) {
	key := kind.playColumn()
	sortCol := "dur"
	if sortByCount(u) {
		sortCol = "cnt"
	}
	order := `ORDER BY top.` + sortCol + ` DESC, top.gid COLLATE "C"`
	sql := `WITH ` + playsCTE + `,
		g AS (SELECT ` + key + ` AS gid, sum(duration_ms) AS dur, count(*) AS cnt,
			(array_agg(track_id ORDER BY played_at, id))[1] AS track_id,
			(array_agg(album_id ORDER BY played_at, id))[1] AS album_id,
			(array_agg(primary_artist_id ORDER BY played_at, id))[1] AS primary_artist_id,
			array_agg(DISTINCT track_id) AS track_ids
			FROM p GROUP BY ` + key + `),
		tot AS (SELECT sum(dur) AS td, sum(cnt) AS tc FROM g),
		top AS (SELECT * FROM g ORDER BY ` + sortCol + ` DESC, gid COLLATE "C" OFFSET $5 LIMIT $6)
		SELECT jsonb_build_object('_id', top.gid, 'duration_ms', top.dur, 'count', top.cnt,
			'trackId', top.track_id, 'albumId', top.album_id, 'primaryArtistId', top.primary_artist_id,
			'trackIds', to_jsonb(top.track_ids), 'differents', cardinality(top.track_ids),
			'total_duration_ms', tot.td, 'total_count', tot.tc,
			'track', ys_light_track_json(t), 'album', ys_light_album_json(al), 'artist', ys_light_artist_json(ar))
		FROM top CROSS JOIN tot
		JOIN tracks t ON t.id = top.track_id
		JOIN albums al ON al.id = top.album_id
		JOIN artists ar ON ar.id = top.primary_artist_id
		` + order
	return s.jsonRows(ctx, sql, append(s.rangeArgs(u, start, end), offset, nb)...)
}

// BestOfHour is /spotify/top/hour-repartition/*: per hour of the day the top
// 20 items by plays ({itemId, total}, ties by id), total plays of the hour and
// full_items = map id -> full document.
func (s *Service) BestOfHour(ctx context.Context, kind ItemKind, u *db.User, start, end time.Time) (json.RawMessage, error) {
	table, full, _ := kind.table()
	sql := `WITH ` + playsCTE + `,
		g AS (SELECT hour, ` + kind.playColumn() + ` AS item, count(*) AS n FROM p GROUP BY hour, ` + kind.playColumn() + `),
		r AS (SELECT g.*, row_number() OVER (PARTITION BY hour ORDER BY n DESC, item COLLATE "C") AS rk,
			sum(n) OVER (PARTITION BY hour) AS tot FROM g)
		SELECT jsonb_build_object('_id', r.hour, 'hour', r.hour, 'total', max(r.tot),
			'items', jsonb_agg(jsonb_build_object('itemId', r.item, 'total', r.n) ORDER BY r.rk) FILTER (WHERE r.rk <= 20),
			'full_items', coalesce(jsonb_object_agg(x.id, ` + full + `(x)) FILTER (WHERE r.rk <= 20 AND x.id IS NOT NULL), '{}'::jsonb))
		FROM r LEFT JOIN ` + table + ` x ON x.id = r.item
		GROUP BY r.hour ORDER BY r.hour`
	return s.jsonRows(ctx, sql, s.rangeArgs(u, start, end)...)
}

// SessionBreak is the gap that ends a listening session (your_spotify: 10 min).
const SessionBreak = 10 * time.Minute

// Sessions is /spotify/top/sessions: the 5 longest listening sessions.
// subtract = played_at - (previous played_at + previous duration) in ms (first
// play: threshold + 1); subtract > threshold starts a new session;
// sessionLength = last played_at - first played_at. Ties by session start.
func (s *Service) Sessions(ctx context.Context, u *db.User, start, end time.Time) (json.RawMessage, error) {
	threshold := SessionBreak.Milliseconds()
	sql := `WITH ` + playsCTE + `,
		w AS (SELECT p.*, CASE WHEN lag(played_at) OVER o IS NULL THEN $5::bigint + 1
			ELSE round(extract(epoch FROM played_at - lag(played_at) OVER o) * 1000)::bigint - lag(duration_ms) OVER o
			END AS subtract FROM p WINDOW o AS (ORDER BY played_at, id)),
		s AS (SELECT w.*, sum(CASE WHEN subtract > $5 THEN 1 ELSE 0 END) OVER (ORDER BY played_at, id
			ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW) AS sid FROM w),
		g AS (SELECT sid, round(extract(epoch FROM max(played_at) - min(played_at)) * 1000)::bigint AS len
			FROM s GROUP BY sid ORDER BY len DESC, sid LIMIT 5)
		SELECT jsonb_build_object('_id', $1::text, 'sessionLength', g.len,
			'distanceToLast', jsonb_build_object('distance',
				(SELECT jsonb_agg(jsonb_build_object('subtract', s.subtract, 'info', ` + infoJSON("s") + `)
					ORDER BY s.played_at, s.id) FROM s WHERE s.sid = g.sid)),
			'full_tracks', coalesce((SELECT jsonb_object_agg(t.id, ys_track_json(t)) FROM tracks t
				WHERE t.id IN (SELECT s.track_id FROM s WHERE s.sid = g.sid)), '{}'::jsonb))
		FROM g ORDER BY g.len DESC, g.sid`
	return s.jsonRows(ctx, sql, append(s.rangeArgs(u, start, end), threshold)...)
}

// History is /spotify/gethistory: the user's plays (not blacklisted), newest
// first, optionally in a range (only when both bounds are given), each with
// "track" = full track + full_album + full_artists.
func (s *Service) History(ctx context.Context, u *db.User, start, end *time.Time, number, offset int) (json.RawMessage, error) {
	args := []any{u.ID, offset, number}
	where := ""
	if start != nil && end != nil {
		where = ` AND pl.played_at > $4 AND pl.played_at < $5`
		args = append(args, *start, *end)
	}
	sql := `SELECT ` + infoJSON("pl") + ` || jsonb_build_object('track', ys_track_json(t)
			|| CASE WHEN al.id IS NULL THEN '{}'::jsonb ELSE jsonb_build_object('full_album', ys_album_json(al)) END
			|| jsonb_build_object('full_artists', ` + fullArtistsOf("t") + `))
		FROM plays pl JOIN tracks t ON t.id = pl.track_id LEFT JOIN albums al ON al.id = t.album_id
		WHERE pl.user_id = $1 AND NOT pl.blacklisted` + where + `
		ORDER BY pl.played_at DESC, pl.id DESC OFFSET $2 LIMIT $3`
	return s.jsonRows(ctx, sql, args...)
}

// fullArtistsOf returns the full artist documents of a track or album row
// (alias a, column artist_ids) in artist order.
func fullArtistsOf(a string) string {
	return `coalesce((SELECT jsonb_agg(ys_artist_json(fa) ORDER BY array_position(` + a + `.artist_ids, fa.id))
		FROM artists fa WHERE fa.id = ANY(` + a + `.artist_ids)), '[]'::jsonb)`
}
