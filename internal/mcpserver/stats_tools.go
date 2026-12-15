package mcpserver

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"yourspotify-extended/internal/playlists"
	"yourspotify-extended/internal/spotify"
)

// artistNames returns the SQL expression for the comma separated artist
// names of an artist id array column (in array order).
func artistNames(col string) string {
	return fmt.Sprintf(`coalesce((SELECT string_agg(a.name, ', ' ORDER BY x.ord) FROM unnest(%s) WITH ORDINALITY AS x(id, ord)
		JOIN artists a ON a.id = x.id), '')`, col)
}

// imageURL returns the SQL expression for the URL of the image closest to
// 300 px width from an images jsonb column (Spotify image list), or an empty string.
func imageURL(col string) string {
	return fmt.Sprintf(`coalesce((SELECT i->>'url' FROM jsonb_array_elements(%s) AS i
		ORDER BY abs(coalesce((i->>'width')::int, 300) - 300) LIMIT 1), '')`, col)
}

// baseWhere filters the plays of the user ($1) in [$2, $3), without blacklisted artists.
const baseWhere = `p.user_id = $1 AND NOT p.blacklisted AND p.played_at >= $2 AND p.played_at < $3`

func (t *tools) registerStats(s *mcp.Server) {
	addTool(s, t, &mcp.Tool{Name: "listening_summary", Annotations: readLocal("Listening summary"),
		Description: "Overview of a period: number of plays, listening minutes (sum of track lengths), distinct tracks/artists/albums, top 5 tracks/artists/albums by play count (with image_url), and the same totals for the previous period of equal length with change in percent (not for period=all). Default period last30."},
		t.listeningSummary)
	addTool(s, t, &mcp.Tool{Name: "top_tracks", Annotations: readLocal("Top tracks"),
		Description: "Most played tracks of a period, ranked by play count (metric=count, default) or by listening minutes (metric=duration). Each entry: rank, track_id, uri, name, artists, album, image_url (album cover), plays, minutes, share_percent of all plays (or minutes) in the period. limit 1-100 (default 20), offset for paging. Default period last30."},
		t.topTracks)
	addTool(s, t, &mcp.Tool{Name: "top_artists", Annotations: readLocal("Top artists"),
		Description: "Most played artists of a period (by primary artist of each track), ranked by play count (metric=count, default) or listening minutes (metric=duration). Each entry: rank, artist_id, uri, name, genres, image_url (artist photo), plays, minutes, distinct_tracks, share_percent. limit 1-100 (default 20), offset for paging. Default period last30."},
		t.topArtists)
	addTool(s, t, &mcp.Tool{Name: "top_albums", Annotations: readLocal("Top albums"),
		Description: "Most played albums of a period, ranked by play count (metric=count, default) or listening minutes (metric=duration). Each entry: rank, album_id, uri, name, artists, release_date, image_url (cover), plays, minutes, distinct_tracks, share_percent. limit 1-100 (default 20), offset for paging. Default period last30."},
		t.topAlbums)
	addTool(s, t, &mcp.Tool{Name: "listening_history", Annotations: readLocal("Listening history"),
		Description: "Plays newest first: played_at (end of the play, user timezone), track, artists, album, track uri, track length. Optional filters: period (default all), artist (id/URI, any artist of the track), track (id/URI). limit 1-200 (default 50), offset for paging; has_more tells whether more plays exist."},
		t.listeningHistory)
	addTool(s, t, &mcp.Tool{Name: "track_stats", Annotations: readLocal("Track stats"),
		Description: "All-time statistics of one track (Spotify id, URI or URL): total plays and minutes, first and last play, best 3 months, plays per hour of day (array of 24 counts, index = hour in user timezone), rank among all tracks by play count, last 5 plays; track.image_url is the album cover."},
		t.trackStats)
	addTool(s, t, &mcp.Tool{Name: "artist_stats", Annotations: readLocal("Artist stats"),
		Description: "All-time statistics of one artist (Spotify id, URI or URL), counting plays where the artist is the primary (first) artist: plays, minutes, distinct tracks, first and last play, best 3 months, plays per hour of day (24 counts), rank among all artists, top 10 tracks and top 5 albums (each with image_url), artist.image_url. plays_including_features also counts tracks where the artist is featured."},
		t.artistStats)
	addTool(s, t, &mcp.Tool{Name: "album_stats", Annotations: readLocal("Album stats"),
		Description: "All-time statistics of one album (Spotify id, URI or URL): plays, minutes, distinct tracks, first and last play, best 3 months, plays per hour of day (24 counts), rank among all albums, and the album's tracks with their play counts; album.image_url is the cover."},
		t.albumStats)
	addTool(s, t, &mcp.Tool{Name: "time_patterns", Annotations: readLocal("Time patterns"),
		Description: "When the user listens in a period: plays and minutes per hour of day (0-23) and per weekday (Monday-Sunday), in the user's timezone, by end time of the play. Optional timeline with plays and minutes per day, week (starting Monday) or month. Default period last30."},
		t.timePatterns)
	addTool(s, t, &mcp.Tool{Name: "sessions", Annotations: readLocal("Listening sessions"),
		Description: "Longest listening sessions of a period. A new session starts when the gap between the end of the previous play and the start of the next play (played_at minus track length) is more than 10 minutes. Each session: start, end, duration_minutes, plays, distinct_tracks, top artists; with include_tracks also the track list (max 100 per session). limit 1-50 (default 5). Default period last30."},
		t.sessions)
	addTool(s, t, &mcp.Tool{Name: "skip_report", Annotations: readLocal("Skip report"),
		Description: "Skips in a period, in two clearly separated parts. measured: from the skip tracker (only since it started, see tracker_since): playback events, skips, skip rate, average listened ms, per track and in total. estimated: from stored plays for any period: a play counts as an estimated early end when the time since the previous play ended is below 80% of the track length and more than 20 s shorter than the track. Plays under 30 s are never stored, so real skips are under-counted there. limit 1-100 tracks per part (default 20), min_events = minimum events/plays for a track to be listed (default 2). Default period last30."},
		t.skipReport)
	addTool(s, t, &mcp.Tool{Name: "rediscover", Annotations: readLocal("Rediscover tracks"),
		Description: "Tracks the user played often in the past (at least min_plays, default 5) but not in the last days (default 90). Sorted by play count. Each entry: track, artists, uri, image_url, plays, first and last play. limit 1-100 (default 20)."},
		t.rediscover)
	addTool(s, t, &mcp.Tool{Name: "search_my_library", Annotations: readLocal("Search listening history"),
		Description: "Find tracks, artists or albums the user has listened to, by name (case-insensitive substring). Returns ids, URIs, image_url, play counts and last play. Use it to get ids for the *_stats tools. type: all (default), track, artist, album. limit 1-50 per type (default 10)."},
		t.searchMyLibrary)
	addTool(s, t, &mcp.Tool{Name: "listening_sources", Annotations: readLocal("Listening sources"),
		Description: "Where the user listens from: liked songs (type collection), playlists, albums, artists, or none (search, single tracks, radio). Stored only since context_since; older and imported plays count as unknown. Without track_id: totals, plays per type, top sources (name, plays, share, skip tracker events and skips in that source) and a monthly timeline for the period (default last30). With track_id: per source the plays, playbacks and skips of that track (a track skipped while running the liked songs in the background can be liked in a mood playlist), plus skips from the imported Spotify data export (chosen = started by click, passive = started automatically). limit 1-100 sources (default 20)."},
		t.listeningSources)
	addTool(s, t, &mcp.Tool{Name: "spotify_top_history", Annotations: readLocal("Spotify top list history"),
		Description: "Spotify's own top lists of the user (what Spotify ranks as top tracks/artists), stored once a day since the server runs; Spotify itself only shows the current state. kind: tracks (default) or artists. time_range: short_term (~4 weeks, default), medium_term (~6 months), long_term (~1 year). Returns the stored snapshots (a new one only when the list changed) and the entries of the newest snapshot (or snapshot_id) with rank, previous rank (null = new), best rank, first seen, plus entries that dropped out."},
		t.spotifyTopHistory)
}

type topHistoryIn struct {
	Kind       string `json:"kind,omitempty" jsonschema:"tracks (default) or artists"`
	TimeRange  string `json:"time_range,omitempty" jsonschema:"short_term (default), medium_term or long_term"`
	SnapshotID int64  `json:"snapshot_id,omitempty" jsonschema:"Id of an older snapshot; default the newest"`
}

func (t *tools) spotifyTopHistory(ctx context.Context, c *caller, in topHistoryIn) (any, error) {
	kind, rng := in.Kind, in.TimeRange
	if kind == "" {
		kind = "tracks"
	}
	if rng == "" {
		rng = "short_term"
	}
	if !slices.Contains(playlists.TopKinds, kind) || !slices.Contains(playlists.TopRanges, rng) {
		return nil, fmt.Errorf("kind must be tracks or artists, time_range short_term, medium_term or long_term")
	}
	return t.d.Playlists.TopHistory(ctx, c.user, kind, rng, in.SnapshotID)
}

type sourcesIn struct {
	periodIn
	TrackID string `json:"track_id,omitempty" jsonschema:"Track id or spotify:track: URI; when set, the sources of this track (period ignored)"`
	Limit   int    `json:"limit,omitempty" jsonschema:"Number of sources, 1-100, default 20"`
}

func (t *tools) listeningSources(ctx context.Context, c *caller, in sourcesIn) (any, error) {
	if id := strings.TrimPrefix(strings.TrimSpace(in.TrackID), "spotify:track:"); id != "" {
		return t.d.Stats.TrackSources(ctx, c.user, id)
	}
	p, err := c.period(in.periodIn, "last30")
	if err != nil {
		return nil, err
	}
	return t.d.Stats.Sources(ctx, c.user, p.Start, p.End, "month", clamp(in.Limit, 20, 100))
}

// ---------- totals and top lists ----------

type totals struct {
	Plays           int64   `json:"plays"`
	Minutes         float64 `json:"listening_minutes"`
	DistinctTracks  int64   `json:"distinct_tracks"`
	DistinctArtists int64   `json:"distinct_artists"`
	DistinctAlbums  int64   `json:"distinct_albums"`
	ms              int64
}

func (t *tools) totals(ctx context.Context, c *caller, p period) (totals, error) {
	var x totals
	err := t.d.Pool.QueryRow(ctx, `SELECT count(*), coalesce(sum(p.duration_ms), 0)::bigint, count(DISTINCT p.track_id),
		count(DISTINCT p.primary_artist_id), count(DISTINCT p.album_id) FROM plays p WHERE `+baseWhere,
		c.user.ID, p.Start, p.End).Scan(&x.Plays, &x.ms, &x.DistinctTracks, &x.DistinctArtists, &x.DistinctAlbums)
	x.Minutes = minutes(x.ms)
	return x, err
}

func orderBy(metric string) (string, error) {
	switch metric {
	case "", "count":
		return "n DESC, ms DESC", nil
	case "duration":
		return "ms DESC, n DESC", nil
	}
	return "", userErrorf("metric: count or duration expected, got %q", metric)
}

type topTrack struct {
	Rank     int     `json:"rank"`
	ID       string  `json:"track_id"`
	URI      string  `json:"uri"`
	Name     string  `json:"name"`
	Artists  string  `json:"artists"`
	Album    string  `json:"album"`
	ImageURL string  `json:"image_url,omitempty"`
	Plays    int64   `json:"plays"`
	Minutes  float64 `json:"minutes"`
	SharePct float64 `json:"share_percent"`
	ms       int64
}

func (t *tools) queryTopTracks(ctx context.Context, c *caller, p period, order string, limit, offset int) ([]topTrack, error) {
	rows, err := t.d.Pool.Query(ctx, `WITH agg AS (
			SELECT p.track_id, count(*) AS n, sum(p.duration_ms)::bigint AS ms FROM plays p WHERE `+baseWhere+`
			GROUP BY p.track_id ORDER BY `+order+`, p.track_id LIMIT $4 OFFSET $5)
		SELECT agg.track_id, agg.n, agg.ms, coalesce(t.name, ''), coalesce(nullif(t.uri, ''), 'spotify:track:' || agg.track_id),
			`+artistNames("t.artist_ids")+`, coalesce(al.name, ''), `+imageURL("al.images")+`
		FROM agg LEFT JOIN tracks t ON t.id = agg.track_id LEFT JOIN albums al ON al.id = t.album_id
		ORDER BY `+order+`, agg.track_id`, c.user.ID, p.Start, p.End, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []topTrack{}
	for rows.Next() {
		x := topTrack{Rank: offset + len(out) + 1}
		if err := rows.Scan(&x.ID, &x.Plays, &x.ms, &x.Name, &x.URI, &x.Artists, &x.Album, &x.ImageURL); err != nil {
			return nil, err
		}
		x.Minutes = minutes(x.ms)
		out = append(out, x)
	}
	return out, rows.Err()
}

type topArtist struct {
	Rank           int     `json:"rank"`
	ID             string  `json:"artist_id"`
	URI            string  `json:"uri"`
	Name           string  `json:"name"`
	Genres         string  `json:"genres,omitempty"`
	ImageURL       string  `json:"image_url,omitempty"`
	Plays          int64   `json:"plays"`
	Minutes        float64 `json:"minutes"`
	DistinctTracks int64   `json:"distinct_tracks"`
	SharePct       float64 `json:"share_percent"`
	ms             int64
}

func (t *tools) queryTopArtists(ctx context.Context, c *caller, p period, order string, limit, offset int) ([]topArtist, error) {
	rows, err := t.d.Pool.Query(ctx, `WITH agg AS (
			SELECT p.primary_artist_id AS id, count(*) AS n, sum(p.duration_ms)::bigint AS ms, count(DISTINCT p.track_id) AS dt
			FROM plays p WHERE `+baseWhere+`
			GROUP BY p.primary_artist_id ORDER BY `+order+`, p.primary_artist_id LIMIT $4 OFFSET $5)
		SELECT agg.id, agg.n, agg.ms, agg.dt, coalesce(a.name, ''), coalesce(nullif(a.uri, ''), 'spotify:artist:' || agg.id),
			coalesce(array_to_string(a.genres[1:3], ', '), ''), `+imageURL("a.images")+`
		FROM agg LEFT JOIN artists a ON a.id = agg.id
		ORDER BY `+order+`, agg.id`, c.user.ID, p.Start, p.End, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []topArtist{}
	for rows.Next() {
		x := topArtist{Rank: offset + len(out) + 1}
		if err := rows.Scan(&x.ID, &x.Plays, &x.ms, &x.DistinctTracks, &x.Name, &x.URI, &x.Genres, &x.ImageURL); err != nil {
			return nil, err
		}
		x.Minutes = minutes(x.ms)
		out = append(out, x)
	}
	return out, rows.Err()
}

type topAlbum struct {
	Rank           int     `json:"rank"`
	ID             string  `json:"album_id"`
	URI            string  `json:"uri"`
	Name           string  `json:"name"`
	Artists        string  `json:"artists"`
	ReleaseDate    string  `json:"release_date,omitempty"`
	ImageURL       string  `json:"image_url,omitempty"`
	Plays          int64   `json:"plays"`
	Minutes        float64 `json:"minutes"`
	DistinctTracks int64   `json:"distinct_tracks"`
	SharePct       float64 `json:"share_percent"`
	ms             int64
}

func (t *tools) queryTopAlbums(ctx context.Context, c *caller, p period, order string, limit, offset int) ([]topAlbum, error) {
	rows, err := t.d.Pool.Query(ctx, `WITH agg AS (
			SELECT p.album_id AS id, count(*) AS n, sum(p.duration_ms)::bigint AS ms, count(DISTINCT p.track_id) AS dt
			FROM plays p WHERE `+baseWhere+`
			GROUP BY p.album_id ORDER BY `+order+`, p.album_id LIMIT $4 OFFSET $5)
		SELECT agg.id, agg.n, agg.ms, agg.dt, coalesce(al.name, ''), coalesce(nullif(al.uri, ''), 'spotify:album:' || agg.id),
			`+artistNames("al.artist_ids")+`, coalesce(al.release_date, ''), `+imageURL("al.images")+`
		FROM agg LEFT JOIN albums al ON al.id = agg.id
		ORDER BY `+order+`, agg.id`, c.user.ID, p.Start, p.End, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []topAlbum{}
	for rows.Next() {
		x := topAlbum{Rank: offset + len(out) + 1}
		if err := rows.Scan(&x.ID, &x.Plays, &x.ms, &x.DistinctTracks, &x.Name, &x.URI, &x.Artists, &x.ReleaseDate, &x.ImageURL); err != nil {
			return nil, err
		}
		x.Minutes = minutes(x.ms)
		out = append(out, x)
	}
	return out, rows.Err()
}

// share returns the share of an entry in percent, by plays or by minutes.
func share(metric string, plays, ms int64, tot totals) float64 {
	if metric == "duration" {
		return pct(float64(ms), float64(tot.ms))
	}
	return pct(float64(plays), float64(tot.Plays))
}

// ---------- listening_summary ----------

type summaryIn struct {
	periodIn
}

type comparison struct {
	Period         periodOut `json:"period"`
	Plays          int64     `json:"plays"`
	Minutes        float64   `json:"listening_minutes"`
	DistinctTracks int64     `json:"distinct_tracks"`
	PlaysChange    *float64  `json:"plays_change_percent"`
	MinutesChange  *float64  `json:"minutes_change_percent"`
}

func (t *tools) listeningSummary(ctx context.Context, c *caller, in summaryIn) (any, error) {
	p, err := c.period(in.periodIn, "last30")
	if err != nil {
		return nil, err
	}
	tot, err := t.totals(ctx, c, p)
	if err != nil {
		return nil, err
	}
	order, _ := orderBy("count")
	tracks, err := t.queryTopTracks(ctx, c, p, order, 5, 0)
	if err != nil {
		return nil, err
	}
	artists, err := t.queryTopArtists(ctx, c, p, order, 5, 0)
	if err != nil {
		return nil, err
	}
	albums, err := t.queryTopAlbums(ctx, c, p, order, 5, 0)
	if err != nil {
		return nil, err
	}
	for i := range tracks {
		tracks[i].SharePct = share("count", tracks[i].Plays, 0, tot)
	}
	for i := range artists {
		artists[i].SharePct = share("count", artists[i].Plays, 0, tot)
	}
	for i := range albums {
		albums[i].SharePct = share("count", albums[i].Plays, 0, tot)
	}
	out := map[string]any{
		"period": c.out(p), "plays": tot.Plays, "listening_minutes": tot.Minutes,
		"distinct_tracks": tot.DistinctTracks, "distinct_artists": tot.DistinctArtists, "distinct_albums": tot.DistinctAlbums,
		"top_tracks": tracks, "top_artists": artists, "top_albums": albums,
	}
	if !p.All {
		prev := p.previous()
		pt, err := t.totals(ctx, c, prev)
		if err != nil {
			return nil, err
		}
		out["previous_period"] = comparison{
			Period: c.out(prev), Plays: pt.Plays, Minutes: pt.Minutes, DistinctTracks: pt.DistinctTracks,
			PlaysChange:   change(float64(tot.Plays), float64(pt.Plays)),
			MinutesChange: change(float64(tot.ms), float64(pt.ms)),
		}
	}
	return out, nil
}

// ---------- top lists ----------

type topIn struct {
	periodIn
	Metric string `json:"metric,omitempty" jsonschema:"Ranking metric: count (number of plays, default) or duration (summed track length)"`
	Limit  int    `json:"limit,omitempty" jsonschema:"Number of entries, 1-100, default 20"`
	Offset int    `json:"offset,omitempty" jsonschema:"Entries to skip for paging, default 0"`
}

func (t *tools) topPrep(ctx context.Context, c *caller, in topIn) (period, string, int, int, totals, error) {
	p, err := c.period(in.periodIn, "last30")
	if err != nil {
		return p, "", 0, 0, totals{}, err
	}
	order, err := orderBy(in.Metric)
	if err != nil {
		return p, "", 0, 0, totals{}, err
	}
	if in.Offset < 0 {
		return p, "", 0, 0, totals{}, userErrorf("offset must not be negative")
	}
	tot, err := t.totals(ctx, c, p)
	return p, order, clamp(in.Limit, 20, 100), in.Offset, tot, err
}

func metricName(m string) string {
	if m == "duration" {
		return "duration"
	}
	return "count"
}

func (t *tools) topTracks(ctx context.Context, c *caller, in topIn) (any, error) {
	p, order, limit, offset, tot, err := t.topPrep(ctx, c, in)
	if err != nil {
		return nil, err
	}
	list, err := t.queryTopTracks(ctx, c, p, order, limit, offset)
	if err != nil {
		return nil, err
	}
	for i := range list {
		list[i].SharePct = share(in.Metric, list[i].Plays, list[i].ms, tot)
	}
	return map[string]any{"period": c.out(p), "metric": metricName(in.Metric), "total_plays": tot.Plays,
		"total_minutes": tot.Minutes, "distinct_tracks": tot.DistinctTracks, "tracks": list}, nil
}

func (t *tools) topArtists(ctx context.Context, c *caller, in topIn) (any, error) {
	p, order, limit, offset, tot, err := t.topPrep(ctx, c, in)
	if err != nil {
		return nil, err
	}
	list, err := t.queryTopArtists(ctx, c, p, order, limit, offset)
	if err != nil {
		return nil, err
	}
	for i := range list {
		list[i].SharePct = share(in.Metric, list[i].Plays, list[i].ms, tot)
	}
	return map[string]any{"period": c.out(p), "metric": metricName(in.Metric), "total_plays": tot.Plays,
		"total_minutes": tot.Minutes, "distinct_artists": tot.DistinctArtists, "artists": list}, nil
}

func (t *tools) topAlbums(ctx context.Context, c *caller, in topIn) (any, error) {
	p, order, limit, offset, tot, err := t.topPrep(ctx, c, in)
	if err != nil {
		return nil, err
	}
	list, err := t.queryTopAlbums(ctx, c, p, order, limit, offset)
	if err != nil {
		return nil, err
	}
	for i := range list {
		list[i].SharePct = share(in.Metric, list[i].Plays, list[i].ms, tot)
	}
	return map[string]any{"period": c.out(p), "metric": metricName(in.Metric), "total_plays": tot.Plays,
		"total_minutes": tot.Minutes, "distinct_albums": tot.DistinctAlbums, "albums": list}, nil
}

// ---------- listening_history ----------

type historyIn struct {
	periodIn
	Artist string `json:"artist,omitempty" jsonschema:"Only plays of tracks with this artist (any position): Spotify artist id, URI or URL"`
	Track  string `json:"track,omitempty" jsonschema:"Only plays of this track: Spotify track id, URI or URL"`
	Limit  int    `json:"limit,omitempty" jsonschema:"Number of plays, 1-200, default 50"`
	Offset int    `json:"offset,omitempty" jsonschema:"Plays to skip for paging, default 0"`
}

type historyPlay struct {
	PlayedAt string `json:"played_at"`
	Track    string `json:"track"`
	Artists  string `json:"artists"`
	Album    string `json:"album"`
	URI      string `json:"uri"`
	Length   string `json:"track_length"`
}

// optionalID parses an optional id/URI/URL; kind is used in the error.
func optionalID(kind, s string) (string, error) {
	if strings.TrimSpace(s) == "" {
		return "", nil
	}
	id := spotify.IDFromURI(strings.TrimSpace(s))
	if !idRe.MatchString(id) {
		return "", userErrorf("%s: Spotify id, URI or URL expected, got %q", kind, s)
	}
	return id, nil
}

func (t *tools) listeningHistory(ctx context.Context, c *caller, in historyIn) (any, error) {
	p, err := c.period(in.periodIn, "all")
	if err != nil {
		return nil, err
	}
	artist, err := optionalID("artist", in.Artist)
	if err != nil {
		return nil, err
	}
	track, err := optionalID("track", in.Track)
	if err != nil {
		return nil, err
	}
	if in.Offset < 0 {
		return nil, userErrorf("offset must not be negative")
	}
	limit := clamp(in.Limit, 50, 200)
	rows, err := t.d.Pool.Query(ctx, `SELECT p.played_at, coalesce(t.name, ''), coalesce(nullif(t.uri, ''), 'spotify:track:' || p.track_id),
			`+artistNames("p.artist_ids")+`, coalesce(al.name, ''), p.duration_ms
		FROM plays p LEFT JOIN tracks t ON t.id = p.track_id LEFT JOIN albums al ON al.id = p.album_id
		WHERE `+baseWhere+` AND ($4::text = '' OR $4::text = ANY(p.artist_ids)) AND ($5::text = '' OR p.track_id = $5::text)
		ORDER BY p.played_at DESC LIMIT $6 OFFSET $7`,
		c.user.ID, p.Start, p.End, artist, track, limit+1, in.Offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	plays := []historyPlay{}
	for rows.Next() {
		var at time.Time
		var d int
		var h historyPlay
		if err := rows.Scan(&at, &h.Track, &h.URI, &h.Artists, &h.Album, &d); err != nil {
			return nil, err
		}
		h.PlayedAt, h.Length = c.ts(at), duration(d)
		plays = append(plays, h)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	more := len(plays) > limit
	if more {
		plays = plays[:limit]
	}
	return map[string]any{"period": c.out(p), "timezone": c.tz, "count": len(plays), "has_more": more, "plays": plays}, nil
}

// ---------- item stats ----------

type itemIn struct {
	ID string `json:"id" jsonschema:"Spotify id, URI (spotify:track:..., spotify:artist:..., spotify:album:...) or open.spotify.com URL"`
}

type monthCount struct {
	Month string `json:"month"`
	Plays int64  `json:"plays"`
}

// itemCommon are the all-time stats shared by tracks, artists and albums.
type itemCommon struct {
	Plays     int64        `json:"plays"`
	Minutes   float64      `json:"minutes"`
	Distinct  int64        `json:"distinct_tracks"`
	FirstPlay string       `json:"first_play,omitempty"`
	LastPlay  string       `json:"last_play,omitempty"`
	BestMonth []monthCount `json:"best_months"`
	ByHour    []int64      `json:"plays_by_hour"`
	Rank      int64        `json:"rank"`
	RankOf    int64        `json:"rank_of"`
	Timezone  string       `json:"timezone"`
}

// itemStats computes the common stats; col is track_id, primary_artist_id or album_id.
func (t *tools) itemStats(ctx context.Context, c *caller, col, id string) (*itemCommon, error) {
	q := t.d.Pool
	uid := c.user.ID
	where := `p.user_id = $1 AND NOT p.blacklisted AND p.` + col + ` = $2`
	x := &itemCommon{Timezone: c.tz, BestMonth: []monthCount{}, ByHour: make([]int64, 24)}
	var ms int64
	var first, last *time.Time
	if err := q.QueryRow(ctx, `SELECT count(*), coalesce(sum(p.duration_ms), 0)::bigint, count(DISTINCT p.track_id),
		min(p.played_at), max(p.played_at) FROM plays p WHERE `+where, uid, id).Scan(&x.Plays, &ms, &x.Distinct, &first, &last); err != nil {
		return nil, err
	}
	x.Minutes = minutes(ms)
	if x.Plays == 0 {
		return x, nil
	}
	x.FirstPlay, x.LastPlay = c.ts(*first), c.ts(*last)
	rows, err := q.Query(ctx, `SELECT to_char(p.played_at AT TIME ZONE $3, 'YYYY-MM') AS m, count(*) AS n FROM plays p
		WHERE `+where+` GROUP BY m ORDER BY n DESC, m LIMIT 3`, uid, id, c.tz)
	if err != nil {
		return nil, err
	}
	x.BestMonth, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (monthCount, error) {
		var m monthCount
		return m, r.Scan(&m.Month, &m.Plays)
	})
	if err != nil {
		return nil, err
	}
	rows, err = q.Query(ctx, `SELECT extract(hour FROM p.played_at AT TIME ZONE $3)::int AS h, count(*) FROM plays p
		WHERE `+where+` GROUP BY h`, uid, id, c.tz)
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
			x.ByHour[h] = n
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	err = q.QueryRow(ctx, `WITH c AS (SELECT p.`+col+` AS id, count(*) AS n FROM plays p
			WHERE p.user_id = $1 AND NOT p.blacklisted GROUP BY p.`+col+`)
		SELECT (SELECT count(*) FROM c WHERE n > $2) + 1, (SELECT count(*) FROM c)`, uid, x.Plays).Scan(&x.Rank, &x.RankOf)
	return x, err
}

func requireID(kind, s string) (string, error) {
	id, err := optionalID(kind, s)
	if err == nil && id == "" {
		err = userErrorf("%s: id is required", kind)
	}
	return id, err
}

func (t *tools) trackStats(ctx context.Context, c *caller, in itemIn) (any, error) {
	id, err := requireID("id", in.ID)
	if err != nil {
		return nil, err
	}
	var name, uri, artists, album, albumID, image string
	var length int
	err = t.d.Pool.QueryRow(ctx, `SELECT t.name, coalesce(nullif(t.uri, ''), 'spotify:track:' || t.id), `+artistNames("t.artist_ids")+`,
		coalesce(al.name, ''), t.album_id, t.duration_ms, `+imageURL("al.images")+`
		FROM tracks t LEFT JOIN albums al ON al.id = t.album_id WHERE t.id = $1`, id).
		Scan(&name, &uri, &artists, &album, &albumID, &length, &image)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, userErrorf("track %s is not in the listening history; use search_my_library to find track ids", id)
	}
	if err != nil {
		return nil, err
	}
	st, err := t.itemStats(ctx, c, "track_id", id)
	if err != nil {
		return nil, err
	}
	out := map[string]any{
		"track": map[string]any{"id": id, "uri": uri, "name": name, "artists": artists, "album": album, "album_id": albumID, "length": duration(length),
			"image_url": image},
		"stats": st,
	}
	if st.Plays == 0 {
		out["note"] = "never listened (or only plays of blacklisted artists)"
		return out, nil
	}
	rows, err := t.d.Pool.Query(ctx, `SELECT p.played_at FROM plays p WHERE p.user_id = $1 AND NOT p.blacklisted AND p.track_id = $2
		ORDER BY p.played_at DESC LIMIT 5`, c.user.ID, id)
	if err != nil {
		return nil, err
	}
	recent, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (string, error) {
		var at time.Time
		err := r.Scan(&at)
		return c.ts(at), err
	})
	if err != nil {
		return nil, err
	}
	out["recent_plays"] = recent
	return out, nil
}

func (t *tools) artistStats(ctx context.Context, c *caller, in itemIn) (any, error) {
	id, err := requireID("id", in.ID)
	if err != nil {
		return nil, err
	}
	var name, uri, image string
	var genres []string
	err = t.d.Pool.QueryRow(ctx, `SELECT name, coalesce(nullif(uri, ''), 'spotify:artist:' || id), genres, `+imageURL("images")+`
		FROM artists WHERE id = $1`, id).Scan(&name, &uri, &genres, &image)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, userErrorf("artist %s is not in the listening history; use search_my_library to find artist ids", id)
	}
	if err != nil {
		return nil, err
	}
	st, err := t.itemStats(ctx, c, "primary_artist_id", id)
	if err != nil {
		return nil, err
	}
	var withFeat int64
	if err := t.d.Pool.QueryRow(ctx, `SELECT count(*) FROM plays p WHERE p.user_id = $1 AND NOT p.blacklisted AND $2 = ANY(p.artist_ids)`,
		c.user.ID, id).Scan(&withFeat); err != nil {
		return nil, err
	}
	out := map[string]any{
		"artist":                   map[string]any{"id": id, "uri": uri, "name": name, "genres": genres, "image_url": image},
		"stats":                    st,
		"plays_including_features": withFeat,
	}
	if st.Plays == 0 {
		out["note"] = "never listened as primary artist"
		return out, nil
	}
	all := period{Start: time.Unix(0, 0), End: time.Now().Add(time.Hour)}
	tracks, err := t.subTop(ctx, c, all, "primary_artist_id", id, "track", 10)
	if err != nil {
		return nil, err
	}
	albums, err := t.subTop(ctx, c, all, "primary_artist_id", id, "album", 5)
	if err != nil {
		return nil, err
	}
	out["top_tracks"], out["top_albums"] = tracks, albums
	return out, nil
}

func (t *tools) albumStats(ctx context.Context, c *caller, in itemIn) (any, error) {
	id, err := requireID("id", in.ID)
	if err != nil {
		return nil, err
	}
	var name, uri, artists, release, image string
	var total *int
	err = t.d.Pool.QueryRow(ctx, `SELECT name, coalesce(nullif(uri, ''), 'spotify:album:' || id), `+artistNames("artist_ids")+`,
		release_date, total_tracks, `+imageURL("images")+` FROM albums WHERE id = $1`, id).Scan(&name, &uri, &artists, &release, &total, &image)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, userErrorf("album %s is not in the listening history; use search_my_library to find album ids", id)
	}
	if err != nil {
		return nil, err
	}
	st, err := t.itemStats(ctx, c, "album_id", id)
	if err != nil {
		return nil, err
	}
	out := map[string]any{
		"album": map[string]any{"id": id, "uri": uri, "name": name, "artists": artists, "release_date": release, "total_tracks": total,
			"image_url": image},
		"stats": st,
	}
	if st.Plays == 0 {
		out["note"] = "never listened"
		return out, nil
	}
	all := period{Start: time.Unix(0, 0), End: time.Now().Add(time.Hour)}
	tracks, err := t.subTop(ctx, c, all, "album_id", id, "track", 50)
	if err != nil {
		return nil, err
	}
	out["tracks"] = tracks
	return out, nil
}

type subEntry struct {
	ID       string  `json:"id"`
	URI      string  `json:"uri"`
	Name     string  `json:"name"`
	ImageURL string  `json:"image_url,omitempty"`
	Plays    int64   `json:"plays"`
	Minutes  float64 `json:"minutes"`
}

// subTop lists the top tracks or albums within plays filtered by col = id.
func (t *tools) subTop(ctx context.Context, c *caller, p period, col, id, kind string, limit int) ([]subEntry, error) {
	group, join, nameCol, uriPrefix, img := "p.track_id", "LEFT JOIN tracks m ON m.id = agg.id LEFT JOIN albums mi ON mi.id = m.album_id",
		"m.name", "spotify:track:", imageURL("mi.images")
	if kind == "album" {
		group, join, uriPrefix, img = "p.album_id", "LEFT JOIN albums m ON m.id = agg.id", "spotify:album:", imageURL("m.images")
	}
	rows, err := t.d.Pool.Query(ctx, `WITH agg AS (
			SELECT `+group+` AS id, count(*) AS n, sum(p.duration_ms)::bigint AS ms FROM plays p
			WHERE `+baseWhere+` AND p.`+col+` = $4 GROUP BY `+group+` ORDER BY n DESC, ms DESC, `+group+` LIMIT $5)
		SELECT agg.id, coalesce(nullif(m.uri, ''), '`+uriPrefix+`' || agg.id), coalesce(`+nameCol+`, ''), agg.n, agg.ms, `+img+`
		FROM agg `+join+` ORDER BY agg.n DESC, agg.ms DESC, agg.id`, c.user.ID, p.Start, p.End, id, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (subEntry, error) {
		var e subEntry
		var ms int64
		err := r.Scan(&e.ID, &e.URI, &e.Name, &e.Plays, &ms, &e.ImageURL)
		e.Minutes = minutes(ms)
		return e, err
	})
}

// ---------- time_patterns ----------

type timePatternsIn struct {
	periodIn
	Timeline string `json:"timeline,omitempty" jsonschema:"Optional timeline granularity: none (default), day, week or month"`
}

type bucket struct {
	Key     string  `json:"bucket"`
	Plays   int64   `json:"plays"`
	Minutes float64 `json:"minutes"`
}

var weekdays = []string{"Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday"}

func (t *tools) buckets(ctx context.Context, c *caller, p period, expr string) (map[string]bucket, []string, error) {
	rows, err := t.d.Pool.Query(ctx, `SELECT `+expr+` AS k, count(*), coalesce(sum(p.duration_ms), 0)::bigint FROM plays p
		WHERE `+baseWhere+` GROUP BY k ORDER BY k`, c.user.ID, p.Start, p.End, c.tz)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	m := map[string]bucket{}
	var keys []string
	for rows.Next() {
		var b bucket
		var ms int64
		if err := rows.Scan(&b.Key, &b.Plays, &ms); err != nil {
			return nil, nil, err
		}
		b.Minutes = minutes(ms)
		m[b.Key] = b
		keys = append(keys, b.Key)
	}
	return m, keys, rows.Err()
}

func (t *tools) timePatterns(ctx context.Context, c *caller, in timePatternsIn) (any, error) {
	p, err := c.period(in.periodIn, "last30")
	if err != nil {
		return nil, err
	}
	var timelineExpr string
	switch in.Timeline {
	case "", "none":
	case "day":
		timelineExpr = `to_char(p.played_at AT TIME ZONE $4, 'YYYY-MM-DD')`
	case "week":
		timelineExpr = `to_char(date_trunc('week', p.played_at AT TIME ZONE $4), 'YYYY-MM-DD')`
	case "month":
		timelineExpr = `to_char(p.played_at AT TIME ZONE $4, 'YYYY-MM')`
	default:
		return nil, userErrorf("timeline: none, day, week or month expected, got %q", in.Timeline)
	}
	hours, _, err := t.buckets(ctx, c, p, `lpad(extract(hour FROM p.played_at AT TIME ZONE $4)::int::text, 2, '0')`)
	if err != nil {
		return nil, err
	}
	days, _, err := t.buckets(ctx, c, p, `extract(isodow FROM p.played_at AT TIME ZONE $4)::int::text`)
	if err != nil {
		return nil, err
	}
	type hourOut struct {
		Hour    int     `json:"hour"`
		Plays   int64   `json:"plays"`
		Minutes float64 `json:"minutes"`
	}
	type dayOut struct {
		Weekday string  `json:"weekday"`
		Plays   int64   `json:"plays"`
		Minutes float64 `json:"minutes"`
	}
	byHour := make([]hourOut, 24)
	for h := range byHour {
		b := hours[fmt.Sprintf("%02d", h)]
		byHour[h] = hourOut{Hour: h, Plays: b.Plays, Minutes: b.Minutes}
	}
	byDay := make([]dayOut, 7)
	for d := range byDay {
		b := days[fmt.Sprint(d+1)]
		byDay[d] = dayOut{Weekday: weekdays[d], Plays: b.Plays, Minutes: b.Minutes}
	}
	out := map[string]any{"period": c.out(p), "by_hour": byHour, "by_weekday": byDay,
		"note": "hour and weekday of the end of each play, user timezone"}
	if timelineExpr != "" {
		m, keys, err := t.buckets(ctx, c, p, timelineExpr)
		if err != nil {
			return nil, err
		}
		tl := make([]bucket, 0, len(keys))
		for _, k := range keys {
			tl = append(tl, m[k])
		}
		out["timeline"] = tl
		out["timeline_granularity"] = in.Timeline
	}
	return out, nil
}

// ---------- sessions ----------

type sessionsIn struct {
	periodIn
	Limit         int  `json:"limit,omitempty" jsonschema:"Number of sessions, 1-50, default 5"`
	IncludeTracks bool `json:"include_tracks,omitempty" jsonschema:"Include the track list of each session (max 100 tracks per session)"`
}

type sessionOut struct {
	Start          string        `json:"start"`
	End            string        `json:"end"`
	DurationMin    float64       `json:"duration_minutes"`
	Plays          int64         `json:"plays"`
	DistinctTracks int64         `json:"distinct_tracks"`
	TopArtists     []string      `json:"top_artists"`
	Tracks         []historyPlay `json:"tracks,omitempty"`
	firstEnd, end  time.Time
}

func (t *tools) sessions(ctx context.Context, c *caller, in sessionsIn) (any, error) {
	p, err := c.period(in.periodIn, "last30")
	if err != nil {
		return nil, err
	}
	limit := clamp(in.Limit, 5, 50)
	rows, err := t.d.Pool.Query(ctx, `WITH x AS (
			SELECT p.played_at, p.track_id, p.duration_ms,
				p.played_at - p.duration_ms * interval '1 millisecond' AS started_at
			FROM plays p WHERE `+baseWhere+`),
		g AS (SELECT *, CASE WHEN started_at - lag(played_at) OVER (ORDER BY played_at) <= interval '10 minutes'
				THEN 0 ELSE 1 END AS brk FROM x),
		s AS (SELECT *, sum(brk) OVER (ORDER BY played_at ROWS UNBOUNDED PRECEDING) AS sid FROM g)
		SELECT min(started_at), min(played_at), max(played_at), count(*), count(DISTINCT track_id)
		FROM s GROUP BY sid ORDER BY max(played_at) - min(started_at) DESC, min(started_at) LIMIT $4`,
		c.user.ID, p.Start, p.End, limit)
	if err != nil {
		return nil, err
	}
	list := []sessionOut{}
	for rows.Next() {
		var s sessionOut
		var start time.Time
		if err := rows.Scan(&start, &s.firstEnd, &s.end, &s.Plays, &s.DistinctTracks); err != nil {
			rows.Close()
			return nil, err
		}
		s.Start, s.End = c.ts(start), c.ts(s.end)
		s.DurationMin = minutes(s.end.Sub(start).Milliseconds())
		list = append(list, s)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range list {
		s := &list[i]
		sp := period{Start: s.firstEnd, End: s.end.Add(time.Microsecond)}
		rows, err := t.d.Pool.Query(ctx, `SELECT coalesce(a.name, p.primary_artist_id), count(*) AS n FROM plays p
			LEFT JOIN artists a ON a.id = p.primary_artist_id WHERE `+baseWhere+`
			GROUP BY 1 ORDER BY n DESC, 1 LIMIT 3`, c.user.ID, sp.Start, sp.End)
		if err != nil {
			return nil, err
		}
		s.TopArtists, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (string, error) {
			var name string
			var n int64
			err := r.Scan(&name, &n)
			return fmt.Sprintf("%s (%d)", name, n), err
		})
		if err != nil {
			return nil, err
		}
		if in.IncludeTracks {
			rows, err := t.d.Pool.Query(ctx, `SELECT p.played_at, coalesce(t.name, ''), coalesce(nullif(t.uri, ''), 'spotify:track:' || p.track_id),
					`+artistNames("p.artist_ids")+`, coalesce(al.name, ''), p.duration_ms
				FROM plays p LEFT JOIN tracks t ON t.id = p.track_id LEFT JOIN albums al ON al.id = p.album_id
				WHERE `+baseWhere+` ORDER BY p.played_at LIMIT 100`, c.user.ID, sp.Start, sp.End)
			if err != nil {
				return nil, err
			}
			s.Tracks, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (historyPlay, error) {
				var at time.Time
				var d int
				var h historyPlay
				err := r.Scan(&at, &h.Track, &h.URI, &h.Artists, &h.Album, &d)
				h.PlayedAt, h.Length = c.ts(at), duration(d)
				return h, err
			})
			if err != nil {
				return nil, err
			}
		}
	}
	return map[string]any{"period": c.out(p), "gap_minutes": 10, "sessions": list}, nil
}

// ---------- skip_report ----------

type skipIn struct {
	periodIn
	Limit     int `json:"limit,omitempty" jsonschema:"Tracks per part, 1-100, default 20"`
	MinEvents int `json:"min_events,omitempty" jsonschema:"Minimum playback events (measured) or plays (estimated) for a track to be listed, default 2"`
}

type skipTrack struct {
	URI      string  `json:"uri"`
	Name     string  `json:"name"`
	Artists  string  `json:"artists"`
	Events   int64   `json:"events"`
	Skips    int64   `json:"skips"`
	SkipRate float64 `json:"skip_rate_percent"`
	AvgMs    int64   `json:"avg_listened_ms"`
	Length   string  `json:"track_length"`
}

type earlyTrack struct {
	URI       string  `json:"uri"`
	Name      string  `json:"name"`
	Artists   string  `json:"artists"`
	Plays     int64   `json:"plays"`
	EarlyEnds int64   `json:"estimated_early_ends"`
	Rate      float64 `json:"early_end_rate_percent"`
}

func (t *tools) skipReport(ctx context.Context, c *caller, in skipIn) (any, error) {
	p, err := c.period(in.periodIn, "last30")
	if err != nil {
		return nil, err
	}
	limit := clamp(in.Limit, 20, 100)
	minEvents := clamp(in.MinEvents, 2, 1000000)
	bl := c.user.Settings.BlacklistedArtists
	if bl == nil {
		bl = []string{}
	}
	q := t.d.Pool

	// measured
	measured := map[string]any{"source": "skip tracker (measured playback events)"}
	var since *time.Time
	if err := q.QueryRow(ctx, `SELECT min(started_at) FROM playback_events WHERE user_id = $1`, c.user.ID).Scan(&since); err != nil {
		return nil, err
	}
	const evWhere = `e.user_id = $1 AND e.item_type = 'track' AND e.started_at >= $2 AND e.started_at < $3
		AND NOT coalesce((SELECT t0.artist_ids[1] FROM tracks t0 WHERE t0.id = e.track_id), '') = ANY($4::text[])`
	if since == nil {
		measured["note"] = "no playback events recorded: the skip tracker has not collected data for this user yet"
	} else {
		measured["tracker_since"] = c.ts(*since)
		var events, skips int64
		var avg float64
		if err := q.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE e.skipped), coalesce(avg(e.progress_ms), 0)::float8
			FROM playback_events e WHERE `+evWhere, c.user.ID, p.Start, p.End, bl).Scan(&events, &skips, &avg); err != nil {
			return nil, err
		}
		measured["events"], measured["skips"] = events, skips
		measured["skip_rate_percent"] = pct(float64(skips), float64(events))
		measured["avg_listened_ms"] = int64(avg)
		if p.Start.Before(*since) {
			measured["note"] = "the period starts before the skip tracker started; measured data covers only the time since tracker_since"
		}
		rows, err := q.Query(ctx, `SELECT e.end_reason, count(*) FROM playback_events e WHERE `+evWhere+` GROUP BY 1 ORDER BY 2 DESC`,
			c.user.ID, p.Start, p.End, bl)
		if err != nil {
			return nil, err
		}
		reasons := map[string]int64{}
		for rows.Next() {
			var r string
			var n int64
			if err := rows.Scan(&r, &n); err != nil {
				rows.Close()
				return nil, err
			}
			reasons[r] = n
		}
		rows.Close()
		measured["end_reasons"] = reasons
		rows, err = q.Query(ctx, `WITH agg AS (
				SELECT e.track_id, count(*) AS n, count(*) FILTER (WHERE e.skipped) AS sk,
					avg(e.progress_ms)::bigint AS avg_ms, max(e.duration_ms) AS len
				FROM playback_events e WHERE `+evWhere+` GROUP BY e.track_id HAVING count(*) >= $5
				ORDER BY sk DESC, count(*) FILTER (WHERE e.skipped)::float8 / count(*) DESC, n DESC, e.track_id LIMIT $6)
			SELECT coalesce(nullif(t.uri, ''), 'spotify:track:' || agg.track_id), coalesce(t.name, ''), `+artistNames("t.artist_ids")+`,
				agg.n, agg.sk, agg.avg_ms, agg.len
			FROM agg LEFT JOIN tracks t ON t.id = agg.track_id
			ORDER BY agg.sk DESC, agg.sk::float8 / agg.n DESC, agg.n DESC, agg.track_id`,
			c.user.ID, p.Start, p.End, bl, minEvents, limit)
		if err != nil {
			return nil, err
		}
		tracks, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (skipTrack, error) {
			var s skipTrack
			var l int
			err := r.Scan(&s.URI, &s.Name, &s.Artists, &s.Events, &s.Skips, &s.AvgMs, &l)
			s.SkipRate, s.Length = pct(float64(s.Skips), float64(s.Events)), duration(l)
			return s, err
		})
		if err != nil {
			return nil, err
		}
		measured["tracks"] = tracks
	}

	// estimated from plays: the window starts one day earlier so the first
	// play of the period has its predecessor.
	estimated := map[string]any{
		"source": "estimate from stored plays",
		"method": "early end if (played_at - previous played_at) < 0.8 x track length and < track length - 20 s; plays under 30 s are never stored",
	}
	const earlyCTE = `WITH w AS (
			SELECT p.track_id, p.played_at, p.duration_ms, p.blacklisted,
				lag(p.played_at) OVER (ORDER BY p.played_at) AS prev
			FROM plays p WHERE p.user_id = $1 AND p.played_at >= $4 AND p.played_at < $3),
		x AS (
			SELECT track_id, (prev IS NOT NULL
				AND extract(epoch FROM played_at - prev) * 1000 < 0.8 * duration_ms
				AND extract(epoch FROM played_at - prev) * 1000 < duration_ms - 20000) AS early
			FROM w WHERE NOT blacklisted AND played_at >= $2)`
	ext := p.Start.Add(-24 * time.Hour)
	var plays, early int64
	if err := q.QueryRow(ctx, earlyCTE+` SELECT count(*), count(*) FILTER (WHERE early) FROM x`,
		c.user.ID, p.Start, p.End, ext).Scan(&plays, &early); err != nil {
		return nil, err
	}
	estimated["plays"], estimated["estimated_early_ends"] = plays, early
	estimated["early_end_rate_percent"] = pct(float64(early), float64(plays))
	rows, err := q.Query(ctx, earlyCTE+`,
		agg AS (SELECT track_id, count(*) AS n, count(*) FILTER (WHERE early) AS e FROM x
			GROUP BY track_id HAVING count(*) >= $5 AND count(*) FILTER (WHERE early) > 0
			ORDER BY e DESC, count(*) FILTER (WHERE early)::float8 / count(*) DESC, track_id LIMIT $6)
		SELECT coalesce(nullif(t.uri, ''), 'spotify:track:' || agg.track_id), coalesce(t.name, ''), `+artistNames("t.artist_ids")+`, agg.n, agg.e
		FROM agg LEFT JOIN tracks t ON t.id = agg.track_id ORDER BY agg.e DESC, agg.e::float8 / agg.n DESC, agg.track_id`,
		c.user.ID, p.Start, p.End, ext, minEvents, limit)
	if err != nil {
		return nil, err
	}
	etracks, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (earlyTrack, error) {
		var e earlyTrack
		err := r.Scan(&e.URI, &e.Name, &e.Artists, &e.Plays, &e.EarlyEnds)
		e.Rate = pct(float64(e.EarlyEnds), float64(e.Plays))
		return e, err
	})
	if err != nil {
		return nil, err
	}
	estimated["tracks"] = etracks
	return map[string]any{"period": c.out(p), "measured": measured, "estimated": estimated}, nil
}

// ---------- rediscover ----------

type rediscoverIn struct {
	Days     int `json:"days,omitempty" jsonschema:"No play in the last N days, 1-3650, default 90"`
	MinPlays int `json:"min_plays,omitempty" jsonschema:"Minimum plays in total, default 5"`
	Limit    int `json:"limit,omitempty" jsonschema:"Number of tracks, 1-100, default 20"`
}

func (t *tools) rediscover(ctx context.Context, c *caller, in rediscoverIn) (any, error) {
	days := clamp(in.Days, 90, 3650)
	minPlays := clamp(in.MinPlays, 5, 1000000)
	limit := clamp(in.Limit, 20, 100)
	cutoff := time.Now().AddDate(0, 0, -days)
	rows, err := t.d.Pool.Query(ctx, `WITH agg AS (
			SELECT p.track_id, count(*) AS n, min(p.played_at) AS first, max(p.played_at) AS last
			FROM plays p WHERE p.user_id = $1 AND NOT p.blacklisted GROUP BY p.track_id
			HAVING count(*) >= $2 AND max(p.played_at) < $3 ORDER BY n DESC, last DESC, p.track_id LIMIT $4)
		SELECT coalesce(nullif(t.uri, ''), 'spotify:track:' || agg.track_id), coalesce(t.name, ''), `+artistNames("t.artist_ids")+`,
			agg.n, agg.first, agg.last, `+imageURL("al.images")+`
		FROM agg LEFT JOIN tracks t ON t.id = agg.track_id LEFT JOIN albums al ON al.id = t.album_id ORDER BY agg.n DESC, agg.last DESC, agg.track_id`,
		c.user.ID, minPlays, cutoff, limit)
	if err != nil {
		return nil, err
	}
	type entry struct {
		URI       string `json:"uri"`
		Name      string `json:"name"`
		Artists   string `json:"artists"`
		ImageURL  string `json:"image_url,omitempty"`
		Plays     int64  `json:"plays"`
		FirstPlay string `json:"first_play"`
		LastPlay  string `json:"last_play"`
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (entry, error) {
		var e entry
		var first, last time.Time
		err := r.Scan(&e.URI, &e.Name, &e.Artists, &e.Plays, &first, &last, &e.ImageURL)
		e.FirstPlay, e.LastPlay = c.ts(first), c.ts(last)
		return e, err
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{"not_played_since": c.ts(cutoff), "min_plays": minPlays, "timezone": c.tz, "tracks": list}, nil
}

// ---------- search_my_library ----------

type searchLibIn struct {
	Query string `json:"query" jsonschema:"Name or part of a name (at least 2 characters)"`
	Type  string `json:"type,omitempty" jsonschema:"all (default), track, artist or album"`
	Limit int    `json:"limit,omitempty" jsonschema:"Results per type, 1-50, default 10"`
}

type libHit struct {
	ID       string `json:"id"`
	URI      string `json:"uri"`
	Name     string `json:"name"`
	Artists  string `json:"artists,omitempty"`
	Album    string `json:"album,omitempty"`
	ImageURL string `json:"image_url,omitempty"`
	Plays    int64  `json:"plays"`
	LastPlay string `json:"last_play"`
}

func (t *tools) searchMyLibrary(ctx context.Context, c *caller, in searchLibIn) (any, error) {
	q := strings.TrimSpace(in.Query)
	if len([]rune(q)) < 2 {
		return nil, userErrorf("query must have at least 2 characters")
	}
	if len(q) > 200 {
		return nil, userErrorf("query is too long")
	}
	typ := in.Type
	if typ == "" {
		typ = "all"
	}
	if typ != "all" && typ != "track" && typ != "artist" && typ != "album" {
		return nil, userErrorf("type: all, track, artist or album expected, got %q", in.Type)
	}
	limit := clamp(in.Limit, 10, 50)
	pattern := "%" + escapeLike(q) + "%"
	out := map[string]any{"query": q, "timezone": c.tz}
	scan := func(r pgx.CollectableRow) (libHit, error) {
		var h libHit
		var last time.Time
		err := r.Scan(&h.ID, &h.URI, &h.Name, &h.Artists, &h.Album, &h.Plays, &last, &h.ImageURL)
		h.LastPlay = c.ts(last)
		return h, err
	}
	if typ == "all" || typ == "track" {
		rows, err := t.d.Pool.Query(ctx, `WITH m AS (SELECT id FROM tracks WHERE name ILIKE $2),
			agg AS (SELECT p.track_id AS id, count(*) AS n, max(p.played_at) AS last FROM plays p JOIN m ON m.id = p.track_id
				WHERE p.user_id = $1 AND NOT p.blacklisted GROUP BY p.track_id ORDER BY n DESC, p.track_id LIMIT $3)
			SELECT agg.id, coalesce(nullif(t.uri, ''), 'spotify:track:' || agg.id), t.name, `+artistNames("t.artist_ids")+`,
				coalesce(al.name, ''), agg.n, agg.last, `+imageURL("al.images")+`
			FROM agg JOIN tracks t ON t.id = agg.id LEFT JOIN albums al ON al.id = t.album_id ORDER BY agg.n DESC, agg.id`,
			c.user.ID, pattern, limit)
		if err != nil {
			return nil, err
		}
		if out["tracks"], err = pgx.CollectRows(rows, scan); err != nil {
			return nil, err
		}
	}
	if typ == "all" || typ == "artist" {
		rows, err := t.d.Pool.Query(ctx, `WITH m AS (SELECT id FROM artists WHERE name ILIKE $2),
			agg AS (SELECT p.primary_artist_id AS id, count(*) AS n, max(p.played_at) AS last FROM plays p JOIN m ON m.id = p.primary_artist_id
				WHERE p.user_id = $1 AND NOT p.blacklisted GROUP BY p.primary_artist_id ORDER BY n DESC, p.primary_artist_id LIMIT $3)
			SELECT agg.id, coalesce(nullif(a.uri, ''), 'spotify:artist:' || agg.id), a.name, '', '', agg.n, agg.last, `+imageURL("a.images")+`
			FROM agg JOIN artists a ON a.id = agg.id ORDER BY agg.n DESC, agg.id`,
			c.user.ID, pattern, limit)
		if err != nil {
			return nil, err
		}
		if out["artists"], err = pgx.CollectRows(rows, scan); err != nil {
			return nil, err
		}
	}
	if typ == "all" || typ == "album" {
		rows, err := t.d.Pool.Query(ctx, `WITH m AS (SELECT id FROM albums WHERE name ILIKE $2),
			agg AS (SELECT p.album_id AS id, count(*) AS n, max(p.played_at) AS last FROM plays p JOIN m ON m.id = p.album_id
				WHERE p.user_id = $1 AND NOT p.blacklisted GROUP BY p.album_id ORDER BY n DESC, p.album_id LIMIT $3)
			SELECT agg.id, coalesce(nullif(al.uri, ''), 'spotify:album:' || agg.id), al.name, `+artistNames("al.artist_ids")+`, '', agg.n, agg.last, `+imageURL("al.images")+`
			FROM agg JOIN albums al ON al.id = agg.id ORDER BY agg.n DESC, agg.id`,
			c.user.ID, pattern, limit)
		if err != nil {
			return nil, err
		}
		if out["albums"], err = pgx.CollectRows(rows, scan); err != nil {
			return nil, err
		}
	}
	return out, nil
}
