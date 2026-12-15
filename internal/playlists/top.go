package playlists

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"yourspotify-extended/internal/db"
)

// Snapshots of Spotify's own top lists (GET /me/top). Spotify only gives the
// current state, so the history exists only when it is stored regularly.

// TopKinds and TopRanges are all lists that are stored.
var (
	TopKinds  = []string{"tracks", "artists"}
	TopRanges = []string{"short_term", "medium_term", "long_term"}
)

// TopScope is needed for the top lists.
const TopScope = "user-top-read"

// topInterval is the minimum time between two checks of a user.
const topInterval = 20 * time.Hour

func topEligible(u *db.User) bool {
	return u.RefreshToken != "" && checkScopes(u, TopScope) == nil
}

// topDue reports whether the top lists of the user were not checked recently.
func (s *Service) topDue(ctx context.Context, u *db.User) (bool, error) {
	var last *time.Time
	err := s.pool.QueryRow(ctx, `SELECT max(last_checked_at) FROM spotify_top_snapshots WHERE user_id = $1`, u.ID).Scan(&last)
	return last == nil || time.Since(*last) >= topInterval, err
}

// SnapshotTop fetches all top lists of the user and stores the changed ones.
// Returns the number of new snapshots.
func (s *Service) SnapshotTop(ctx context.Context, u *db.User) (int, error) {
	if err := checkScopes(u, TopScope); err != nil {
		return 0, err
	}
	n := 0
	for _, kind := range TopKinds {
		for _, rng := range TopRanges {
			items, err := s.sp.TopItems(ctx, u.ID, kind, rng)
			if err != nil {
				return n, err
			}
			ids := make([]string, 0, len(items))
			for _, raw := range items {
				var it struct {
					ID string `json:"id"`
				}
				_ = json.Unmarshal(raw, &it)
				ids = append(ids, it.ID)
			}
			created, err := s.saveTop(ctx, u, kind, rng, ids, items)
			if err != nil {
				return n, err
			}
			if created {
				n++
			}
		}
	}
	return n, nil
}

func (s *Service) saveTop(ctx context.Context, u *db.User, kind, rng string, ids []string, items []json.RawMessage) (bool, error) {
	created := false
	err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		var lastID int64
		var lastIDs []string
		err := tx.QueryRow(ctx, `SELECT id, ids FROM spotify_top_snapshots WHERE user_id = $1 AND kind = $2 AND time_range = $3
			ORDER BY taken_at DESC, id DESC LIMIT 1 FOR UPDATE`, u.ID, kind, rng).Scan(&lastID, &lastIDs)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if err == nil && slices.Equal(lastIDs, ids) {
			_, err := tx.Exec(ctx, `UPDATE spotify_top_snapshots SET last_checked_at = now() WHERE id = $1`, lastID)
			return err
		}
		if items == nil {
			items = []json.RawMessage{}
		}
		ij, _ := json.Marshal(items)
		_, err = tx.Exec(ctx, `INSERT INTO spotify_top_snapshots (user_id, kind, time_range, ids, items) VALUES ($1, $2, $3, $4, $5)`,
			u.ID, kind, rng, ids, ij)
		created = err == nil
		return err
	})
	return created, err
}

// runTop checks the top lists of a user when due (called by Run).
func (s *Service) runTop(ctx context.Context, u *db.User) {
	if !topEligible(u) {
		return
	}
	due, err := s.topDue(ctx, u)
	if err != nil || !due {
		return
	}
	n, err := s.SnapshotTop(ctx, u)
	if err != nil {
		s.log.Warn("spotify top lists", "user", u.Username, "err", err)
		return
	}
	s.log.Info("spotify top lists checked", "user", u.Username, "changed", n)
}

// TopEntry is one entry of a top list with its history.
type TopEntry struct {
	Rank         int         `json:"rank"` // 1 = top
	ID           string      `json:"id"`
	URI          string      `json:"uri"`
	Name         string      `json:"name"`
	Artists      []TopArtist `json:"artists"` // tracks only
	Image        *string     `json:"image"`
	PreviousRank *int        `json:"previousRank"` // in the snapshot before (nil: new in the list)
	BestRank     int         `json:"bestRank"`     // best rank in all snapshots up to this one
	FirstSeenAt  string      `json:"firstSeenAt"`  // first snapshot with this entry
}

// TopArtist is an artist of a track in a top list.
type TopArtist struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// TopSnapshot is the head of a stored snapshot.
type TopSnapshot struct {
	ID            int64     `json:"id"`
	TakenAt       time.Time `json:"takenAt"`
	LastCheckedAt time.Time `json:"lastCheckedAt"`
	Count         int       `json:"count"`
}

// TopHistory is the answer of GET /api/spotify-top.
type TopHistory struct {
	Kind          string        `json:"kind"`
	TimeRange     string        `json:"timeRange"`
	MissingScopes []string      `json:"missingScopes"`
	Snapshots     []TopSnapshot `json:"snapshots"` // newest first
	Current       *TopSnapshot  `json:"current"`   // the shown snapshot (nil: none stored)
	Entries       []TopEntry    `json:"entries"`
	Dropped       []TopEntry    `json:"dropped"` // in the snapshot before, not in this one (rank = old rank)
}

type topRow struct {
	snap  TopSnapshot
	ids   []string
	items []json.RawMessage
}

// TopHistory returns a snapshot (snapshotID 0: the newest) with rank changes.
func (s *Service) TopHistory(ctx context.Context, u *db.User, kind, rng string, snapshotID int64) (*TopHistory, error) {
	h := &TopHistory{Kind: kind, TimeRange: rng, MissingScopes: []string{}, Snapshots: []TopSnapshot{},
		Entries: []TopEntry{}, Dropped: []TopEntry{}}
	if err := checkScopes(u, TopScope); err != nil {
		h.MissingScopes = err.(*MissingScopesError).Missing
	}
	rows, err := s.pool.Query(ctx, `SELECT id, taken_at, last_checked_at, ids, items FROM spotify_top_snapshots
		WHERE user_id = $1 AND kind = $2 AND time_range = $3 ORDER BY taken_at DESC, id DESC`, u.ID, kind, rng)
	if err != nil {
		return nil, err
	}
	all, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (topRow, error) {
		var x topRow
		var items []byte
		if err := r.Scan(&x.snap.ID, &x.snap.TakenAt, &x.snap.LastCheckedAt, &x.ids, &items); err != nil {
			return x, err
		}
		x.snap.Count = len(x.ids)
		return x, json.Unmarshal(items, &x.items)
	})
	if err != nil {
		return nil, err
	}
	if len(all) == 0 {
		return h, nil
	}
	cur := -1
	for i, x := range all {
		h.Snapshots = append(h.Snapshots, x.snap)
		if (snapshotID == 0 && cur < 0) || x.snap.ID == snapshotID {
			cur = i
		}
	}
	if cur < 0 {
		return nil, ErrNotFound
	}
	c := all[cur]
	h.Current = &c.snap
	var prev *topRow
	if cur+1 < len(all) {
		prev = &all[cur+1]
	}
	// best rank and first seen over all snapshots up to the current one
	best, first := map[string]int{}, map[string]time.Time{}
	for _, x := range all[cur:] {
		for i, id := range x.ids {
			if b, ok := best[id]; !ok || i+1 < b {
				best[id] = i + 1
			}
			first[id] = x.snap.TakenAt // all is newest first: the last write is the oldest
		}
	}
	prevRank := map[string]int{}
	if prev != nil {
		for i, id := range prev.ids {
			if _, ok := prevRank[id]; !ok {
				prevRank[id] = i + 1
			}
		}
	}
	inCur := map[string]bool{}
	for i, raw := range c.items {
		e := topEntry(raw, kind)
		e.Rank, e.BestRank = i+1, best[e.ID]
		e.FirstSeenAt = first[e.ID].UTC().Format(time.RFC3339)
		if r, ok := prevRank[e.ID]; ok {
			e.PreviousRank = &r
		}
		inCur[e.ID] = true
		h.Entries = append(h.Entries, e)
	}
	if prev != nil {
		for i, raw := range prev.items {
			e := topEntry(raw, kind)
			if inCur[e.ID] {
				continue
			}
			e.Rank, e.BestRank = i+1, best[e.ID]
			e.FirstSeenAt = first[e.ID].UTC().Format(time.RFC3339)
			h.Dropped = append(h.Dropped, e)
		}
	}
	return h, nil
}

func topEntry(raw json.RawMessage, kind string) TopEntry {
	var it struct {
		ID      string      `json:"id"`
		URI     string      `json:"uri"`
		Name    string      `json:"name"`
		Artists []TopArtist `json:"artists"`
		Images  []struct {
			URL   string `json:"url"`
			Width *int   `json:"width"`
		} `json:"images"`
		Album struct {
			Images []struct {
				URL   string `json:"url"`
				Width *int   `json:"width"`
			} `json:"images"`
		} `json:"album"`
	}
	_ = json.Unmarshal(raw, &it)
	e := TopEntry{ID: it.ID, URI: it.URI, Name: it.Name, Artists: []TopArtist{}}
	imgs := it.Images
	if kind == "tracks" {
		imgs = it.Album.Images
		for _, a := range it.Artists {
			if a.Name != "" {
				e.Artists = append(e.Artists, a)
			}
		}
	}
	if len(imgs) > 0 {
		e.Image = &imgs[0].URL
	}
	return e
}
