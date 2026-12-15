package stats

import (
	"context"
	"encoding/json"
	"time"

	"yourspotify-extended/internal/db"
)

// SkipReport is the answer of /api/skips.
type SkipReport struct {
	TrackedSince *time.Time     `json:"trackedSince"` // first playback event of the user
	Totals       SkipTotals     `json:"totals"`
	Songs        []SkipSong     `json:"songs"`     // measured by the skip tracker
	Estimated    []EstimatedEnd `json:"estimated"` // heuristic from the plays history
	// From the Spotify data export (streaming_history, also plays < 30 s).
	HistoryRange  *HistoryRange `json:"historyRange"` // nil: no export imported
	HistoryTotals HistorySkips  `json:"historyTotals"`
	History       []HistorySong `json:"history"`
}

// HistoryRange is the time span of the imported export entries.
type HistoryRange struct {
	First time.Time `json:"first"`
	Last  time.Time `json:"last"`
}

// HistorySong is one track with skips in the data export.
type HistorySong struct {
	HistorySkips
	TrackID    string          `json:"trackId"`
	TrackName  string          `json:"trackName"`  // name from the export (also without catalog entry)
	ArtistName string          `json:"artistName"` // album artist from the export
	SkipRate   float64         `json:"skipRate"`
	Track      json.RawMessage `json:"track"` // null when the track is not in the catalog
	Album      json.RawMessage `json:"album"`
	Artist     json.RawMessage `json:"artist"`
}

// SkipTotals counts playback events in the range.
type SkipTotals struct {
	Events int64 `json:"events"`
	Skips  int64 `json:"skips"`
}

// SkipSong is one track with measured skips (playback_events).
type SkipSong struct {
	TrackID          string          `json:"-"`
	TrackName        string          `json:"-"`
	ArtistName       string          `json:"-"`
	Track            json.RawMessage `json:"track"`  // light track document
	Album            json.RawMessage `json:"album"`  // light album document
	Artist           json.RawMessage `json:"artist"` // light document of the first artist
	Plays            int64           `json:"plays"`  // playback events
	Skips            int64           `json:"skips"`
	SkipRate         float64         `json:"skipRate"`
	AvgListenedMs    float64         `json:"avgListenedMs"`
	AvgListenedRatio float64         `json:"avgListenedRatio"` // per event progress/duration (max 1), averaged
	LastSkippedAt    *time.Time      `json:"lastSkippedAt"`    // ended_at of the last skip
	// Playbacks per source (playlist, liked songs, ...): a song skipped in
	// one source can be liked in another.
	Sources []TrackSource `json:"sources"`
}

// EstimatedEnd is one track with plays that probably ended early.
type EstimatedEnd struct {
	TrackID    string          `json:"-"`
	TrackName  string          `json:"-"`
	ArtistName string          `json:"-"`
	Track      json.RawMessage `json:"track"`
	Album      json.RawMessage `json:"album"`
	Artist     json.RawMessage `json:"artist"`
	Plays      int64           `json:"plays"`
	EarlyEnds  int64           `json:"earlyEnds"`
	Rate       float64         `json:"rate"`
}

// Early end heuristic (plays have no listened time, played_at is the END of
// a play): a play ended early when the time since the previous play ended is
// shorter than 80 % of its duration and at least 20 s shorter than its
// duration. Plays below 30 s are never stored, so these are partial plays of
// at least 30 s.
const (
	earlyEndRatio  = 0.8
	earlyEndMargin = 20 * time.Second
)

// skipDocs selects the light documents of a track (alias t) plus names.
const skipDocs = `CASE WHEN t.id IS NULL THEN NULL ELSE ys_light_track_json(t) END,
	CASE WHEN al.id IS NULL THEN NULL ELSE ys_light_album_json(al) END,
	CASE WHEN ar.id IS NULL THEN NULL ELSE ys_light_artist_json(ar) END,
	coalesce(t.name, ''), coalesce(ar.name, '')`

const skipJoins = `LEFT JOIN tracks t ON t.id = x.track_id
	LEFT JOIN albums al ON al.id = t.album_id
	LEFT JOIN artists ar ON ar.id = t.artist_ids[1]`

// SkipReport computes the skip report for start < time < end. nb and offset
// page both lists. songs only lists tracks with at least one skip, estimated
// only tracks with at least 2 plays and one early end.
func (s *Service) SkipReport(ctx context.Context, u *db.User, start, end time.Time, nb, offset int) (*SkipReport, error) {
	r := &SkipReport{Songs: []SkipSong{}, Estimated: []EstimatedEnd{}}
	if err := s.Pool.QueryRow(ctx, `SELECT min(started_at) FROM playback_events WHERE user_id = $1`, u.ID).
		Scan(&r.TrackedSince); err != nil {
		return nil, err
	}
	if err := s.Pool.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE skipped) FROM playback_events
		WHERE user_id = $1 AND item_type = 'track' AND started_at > $2 AND started_at < $3`, u.ID, start, end).
		Scan(&r.Totals.Events, &r.Totals.Skips); err != nil {
		return nil, err
	}

	rows, err := s.Pool.Query(ctx, `WITH x AS (
			SELECT track_id, count(*) AS plays, count(*) FILTER (WHERE skipped) AS skips,
				avg(progress_ms)::float8 AS avg_ms,
				avg(least(progress_ms::float8 / nullif(duration_ms, 0), 1)) AS avg_ratio,
				max(ended_at) FILTER (WHERE skipped) AS last_skip
			FROM playback_events WHERE user_id = $1 AND item_type = 'track' AND started_at > $2 AND started_at < $3
			GROUP BY track_id HAVING count(*) FILTER (WHERE skipped) > 0)
		SELECT x.track_id, x.plays, x.skips, x.skips::float8 / x.plays, x.avg_ms, coalesce(x.avg_ratio, 0), x.last_skip,
			`+skipDocs+`
		FROM x `+skipJoins+`
		ORDER BY x.skips DESC, x.skips::float8 / x.plays DESC, x.track_id COLLATE "C"
		OFFSET $4 LIMIT $5`, u.ID, start, end, offset, nb)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var x SkipSong
		if err := rows.Scan(&x.TrackID, &x.Plays, &x.Skips, &x.SkipRate, &x.AvgListenedMs, &x.AvgListenedRatio,
			&x.LastSkippedAt, &x.Track, &x.Album, &x.Artist, &x.TrackName, &x.ArtistName); err != nil {
			rows.Close()
			return nil, err
		}
		r.Songs = append(r.Songs, x)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if err := s.skipSources(ctx, u, start, end, r.Songs); err != nil {
		return nil, err
	}
	if err := s.historySkips(ctx, u, start, end, nb, offset, r); err != nil {
		return nil, err
	}

	// The window starts a day before the range so the first play in the
	// range still has its predecessor.
	rows, err = s.Pool.Query(ctx, `WITH w AS (
			SELECT track_id, played_at, duration_ms,
				extract(epoch FROM played_at - lag(played_at) OVER (ORDER BY played_at, id)) * 1000 AS gap_ms
			FROM plays WHERE user_id = $1 AND NOT blacklisted
				AND played_at > $2::timestamptz - interval '1 day' AND played_at < $3),
		x AS (SELECT track_id, count(*) AS plays,
				count(*) FILTER (WHERE gap_ms IS NOT NULL AND gap_ms < $6::float8 * duration_ms
					AND gap_ms < duration_ms - $7::bigint) AS early
			FROM w WHERE played_at > $2 GROUP BY track_id)
		SELECT x.track_id, x.plays, x.early, x.early::float8 / x.plays, `+skipDocs+`
		FROM x `+skipJoins+`
		WHERE x.plays >= 2 AND x.early > 0
		ORDER BY x.early DESC, x.early::float8 / x.plays DESC, x.track_id COLLATE "C"
		OFFSET $4 LIMIT $5`, u.ID, start, end, offset, nb, earlyEndRatio, earlyEndMargin.Milliseconds())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var x EstimatedEnd
		if err := rows.Scan(&x.TrackID, &x.Plays, &x.EarlyEnds, &x.Rate, &x.Track, &x.Album, &x.Artist,
			&x.TrackName, &x.ArtistName); err != nil {
			return nil, err
		}
		r.Estimated = append(r.Estimated, x)
	}
	return r, rows.Err()
}

// skipSources adds the playbacks per source to the songs.
func (s *Service) skipSources(ctx context.Context, u *db.User, start, end time.Time, songs []SkipSong) error {
	if len(songs) == 0 {
		return nil
	}
	ids := make([]string, len(songs))
	idx := map[string]int{}
	for i := range songs {
		ids[i], idx[songs[i].TrackID] = songs[i].TrackID, i
		songs[i].Sources = []TrackSource{}
	}
	rows, err := s.Pool.Query(ctx, `WITH x AS (
			SELECT track_id, `+sourceTypeOf("playback_events")+` AS typ, `+sourceKey("playback_events")+` AS uri,
				count(*) AS events, count(*) FILTER (WHERE skipped) AS skips
			FROM playback_events WHERE user_id = $1 AND item_type = 'track' AND started_at > $2 AND started_at < $3
				AND track_id = ANY($4) GROUP BY 1, 2, 3)
		SELECT x.track_id, x.uri, x.typ, `+sourceNames+`, x.events, x.skips
		FROM x `+sourceJoins+` ORDER BY x.track_id, x.events DESC, x.uri`, u.ID, start, end, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var x TrackSource
		if err := rows.Scan(&id, &x.URI, &x.Type, &x.ID, &x.Name, &x.Image, &x.Events, &x.Skips); err != nil {
			return err
		}
		songs[idx[id]].Sources = append(songs[idx[id]].Sources, x)
	}
	return rows.Err()
}

// historySkips fills the export part of the skip report (ts in the range).
func (s *Service) historySkips(ctx context.Context, u *db.User, start, end time.Time, nb, offset int, r *SkipReport) error {
	r.History = []HistorySong{}
	var first, last *time.Time
	if err := s.Pool.QueryRow(ctx, `SELECT min(ts), max(ts) FROM streaming_history WHERE user_id = $1 AND item_type = 'track'`,
		u.ID).Scan(&first, &last); err != nil {
		return err
	}
	if first == nil {
		return nil
	}
	r.HistoryRange = &HistoryRange{First: *first, Last: *last}
	counts := `count(*) AS n, count(*) FILTER (WHERE ` + historySkip + `) AS sk,
		count(*) FILTER (WHERE h.reason_start = 'clickrow') AS ch,
		count(*) FILTER (WHERE h.reason_start = 'clickrow' AND ` + historySkip + `) AS ch_sk,
		count(*) FILTER (WHERE h.reason_start IN ('trackdone', 'fwdbtn')) AS pa,
		count(*) FILTER (WHERE h.reason_start IN ('trackdone', 'fwdbtn') AND ` + historySkip + `) AS pa_sk`
	where := `h.user_id = $1 AND h.item_type = 'track' AND h.track_id IS NOT NULL AND h.ts > $2 AND h.ts < $3`
	t := &r.HistoryTotals
	if err := s.Pool.QueryRow(ctx, `SELECT `+counts+` FROM streaming_history h WHERE `+where, u.ID, start, end).
		Scan(&t.Entries, &t.Skips, &t.Chosen, &t.ChosenSkips, &t.Passive, &t.PassiveSkips); err != nil {
		return err
	}
	rows, err := s.Pool.Query(ctx, `WITH x AS (
			SELECT h.track_id, `+counts+`, max(h.track_name) AS tn, max(h.artist_name) AS an
			FROM streaming_history h WHERE `+where+` GROUP BY h.track_id
			HAVING count(*) FILTER (WHERE `+historySkip+`) > 0)
		SELECT x.*, `+skipDocs+`
		FROM x `+skipJoins+`
		ORDER BY x.sk DESC, x.sk::float8 / x.n DESC, x.track_id COLLATE "C"
		OFFSET $4 LIMIT $5`, u.ID, start, end, offset, nb)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var x HistorySong
		var tn, an *string
		var tName, aName string
		if err := rows.Scan(&x.TrackID, &x.Entries, &x.Skips, &x.Chosen, &x.ChosenSkips, &x.Passive, &x.PassiveSkips,
			&tn, &an, &x.Track, &x.Album, &x.Artist, &tName, &aName); err != nil {
			return err
		}
		x.TrackName, x.ArtistName = tName, aName
		if tn != nil && tName == "" {
			x.TrackName = *tn
		}
		if an != nil && aName == "" {
			x.ArtistName = *an
		}
		if x.Entries > 0 {
			x.SkipRate = float64(x.Skips) / float64(x.Entries)
		}
		r.History = append(r.History, x)
	}
	return rows.Err()
}
