// Package playlists backs up the user's playlists and liked songs (version
// history) and cleans them up (move tracks to an archive playlist, undo).
//
// Spotify has no webhooks for playlist changes. The server polls: playlists
// carry a snapshot_id that changes with every modification; the liked songs
// have none, so their signature is total + ids of the first page (new likes
// land on top, every removal changes the total).
// Since 02/2026 Spotify only returns the items of playlists the user owns or
// collaborates on; other playlists are stored with metadata only.
package playlists

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"yourspotify-extended/internal/db"
	"yourspotify-extended/internal/spotify"
)

// LikedID is the playlist id used for the liked songs.
const LikedID = "liked"

// LikedName is the display name of the liked songs.
const LikedName = "Lieblingssongs"

// Scopes needed to read and to change playlists and liked songs.
var (
	ReadScopes  = []string{"playlist-read-private", "playlist-read-collaborative", "user-library-read"}
	WriteScopes = []string{"user-library-modify", "playlist-modify-private", "playlist-modify-public"}
)

// Errors for the API.
var (
	ErrNotFound    = errors.New("not found")
	ErrNotWritable = errors.New("playlist cannot be changed by this user")
)

// MissingScopesError reports scopes the user's Spotify token lacks.
type MissingScopesError struct{ Missing []string }

func (e *MissingScopesError) Error() string {
	return "missing Spotify permissions: " + strings.Join(e.Missing, " ")
}

func checkScopes(u *db.User, wanted ...string) error {
	var missing []string
	for _, w := range wanted {
		if !spotify.HasScopes(u.Scopes, w) {
			missing = append(missing, w)
		}
	}
	if len(missing) > 0 {
		return &MissingScopesError{Missing: missing}
	}
	return nil
}

// Service runs backups and cleanups.
type Service struct {
	pool     *pgxpool.Pool
	sp       *spotify.Client
	log      *slog.Logger
	interval time.Duration

	mu      sync.Mutex
	running map[string]bool // user id → backup running
	nextRun time.Time
}

// New creates the service. interval = time between automatic backups.
func New(pool *pgxpool.Pool, sp *spotify.Client, log *slog.Logger, interval time.Duration) *Service {
	return &Service{pool: pool, sp: sp, log: log, interval: interval, running: map[string]bool{}}
}

// ---------- JSON types ----------

// TrackRef is a track as shown in backups and cleanup.
type TrackRef struct {
	ID         string      `json:"id"`
	URI        string      `json:"uri"`
	Name       string      `json:"name"`
	Artists    []ArtistRef `json:"artists"`
	Album      AlbumRef    `json:"album"`
	DurationMs int         `json:"duration_ms"`
	// ISRC from Spotify's external_ids ("" when unknown). Only stored and
	// passed on, never used to merge tracks.
	ISRC string `json:"isrc,omitempty"`
}

// ArtistRef is the artist of a TrackRef.
type ArtistRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// AlbumRef is the album of a TrackRef.
type AlbumRef struct {
	ID    string  `json:"id"`
	Name  string  `json:"name"`
	Image *string `json:"image"`
}

// Owner of a playlist.
type Owner struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// PlaylistRef describes a playlist or the liked songs.
type PlaylistRef struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	Image      *string `json:"image"`
	IsLiked    bool    `json:"isLiked"`
	Owner      *Owner  `json:"owner"`
	TrackCount int     `json:"trackCount"`
	URL        *string `json:"url"`
}

func playlistURL(id string) *string {
	u := "https://open.spotify.com/playlist/" + id
	if id == LikedID {
		u = "https://open.spotify.com/collection/tracks"
	}
	return &u
}

func likedRef(total int) PlaylistRef {
	return PlaylistRef{ID: LikedID, Name: LikedName, IsLiked: true, TrackCount: total, URL: playlistURL(LikedID)}
}

func refFromSpotify(p *spotify.SimplePlaylist) PlaylistRef {
	return PlaylistRef{ID: p.ID, Name: p.Name, Image: biggestImage(p.Images),
		Owner: &Owner{ID: p.Owner.ID, Name: p.Owner.DisplayName}, TrackCount: p.TotalItems(), URL: playlistURL(p.ID)}
}

func biggestImage(imgs []spotify.Image) *string {
	best, bestSize := "", -1
	for _, im := range imgs {
		size := 0
		if im.Width != nil {
			size = *im.Width
		}
		if size > bestSize {
			best, bestSize = im.URL, size
		}
	}
	if best == "" {
		return nil
	}
	return &best
}

// writable reports whether the user may change the playlist.
func writable(u *db.User, p *spotify.SimplePlaylist) bool {
	return p.Owner.ID == u.SpotifyID || p.Collaborative
}

// ---------- live state of a source ----------

// item is one entry of a stored version.
type item struct {
	ID      string     `json:"id"` // the track as stored in the list (used for all writes)
	AddedAt *time.Time `json:"added_at,omitempty"`
	AddedBy string     `json:"added_by,omitempty"` // Spotify user id (playlists)
	// PlayID: the version of the track that is playable in the user's
	// country, when Spotify relinks it (else empty). Plays are stored with
	// this id.
	PlayID string `json:"play_id,omitempty"`
	// unplayable: Spotify says the track is not playable in the user's
	// country (is_playable false). Not stored.
	unplayable bool
}

// notPlayable reports Spotify's is_playable = false.
func notPlayable(t spotify.Track) bool { return t.IsPlayable != nil && !*t.IsPlayable }

// playID is the playable id of the entry.
func (it item) playID() string {
	if it.PlayID != "" {
		return it.PlayID
	}
	return it.ID
}

// relink undoes Spotify's track relinking: returns the track with the id
// stored in the list, and the playable id when it differs (else "").
func relink(t spotify.Track) (spotify.Track, string) {
	if t.LinkedFrom == nil || t.LinkedFrom.ID == "" || t.LinkedFrom.ID == t.ID {
		t.LinkedFrom = nil
		return t, ""
	}
	play := t.ID
	t.ID, t.URI = t.LinkedFrom.ID, t.LinkedFrom.URI
	if t.URI == "" {
		t.URI = spotify.TrackURI(t.ID)
	}
	t.LinkedFrom = nil
	return t, play
}

// otherItem is a playlist entry that is not a normal track (local file,
// podcast episode, removed track). Kept in the version metadata only.
type otherItem struct {
	URI     string     `json:"uri,omitempty"`
	Name    string     `json:"name,omitempty"`
	Type    string     `json:"type,omitempty"`
	AddedAt *time.Time `json:"added_at,omitempty"`
	AddedBy string     `json:"added_by,omitempty"`
}

// versionMeta is the metadata of a playlist at the time of a version.
type versionMeta struct {
	Description   string      `json:"description"`
	Public        *bool       `json:"public"`
	Collaborative bool        `json:"collaborative"`
	Image         *string     `json:"image"`
	OwnerID       string      `json:"ownerId,omitempty"`
	OwnerName     string      `json:"ownerName,omitempty"`
	OtherItems    []otherItem `json:"otherItems,omitempty"`
}

// live is the current state of a playlist or the liked songs.
type live struct {
	ref           PlaylistRef
	description   string
	snapshot      string
	writable      bool
	collaborative bool
	items         []item
	tracks        map[string]spotify.Track
	meta          versionMeta
}

func (l *live) uris(ids []string) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		out = append(out, spotify.TrackURI(id))
	}
	return out
}

func usable(t *spotify.Track) bool {
	return t != nil && t.ID != "" && !t.IsLocal && (t.Type == "" || t.Type == "track")
}

// likedSignature is the change marker of the liked songs.
func likedSignature(total int, first []spotify.SavedTrack) string {
	h := sha256.New()
	for _, s := range first {
		t, _ := relink(s.Track)
		h.Write([]byte(t.ID))
		h.Write([]byte(s.AddedAt.UTC().Format(time.RFC3339)))
	}
	return "liked:" + strconv.Itoa(total) + ":" + hex.EncodeToString(h.Sum(nil))[:16]
}

// fetchLiked loads all liked songs; first page may be passed in (already loaded).
func (s *Service) fetchLiked(ctx context.Context, u *db.User, first []spotify.SavedTrack, total int) (*live, error) {
	if first == nil {
		var err error
		if first, total, err = s.sp.SavedTracks(ctx, u.ID, 0, 50, spotify.MarketFromToken); err != nil {
			return nil, err
		}
	}
	l := &live{ref: likedRef(total), writable: true, snapshot: likedSignature(total, first), tracks: map[string]spotify.Track{}}
	add := func(page []spotify.SavedTrack) {
		for _, st := range page {
			t, play := relink(st.Track)
			if !usable(&t) {
				continue
			}
			at := st.AddedAt
			l.items = append(l.items, item{ID: t.ID, AddedAt: &at, PlayID: play, unplayable: notPlayable(st.Track)})
			l.tracks[t.ID] = t
		}
	}
	add(first)
	for offset := len(first); offset < total && len(first) > 0; {
		page, _, err := s.sp.SavedTracks(ctx, u.ID, offset, 50, spotify.MarketFromToken)
		if err != nil {
			return nil, err
		}
		if len(page) == 0 {
			break
		}
		add(page)
		offset += len(page)
	}
	return l, nil
}

// fetchPlaylist loads metadata and (when readable) all items of a playlist.
func (s *Service) fetchPlaylist(ctx context.Context, u *db.User, meta *spotify.SimplePlaylist) (*live, error) {
	if meta == nil {
		return nil, ErrNotFound
	}
	l := &live{ref: refFromSpotify(meta), description: meta.Description, snapshot: meta.SnapshotID,
		writable: writable(u, meta), collaborative: meta.Collaborative, tracks: map[string]spotify.Track{}}
	l.meta = versionMeta{Description: meta.Description, Public: meta.Public, Collaborative: meta.Collaborative,
		Image: biggestImage(meta.Images), OwnerID: meta.Owner.ID, OwnerName: meta.Owner.DisplayName}
	items, _, err := s.sp.PlaylistItems(ctx, u.ID, meta.ID, 0, 0, spotify.MarketFromToken)
	if err != nil {
		return nil, err
	}
	for _, it := range items {
		t, play := it.Get(), ""
		if t != nil {
			r, p := relink(*t)
			t, play = &r, p
		}
		by := ""
		if it.AddedBy != nil {
			by = it.AddedBy.ID
		}
		if !usable(t) {
			o := otherItem{AddedAt: it.AddedAt, AddedBy: by, Type: "removed"}
			if t != nil {
				o.URI, o.Name, o.Type = t.URI, t.Name, t.Type
				if t.IsLocal || it.IsLocal {
					o.Type = "local"
				}
			}
			l.meta.OtherItems = append(l.meta.OtherItems, o)
			continue
		}
		l.items = append(l.items, item{ID: t.ID, AddedAt: it.AddedAt, AddedBy: by, PlayID: play, unplayable: notPlayable(*t)})
		l.tracks[t.ID] = *t
	}
	return l, nil
}

// fetchSource loads a source by id (LikedID or a playlist id).
func (s *Service) fetchSource(ctx context.Context, u *db.User, id string) (*live, error) {
	if id == LikedID {
		return s.fetchLiked(ctx, u, nil, 0)
	}
	meta, err := s.sp.GetPlaylist(ctx, u.ID, id)
	if spotify.IsStatus(err, 404) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if !writable(u, meta) {
		return nil, ErrNotWritable
	}
	return s.fetchPlaylist(ctx, u, meta)
}

// ---------- storing versions ----------

func trackRow(t spotify.Track) (string, string, string, []byte, []byte, int) {
	artists := make([]ArtistRef, 0, len(t.Artists))
	for _, a := range t.Artists {
		artists = append(artists, ArtistRef{ID: a.ID, Name: a.Name})
	}
	aj, _ := json.Marshal(artists)
	alb, _ := json.Marshal(AlbumRef{ID: t.Album.ID, Name: t.Album.Name, Image: biggestImage(t.Album.Images)})
	uri := t.URI
	if uri == "" {
		uri = spotify.TrackURI(t.ID)
	}
	return t.ID, uri, t.Name, aj, alb, t.DurationMs
}

// isrcOf returns the ISRC of a track or nil.
func isrcOf(t spotify.Track) *string {
	if v := strings.TrimSpace(t.ExternalIDs["isrc"]); v != "" {
		return &v
	}
	return nil
}

func upsertTracks(ctx context.Context, tx pgx.Tx, tracks map[string]spotify.Track) error {
	if len(tracks) == 0 {
		return nil
	}
	// sorted: concurrent transactions lock the rows in the same order (no deadlock)
	keys := make([]string, 0, len(tracks))
	for k := range tracks {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	b := &pgx.Batch{}
	for _, k := range keys {
		id, uri, name, artists, album, dur := trackRow(tracks[k])
		b.Queue(`INSERT INTO backup_tracks (id, uri, name, artists, album, duration_ms, isrc) VALUES ($1, $2, $3, $4, $5, $6, $7)
			ON CONFLICT (id) DO UPDATE SET uri = EXCLUDED.uri, name = EXCLUDED.name, artists = EXCLUDED.artists,
			album = EXCLUDED.album, duration_ms = EXCLUDED.duration_ms, isrc = coalesce(EXCLUDED.isrc, backup_tracks.isrc),
			updated_at = now()`, id, uri, name, artists, album, dur, isrcOf(tracks[k]))
	}
	return tx.SendBatch(ctx, b).Close()
}

func upsertMeta(ctx context.Context, q db.Querier, userID string, ref PlaylistRef, description string, collaborative, readable bool) error {
	ownerID, ownerName := "", ""
	if ref.Owner != nil {
		ownerID, ownerName = ref.Owner.ID, ref.Owner.Name
	}
	_, err := q.Exec(ctx, `INSERT INTO playlist_backups (user_id, playlist_id, name, description, image, owner_id, owner_name,
			collaborative, readable, track_count, last_checked_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, now())
		ON CONFLICT (user_id, playlist_id) DO UPDATE SET name = EXCLUDED.name, description = EXCLUDED.description,
			image = EXCLUDED.image, owner_id = EXCLUDED.owner_id, owner_name = EXCLUDED.owner_name,
			collaborative = EXCLUDED.collaborative, readable = EXCLUDED.readable, track_count = EXCLUDED.track_count,
			last_checked_at = now(), deleted_at = NULL`,
		userID, ref.ID, ref.Name, description, ref.Image, ownerID, ownerName, collaborative, readable, ref.TrackCount)
	return err
}

// diff returns the ids added to and removed from old (multiset, order ignored).
func diff(old, cur []item) (added, removed []string) {
	count := map[string]int{}
	for _, it := range old {
		count[it.ID]++
	}
	for _, it := range cur {
		if count[it.ID] > 0 {
			count[it.ID]--
		} else {
			added = append(added, it.ID)
		}
	}
	for _, it := range old { // keep the old order for removed tracks
		if count[it.ID] > 0 {
			count[it.ID]--
			removed = append(removed, it.ID)
		}
	}
	return added, removed
}

func sameItems(a, b []item) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].ID != b[i].ID {
			return false
		}
	}
	return true
}

// save stores the live state. A new version is written only when the
// track list or the name changed. Returns true for a new version.
func (s *Service) save(ctx context.Context, u *db.User, l *live) (bool, error) {
	created := false
	err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		// one save per user and playlist at a time (a cleanup refreshes the
		// backup in the background while the page may load it again)
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1), hashtext($2))`, u.ID, l.ref.ID); err != nil {
			return err
		}
		if err := upsertTracks(ctx, tx, l.tracks); err != nil {
			return err
		}
		if err := upsertMeta(ctx, tx, u.ID, l.ref, l.description, l.collaborative, true); err != nil {
			return err
		}
		mj, _ := json.Marshal(l.meta)
		var prevItems []byte
		var prevName string
		var prevID int64
		var sameMeta, noMeta bool
		err := tx.QueryRow(ctx, `SELECT id, items, name, meta = $3::jsonb, meta = '{}'::jsonb FROM playlist_versions
			WHERE user_id = $1 AND playlist_id = $2 ORDER BY taken_at DESC, id DESC LIMIT 1`, u.ID, l.ref.ID, mj).
			Scan(&prevID, &prevItems, &prevName, &sameMeta, &noMeta)
		first := errors.Is(err, pgx.ErrNoRows)
		if err != nil && !first {
			return err
		}
		var prev []item
		if !first {
			if err := json.Unmarshal(prevItems, &prev); err != nil {
				return err
			}
			// versions from before the metadata was stored ('{}') get it
			// filled in instead of a new version
			if sameItems(prev, l.items) && prevName == l.ref.Name && (sameMeta || noMeta) {
				if noMeta {
					if _, err := tx.Exec(ctx, `UPDATE playlist_versions SET meta = $2::jsonb, items = $3::jsonb WHERE id = $1`,
						prevID, mj, mustJSON(l.items)); err != nil {
						return err
					}
				}
				_, err := tx.Exec(ctx, `UPDATE playlist_backups SET snapshot_id = $3 WHERE user_id = $1 AND playlist_id = $2`,
					u.ID, l.ref.ID, l.snapshot)
				return err
			}
		}
		added, removed := diff(prev, l.items)
		var dur int64
		for _, it := range l.items {
			dur += int64(l.tracks[it.ID].DurationMs)
		}
		items := l.items
		if items == nil {
			items = []item{}
		}
		ij, _ := json.Marshal(items)
		if first {
			added, removed = nil, nil
		}
		if _, err := tx.Exec(ctx, `INSERT INTO playlist_versions (user_id, playlist_id, snapshot_id, name, track_count,
				duration_ms, added, removed, first, items, meta) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11::jsonb)`,
			u.ID, l.ref.ID, l.snapshot, l.ref.Name, len(l.items), dur, len(added), len(removed), first, ij, mj); err != nil {
			return err
		}
		created = true
		_, err = tx.Exec(ctx, `UPDATE playlist_backups SET snapshot_id = $3, track_count = $4 WHERE user_id = $1 AND playlist_id = $2`,
			u.ID, l.ref.ID, l.snapshot, len(l.items))
		return err
	})
	return created, err
}

func mustJSON(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}

// ---------- backup runs ----------

// storedSnapshots returns playlist id → snapshot of the newest version.
func (s *Service) storedSnapshots(ctx context.Context, userID string) (map[string]string, error) {
	rows, err := s.pool.Query(ctx, `SELECT b.playlist_id, b.snapshot_id FROM playlist_backups b
		WHERE b.user_id = $1 AND EXISTS (SELECT 1 FROM playlist_versions v WHERE v.user_id = b.user_id AND v.playlist_id = b.playlist_id)`, userID)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for rows.Next() {
		var id, snap string
		if err := rows.Scan(&id, &snap); err != nil {
			return nil, err
		}
		out[id] = snap
	}
	return out, rows.Err()
}

// BackupUser checks all playlists and the liked songs of the user and stores
// new versions where something changed. Returns the number of new versions.
func (s *Service) BackupUser(ctx context.Context, u *db.User) (int, error) {
	if err := checkScopes(u, ReadScopes...); err != nil {
		return 0, err
	}
	stored, err := s.storedSnapshots(ctx, u.ID)
	if err != nil {
		return 0, err
	}
	versions := 0

	// liked songs: cheap check with the first page
	first, total, err := s.sp.SavedTracks(ctx, u.ID, 0, 50, spotify.MarketFromToken)
	if err != nil {
		return 0, err
	}
	if sig := likedSignature(total, first); stored[LikedID] == sig {
		if err := upsertMeta(ctx, s.pool, u.ID, likedRef(total), "", false, true); err != nil {
			return 0, err
		}
	} else {
		l, err := s.fetchLiked(ctx, u, first, total)
		if err != nil {
			return 0, err
		}
		if ok, err := s.save(ctx, u, l); err != nil {
			return 0, err
		} else if ok {
			versions++
		}
	}

	lists, err := s.sp.MyPlaylists(ctx, u.ID)
	if err != nil {
		return versions, err
	}
	seen := []string{LikedID}
	var errs []error
	for i := range lists {
		p := &lists[i]
		seen = append(seen, p.ID)
		ref := refFromSpotify(p)
		readable := writable(u, p)
		if !readable || stored[p.ID] == p.SnapshotID {
			if err := upsertMeta(ctx, s.pool, u.ID, ref, p.Description, p.Collaborative, readable); err != nil {
				return versions, err
			}
			continue
		}
		l, err := s.fetchPlaylist(ctx, u, p)
		if err != nil {
			if ctx.Err() != nil {
				return versions, ctx.Err()
			}
			errs = append(errs, fmt.Errorf("%s: %w", p.Name, err))
			continue
		}
		if ok, err := s.save(ctx, u, l); err != nil {
			return versions, err
		} else if ok {
			versions++
		}
	}
	if _, err := s.pool.Exec(ctx, `UPDATE playlist_backups SET deleted_at = now()
		WHERE user_id = $1 AND deleted_at IS NULL AND NOT (playlist_id = ANY($2))`, u.ID, seen); err != nil {
		return versions, err
	}
	return versions, errors.Join(errs...)
}

// backupOne refreshes the backup of one source (after a cleanup).
func (s *Service) backupOne(ctx context.Context, u *db.User, id string) {
	l, err := s.fetchSource(ctx, u, id)
	if err == nil {
		_, err = s.save(ctx, u, l)
	}
	if err != nil {
		s.log.Warn("playlist backup failed", "user", u.Username, "playlist", id, "err", err)
	}
}

// CheckRead returns a *MissingScopesError when the user cannot be backed up.
func (s *Service) CheckRead(u *db.User) error { return checkScopes(u, ReadScopes...) }

// eligible reports whether automatic backups run for the user.
func eligible(u *db.User) bool {
	return u.RefreshToken != "" && checkScopes(u, ReadScopes...) == nil
}

func (s *Service) lock(userID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.running[userID] {
		return false
	}
	s.running[userID] = true
	return true
}

func (s *Service) unlock(userID string) {
	s.mu.Lock()
	delete(s.running, userID)
	s.mu.Unlock()
}

// Running reports whether a backup of the user runs.
func (s *Service) Running(userID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.running[userID]
}

// NextRun is the time of the next automatic backup (zero before the first).
func (s *Service) NextRun() time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.nextRun
}

func (s *Service) runUser(ctx context.Context, u *db.User) {
	defer s.unlock(u.ID)
	start := time.Now()
	n, err := s.BackupUser(ctx, u)
	if err != nil {
		s.log.Warn("playlist backup", "user", u.Username, "new_versions", n, "err", err)
		return
	}
	s.log.Info("playlist backup done", "user", u.Username, "new_versions", n, "took", time.Since(start).Round(time.Millisecond))
}

// StartUser starts a backup of the user in the background. Returns false
// when one is already running.
func (s *Service) StartUser(u *db.User) bool {
	if !s.lock(u.ID) {
		return false
	}
	go s.runUser(context.Background(), u)
	return true
}

// Run backs up all eligible users every interval (first run after 1 minute)
// and stores the Spotify top lists once a day.
func (s *Service) Run(ctx context.Context) {
	s.log.Info("playlist backup started", "interval", s.interval)
	s.mu.Lock()
	s.nextRun = time.Now().Add(time.Minute)
	s.mu.Unlock()
	t := time.NewTicker(30 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		if time.Now().Before(s.NextRun()) {
			continue
		}
		users, err := db.ListUsers(ctx, s.pool)
		if err != nil {
			s.log.Warn("playlist backup: list users", "err", err)
		}
		for _, u := range users {
			s.runTop(ctx, u) // Spotify top lists, once a day
			if u.RefreshToken != "" {
				if err := s.ResolveContextNames(ctx, u, 50); err != nil && ctx.Err() == nil {
					s.log.Warn("resolve context names", "user", u.Username, "err", err)
				}
			}
			if !eligible(u) || !s.lock(u.ID) {
				continue
			}
			s.runUser(ctx, u) // one user after the other (Spotify quota)
		}
		s.mu.Lock()
		s.nextRun = time.Now().Add(s.interval)
		s.mu.Unlock()
	}
}

// ---------- reading backups ----------

// Backup is an entry of the backup overview.
type Backup struct {
	PlaylistRef
	Readable      bool       `json:"readable"`
	Deleted       bool       `json:"deleted"`
	Versions      int        `json:"versions"`
	LastCheckedAt *time.Time `json:"lastCheckedAt"`
	LastChangedAt *time.Time `json:"lastChangedAt"`
	// Writable: the user may change the playlist (own, collaborative or liked songs).
	Writable      bool `json:"writable"`
	collaborative bool
}

func (b *Backup) setWritable(u *db.User) {
	b.Writable = b.ID == LikedID || b.collaborative || (b.Owner != nil && b.Owner.ID == u.SpotifyID)
}

const backupCols = `b.playlist_id, b.name, b.image, b.owner_id, b.owner_name, b.track_count, b.readable,
	b.deleted_at IS NOT NULL, b.last_checked_at, b.collaborative,
	(SELECT count(*) FROM playlist_versions v WHERE v.user_id = b.user_id AND v.playlist_id = b.playlist_id),
	(SELECT max(taken_at) FROM playlist_versions v WHERE v.user_id = b.user_id AND v.playlist_id = b.playlist_id)`

func scanBackup(row pgx.Row) (Backup, error) {
	var b Backup
	var ownerID, ownerName string
	err := row.Scan(&b.ID, &b.Name, &b.Image, &ownerID, &ownerName, &b.TrackCount, &b.Readable, &b.Deleted,
		&b.LastCheckedAt, &b.collaborative, &b.Versions, &b.LastChangedAt)
	b.URL = playlistURL(b.ID)
	if b.ID == LikedID {
		b.IsLiked, b.Name = true, LikedName
	} else {
		b.Owner = &Owner{ID: ownerID, Name: ownerName}
	}
	return b, err
}

// Overview is the answer of GET /api/backups.
type Overview struct {
	Running       bool       `json:"running"`
	LastRunAt     *time.Time `json:"lastRunAt"`
	NextRunAt     *time.Time `json:"nextRunAt"`
	MissingScopes []string   `json:"missingScopes"`
	Playlists     []Backup   `json:"playlists"`
}

// List returns the backup overview of the user.
func (s *Service) List(ctx context.Context, u *db.User) (*Overview, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+backupCols+` FROM playlist_backups b WHERE b.user_id = $1
		ORDER BY b.playlist_id <> 'liked', b.owner_id <> $2 AND NOT b.collaborative, lower(b.name), b.playlist_id`, u.ID, u.SpotifyID)
	if err != nil {
		return nil, err
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Backup, error) { return scanBackup(r) })
	if err != nil {
		return nil, err
	}
	for i := range list {
		list[i].setWritable(u)
	}
	o := &Overview{Running: s.Running(u.ID), MissingScopes: []string{}, Playlists: list}
	if o.Playlists == nil {
		o.Playlists = []Backup{}
	}
	if err := checkScopes(u, ReadScopes...); err != nil {
		o.MissingScopes = err.(*MissingScopesError).Missing
	}
	for _, b := range list {
		if b.LastCheckedAt != nil && (o.LastRunAt == nil || b.LastCheckedAt.After(*o.LastRunAt)) {
			t := *b.LastCheckedAt
			o.LastRunAt = &t
		}
	}
	if n := s.NextRun(); !n.IsZero() && eligible(u) {
		o.NextRunAt = &n
	}
	return o, nil
}

// Version is a saved state of a playlist.
type Version struct {
	ID         int64     `json:"id"`
	TakenAt    time.Time `json:"takenAt"`
	Name       string    `json:"name"`
	TrackCount int       `json:"trackCount"`
	DurationMs int64     `json:"durationMs"`
	Added      int       `json:"added"`
	Removed    int       `json:"removed"`
	First      bool      `json:"first"`
	// Meta: description, public, collaborative, image, owner and entries
	// that are no normal tracks (local files, episodes) at that time; {}
	// for versions from before migration 00003.
	Meta  json.RawMessage `json:"meta"`
	items []item
}

const versionCols = `id, taken_at, name, track_count, duration_ms, added, removed, first, items, meta`

func scanVersion(row pgx.Row) (Version, error) {
	var v Version
	var items []byte
	if err := row.Scan(&v.ID, &v.TakenAt, &v.Name, &v.TrackCount, &v.DurationMs, &v.Added, &v.Removed, &v.First, &items, &v.Meta); err != nil {
		return v, err
	}
	return v, json.Unmarshal(items, &v.items)
}

func (s *Service) backup(ctx context.Context, u *db.User, playlistID string) (*Backup, error) {
	b, err := scanBackup(s.pool.QueryRow(ctx, `SELECT `+backupCols+` FROM playlist_backups b WHERE b.user_id = $1 AND b.playlist_id = $2`,
		u.ID, playlistID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	b.setWritable(u)
	return &b, err
}

// History is the answer of GET /api/backups/{id}.
type History struct {
	Playlist *Backup   `json:"playlist"`
	Versions []Version `json:"versions"`
}

// Versions returns the version list of a playlist, newest first.
func (s *Service) Versions(ctx context.Context, u *db.User, playlistID string) (*History, error) {
	b, err := s.backup(ctx, u, playlistID)
	if err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `SELECT `+versionCols+` FROM playlist_versions WHERE user_id = $1 AND playlist_id = $2
		ORDER BY taken_at DESC, id DESC`, u.ID, playlistID)
	if err != nil {
		return nil, err
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Version, error) { return scanVersion(r) })
	if err != nil {
		return nil, err
	}
	if list == nil {
		list = []Version{}
	}
	return &History{Playlist: b, Versions: list}, nil
}

// PositionedTrack is a track of a version.
type PositionedTrack struct {
	Position int        `json:"position"`
	AddedAt  *time.Time `json:"addedAt"`
	Track    TrackRef   `json:"track"`
}

// VersionDetail is the answer of GET /api/backups/{id}/versions/{vid}.
type VersionDetail struct {
	Version Version           `json:"version"`
	Tracks  []PositionedTrack `json:"tracks"`
	Added   []TrackRef        `json:"added"`
	Removed []TrackRef        `json:"removed"`
}

func (s *Service) version(ctx context.Context, u *db.User, playlistID string, versionID int64) (*Version, *Version, error) {
	v, err := scanVersion(s.pool.QueryRow(ctx, `SELECT `+versionCols+` FROM playlist_versions
		WHERE user_id = $1 AND playlist_id = $2 AND id = $3`, u.ID, playlistID, versionID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, ErrNotFound
	}
	if err != nil {
		return nil, nil, err
	}
	prev, err := scanVersion(s.pool.QueryRow(ctx, `SELECT `+versionCols+` FROM playlist_versions
		WHERE user_id = $1 AND playlist_id = $2 AND (taken_at, id) < ($3, $4) ORDER BY taken_at DESC, id DESC LIMIT 1`,
		u.ID, playlistID, v.TakenAt, v.ID))
	if errors.Is(err, pgx.ErrNoRows) {
		return &v, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	return &v, &prev, nil
}

// trackRefs loads TrackRefs for ids (unknown ids get a placeholder).
func (s *Service) trackRefs(ctx context.Context, ids []string) (map[string]TrackRef, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, uri, name, artists, album, duration_ms, coalesce(isrc, '') FROM backup_tracks WHERE id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	out := map[string]TrackRef{}
	for rows.Next() {
		var t TrackRef
		var artists, album []byte
		if err := rows.Scan(&t.ID, &t.URI, &t.Name, &artists, &album, &t.DurationMs, &t.ISRC); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(artists, &t.Artists)
		_ = json.Unmarshal(album, &t.Album)
		if t.Artists == nil {
			t.Artists = []ArtistRef{}
		}
		out[t.ID] = t
	}
	return out, rows.Err()
}

func refOf(m map[string]TrackRef, id string) TrackRef {
	if t, ok := m[id]; ok {
		return t
	}
	return TrackRef{ID: id, URI: spotify.TrackURI(id), Name: id, Artists: []ArtistRef{}}
}

func refsOf(m map[string]TrackRef, ids []string) []TrackRef {
	out := make([]TrackRef, 0, len(ids))
	for _, id := range ids {
		out = append(out, refOf(m, id))
	}
	return out
}

// VersionDetail returns the tracks of a version and the changes to the version before.
func (s *Service) VersionDetail(ctx context.Context, u *db.User, playlistID string, versionID int64) (*VersionDetail, error) {
	v, prev, err := s.version(ctx, u, playlistID, versionID)
	if err != nil {
		return nil, err
	}
	var added, removed []string
	if prev != nil {
		added, removed = diff(prev.items, v.items)
	}
	ids := make([]string, 0, len(v.items)+len(removed))
	for _, it := range v.items {
		ids = append(ids, it.ID)
	}
	refs, err := s.trackRefs(ctx, append(ids, removed...))
	if err != nil {
		return nil, err
	}
	d := &VersionDetail{Version: *v, Tracks: make([]PositionedTrack, 0, len(v.items)),
		Added: refsOf(refs, added), Removed: refsOf(refs, removed)}
	for i, it := range v.items {
		d.Tracks = append(d.Tracks, PositionedTrack{Position: i, AddedAt: it.AddedAt, Track: refOf(refs, it.ID)})
	}
	return d, nil
}

// Restore with mode "new" creates a new playlist with the tracks of the
// version; mode "readd" adds the tracks removed with this version back to
// the current playlist (liked songs: like again). Returns the new playlist
// (mode new) or the number of re-added tracks.
func (s *Service) Restore(ctx context.Context, u *db.User, playlistID string, versionID int64, mode string) (*PlaylistRef, int, error) {
	if err := checkScopes(u, WriteScopes...); err != nil {
		return nil, 0, err
	}
	v, prev, err := s.version(ctx, u, playlistID, versionID)
	if err != nil {
		return nil, 0, err
	}
	switch mode {
	case "new":
		name := v.Name
		if playlistID == LikedID {
			name = likedName(ctx)
		}
		p, err := s.sp.CreatePlaylist(ctx, u.ID, restoredName(ctx, name, v.TakenAt), restoredDescription(ctx, v.TakenAt), false)
		if err != nil {
			return nil, 0, err
		}
		ids := make([]string, 0, len(v.items))
		for _, it := range v.items {
			ids = append(ids, it.ID)
		}
		if _, err := s.sp.AddToPlaylist(ctx, u.ID, p.ID, (&live{}).uris(ids), -1); err != nil {
			return nil, 0, err
		}
		ref := refFromSpotify(p)
		ref.TrackCount = len(ids)
		if ref.Owner.ID == "" {
			ref.Owner = &Owner{ID: u.SpotifyID, Name: u.Username}
		}
		return &ref, 0, nil
	case "readd":
		if prev == nil {
			return nil, 0, nil
		}
		_, removed := diff(prev.items, v.items)
		if len(removed) == 0 {
			return nil, 0, nil
		}
		cur, err := s.fetchSource(ctx, u, playlistID)
		if errors.Is(err, ErrNotFound) {
			return nil, 0, ErrNotWritable
		}
		if err != nil {
			return nil, 0, err
		}
		have := map[string]bool{}
		for _, it := range cur.items {
			have[it.ID] = true
		}
		var missing []string
		for _, id := range removed {
			if !have[id] {
				have[id] = true
				missing = append(missing, id)
			}
		}
		if len(missing) == 0 {
			return nil, 0, nil
		}
		if playlistID == LikedID {
			err = s.sp.SaveToLibrary(ctx, u.ID, cur.uris(missing))
		} else {
			_, err = s.sp.AddToPlaylist(ctx, u.ID, playlistID, cur.uris(missing), -1)
		}
		if err != nil {
			return nil, 0, err
		}
		go s.backupOne(context.Background(), u, playlistID)
		return nil, len(missing), nil
	}
	return nil, 0, fmt.Errorf("unknown mode %q", mode)
}

// ExportRow is one line of an export.
type ExportRow struct {
	Position   int        `json:"position"`
	AddedAt    *time.Time `json:"added_at"`
	Track      string     `json:"track"`
	Artists    string     `json:"artists"`
	Album      string     `json:"album"`
	DurationMs int        `json:"duration_ms"`
	URI        string     `json:"uri"`
}

// Export returns the rows of a version and a file name (without extension).
func (s *Service) Export(ctx context.Context, u *db.User, playlistID string, versionID int64) ([]ExportRow, string, error) {
	d, err := s.VersionDetail(ctx, u, playlistID, versionID)
	if err != nil {
		return nil, "", err
	}
	rows := make([]ExportRow, 0, len(d.Tracks))
	for _, t := range d.Tracks {
		names := make([]string, 0, len(t.Track.Artists))
		for _, a := range t.Track.Artists {
			names = append(names, a.Name)
		}
		rows = append(rows, ExportRow{Position: t.Position + 1, AddedAt: t.AddedAt, Track: t.Track.Name,
			Artists: strings.Join(names, ", "), Album: t.Track.Album.Name, DurationMs: t.Track.DurationMs, URI: t.Track.URI})
	}
	name := d.Version.Name
	if playlistID == LikedID {
		name = likedName(ctx)
	}
	file := strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune(`/\:*?"<>|`, r) {
			return '_'
		}
		return r
	}, name) + "_" + d.Version.TakenAt.Format("2006-01-02")
	return rows, file, nil
}
