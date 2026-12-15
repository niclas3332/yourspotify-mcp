package stats

import (
	"context"
	"encoding/json"
	"time"

	"yourspotify-extended/internal/db"
)

// SongsPer is /spotify/songs_per: per bucket count = plays, differents =
// distinct tracks.
func (s *Service) SongsPer(ctx context.Context, u *db.User, start, end time.Time, ts TimeSplit) (json.RawMessage, error) {
	b := newBucket(ts)
	sql := `WITH ` + playsCTE + `
		SELECT jsonb_build_object('_id', ` + b.id("") + `, 'count', count(*), 'differents', count(DISTINCT track_id))
		FROM p ` + b.groupBy("") + ` HAVING count(*) > 0 ` + b.orderBy("")
	return s.jsonRows(ctx, sql, s.rangeArgs(u, start, end)...)
}

// ListenedTo is /spotify/listened_to. Deliberate fix: your_spotify returned
// the count of the first day only; this returns the total of the range.
func (s *Service) ListenedTo(ctx context.Context, u *db.User, start, end time.Time) (int64, error) {
	var n int64
	err := s.Pool.QueryRow(ctx, `WITH `+playsCTE+` SELECT count(*) FROM p`, s.rangeArgs(u, start, end)...).Scan(&n)
	return n, err
}

// TimePer is /spotify/time_per: per bucket count = sum of duration_ms (always duration).
func (s *Service) TimePer(ctx context.Context, u *db.User, start, end time.Time, ts TimeSplit) (json.RawMessage, error) {
	b := newBucket(ts)
	sql := `WITH ` + playsCTE + `
		SELECT jsonb_build_object('_id', ` + b.id("") + `, 'count', sum(duration_ms))
		FROM p ` + b.groupBy("") + ` HAVING count(*) > 0 ` + b.orderBy("")
	return s.jsonRows(ctx, sql, s.rangeArgs(u, start, end)...)
}

// releaseYear is $toInt of the first part of release_date ("2015-03-01" ->
// 2015); NULL when it is not a number (Mongo would fail the whole query).
const releaseYear = `CASE WHEN split_part(a.release_date, '-', 1) ~ '^-?[0-9]{1,9}$'
	THEN split_part(a.release_date, '-', 1)::bigint END`

// AlbumDateRatio is /spotify/album_date_ratio: per bucket the play-weighted
// average release year (totalYear) and count. Plays of unknown albums are
// dropped (Mongo $unwind).
func (s *Service) AlbumDateRatio(ctx context.Context, u *db.User, start, end time.Time, ts TimeSplit) (json.RawMessage, error) {
	b := newBucket(ts)
	sql := `WITH ` + playsCTE + `,
		g AS (SELECT ` + b.list("", true) + `album_id, count(*) AS plays FROM p GROUP BY ` + b.list("", true) + `album_id)
		SELECT jsonb_build_object('_id', ` + b.id("g.") + `, 'count', sum(g.plays),
			'totalYear', coalesce(sum(g.plays * ` + releaseYear + `), 0)::float8 / sum(g.plays))
		FROM g JOIN albums a ON a.id = g.album_id ` + b.groupBy("g.") + ` HAVING count(*) > 0 ` + b.orderBy("g.")
	return s.jsonRows(ctx, sql, s.rangeArgs(u, start, end)...)
}

// FeatRatio is /spotify/feat_ratio: per bucket the number of plays with
// exactly 1..5 artists, totalPeople, count and average artists per play.
func (s *Service) FeatRatio(ctx context.Context, u *db.User, start, end time.Time, ts TimeSplit) (json.RawMessage, error) {
	b := newBucket(ts)
	sql := `WITH ` + playsCTE + `,
		x AS (SELECT p.*, coalesce(cardinality(artist_ids), 0) AS n FROM p)
		SELECT jsonb_build_object('_id', ` + b.id("") + `,
			'1', count(*) FILTER (WHERE n = 1), '2', count(*) FILTER (WHERE n = 2),
			'3', count(*) FILTER (WHERE n = 3), '4', count(*) FILTER (WHERE n = 4),
			'5', count(*) FILTER (WHERE n = 5), 'count', count(*), 'totalPeople', sum(n),
			'average', sum(n)::float8 / count(*))
		FROM x ` + b.groupBy("") + ` HAVING count(*) > 0 ` + b.orderBy("")
	return s.jsonRows(ctx, sql, s.rangeArgs(u, start, end)...)
}

// DifferentArtistsPer is /spotify/different_artists_per: per bucket all
// primary artists (full documents, by plays desc, id asc), their play counts
// and the number of different artists.
func (s *Service) DifferentArtistsPer(ctx context.Context, u *db.User, start, end time.Time, ts TimeSplit) (json.RawMessage, error) {
	b := newBucket(ts)
	order := `ORDER BY g.n DESC, g.aid COLLATE "C"`
	sql := `WITH ` + playsCTE + `,
		g AS (SELECT ` + b.list("", true) + `primary_artist_id AS aid, count(*) AS n FROM p
			GROUP BY ` + b.list("", true) + `primary_artist_id)
		SELECT jsonb_build_object('_id', ` + b.id("g.") + `,
			'artists', jsonb_agg(ys_artist_json(a) ` + order + `),
			'differents', count(*), 'counts', jsonb_agg(g.n ` + order + `))
		FROM g JOIN artists a ON a.id = g.aid ` + b.groupBy("g.") + ` HAVING count(*) > 0 ` + b.orderBy("g.")
	return s.jsonRows(ctx, sql, s.rangeArgs(u, start, end)...)
}

// MostListened is /spotify/most_listened: per bucket the top nbElements
// tracks by play count (always count; ties by id), full track documents with
// "album" replaced by the full album document.
func (s *Service) MostListened(ctx context.Context, u *db.User, start, end time.Time, ts TimeSplit) (json.RawMessage, error) {
	b := newBucket(ts)
	sql := `WITH ` + playsCTE + `,
		g AS (SELECT ` + b.list("", true) + `track_id, count(*) AS n,
			row_number() OVER (` + b.partitionBy("") + ` ORDER BY count(*) DESC, track_id COLLATE "C") AS rk
			FROM p GROUP BY ` + b.list("", true) + `track_id)
		SELECT jsonb_build_object('_id', ` + b.id("g.") + `,
			'tracks', jsonb_agg(ys_track_json(t) || jsonb_build_object('album', ys_album_json(al)) ORDER BY g.rk),
			'counts', jsonb_agg(g.n ORDER BY g.rk))
		FROM g JOIN tracks t ON t.id = g.track_id JOIN albums al ON al.id = t.album_id
		WHERE g.rk <= $5 ` + b.groupBy("g.") + ` HAVING count(*) > 0 ` + b.orderBy("g.")
	return s.jsonRows(ctx, sql, append(s.rangeArgs(u, start, end), u.Settings.NbElements)...)
}

// MostListenedArtist is /spotify/most_listened_artist (and best_artists_per,
// which is the same query in your_spotify): per bucket the top nbElements
// primary artists by the user's metric, full artist documents.
func (s *Service) MostListenedArtist(ctx context.Context, u *db.User, start, end time.Time, ts TimeSplit) (json.RawMessage, error) {
	b := newBucket(ts)
	sql := `WITH ` + playsCTE + `,
		g AS (SELECT ` + b.list("", true) + `primary_artist_id AS aid, sum(` + sumExpr(u) + `) AS n,
			row_number() OVER (` + b.partitionBy("") + ` ORDER BY sum(` + sumExpr(u) + `) DESC, primary_artist_id COLLATE "C") AS rk
			FROM p GROUP BY ` + b.list("", true) + `primary_artist_id)
		SELECT jsonb_build_object('_id', ` + b.id("g.") + `,
			'artists', jsonb_agg(ys_artist_json(a) ORDER BY g.rk), 'counts', jsonb_agg(g.n ORDER BY g.rk))
		FROM g JOIN artists a ON a.id = g.aid
		WHERE g.rk <= $5 ` + b.groupBy("g.") + ` HAVING count(*) > 0 ` + b.orderBy("g.")
	return s.jsonRows(ctx, sql, append(s.rangeArgs(u, start, end), u.Settings.NbElements)...)
}

// TimePerHourOfDay is /spotify/time_per_hour_of_day: per hour of the day
// (user timezone) the sum of the user's metric, [{_id: hour, count}].
func (s *Service) TimePerHourOfDay(ctx context.Context, u *db.User, start, end time.Time) (json.RawMessage, error) {
	sql := `WITH ` + playsCTE + `
		SELECT jsonb_build_object('_id', hour, 'count', sum(` + sumExpr(u) + `))
		FROM p GROUP BY hour ORDER BY hour`
	return s.jsonRows(ctx, sql, s.rangeArgs(u, start, end)...)
}
