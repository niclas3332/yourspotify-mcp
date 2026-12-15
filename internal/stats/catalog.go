package stats

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"yourspotify-extended/internal/db"
)

// NeverListened is the answer of the stats pages for items without plays.
var NeverListened = json.RawMessage(`{"code":"NEVER_LISTENED"}`)

// Items returns the full documents of the given ids (/api/artist|album|track/:ids),
// in the order of ids, unknown ids skipped.
func (s *Service) Items(ctx context.Context, kind ItemKind, ids []string) (json.RawMessage, error) {
	table, full, _ := kind.table()
	return s.jsonRows(ctx, `SELECT `+full+`(x) FROM `+table+` x WHERE x.id = ANY($1)
		ORDER BY array_position($1, x.id)`, ids)
}

// Exists reports whether an item document exists.
func (s *Service) Exists(ctx context.Context, kind ItemKind, id string) (bool, error) {
	table, _, _ := kind.table()
	var ok bool
	err := s.Pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM `+table+` WHERE id = $1)`, id).Scan(&ok)
	return ok, err
}

// monthCols returns the date parts of a plays row (alias) in the timezone $3.
func monthCols(alias string) string {
	return `extract(year FROM ` + alias + `.played_at AT TIME ZONE $3::text)::int AS year,
		extract(month FROM ` + alias + `.played_at AT TIME ZONE $3::text)::int AS month,
		extract(day FROM ` + alias + `.played_at AT TIME ZONE $3::text)::int AS day,
		extract(hour FROM ` + alias + `.played_at AT TIME ZONE $3::text)::int AS hour,
		ys_week(` + alias + `.played_at AT TIME ZONE $3::text) AS week`
}

// ArtistStats is /api/artist/:id/stats. Returns nil when the artist does not
// exist and NeverListened without plays. All-time, blacklist ignored (as in
// your_spotify). Plays count when primary artist and the track's first
// artist are the artist (getArtistInfos).
//
// Ties (count) are ordered by id; bestPeriod.artist is the latest play of the
// month ($last without sort in the original = arbitrary play).
func (s *Service) ArtistStats(ctx context.Context, u *db.User, id string) (json.RawMessage, error) {
	ok, err := s.Exists(ctx, KindArtist, id)
	if err != nil || !ok {
		return nil, err
	}
	var total int64
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM plays pl JOIN tracks t ON t.id = pl.track_id
		WHERE pl.user_id = $1 AND pl.primary_artist_id = $2 AND t.artist_ids[1] = $2`, u.ID, id).Scan(&total); err != nil {
		return nil, err
	}
	if total == 0 {
		return NeverListened, nil
	}
	firstLast := func(dir string) string {
		return `(SELECT ` + infoJSON("x") + ` || jsonb_build_object(
				'artistInfos', jsonb_build_object('trackId', x.track_id, 'artistId', $2::text),
				'track', ys_track_json(t) || jsonb_build_object('album', ys_album_json(al)))
			FROM (SELECT * FROM ap ORDER BY played_at ` + dir + `, id ` + dir + ` LIMIT 1) x
			JOIN tracks t ON t.id = x.track_id JOIN albums al ON al.id = t.album_id)`
	}
	sql := `WITH ap AS (SELECT pl.*, ` + monthCols("pl") + ` FROM plays pl JOIN tracks t ON t.id = pl.track_id
			WHERE pl.user_id = $1 AND pl.primary_artist_id = $2 AND t.artist_ids[1] = $2)
		SELECT jsonb_build_object(
			'artist', (SELECT ys_artist_json(a) FROM artists a WHERE a.id = $2),
			'firstLast', (SELECT jsonb_build_object('_id', NULL, 'first', f, 'last', l)
				FROM (SELECT ` + firstLast("ASC") + ` AS f, ` + firstLast("DESC") + ` AS l) fl
				WHERE f IS NOT NULL AND l IS NOT NULL),
			'mostListened', coalesce((SELECT jsonb_agg(jsonb_build_object('_id', m.track_id, 'count', m.n,
					'track', ys_track_json(t) || jsonb_build_object('album', ys_album_json(al))) ORDER BY m.n DESC, m.track_id COLLATE "C")
				FROM (SELECT track_id, count(*) AS n FROM ap GROUP BY track_id
					ORDER BY n DESC, track_id COLLATE "C" LIMIT 10) m
				JOIN tracks t ON t.id = m.track_id JOIN albums al ON al.id = t.album_id), '[]'::jsonb),
			'albumMostListened', coalesce((SELECT jsonb_agg(jsonb_build_object('_id', jsonb_build_array(m.album_id),
					'count', m.n, 'album', ys_album_json(al)) ORDER BY m.n DESC, m.album_id COLLATE "C")
				FROM (SELECT t.album_id, count(*) AS n FROM plays pl JOIN tracks t ON t.id = pl.track_id
					JOIN albums al2 ON al2.id = t.album_id
					WHERE pl.user_id = $1 AND pl.primary_artist_id = $2
					GROUP BY t.album_id ORDER BY n DESC, t.album_id COLLATE "C" LIMIT 10) m
				JOIN albums al ON al.id = m.album_id), '[]'::jsonb),
			'bestPeriod', coalesce((SELECT jsonb_agg(jsonb_build_object('_id', jsonb_build_object('year', b.year, 'month', b.month),
					'artist', b.last, 'count', b.n, 'total', b.total) ORDER BY b.n DESC, b.year, b.month)
				FROM (SELECT year, month, count(*) AS n, (SELECT count(*) FROM ap) AS total,
						(array_agg(jsonb_build_object('_id', coalesce(mongo_id, id::text), 'year', year, 'month', month,
							'day', day, 'week', week, 'hour', hour,
							'artistInfos', jsonb_build_object('trackId', track_id, 'artistId', $2::text))
							ORDER BY played_at DESC, id DESC))[1] AS last
					FROM ap GROUP BY year, month ORDER BY n DESC, year, month LIMIT 2) b), '[]'::jsonb),
			'total', (SELECT jsonb_build_object('_id', 1, 'count', count(*), 'differents', count(DISTINCT track_id)) FROM ap),
			'dayRepartition', coalesce((SELECT jsonb_agg(jsonb_build_object('_id', d.hour, 'count', d.n, 'duration', d.dur) ORDER BY d.hour)
				FROM (SELECT ap.hour, count(*) AS n, sum(t.duration_ms) AS dur FROM ap JOIN tracks t ON t.id = ap.track_id
					GROUP BY ap.hour) d), '[]'::jsonb))`
	return s.jsonValue(ctx, sql, u.ID, id, s.tz(u))
}

// AlbumStats is /api/album/:id/stats. Returns nil when the album does not
// exist. Deliberate fix: NeverListened without plays (the original answered
// with empty stats).
func (s *Service) AlbumStats(ctx context.Context, u *db.User, id string) (json.RawMessage, error) {
	ok, err := s.Exists(ctx, KindAlbum, id)
	if err != nil || !ok {
		return nil, err
	}
	var total int64
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM plays pl JOIN tracks t ON t.id = pl.track_id
		WHERE pl.user_id = $1 AND pl.album_id = $2 AND t.album_id = $2`, u.ID, id).Scan(&total); err != nil {
		return nil, err
	}
	if total == 0 {
		return NeverListened, nil
	}
	firstLast := func(dir string) string {
		return `(SELECT ` + infoJSON("x") + ` || jsonb_build_object(
				'albumInfos', jsonb_build_object('trackId', x.track_id, 'albumId', $2::text),
				'track', ys_track_json(t))
			FROM (SELECT * FROM ap ORDER BY played_at ` + dir + `, id ` + dir + ` LIMIT 1) x
			JOIN tracks t ON t.id = x.track_id)`
	}
	sql := `WITH ap AS (SELECT pl.* FROM plays pl JOIN tracks t ON t.id = pl.track_id
			WHERE pl.user_id = $1 AND pl.album_id = $2 AND t.album_id = $2)
		SELECT jsonb_build_object(
			'album', ys_album_json(al),
			'artists', ` + fullArtistsOf("al") + `,
			'firstLast', (SELECT jsonb_build_object('_id', NULL, 'first', f, 'last', l)
				FROM (SELECT ` + firstLast("ASC") + ` AS f, ` + firstLast("DESC") + ` AS l) fl
				WHERE f IS NOT NULL AND l IS NOT NULL),
			'tracks', coalesce((SELECT jsonb_agg(jsonb_build_object('_id', m.track_id, 'count', m.n, 'track', ys_track_json(t))
					ORDER BY m.n DESC, m.track_id COLLATE "C")
				FROM (SELECT track_id, count(*) AS n FROM ap GROUP BY track_id) m
				JOIN tracks t ON t.id = m.track_id), '[]'::jsonb))
		FROM albums al WHERE al.id = $2`
	return s.jsonValue(ctx, sql, u.ID, id)
}

// TrackStats is /api/track/:id/stats. Returns nil when the track does not
// exist or has no artist, NeverListened without plays. Blacklist ignored.
func (s *Service) TrackStats(ctx context.Context, u *db.User, id string) (json.RawMessage, error) {
	var hasArtist bool
	err := s.Pool.QueryRow(ctx, `SELECT cardinality(artist_ids) > 0 FROM tracks WHERE id = $1`, id).Scan(&hasArtist)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !hasArtist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var total int64
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM plays WHERE user_id = $1 AND track_id = $2`, u.ID, id).Scan(&total); err != nil {
		return nil, err
	}
	if total == 0 {
		return NeverListened, nil
	}
	sql := `WITH tp AS (SELECT pl.*, ` + monthCols("pl") + ` FROM plays pl WHERE pl.user_id = $1 AND pl.track_id = $2)
		SELECT jsonb_build_object(
			'track', ys_track_json(t),
			'artist', (SELECT ys_artist_json(a) FROM artists a WHERE a.id = t.artist_ids[1]),
			'album', (SELECT ys_album_json(al) FROM albums al WHERE al.id = t.album_id),
			'bestPeriod', coalesce((SELECT jsonb_agg(jsonb_build_object('_id', jsonb_build_object('year', b.year, 'month', b.month),
					'count', b.n, 'total', b.total) ORDER BY b.n DESC, b.year, b.month)
				FROM (SELECT year, month, count(*) AS n, (SELECT count(*) FROM tp) AS total
					FROM tp GROUP BY year, month ORDER BY n DESC, year, month LIMIT 2) b), '[]'::jsonb),
			'firstLast', jsonb_build_object('_id', NULL,
				'first', (SELECT ` + infoJSON("x") + ` FROM tp x ORDER BY x.played_at, x.id LIMIT 1),
				'last', (SELECT ` + infoJSON("x") + ` FROM tp x ORDER BY x.played_at DESC, x.id DESC LIMIT 1)),
			'recentHistory', coalesce((SELECT jsonb_agg(r.j ORDER BY r.played_at DESC, r.id DESC)
				FROM (SELECT ` + infoJSON("x") + ` AS j, x.played_at, x.id FROM tp x
					ORDER BY x.played_at DESC, x.id DESC LIMIT 10) r), '[]'::jsonb),
			'total', jsonb_build_object('count', (SELECT count(*) FROM tp)))
		FROM tracks t WHERE t.id = $2`
	out, err := s.jsonValue(ctx, sql, u.ID, id, s.tz(u))
	if err != nil {
		return nil, err
	}
	return stripNullKeys(out, "album", "artist"), nil
}

// stripNullKeys removes top-level keys with null values (undefined in the
// original is not serialized).
func stripNullKeys(raw json.RawMessage, keys ...string) json.RawMessage {
	var m map[string]json.RawMessage
	if json.Unmarshal(raw, &m) != nil {
		return raw
	}
	changed := false
	for _, k := range keys {
		if v, ok := m[k]; ok && string(v) == "null" {
			delete(m, k)
			changed = true
		}
	}
	if !changed {
		return raw
	}
	b, err := json.Marshal(m)
	if err != nil {
		return raw
	}
	return b
}

// MostListenedSongsOfArtist returns the most played tracks of an artist
// (getMostListenedSongOfArtist, used by the "top-artist" playlist).
func (s *Service) MostListenedSongsOfArtist(ctx context.Context, u *db.User, artistID string, nb int) ([]string, error) {
	rows, err := s.Pool.Query(ctx, `SELECT pl.track_id FROM plays pl JOIN tracks t ON t.id = pl.track_id
		JOIN albums al ON al.id = t.album_id
		WHERE pl.user_id = $1 AND pl.primary_artist_id = $2 AND t.artist_ids[1] = $2
		GROUP BY pl.track_id ORDER BY count(*) DESC, pl.track_id COLLATE "C" LIMIT $3`, u.ID, artistID, nb)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// Rank is /api/artist|album|track/:id/rank: position of the item among all
// items of the user by plays (all time, blacklist ignored), sorted by count
// desc, id asc. index is 0-based (-1 = never played); results are 3 entries
// starting at max(index-1, 0).
func (s *Service) Rank(ctx context.Context, kind ItemKind, u *db.User, id string) (json.RawMessage, error) {
	col := kind.playColumn()
	sql := `WITH g AS (SELECT ` + col + ` AS id, count(*) AS n FROM plays WHERE user_id = $1 GROUP BY ` + col + `),
		r AS (SELECT id, n, row_number() OVER (ORDER BY n DESC, id COLLATE "C") - 1 AS idx FROM g),
		me AS (SELECT coalesce((SELECT idx FROM r WHERE id = $2), -1) AS idx, (SELECT count(*) FROM g) AS size)
		SELECT jsonb_build_object('_id', 1, 'index', me.idx, 'isMax', me.idx = 0, 'isMin', me.idx = me.size - 1,
			'results', coalesce((SELECT jsonb_agg(jsonb_build_object('id', r.id, 'count', r.n) ORDER BY r.idx) FROM r
				WHERE r.idx >= greatest(me.idx - 1, 0) AND r.idx < greatest(me.idx - 1, 0) + 3), '[]'::jsonb))
		FROM me`
	return s.jsonValue(ctx, sql, u.ID, id)
}

// SearchLimit is the maximum number of results per type.
const SearchLimit = 20

// escapeLike escapes LIKE wildcards so the query is matched literally.
func escapeLike(q string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + r.Replace(q) + "%"
}

// Search is /api/search/:query. Deliberate change: case-insensitive
// substring match (ILIKE, no regex from user input), only items the user has
// played (the original searched the whole database, also other users'
// items), at most SearchLimit per type, most played first.
func (s *Service) Search(ctx context.Context, u *db.User, query string) (artists, tracks, albums json.RawMessage, err error) {
	if artists, err = s.SearchArtists(ctx, u, query); err != nil {
		return
	}
	pattern := escapeLike(query)
	tracks, err = s.jsonRows(ctx, `SELECT ys_track_json(t)
			|| jsonb_build_object('full_album', (SELECT ys_album_json(al) FROM albums al WHERE al.id = t.album_id))
			|| jsonb_build_object('full_artists', `+fullArtistsOf("t")+`)
		FROM tracks t JOIN (SELECT track_id, count(*) AS n FROM plays WHERE user_id = $1 GROUP BY track_id) c
			ON c.track_id = t.id
		WHERE t.name ILIKE $2 ORDER BY c.n DESC, t.name, t.id LIMIT $3`, u.ID, pattern, SearchLimit)
	if err != nil {
		return
	}
	albums, err = s.jsonRows(ctx, `SELECT ys_album_json(al) || jsonb_build_object('full_artists', `+fullArtistsOf("al")+`)
		FROM albums al JOIN (SELECT album_id, count(*) AS n FROM plays WHERE user_id = $1 GROUP BY album_id) c
			ON c.album_id = al.id
		WHERE al.name ILIKE $2 ORDER BY c.n DESC, al.name, al.id LIMIT $3`, u.ID, pattern, SearchLimit)
	return
}

// SearchArtists is /api/artist/search/:query (same rules as Search; an
// artist counts as played when it is one of the artists of a played track).
func (s *Service) SearchArtists(ctx context.Context, u *db.User, query string) (json.RawMessage, error) {
	return s.jsonRows(ctx, `SELECT ys_artist_json(a)
		FROM artists a JOIN (SELECT x.aid, count(*) AS n FROM plays pl CROSS JOIN LATERAL unnest(pl.artist_ids) AS x(aid)
			WHERE pl.user_id = $1 GROUP BY x.aid) c ON c.aid = a.id
		WHERE a.name ILIKE $2 ORDER BY c.n DESC, a.name, a.id LIMIT $3`, u.ID, escapeLike(query), SearchLimit)
}

// SetArtistBlacklisted adds or removes the artist from the user's blacklist
// and marks the user's plays of tracks whose first artist is the artist.
func (s *Service) SetArtistBlacklisted(ctx context.Context, u *db.User, artistID string, blacklisted bool) error {
	return db.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		cur, err := db.GetUser(ctx, tx, u.ID)
		if err != nil {
			return err
		}
		settings := cur.Settings
		list := make([]string, 0, len(settings.BlacklistedArtists)+1)
		for _, a := range settings.BlacklistedArtists {
			if a != artistID {
				list = append(list, a)
			}
		}
		if blacklisted {
			list = append(list, artistID)
		}
		settings.BlacklistedArtists = list
		if err := db.SaveSettings(ctx, tx, u.ID, settings); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE plays SET blacklisted = $3 WHERE user_id = $1
			AND track_id IN (SELECT id FROM tracks WHERE artist_ids[1] = $2)`, u.ID, artistID, blacklisted)
		return err
	})
}
