// Package tracker polls Spotify: recently-played (stores plays, like
// your_spotify) and currently-playing (skip tracker).
package tracker

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"yourspotify-extended/internal/config"
	"yourspotify-extended/internal/db"
	"yourspotify-extended/internal/metrics"
	"yourspotify-extended/internal/spotify"
)

// Tracker runs the background polling.
type Tracker struct {
	cfg     *config.Config
	pool    *pgxpool.Pool
	spotify *spotify.Client
	log     *slog.Logger

	mu     sync.Mutex
	warned map[string]bool // users already warned about missing tokens
	skips  map[string]*skipState
	kick   chan string // user id: fetch now (e.g. right after login)
}

// New creates the tracker.
func New(cfg *config.Config, pool *pgxpool.Pool, sp *spotify.Client, log *slog.Logger) *Tracker {
	return &Tracker{cfg: cfg, pool: pool, spotify: sp, log: log,
		warned: map[string]bool{}, skips: map[string]*skipState{}, kick: make(chan string, 16)}
}

// Kick asks the tracker to fetch the user's recently played tracks soon.
func (t *Tracker) Kick(userID string) {
	select {
	case t.kick <- userID:
	default:
	}
}

// Run polls recently-played for all users every POLL_INTERVAL until ctx ends.
func (t *Tracker) Run(ctx context.Context) {
	t.log.Info("tracker started", "interval", t.cfg.PollInterval)
	timer := time.NewTimer(5 * time.Second)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case id := <-t.kick:
			if u, err := db.GetUser(ctx, t.pool, id); err == nil {
				t.syncUser(ctx, u)
			}
		case <-timer.C:
			t.syncAll(ctx)
			timer.Reset(t.cfg.PollInterval)
		}
	}
}

func (t *Tracker) syncAll(ctx context.Context) {
	users, err := db.ListUsers(ctx, t.pool)
	if err != nil {
		t.log.Error("tracker: list users", "err", err)
		return
	}
	// A few users in parallel; the Spotify client handles 429 per request.
	sem := make(chan struct{}, 3)
	var wg sync.WaitGroup
	for _, u := range users {
		wg.Add(1)
		sem <- struct{}{}
		go func(u *db.User) {
			defer wg.Done()
			defer func() { <-sem }()
			t.syncUser(ctx, u)
		}(u)
	}
	wg.Wait()
}

// warnOnce logs a missing/revoked token only once per user until it works again.
func (t *Tracker) warnOnce(u *db.User, msg string, err error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.warned[u.ID] {
		t.warned[u.ID] = true
		t.log.Warn(msg, "user", u.Username, "err", err)
	}
}

func (t *Tracker) clearWarn(u *db.User) {
	t.mu.Lock()
	delete(t.warned, u.ID)
	t.mu.Unlock()
}

// syncUser fetches recently-played and stores new plays (looper.ts of your_spotify).
func (t *Tracker) syncUser(ctx context.Context, u *db.User) {
	if u.RefreshToken == "" && u.AccessToken == "" {
		metrics.TrackerRuns.WithLabelValues(u.Username, "no_token").Inc()
		t.warnOnce(u, "tracker: user has no Spotify token, login required", nil)
		return
	}
	n, err := t.SyncUser(ctx, u)
	switch {
	case errors.Is(err, spotify.ErrNoToken), errors.Is(err, spotify.ErrRevoked):
		metrics.TrackerRuns.WithLabelValues(u.Username, "no_token").Inc()
		t.warnOnce(u, "tracker: Spotify login required", err)
	case err != nil:
		if ctx.Err() == nil {
			metrics.TrackerRuns.WithLabelValues(u.Username, "error").Inc()
			t.log.Error("tracker: sync failed", "user", u.Username, "err", err)
		}
	default:
		t.clearWarn(u)
		metrics.TrackerRuns.WithLabelValues(u.Username, "ok").Inc()
		metrics.TrackerLastSuccess.WithLabelValues(u.Username).SetToCurrentTime()
		if n > 0 {
			metrics.TrackerPlays.WithLabelValues(u.Username).Add(float64(n))
			t.log.Info("tracker: new plays", "user", u.Username, "count", n)
		}
	}
}

// SyncUser fetches the plays since last_timestamp − 2 h and stores the new
// ones. Returns the number of new plays.
func (t *Tracker) SyncUser(ctx context.Context, u *db.User) (int, error) {
	after := time.Now().Add(-24 * time.Hour)
	if u.LastTimestamp != nil {
		after = u.LastTimestamp.Add(-2 * time.Hour)
	}
	items, err := t.spotify.RecentlyPlayed(ctx, u.ID, after)
	if err != nil {
		return 0, err
	}
	fetchedAt := time.Now()
	if err := saveRawRecent(ctx, t.pool, u.ID, items); err != nil {
		return 0, err
	}

	var tracks []spotify.Track
	for _, it := range items {
		tracks = append(tracks, it.Track)
	}
	if err := EnsureCatalog(ctx, t.pool, t.spotify, u.ID, tracks); err != nil {
		return 0, err
	}

	var plays []db.Play
	var first time.Time
	for _, it := range items {
		tr := it.Track
		if tr.ID == "" || len(tr.Artists) == 0 {
			continue
		}
		dup, err := db.HasPlayNear(ctx, t.pool, u.ID, tr.ID, it.PlayedAt, 30*time.Second)
		if err != nil {
			return 0, err
		}
		ctxType, ctxURI := playContext(it.Context)
		if dup {
			// e.g. imported from Mongo without context: add it now
			if ctxURI != nil {
				if _, err := t.pool.Exec(ctx, `UPDATE plays SET context_type = $4, context_uri = $5
					WHERE user_id = $1 AND track_id = $2 AND played_at BETWEEN $3::timestamptz - interval '30 seconds'
						AND $3::timestamptz + interval '30 seconds' AND context_uri IS NULL`,
					u.ID, tr.ID, it.PlayedAt, ctxType, ctxURI); err != nil {
					return 0, err
				}
			}
			continue
		}
		if hasNear(plays, tr.ID, it.PlayedAt) {
			continue
		}
		artistIDs := make([]string, 0, len(tr.Artists))
		for _, a := range tr.Artists {
			artistIDs = append(artistIDs, a.ID)
		}
		plays = append(plays, db.Play{
			UserID: u.ID, TrackID: tr.ID, AlbumID: tr.Album.ID, PrimaryArtistID: artistIDs[0],
			ArtistIDs: artistIDs, PlayedAt: it.PlayedAt, DurationMs: tr.DurationMs,
			Blacklisted: u.IsBlacklisted(artistIDs[0]), Source: "live",
			ContextType: ctxType, ContextURI: ctxURI,
		})
		if first.IsZero() || it.PlayedAt.Before(first) {
			first = it.PlayedAt
		}
	}
	n, err := db.InsertPlays(ctx, t.pool, plays)
	if err != nil {
		return 0, err
	}
	if err := BackfillContext(ctx, t.pool, u.ID, after); err != nil {
		return n, err
	}
	if !first.IsZero() {
		if err := db.UpdateFirstListenedAt(ctx, t.pool, u.ID, first); err != nil {
			return n, err
		}
	}
	return n, db.SetLastTimestamp(ctx, t.pool, u.ID, fetchedAt)
}

// playContext returns type and uri of a play context (nil when unknown).
func playContext(c *spotify.Context) (*string, *string) {
	if c == nil || c.URI == "" {
		return nil, nil
	}
	typ, uri := c.Type, c.URI
	return &typ, &uri
}

// BackfillContext sets the source of live plays (played after since) that
// recently-played sent without context, from the skip tracker playback of the
// same track at the same time. recently-played often has no context (e.g. for
// Spotify's own mixes) while the player state has it. A playback without
// context is stored as type "none".
func BackfillContext(ctx context.Context, pool *pgxpool.Pool, userID string, since time.Time) error {
	_, err := pool.Exec(ctx, `UPDATE plays p SET
			context_type = coalesce(nullif(e.context_type, ''), CASE WHEN e.context_uri IS NULL THEN 'none'
				WHEN e.context_uri LIKE '%:collection%' THEN 'collection' ELSE split_part(e.context_uri, ':', 2) END),
			context_uri = e.context_uri
		FROM playback_events e
		WHERE p.user_id = $1 AND p.context_type IS NULL AND p.source = 'live' AND p.played_at > $2
			AND e.user_id = p.user_id AND e.track_id = p.track_id AND e.item_type = 'track'
			AND p.played_at BETWEEN e.started_at - interval '30 seconds' AND e.ended_at + interval '90 seconds'`,
		userID, since)
	return err
}

// saveRawRecent keeps every recently-played item exactly as Spotify sent it.
func saveRawRecent(ctx context.Context, pool *pgxpool.Pool, userID string, items []spotify.PlayHistory) error {
	if len(items) == 0 {
		return nil
	}
	var playedAt []time.Time
	var tracks, raws []string
	var ctxTypes, ctxURIs []*string
	for _, it := range items {
		if it.Raw == nil {
			continue
		}
		ct, cu := playContext(it.Context)
		playedAt = append(playedAt, it.PlayedAt)
		tracks = append(tracks, it.Track.ID)
		raws = append(raws, string(it.Raw))
		ctxTypes = append(ctxTypes, ct)
		ctxURIs = append(ctxURIs, cu)
	}
	if len(raws) == 0 {
		return nil
	}
	_, err := pool.Exec(ctx, `INSERT INTO recent_plays_raw (user_id, played_at, track_id, context_type, context_uri, item)
		SELECT $1, pa, t, ct, cu, i::jsonb
		FROM unnest($2::timestamptz[], $3::text[], $4::text[], $5::text[], $6::text[]) AS x(pa, t, ct, cu, i)
		ON CONFLICT DO NOTHING`, userID, playedAt, tracks, ctxTypes, ctxURIs, raws)
	return err
}

func hasNear(plays []db.Play, trackID string, at time.Time) bool {
	for _, p := range plays {
		if p.TrackID == trackID && p.PlayedAt.Sub(at).Abs() <= 30*time.Second {
			return true
		}
	}
	return false
}

// EnsureCatalog stores the given tracks and fetches their albums and artists
// from Spotify when they are not in the database yet (one request per id:
// Spotify removed the batch endpoints for Development Mode apps).
func EnsureCatalog(ctx context.Context, pool *pgxpool.Pool, sp *spotify.Client, userID string, tracks []spotify.Track) error {
	if len(tracks) == 0 {
		return nil
	}
	seen := map[string]bool{}
	var rows []db.Track
	var albumIDs, artistIDs []string
	albumOf := map[string]spotify.SimpleAlbum{}
	for _, tr := range tracks {
		if tr.ID == "" || seen[tr.ID] {
			continue
		}
		seen[tr.ID] = true
		rows = append(rows, TrackRow(tr))
		if tr.Album.ID != "" {
			albumIDs = append(albumIDs, tr.Album.ID)
			albumOf[tr.Album.ID] = tr.Album
		}
		for _, a := range tr.Artists {
			if a.ID != "" {
				artistIDs = append(artistIDs, a.ID)
			}
		}
		for _, a := range tr.Album.Artists {
			if a.ID != "" {
				artistIDs = append(artistIDs, a.ID)
			}
		}
	}
	missingTracks, err := db.MissingIDs(ctx, pool, "tracks", keys(seen))
	if err != nil {
		return err
	}
	if len(missingTracks) > 0 {
		var newRows []db.Track
		missing := map[string]bool{}
		for _, id := range missingTracks {
			missing[id] = true
		}
		for _, r := range rows {
			if missing[r.ID] {
				newRows = append(newRows, r)
			}
		}
		if err := db.UpsertTracks(ctx, pool, newRows); err != nil {
			return err
		}
		metrics.CatalogFetched.WithLabelValues("track").Add(float64(len(newRows)))
	}

	missingAlbums, err := db.MissingIDs(ctx, pool, "albums", uniq(albumIDs))
	if err != nil {
		return err
	}
	var albums []db.Album
	for _, id := range missingAlbums {
		full, err := sp.GetAlbum(ctx, userID, id)
		if err != nil {
			if spotify.IsStatus(err, 404) || spotify.IsStatus(err, 403) {
				full = &spotify.Album{SimpleAlbum: albumOf[id]} // fall back to the simplified album
			} else {
				return err
			}
		}
		albums = append(albums, AlbumRow(full))
		for _, a := range full.Artists {
			if a.ID != "" {
				artistIDs = append(artistIDs, a.ID)
			}
		}
	}
	if err := db.UpsertAlbums(ctx, pool, albums); err != nil {
		return err
	}
	metrics.CatalogFetched.WithLabelValues("album").Add(float64(len(albums)))

	missingArtists, err := db.MissingIDs(ctx, pool, "artists", uniq(artistIDs))
	if err != nil {
		return err
	}
	var artists []db.Artist
	for _, id := range missingArtists {
		a, err := sp.GetArtist(ctx, userID, id)
		if err != nil {
			if spotify.IsStatus(err, 404) || spotify.IsStatus(err, 403) {
				continue
			}
			return err
		}
		artists = append(artists, ArtistRow(a))
	}
	if err := db.UpsertArtists(ctx, pool, artists); err != nil {
		return err
	}
	metrics.CatalogFetched.WithLabelValues("artist").Add(float64(len(artists)))
	return nil
}

func keys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func uniq(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

func images(in []spotify.Image) []db.Image {
	out := make([]db.Image, 0, len(in))
	for _, i := range in {
		out = append(out, db.Image{URL: i.URL, Height: i.Height, Width: i.Width})
	}
	return out
}

// TrackRow converts a Spotify track to a database row.
func TrackRow(t spotify.Track) db.Track {
	ids := make([]string, 0, len(t.Artists))
	for _, a := range t.Artists {
		ids = append(ids, a.ID)
	}
	return db.Track{ID: t.ID, Name: t.Name, AlbumID: t.Album.ID, ArtistIDs: ids, DurationMs: t.DurationMs,
		DiscNumber: t.DiscNumber, TrackNumber: t.TrackNumber, Explicit: t.Explicit, Popularity: t.Popularity,
		PreviewURL: t.PreviewURL, IsLocal: t.IsLocal, ExternalIDs: t.ExternalIDs, ExternalURLs: t.ExternalURLs,
		Href: t.Href, URI: t.URI}
}

// AlbumRow converts a Spotify album to a database row.
func AlbumRow(a *spotify.Album) db.Album {
	ids := make([]string, 0, len(a.Artists))
	for _, ar := range a.Artists {
		ids = append(ids, ar.ID)
	}
	return db.Album{ID: a.ID, Name: a.Name, AlbumType: a.AlbumType, ArtistIDs: ids, Images: images(a.Images),
		ReleaseDate: a.ReleaseDate, ReleaseDatePrecision: a.ReleaseDatePrecision, Genres: a.Genres,
		Copyrights: a.Copyrights, ExternalIDs: a.ExternalIDs, ExternalURLs: a.ExternalURLs, Label: a.Label,
		Popularity: a.Popularity, TotalTracks: a.TotalTracks, Href: a.Href, URI: a.URI}
}

// ArtistRow converts a Spotify artist to a database row.
func ArtistRow(a *spotify.Artist) db.Artist {
	var followers *int
	if a.Followers != nil {
		f := a.Followers.Total
		followers = &f
	}
	return db.Artist{ID: a.ID, Name: a.Name, Genres: a.Genres, Images: images(a.Images), Popularity: a.Popularity,
		Followers: followers, ExternalURLs: a.ExternalURLs, Href: a.Href, URI: a.URI}
}
