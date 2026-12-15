package tracker

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"sync"
	"time"

	"yourspotify-extended/internal/db"
	"yourspotify-extended/internal/metrics"
	"yourspotify-extended/internal/spotify"
)

// Skip tracker: Spotify's recently-played only lists tracks played ≥ 30 s
// and never says how long they ran. The skip tracker polls the player state
// and records every playback of a track with the furthest position seen.

const (
	// A playback that ends by a track change with more than skipMinRemaining
	// left and less than skipMaxRatio of the track heard is a skip.
	skipMaxRatio     = 0.9
	skipMinRemaining = 10 * time.Second
	// Paused or nothing playing for this long ends the current playback.
	stopTimeout = 30 * time.Minute
	// Poll less often when nothing plays.
	idleInterval = 30 * time.Second
)

// PlaybackEvent is one finished playback of a track or podcast episode.
type PlaybackEvent struct {
	TrackID        string
	ItemType       string // track, episode
	StartedAt      time.Time
	EndedAt        time.Time
	ProgressMs     int // furthest position heard (estimated at the end)
	DurationMs     int
	Skipped        bool
	EndReason      string // track_change, restart, stopped, interrupted (server stopped)
	StartReason    string // first, trackdone, after_skip, context_change, restart
	ContextType    string
	ContextURI     string
	Shuffle        bool
	RepeatState    string
	DeviceID       string
	DeviceName     string
	DeviceType     string
	VolumePercent  *int
	PrivateSession *bool
	PausedMs       int
	Polls          int
	StateStart     json.RawMessage // player state as Spotify sent it, first poll
	StateEnd       json.RawMessage // last poll
}

// skipState is the per-user state machine.
type skipState struct {
	cur        *PlaybackEvent
	last       *PlaybackEvent // last finished playback (start reason of the next one)
	lastSeen   time.Time      // last poll that showed cur
	lastPlay   time.Time      // last poll where cur was playing
	isPlaying  bool
	lastPollOK time.Time
}

// startReason estimates why a playback started from the one before it.
func (s *skipState) startReason(now time.Time, contextURI string) string {
	p := s.last
	switch {
	case p == nil || now.Sub(p.EndedAt) > stopTimeout || p.EndReason == "stopped" || p.EndReason == "interrupted":
		return "first"
	case p.EndReason == "restart":
		return "restart"
	case p.ContextURI != contextURI:
		return "context_change"
	case p.Skipped:
		return "after_skip"
	}
	return "trackdone"
}

// observe processes one poll result (st == nil: nothing playing) at time now
// and returns finished playbacks.
func (s *skipState) observe(now time.Time, st *spotify.PlaybackState, pollInterval time.Duration) []PlaybackEvent {
	var out []PlaybackEvent
	var item *spotify.Track
	if st != nil && st.Item != nil && st.Item.ID != "" && st.CurrentlyPlayingType != "ad" {
		item = st.Item
	}

	if item == nil {
		// Nothing (or an episode/ad) playing: end the current playback after a while.
		if s.cur != nil && now.Sub(s.lastPlay) > stopTimeout {
			out = append(out, s.finish("stopped", now, pollInterval))
		}
		return out
	}

	progress := 0
	if st.ProgressMs != nil {
		progress = *st.ProgressMs
	}
	itemType := "track"
	if st.CurrentlyPlayingType == "episode" || st.Item.Type == "episode" {
		itemType = "episode"
	}
	contextURI, contextType := "", ""
	if st.Context != nil {
		contextURI, contextType = st.Context.URI, st.Context.Type
	}

	if s.cur != nil {
		switch {
		case s.cur.TrackID != item.ID:
			out = append(out, s.finish("track_change", now, pollInterval))
		case progress+10_000 < s.cur.ProgressMs && progress < 15_000:
			// Same track started again (repeat one or played again).
			out = append(out, s.finish("restart", now, pollInterval))
		case !st.IsPlaying && now.Sub(s.lastPlay) > stopTimeout:
			out = append(out, s.finish("stopped", now, pollInterval))
		}
	}

	if s.cur == nil {
		s.cur = &PlaybackEvent{
			TrackID: item.ID, ItemType: itemType, StartedAt: now.Add(-time.Duration(progress) * time.Millisecond),
			DurationMs: item.DurationMs, ContextURI: contextURI, ContextType: contextType,
			Shuffle: st.ShuffleState, RepeatState: st.RepeatState, StartReason: s.startReason(now, contextURI),
			StateStart: st.Raw,
		}
		if d := st.Device; d != nil {
			if d.ID != nil {
				s.cur.DeviceID = *d.ID
			}
			priv := d.IsPrivate
			s.cur.DeviceName, s.cur.DeviceType, s.cur.VolumePercent, s.cur.PrivateSession = d.Name, d.Type, d.VolumePercent, &priv
		}
		s.lastPlay = now
	} else if !st.IsPlaying && !s.isPlaying {
		// paused between the last poll and this one
		s.cur.PausedMs += int(now.Sub(s.lastSeen).Milliseconds())
	}
	if progress > s.cur.ProgressMs {
		s.cur.ProgressMs = progress
	}
	s.cur.Polls++
	s.cur.StateEnd = st.Raw
	if st.IsPlaying {
		s.lastPlay = now
	}
	s.isPlaying = st.IsPlaying
	s.lastSeen = now
	return out
}

// finish closes the current playback. When the track changed while playing,
// it may have run up to one poll interval longer than last seen: half an
// interval is added as estimate (capped at the duration).
func (s *skipState) finish(reason string, now time.Time, pollInterval time.Duration) PlaybackEvent {
	e := *s.cur
	s.cur = nil
	progress := e.ProgressMs
	if reason != "stopped" && s.isPlaying {
		extra := now.Sub(s.lastSeen)
		if extra > pollInterval {
			extra = pollInterval
		}
		progress += int(extra.Milliseconds() / 2)
	}
	if e.DurationMs > 0 && progress > e.DurationMs {
		progress = e.DurationMs
	}
	e.ProgressMs = progress
	e.EndReason = reason
	e.EndedAt = s.lastSeen
	if reason != "stopped" {
		e.EndedAt = now
	}
	remaining := time.Duration(e.DurationMs-progress) * time.Millisecond
	e.Skipped = reason == "track_change" && e.DurationMs > 0 &&
		float64(progress) < skipMaxRatio*float64(e.DurationMs) && remaining > skipMinRemaining
	last := e
	s.last = &last
	return e
}

// RunSkipTracker polls the player state of all users with the needed scope
// until ctx ends. Polls every SKIP_POLL_INTERVAL while something plays,
// otherwise every 30 s.
func (t *Tracker) RunSkipTracker(ctx context.Context) {
	t.log.Info("skip tracker started", "interval", t.cfg.SkipPollInterval)
	var mu sync.Mutex
	next := map[string]time.Time{}
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	var refresh time.Time
	var users []*db.User
	for {
		select {
		case <-ctx.Done():
			// Running playbacks are saved with end reason "interrupted"
			// (how they would have ended is unknown; never a skip).
			t.saveRunning(users)
			return
		case now := <-tick.C:
			if now.Sub(refresh) > time.Minute {
				list, err := db.ListUsers(ctx, t.pool)
				if err != nil {
					t.log.Error("skip tracker: list users", "err", err)
					continue
				}
				users, refresh = list, now
			}
			for _, u := range users {
				if !skipEnabled(u) {
					continue
				}
				mu.Lock()
				due := !now.Before(next[u.ID])
				if due {
					next[u.ID] = now.Add(time.Hour) // reserved until the poll finishes
				}
				mu.Unlock()
				if !due {
					continue
				}
				go func(u *db.User) {
					interval := t.pollSkips(ctx, u)
					mu.Lock()
					next[u.ID] = time.Now().Add(interval)
					mu.Unlock()
				}(u)
			}
		}
	}
}

func skipEnabled(u *db.User) bool {
	if u.Settings.SkipTracking != nil && !*u.Settings.SkipTracking {
		return false
	}
	if u.RefreshToken == "" {
		return false
	}
	return spotify.HasScopes(u.Scopes, "user-read-playback-state")
}

// pollSkips polls one user and returns the delay until the next poll.
func (t *Tracker) pollSkips(ctx context.Context, u *db.User) time.Duration {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	st, err := t.spotify.PlaybackState(ctx, u.ID)
	if err != nil {
		if errors.Is(err, spotify.ErrNoToken) || errors.Is(err, spotify.ErrRevoked) {
			return 10 * time.Minute
		}
		if ctx.Err() == nil {
			t.log.Warn("skip tracker: player state", "user", u.Username, "err", err)
		}
		return time.Minute
	}
	now := time.Now()
	t.mu.Lock()
	s := t.skips[u.ID]
	if s == nil {
		s = &skipState{}
		t.skips[u.ID] = s
	}
	events := s.observe(now, st, t.cfg.SkipPollInterval)
	s.lastPollOK = now
	playing := st != nil && st.IsPlaying
	t.mu.Unlock()

	for _, e := range events {
		if err := t.saveEvent(ctx, u, e); err != nil {
			t.log.Error("skip tracker: save event", "user", u.Username, "err", err)
		}
	}
	if playing {
		return t.cfg.SkipPollInterval
	}
	return idleInterval
}

// saveRunning stores the running playbacks when the server stops.
func (t *Tracker) saveRunning(users []*db.User) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	byID := map[string]*db.User{}
	for _, u := range users {
		byID[u.ID] = u
	}
	t.mu.Lock()
	var events []PlaybackEvent
	var owners []*db.User
	for id, s := range t.skips {
		if s.cur != nil && byID[id] != nil {
			events = append(events, s.finish("interrupted", time.Now(), 0))
			owners = append(owners, byID[id])
		}
	}
	t.mu.Unlock()
	for i, e := range events {
		if err := t.saveEvent(ctx, owners[i], e); err != nil {
			t.log.Error("skip tracker: save running playback", "user", owners[i].Username, "err", err)
		}
	}
}

func nullJSON(b json.RawMessage) any {
	if len(b) == 0 {
		return nil
	}
	return string(b)
}

func (t *Tracker) saveEvent(ctx context.Context, u *db.User, e PlaybackEvent) error {
	if e.TrackID == "" || e.DurationMs <= 0 {
		return nil
	}
	if e.ItemType == "" {
		e.ItemType = "track"
	}
	_, err := t.pool.Exec(ctx, `INSERT INTO playback_events (user_id, track_id, started_at, ended_at,
		progress_ms, duration_ms, skipped, end_reason, context_uri, shuffle, device_name,
		item_type, context_type, device_id, device_type, volume_percent, repeat_state, private_session,
		start_reason, paused_ms, polls, state_start, state_end)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, nullif($9, ''), $10, nullif($11, ''),
		$12, nullif($13, ''), nullif($14, ''), nullif($15, ''), $16, nullif($17, ''), $18,
		nullif($19, ''), $20, $21, $22::jsonb, $23::jsonb)`,
		u.ID, e.TrackID, e.StartedAt, e.EndedAt, e.ProgressMs, e.DurationMs, e.Skipped, e.EndReason,
		e.ContextURI, e.Shuffle, e.DeviceName,
		e.ItemType, e.ContextType, e.DeviceID, e.DeviceType, e.VolumePercent, e.RepeatState, e.PrivateSession,
		e.StartReason, e.PausedMs, e.Polls, nullJSON(e.StateStart), nullJSON(e.StateEnd))
	if err != nil {
		return err
	}
	metrics.SkipEvents.WithLabelValues(u.Username, strconv.FormatBool(e.Skipped)).Inc()
	if e.ItemType != "track" {
		return nil
	}
	// the play may already be stored (recently-played without context)
	if err := BackfillContext(ctx, t.pool, u.ID, e.StartedAt.Add(-time.Minute)); err != nil {
		t.log.Warn("skip tracker: backfill context", "user", u.Username, "err", err)
	}
	// Make sure the track exists in the catalog (track pages, joins).
	if missing, err := db.MissingIDs(ctx, t.pool, "tracks", []string{e.TrackID}); err == nil && len(missing) == 1 {
		if tr, err := t.spotify.GetTrack(ctx, u.ID, e.TrackID); err == nil {
			_ = EnsureCatalog(ctx, t.pool, t.spotify, u.ID, []spotify.Track{*tr})
		}
	}
	return nil
}
