package stats

import (
	"context"
	"encoding/json"
	"time"

	"yourspotify-extended/internal/db"
)

// Listening sources: where plays started from (recently-played "context",
// stored since migration 00003). Plays before that and imported plays have
// no source ("unknown").

// SourceType counts plays of one context type.
type SourceType struct {
	Type       string `json:"type"` // collection (liked songs), playlist, album, artist, show, none (search, single track, radio)
	Count      int64  `json:"count"`
	DurationMs int64  `json:"durationMs"`
}

// Source is one playback context (a playlist, the liked songs, an album, ...).
type Source struct {
	URI        string  `json:"uri"` // "none" for plays without context
	Type       string  `json:"type"`
	ID         *string `json:"id"` // playlist/album/artist id
	Name       *string `json:"name"`
	Image      *string `json:"image"`
	Count      int64   `json:"count"`
	DurationMs int64   `json:"durationMs"`
	Share      float64 `json:"share"` // of the plays with known source
	// skip tracker playbacks in this context (same range)
	Events int64 `json:"events"`
	Skips  int64 `json:"skips"`
}

// SourceTimeline is one period of the timeline (counts per type).
type SourceTimeline struct {
	Date   string           `json:"date"` // start of the period, YYYY-MM-DD in the user's timezone
	Counts map[string]int64 `json:"counts"`
}

// SourceReport is the answer of GET /api/sources.
type SourceReport struct {
	ContextSince *time.Time `json:"contextSince"` // first play with a stored source
	Totals       struct {
		Plays   int64 `json:"plays"`
		Known   int64 `json:"known"`
		Unknown int64 `json:"unknown"`
	} `json:"totals"`
	ByType   []SourceType     `json:"byType"`
	Sources  []Source         `json:"sources"`
	Timeline []SourceTimeline `json:"timeline"`
}

// contextSince returns the time of the first play with a known source.
func (s *Service) contextSince(ctx context.Context, u *db.User) (*time.Time, error) {
	var t *time.Time
	err := s.Pool.QueryRow(ctx, `SELECT min(played_at) FROM plays WHERE user_id = $1 AND context_type IS NOT NULL`, u.ID).Scan(&t)
	return t, err
}

// knownPlays selects the plays with a known source (alias p). context_type
// "none" = the player had no context (search, single track); NULL = unknown.
const knownPlays = `(p.context_type IS NOT NULL)`

// sourceKey groups the contexts of a table alias: all liked songs contexts
// (spotify:user:x:collection, the generated playlist) are one source "collection".
func sourceKey(a string) string {
	return `CASE WHEN ` + isLiked(a) + ` THEN 'collection' ELSE coalesce(` + a + `.context_uri, 'none') END`
}

// sourceTypeOf is the context type of a table alias ("collection" for all
// liked songs contexts, also old rows without type).
func sourceTypeOf(a string) string {
	return `CASE WHEN ` + isLiked(a) + ` THEN 'collection' ELSE coalesce(` + a + `.context_type, 'none') END`
}

func isLiked(a string) string {
	return `(` + a + `.context_type = 'collection' OR ` + a + `.context_uri LIKE '%:collection%')`
}

// sourceType normalizes the context type of alias p.
var sourceType = sourceTypeOf("p")

// sourceNames selects id, name and image of a context (columns typ, uri of
// alias x; $1 = user id).
const sourceNames = `CASE WHEN x.typ IN ('playlist', 'album', 'artist', 'show') THEN split_part(x.uri, ':', 3) END,
	CASE x.typ WHEN 'collection' THEN 'Lieblingssongs' WHEN 'none' THEN NULL
		ELSE coalesce(b.name, al.name, ar.name, cn.name) END,
	CASE x.typ WHEN 'none' THEN NULL WHEN 'collection' THEN NULL
		ELSE coalesce(b.image, al.images->0->>'url', ar.images->0->>'url', cn.image) END`

const sourceJoins = `LEFT JOIN playlist_backups b ON x.typ = 'playlist' AND b.user_id = $1 AND b.playlist_id = split_part(x.uri, ':', 3)
	LEFT JOIN albums al ON x.typ = 'album' AND al.id = split_part(x.uri, ':', 3)
	LEFT JOIN artists ar ON x.typ = 'artist' AND ar.id = split_part(x.uri, ':', 3)
	LEFT JOIN context_names cn ON cn.uri = x.uri`

// Sources computes where the user listened from in start < played_at < end.
// split groups the timeline (day, week, month, year); nb limits the sources.
func (s *Service) Sources(ctx context.Context, u *db.User, start, end time.Time, split string, nb int) (*SourceReport, error) {
	r := &SourceReport{ByType: []SourceType{}, Sources: []Source{}, Timeline: []SourceTimeline{}}
	since, err := s.contextSince(ctx, u)
	if err != nil {
		return nil, err
	}
	r.ContextSince = since
	base := `FROM plays p WHERE p.user_id = $1 AND NOT p.blacklisted AND p.played_at > $2 AND p.played_at < $3`

	if err := s.Pool.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE `+knownPlays+`) `+base,
		u.ID, start, end).Scan(&r.Totals.Plays, &r.Totals.Known); err != nil {
		return nil, err
	}
	r.Totals.Unknown = r.Totals.Plays - r.Totals.Known

	rows, err := s.Pool.Query(ctx, `SELECT `+sourceType+`, count(*), coalesce(sum(p.duration_ms), 0) `+base+
		` AND `+knownPlays+` GROUP BY 1 ORDER BY 2 DESC, 1`, u.ID, start, end)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var t SourceType
		if err := rows.Scan(&t.Type, &t.Count, &t.DurationMs); err != nil {
			rows.Close()
			return nil, err
		}
		r.ByType = append(r.ByType, t)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	rows, err = s.Pool.Query(ctx, `WITH x AS (
			SELECT `+sourceType+` AS typ, `+sourceKey("p")+` AS uri, count(*) AS cnt, coalesce(sum(p.duration_ms), 0) AS dur
			`+base+` AND `+knownPlays+` GROUP BY 1, 2 ORDER BY 3 DESC, 2 LIMIT $4),
		e AS (SELECT `+sourceKey("playback_events")+` AS uri, count(*) AS events, count(*) FILTER (WHERE skipped) AS skips
			FROM playback_events WHERE user_id = $1 AND item_type = 'track' AND started_at > $2 AND started_at < $3 GROUP BY 1)
		SELECT x.uri, x.typ, `+sourceNames+`, x.cnt, x.dur, coalesce(e.events, 0), coalesce(e.skips, 0)
		FROM x LEFT JOIN e ON e.uri = x.uri `+sourceJoins+`
		ORDER BY x.cnt DESC, x.uri`, u.ID, start, end, nb)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var x Source
		if err := rows.Scan(&x.URI, &x.Type, &x.ID, &x.Name, &x.Image, &x.Count, &x.DurationMs, &x.Events, &x.Skips); err != nil {
			rows.Close()
			return nil, err
		}
		if r.Totals.Known > 0 {
			x.Share = float64(x.Count) / float64(r.Totals.Known)
		}
		r.Sources = append(r.Sources, x)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if split == "" {
		split = "month"
	}
	rows, err = s.Pool.Query(ctx, `SELECT to_char(date_trunc($4, p.played_at AT TIME ZONE $5), 'YYYY-MM-DD') AS d, `+
		sourceType+`, count(*) `+base+` AND `+knownPlays+` GROUP BY 1, 2 ORDER BY 1, 2`,
		u.ID, start, end, split, s.tz(u))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var d, typ string
		var n int64
		if err := rows.Scan(&d, &typ, &n); err != nil {
			return nil, err
		}
		if len(r.Timeline) == 0 || r.Timeline[len(r.Timeline)-1].Date != d {
			r.Timeline = append(r.Timeline, SourceTimeline{Date: d, Counts: map[string]int64{}})
		}
		r.Timeline[len(r.Timeline)-1].Counts[typ] = n
	}
	return r, rows.Err()
}

// TrackSource is one context of a track.
type TrackSource struct {
	URI    string  `json:"uri"`
	Type   string  `json:"type"`
	ID     *string `json:"id"`
	Name   *string `json:"name"`
	Image  *string `json:"image"`
	Plays  int64   `json:"plays"`  // plays >= 30 s started from this context
	Events int64   `json:"events"` // skip tracker playbacks
	Skips  int64   `json:"skips"`
}

// HistorySkips counts entries of the Spotify data export (streaming_history)
// of a track: chosen = started by click (reason_start clickrow), passive =
// started automatically (trackdone, fwdbtn: playlist/album running).
type HistorySkips struct {
	Entries      int64 `json:"entries"`
	Skips        int64 `json:"skips"` // skipped = true or ended with the next button
	Chosen       int64 `json:"chosen"`
	ChosenSkips  int64 `json:"chosenSkips"`
	Passive      int64 `json:"passive"`
	PassiveSkips int64 `json:"passiveSkips"`
}

// TrackSources is the answer of GET /api/track/{id}/sources.
type TrackSources struct {
	ContextSince     *time.Time    `json:"contextSince"`
	SkipTrackerSince *time.Time    `json:"skipTrackerSince"`
	UnknownPlays     int64         `json:"unknownPlays"` // plays without stored source (older, imported)
	Sources          []TrackSource `json:"sources"`
	History          HistorySkips  `json:"history"`
}

// historySkip is the skip condition for streaming_history (alias h).
const historySkip = `(h.skipped IS TRUE OR h.reason_end = 'fwdbtn')`

// TrackSources returns plays and skips of a track per source.
func (s *Service) TrackSources(ctx context.Context, u *db.User, trackID string) (*TrackSources, error) {
	r := &TrackSources{Sources: []TrackSource{}}
	since, err := s.contextSince(ctx, u)
	if err != nil {
		return nil, err
	}
	r.ContextSince = since
	if err := s.Pool.QueryRow(ctx, `SELECT min(started_at) FROM playback_events WHERE user_id = $1`, u.ID).
		Scan(&r.SkipTrackerSince); err != nil {
		return nil, err
	}
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE NOT `+knownPlays+`)
		FROM plays p WHERE p.user_id = $1 AND p.track_id = $2`, u.ID, trackID).Scan(&r.UnknownPlays); err != nil {
		return nil, err
	}
	rows, err := s.Pool.Query(ctx, `WITH pl AS (
			SELECT `+sourceType+` AS typ, `+sourceKey("p")+` AS uri, count(*) AS plays
			FROM plays p WHERE p.user_id = $1 AND p.track_id = $2 AND `+knownPlays+` GROUP BY 1, 2),
		ev AS (SELECT `+sourceTypeOf("playback_events")+` AS typ, `+sourceKey("playback_events")+` AS uri,
				count(*) AS events, count(*) FILTER (WHERE skipped) AS skips
			FROM playback_events WHERE user_id = $1 AND track_id = $2 GROUP BY 1, 2),
		x AS (SELECT coalesce(pl.typ, ev.typ) AS typ, coalesce(pl.uri, ev.uri) AS uri,
				coalesce(pl.plays, 0) AS plays, coalesce(ev.events, 0) AS events, coalesce(ev.skips, 0) AS skips
			FROM pl FULL JOIN ev ON ev.uri = pl.uri)
		SELECT x.uri, x.typ, `+sourceNames+`, x.plays, x.events, x.skips
		FROM x `+sourceJoins+` ORDER BY x.plays + x.events DESC, x.uri`, u.ID, trackID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var x TrackSource
		if err := rows.Scan(&x.URI, &x.Type, &x.ID, &x.Name, &x.Image, &x.Plays, &x.Events, &x.Skips); err != nil {
			rows.Close()
			return nil, err
		}
		r.Sources = append(r.Sources, x)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	h := &r.History
	err = s.Pool.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE `+historySkip+`),
			count(*) FILTER (WHERE h.reason_start = 'clickrow'),
			count(*) FILTER (WHERE h.reason_start = 'clickrow' AND `+historySkip+`),
			count(*) FILTER (WHERE h.reason_start IN ('trackdone', 'fwdbtn')),
			count(*) FILTER (WHERE h.reason_start IN ('trackdone', 'fwdbtn') AND `+historySkip+`)
		FROM streaming_history h WHERE h.user_id = $1 AND h.track_id = $2`, u.ID, trackID).
		Scan(&h.Entries, &h.Skips, &h.Chosen, &h.ChosenSkips, &h.Passive, &h.PassiveSkips)
	return r, err
}

// SourceSong is one track played from a source.
type SourceSong struct {
	Track        json.RawMessage `json:"track"` // light documents (null when not in the catalog)
	Album        json.RawMessage `json:"album"`
	Artist       json.RawMessage `json:"artist"`
	TrackID      string          `json:"trackId"`
	Plays        int64           `json:"plays"`  // plays >= 30 s started from this source
	Events       int64           `json:"events"` // skip tracker playbacks in this source
	Skips        int64           `json:"skips"`
	LastPlayedAt *time.Time      `json:"lastPlayedAt"`
}

// SourceArtist is an artist played from a source.
type SourceArtist struct {
	Artist json.RawMessage `json:"artist"`
	Plays  int64           `json:"plays"`
}

// SourceDetail is the answer of GET /api/sources/detail.
type SourceDetail struct {
	Source        Source         `json:"source"` // count/share/events/skips in the range
	ContextSince  *time.Time     `json:"contextSince"`
	FirstPlayedAt *time.Time     `json:"firstPlayedAt"` // in the range
	LastPlayedAt  *time.Time     `json:"lastPlayedAt"`
	Tracks        int64          `json:"tracks"` // different songs played from the source
	Timeline      []SourcePeriod `json:"timeline"`
	Hours         []int64        `json:"hours"` // plays per hour of day (0–23, user's timezone)
	Songs         []SourceSong   `json:"songs"` // most played first (also songs only skipped)
	MostSkipped   []SourceSong   `json:"mostSkipped"`
	Artists       []SourceArtist `json:"artists"`
}

// SourcePeriod is one period of a source timeline.
type SourcePeriod struct {
	Date  string `json:"date"` // start of the period, YYYY-MM-DD in the user's timezone
	Count int64  `json:"count"`
}

// SourceDetail returns the plays and skips of one source (key = uri of
// Source: a context URI, "collection" or "none") in start < time < end.
// nb limits the songs. Returns nil when the key is empty.
func (s *Service) SourceDetail(ctx context.Context, u *db.User, key string, start, end time.Time, split string, nb int) (*SourceDetail, error) {
	if key == "" {
		return nil, nil
	}
	d := &SourceDetail{Timeline: []SourcePeriod{}, Hours: make([]int64, 24), Songs: []SourceSong{}, MostSkipped: []SourceSong{},
		Artists: []SourceArtist{}}
	since, err := s.contextSince(ctx, u)
	if err != nil {
		return nil, err
	}
	d.ContextSince = since
	x := &d.Source
	if err := s.Pool.QueryRow(ctx, `WITH x AS (SELECT $2::text AS uri, CASE WHEN $2 IN ('collection', 'none') THEN $2
			ELSE split_part($2, ':', 2) END AS typ)
		SELECT x.uri, x.typ, `+sourceNames+` FROM x `+sourceJoins, u.ID, key).
		Scan(&x.URI, &x.Type, &x.ID, &x.Name, &x.Image); err != nil {
		return nil, err
	}

	// $1 user, $2/$3 range, $4 key
	base := `FROM plays p WHERE p.user_id = $1 AND NOT p.blacklisted AND p.played_at > $2 AND p.played_at < $3 AND ` +
		knownPlays + ` AND ` + sourceKey("p") + ` = $4`
	events := `FROM playback_events e WHERE e.user_id = $1 AND e.item_type = 'track' AND e.started_at > $2 AND e.started_at < $3
		AND ` + sourceKey("e") + ` = $4`
	var known int64
	if err := s.Pool.QueryRow(ctx, `SELECT count(*), coalesce(sum(p.duration_ms), 0), min(p.played_at), max(p.played_at),
			count(DISTINCT p.track_id),
			(SELECT count(*) FROM plays k WHERE k.user_id = $1 AND NOT k.blacklisted AND k.played_at > $2 AND k.played_at < $3
				AND k.context_type IS NOT NULL),
			(SELECT count(*) `+events+`), (SELECT count(*) FILTER (WHERE e.skipped) `+events+`) `+base,
		u.ID, start, end, key).Scan(&x.Count, &x.DurationMs, &d.FirstPlayedAt, &d.LastPlayedAt, &d.Tracks, &known,
		&x.Events, &x.Skips); err != nil {
		return nil, err
	}
	if known > 0 {
		x.Share = float64(x.Count) / float64(known)
	}

	if split == "" {
		split = "month"
	}
	rows, err := s.Pool.Query(ctx, `SELECT to_char(date_trunc($5, p.played_at AT TIME ZONE $6), 'YYYY-MM-DD'), count(*) `+base+`
		GROUP BY 1 ORDER BY 1`, u.ID, start, end, key, split, s.tz(u))
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var p SourcePeriod
		if err := rows.Scan(&p.Date, &p.Count); err != nil {
			rows.Close()
			return nil, err
		}
		d.Timeline = append(d.Timeline, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	rows, err = s.Pool.Query(ctx, `SELECT extract(hour FROM p.played_at AT TIME ZONE $5)::int, count(*) `+base+` GROUP BY 1`,
		u.ID, start, end, key, s.tz(u))
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var h int
		var n int64
		if err := rows.Scan(&h, &n); err != nil {
			rows.Close()
			return nil, err
		}
		if h >= 0 && h < 24 {
			d.Hours[h] = n
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// songs: plays and skip tracker playbacks from this source
	songs := `WITH pl AS (SELECT p.track_id, count(*) AS plays, max(p.played_at) AS last ` + base + ` GROUP BY 1),
		ev AS (SELECT e.track_id, count(*) AS events, count(*) FILTER (WHERE e.skipped) AS skips ` + events + ` GROUP BY 1),
		x AS (SELECT coalesce(pl.track_id, ev.track_id) AS track_id, coalesce(pl.plays, 0) AS plays,
				coalesce(ev.events, 0) AS events, coalesce(ev.skips, 0) AS skips, pl.last
			FROM pl FULL JOIN ev ON ev.track_id = pl.track_id)
		SELECT ` + skipDocs + `, x.track_id, x.plays, x.events, x.skips, x.last FROM x ` + skipJoins
	scan := func(q string, args ...any) ([]SourceSong, error) {
		rows, err := s.Pool.Query(ctx, q, args...)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		out := []SourceSong{}
		for rows.Next() {
			var x SourceSong
			var name, artist string
			if err := rows.Scan(&x.Track, &x.Album, &x.Artist, &name, &artist, &x.TrackID, &x.Plays, &x.Events, &x.Skips,
				&x.LastPlayedAt); err != nil {
				return nil, err
			}
			out = append(out, x)
		}
		return out, rows.Err()
	}
	if d.Songs, err = scan(songs+` ORDER BY x.plays DESC, x.events DESC, x.track_id LIMIT $5`, u.ID, start, end, key, nb); err != nil {
		return nil, err
	}
	// most skipped: at least 2 playbacks, by skip rate
	if d.MostSkipped, err = scan(songs+` WHERE x.skips > 0 AND x.events >= 2
		ORDER BY x.skips::float8 / x.events DESC, x.skips DESC, x.track_id LIMIT 20`, u.ID, start, end, key); err != nil {
		return nil, err
	}

	rows, err = s.Pool.Query(ctx, `SELECT ys_light_artist_json(ar), c.n FROM (SELECT p.primary_artist_id AS id, count(*) AS n `+base+`
		GROUP BY 1 ORDER BY 2 DESC, 1 LIMIT 10) c JOIN artists ar ON ar.id = c.id ORDER BY c.n DESC, c.id`, u.ID, start, end, key)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var a SourceArtist
		if err := rows.Scan(&a.Artist, &a.Plays); err != nil {
			return nil, err
		}
		d.Artists = append(d.Artists, a)
	}
	return d, rows.Err()
}
