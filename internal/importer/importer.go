// Package importer imports Spotify data exports, like your_spotify:
//   - "privacy" (Account data): StreamingHistory*.json, matched by search
//   - "full-privacy" (Extended streaming history): Streaming_History_Audio*.json, with track URIs
//
// Every entry is stored with all fields in streaming_history (also < 30 s,
// podcasts, audiobooks). Into plays go only tracks of at least 30 s,
// played_at = end of the play, duration_ms = full track length (same rules
// as the original).
package importer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"

	"yourspotify-extended/internal/config"
	"yourspotify-extended/internal/db"
	"yourspotify-extended/internal/metrics"
	"yourspotify-extended/internal/spotify"
	"yourspotify-extended/internal/tracker"
)

// Import types.
const (
	TypePrivacy     = "privacy"
	TypeFullPrivacy = "full-privacy"
)

// Errors returned to the API.
var (
	ErrAlreadyImporting = errors.New("ALREADY_IMPORTING")
	ErrInitFailed       = errors.New("IMPORT_INIT_FAILED")
	ErrNotFound         = errors.New("import not found")
	ErrNotRetryable     = errors.New("import is not in state failure")
)

// Service runs imports.
type Service struct {
	cfg     *config.Config
	pool    *pgxpool.Pool
	spotify *spotify.Client
	log     *slog.Logger

	mu      sync.Mutex
	running map[string]bool // user id → import running
}

// New creates the import service.
func New(cfg *config.Config, pool *pgxpool.Pool, sp *spotify.Client, log *slog.Logger) *Service {
	return &Service{cfg: cfg, pool: pool, spotify: sp, log: log, running: map[string]bool{}}
}

// FixRunningAtStart marks imports that were running at shutdown as failed.
func (s *Service) FixRunningAtStart(ctx context.Context) error {
	_, err := s.pool.Exec(ctx, `UPDATE import_states SET status = 'failure', updated_at = now() WHERE status = 'progress'`)
	return err
}

// State is an import state in the JSON shape of your_spotify.
type State struct {
	ID        string    `json:"_id"`
	User      string    `json:"user"`
	Type      string    `json:"type"`
	Status    string    `json:"status"`
	Total     int       `json:"total"`
	Current   int       `json:"current"`
	Error     *string   `json:"error,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
	files     []string
}

// List returns the import states of the user, newest first.
func (s *Service) List(ctx context.Context, userID string) ([]State, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, user_id, type, status, total, current, error, created_at, updated_at, files
		FROM import_states WHERE user_id = $1 ORDER BY created_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []State{}
	for rows.Next() {
		var st State
		var files []byte
		if err := rows.Scan(&st.ID, &st.User, &st.Type, &st.Status, &st.Total, &st.Current, &st.Error,
			&st.CreatedAt, &st.UpdatedAt, &files); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(files, &st.files)
		out = append(out, st)
	}
	return out, rows.Err()
}

func (s *Service) get(ctx context.Context, id string) (*State, error) {
	var st State
	var files []byte
	err := s.pool.QueryRow(ctx, `SELECT id, user_id, type, status, total, current, error, created_at, updated_at, files
		FROM import_states WHERE id = $1`, id).Scan(&st.ID, &st.User, &st.Type, &st.Status, &st.Total, &st.Current,
		&st.Error, &st.CreatedAt, &st.UpdatedAt, &files)
	if err != nil {
		return nil, ErrNotFound
	}
	_ = json.Unmarshal(files, &st.files)
	return &st, nil
}

// Dir returns the directory for the files of a new import.
func (s *Service) Dir(stateID string) string {
	return filepath.Join(s.cfg.ImportDir, stateID)
}

// CanImport reports whether the user can start an import now.
func (s *Service) CanImport(userID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return !s.running[userID]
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

// Start parses the uploaded files (already stored in Dir(stateID)) and
// starts the import in the background. Returns ErrInitFailed when the files
// are not a valid export of the given type.
func (s *Service) Start(ctx context.Context, user *db.User, typ, stateID string, files []string) error {
	if user.RefreshToken == "" && user.AccessToken == "" {
		removeFiles(files)
		return ErrInitFailed
	}
	if !s.lock(user.ID) {
		removeFiles(files)
		return ErrAlreadyImporting
	}
	items, err := parseFiles(typ, files)
	if err != nil {
		s.unlock(user.ID)
		s.log.Warn("import: invalid files", "user", user.Username, "type", typ, "err", err)
		removeFiles(files)
		metrics.Imports.WithLabelValues(typ, "failure").Inc()
		return ErrInitFailed
	}
	fj, _ := json.Marshal(files)
	if _, err := s.pool.Exec(ctx, `INSERT INTO import_states (id, user_id, type, status, total, current, files)
		VALUES ($1, $2, $3, 'progress', $4, 0, $5)`, stateID, user.ID, typ, len(items), fj); err != nil {
		s.unlock(user.ID)
		removeFiles(files)
		return err
	}
	go s.run(user.ID, stateID, typ, items, 0, files)
	return nil
}

// Retry restarts a failed import from where it stopped.
func (s *Service) Retry(ctx context.Context, user *db.User, stateID string) error {
	st, err := s.get(ctx, stateID)
	if err != nil || st.User != user.ID {
		return ErrNotFound
	}
	if st.Status != "failure" {
		return ErrNotRetryable
	}
	if !s.lock(user.ID) {
		return ErrAlreadyImporting
	}
	items, err := parseFiles(st.Type, st.files)
	if err != nil {
		s.unlock(user.ID)
		_ = s.Clean(ctx, user, stateID)
		return ErrInitFailed
	}
	if _, err := s.pool.Exec(ctx, `UPDATE import_states SET status = 'progress', error = NULL, updated_at = now() WHERE id = $1`, stateID); err != nil {
		s.unlock(user.ID)
		return err
	}
	go s.run(user.ID, stateID, st.Type, items, st.Current, st.files)
	return nil
}

// Clean deletes the files of a failed import (status failure-removed).
func (s *Service) Clean(ctx context.Context, user *db.User, stateID string) error {
	st, err := s.get(ctx, stateID)
	if err != nil || st.User != user.ID {
		return ErrNotFound
	}
	if st.Status != "failure" {
		return nil
	}
	removeFiles(st.files)
	_, err = s.pool.Exec(ctx, `UPDATE import_states SET status = 'failure-removed', files = '[]', updated_at = now() WHERE id = $1`, stateID)
	return err
}

func removeFiles(files []string) {
	dirs := map[string]bool{}
	for _, f := range files {
		_ = os.Remove(f)
		dirs[filepath.Dir(f)] = true
	}
	for d := range dirs {
		_ = os.Remove(d) // only if empty
	}
}

// item is one parsed entry of an export.
type item struct {
	EndTime  time.Time
	MsPlayed int
	TrackURI string // full-privacy
	Track    string
	Artist   string
	Full     *fullPrivacyEntry // full-privacy: all fields
	Raw      json.RawMessage   // the entry exactly as in the file
}

type privacyEntry struct {
	EndTime    *string  `json:"endTime"`
	ArtistName *string  `json:"artistName"`
	TrackName  *string  `json:"trackName"`
	MsPlayed   *float64 `json:"msPlayed"`
}

// fullPrivacyEntry has all documented fields of the extended streaming
// history; unknown fields stay in the raw JSON.
type fullPrivacyEntry struct {
	TS               *string  `json:"ts"`
	MsPlayed         *float64 `json:"ms_played"`
	URI              *string  `json:"spotify_track_uri"`
	Track            *string  `json:"master_metadata_track_name"`
	Artist           *string  `json:"master_metadata_album_artist_name"`
	Album            *string  `json:"master_metadata_album_album_name"`
	EpisodeName      *string  `json:"episode_name"`
	ShowName         *string  `json:"episode_show_name"`
	EpisodeURI       *string  `json:"spotify_episode_uri"`
	AudiobookTitle   *string  `json:"audiobook_title"`
	AudiobookURI     *string  `json:"audiobook_uri"`
	AudiobookChapter *string  `json:"audiobook_chapter_title"`
	ChapterURI       *string  `json:"audiobook_chapter_uri"`
	Platform         *string  `json:"platform"`
	ConnCountry      *string  `json:"conn_country"`
	IPAddr           *string  `json:"ip_addr"`
	ReasonStart      *string  `json:"reason_start"`
	ReasonEnd        *string  `json:"reason_end"`
	Shuffle          *bool    `json:"shuffle"`
	Skipped          *bool    `json:"skipped"`
	Offline          *bool    `json:"offline"`
	OfflineTimestamp *float64 `json:"offline_timestamp"`
	Incognito        *bool    `json:"incognito_mode"`
}

// parseFiles reads and validates all files (concatenated in order).
func parseFiles(typ string, files []string) ([]item, error) {
	if len(files) == 0 {
		return nil, errors.New("no files")
	}
	var out []item
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		switch typ {
		case TypePrivacy:
			raws, err := rawEntries(f, data)
			if err != nil {
				return nil, err
			}
			for i, raw := range raws {
				var e privacyEntry
				if err := json.Unmarshal(raw, &e); err != nil {
					return nil, fmt.Errorf("%s: entry %d: %w", filepath.Base(f), i, err)
				}
				if e.EndTime == nil || e.ArtistName == nil || e.TrackName == nil || e.MsPlayed == nil {
					return nil, fmt.Errorf("%s: entry %d: endTime, artistName, trackName and msPlayed are required", filepath.Base(f), i)
				}
				t, err := time.Parse("2006-01-02 15:04", *e.EndTime) // UTC, as new Date(endTime + "Z")
				if err != nil {
					return nil, fmt.Errorf("%s: entry %d: endTime %q", filepath.Base(f), i, *e.EndTime)
				}
				out = append(out, item{EndTime: t, MsPlayed: int(*e.MsPlayed), Track: *e.TrackName, Artist: *e.ArtistName, Raw: raw})
			}
		case TypeFullPrivacy:
			raws, err := rawEntries(f, data)
			if err != nil {
				return nil, err
			}
			for i, raw := range raws {
				e := &fullPrivacyEntry{}
				if err := json.Unmarshal(raw, e); err != nil {
					return nil, fmt.Errorf("%s: entry %d: %w", filepath.Base(f), i, err)
				}
				if e.TS == nil || e.MsPlayed == nil {
					return nil, fmt.Errorf("%s: entry %d: ts and ms_played are required", filepath.Base(f), i)
				}
				t, err := time.Parse(time.RFC3339, *e.TS)
				if err != nil {
					return nil, fmt.Errorf("%s: entry %d: ts %q", filepath.Base(f), i, *e.TS)
				}
				it := item{EndTime: t, MsPlayed: int(*e.MsPlayed), Full: e, Raw: raw}
				if e.URI != nil {
					it.TrackURI = *e.URI
				}
				if e.Track != nil {
					it.Track = *e.Track
				}
				if e.Artist != nil {
					it.Artist = *e.Artist
				}
				out = append(out, it)
			}
		default:
			return nil, fmt.Errorf("unknown import type %q", typ)
		}
	}
	return out, nil
}

func rawEntries(f string, data []byte) ([]json.RawMessage, error) {
	var raws []json.RawMessage
	if err := json.Unmarshal(data, &raws); err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Base(f), err)
	}
	return raws, nil
}

type pending struct {
	track    spotify.Track
	playedAt time.Time
	item     item
}

// run processes the items from index start on (background goroutine).
func (s *Service) run(userID, stateID, typ string, items []item, start int, files []string) {
	defer s.unlock(userID)
	ctx := context.Background()
	err := s.storeHistory(ctx, userID, stateID, typ, items)
	if err == nil {
		err = s.process(ctx, userID, stateID, typ, items, start)
	}
	if err != nil {
		s.log.Error("import failed (files kept for retry)", "user", userID, "type", typ, "err", err)
		msg := err.Error()
		_, _ = s.pool.Exec(ctx, `UPDATE import_states SET status = 'failure', error = $2, updated_at = now() WHERE id = $1`, stateID, msg)
		metrics.Imports.WithLabelValues(typ, "failure").Inc()
		return
	}
	removeFiles(files)
	_, _ = s.pool.Exec(ctx, `UPDATE import_states SET status = 'success', current = total, files = '[]', updated_at = now() WHERE id = $1`, stateID)
	metrics.Imports.WithLabelValues(typ, "success").Inc()
	s.log.Info("import finished", "user", userID, "type", typ, "items", len(items))
}

func (s *Service) process(ctx context.Context, userID, stateID, typ string, items []item, start int) error {
	cache := map[string]*spotify.Track{} // key → track (nil = not found)
	var batch []pending
	flush := func(current int) error {
		if len(batch) > 0 {
			if err := s.store(ctx, userID, typ, batch); err != nil {
				return err
			}
			if typ == TypePrivacy {
				if err := s.linkHistory(ctx, userID, batch); err != nil {
					return err
				}
			}
			batch = batch[:0]
		}
		_, err := s.pool.Exec(ctx, `UPDATE import_states SET current = $2, updated_at = now() WHERE id = $1`, stateID, current)
		return err
	}
	for i := start; i < len(items); i++ {
		it := items[i]
		if it.MsPlayed < 30_000 {
			continue
		}
		var key string
		switch typ {
		case TypeFullPrivacy:
			if it.TrackURI == "" || it.Track == "" || it.Artist == "" {
				continue // podcasts, unknown tracks
			}
			parts := strings.Split(it.TrackURI, ":")
			if len(parts) < 3 || parts[2] == "" {
				continue
			}
			key = parts[2]
		default:
			key = it.Track + "-" + it.Artist
		}
		tr, ok := cache[key]
		if !ok {
			var err error
			if typ == TypeFullPrivacy {
				tr, err = s.fetchTrack(ctx, userID, key)
			} else {
				tr, err = s.searchTrack(ctx, userID, it.Track, it.Artist)
			}
			if err != nil {
				return err
			}
			if len(cache) > 100_000 {
				clear(cache)
			}
			cache[key] = tr
		}
		if tr == nil {
			continue
		}
		batch = append(batch, pending{track: *tr, playedAt: it.EndTime, item: it})
		if len(batch) >= 20 {
			if err := flush(i + 1); err != nil {
				return err
			}
		}
	}
	return flush(len(items))
}

func (s *Service) fetchTrack(ctx context.Context, userID, id string) (*spotify.Track, error) {
	tr, err := s.spotify.GetTrack(ctx, userID, id)
	if spotify.IsStatus(err, 404) || spotify.IsStatus(err, 400) {
		return nil, nil
	}
	return tr, err
}

// searchTrack matches "track - artist" like your_spotify: first hit of
// track:<t> artist:<a>, then the same with the text before brackets.
func (s *Service) searchTrack(ctx context.Context, userID, track, artist string) (*spotify.Track, error) {
	try := func(t, a string) (*spotify.Track, error) {
		t, a = cut(removeDiacritics(t), 100), cut(removeDiacritics(a), 100)
		res, err := s.spotify.Search(ctx, userID, "track:"+t+" artist:"+a, []string{"track"}, 10, 0)
		if spotify.IsStatus(err, 404) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		if res.Tracks == nil || len(res.Tracks.Items) == 0 {
			return nil, nil
		}
		tr := res.Tracks.Items[0]
		return &tr, nil
	}
	tr, err := try(track, artist)
	if err != nil || tr != nil {
		return tr, err
	}
	return try(beforeParenthesis(track), beforeParenthesis(artist))
}

// store saves a batch: catalog, duplicate check (same track ±60 s in the DB,
// or any play of this batch within 60 s), first_listened_at.
func (s *Service) store(ctx context.Context, userID, typ string, batch []pending) error {
	u, err := db.GetUser(ctx, s.pool, userID)
	if err != nil {
		return err
	}
	tracks := make([]spotify.Track, 0, len(batch))
	for _, p := range batch {
		tracks = append(tracks, p.track)
	}
	if err := tracker.EnsureCatalog(ctx, s.pool, s.spotify, userID, tracks); err != nil {
		return err
	}
	var plays []db.Play
	var first time.Time
	for _, p := range batch {
		if len(p.track.Artists) == 0 {
			continue
		}
		dup, err := db.HasPlayNear(ctx, s.pool, userID, p.track.ID, p.playedAt, 60*time.Second)
		if err != nil {
			return err
		}
		if dup {
			continue
		}
		inBatch := false
		for _, q := range plays {
			if q.PlayedAt.Sub(p.playedAt).Abs() <= 60*time.Second {
				inBatch = true
				break
			}
		}
		if inBatch {
			continue
		}
		ids := make([]string, 0, len(p.track.Artists))
		for _, a := range p.track.Artists {
			ids = append(ids, a.ID)
		}
		plays = append(plays, db.Play{UserID: userID, TrackID: p.track.ID, AlbumID: p.track.Album.ID,
			PrimaryArtistID: ids[0], ArtistIDs: ids, PlayedAt: p.playedAt, DurationMs: p.track.DurationMs,
			Blacklisted: u.IsBlacklisted(ids[0]), Source: typ})
		if first.IsZero() || p.playedAt.Before(first) {
			first = p.playedAt
		}
	}
	if _, err := db.InsertPlays(ctx, s.pool, plays); err != nil {
		return err
	}
	if !first.IsZero() {
		return db.UpdateFirstListenedAt(ctx, s.pool, userID, first)
	}
	return nil
}

func cut(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}

var diacritics = transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)

func removeDiacritics(s string) string {
	out, _, err := transform.String(diacritics, s)
	if err != nil {
		return s
	}
	return out
}

// beforeParenthesis returns the text before the first ( ) [ ] with ' replaced by a space.
func beforeParenthesis(s string) string {
	if i := strings.IndexAny(s, "()[]"); i >= 0 {
		return strings.ReplaceAll(s[:i], "'", " ")
	}
	return s
}
