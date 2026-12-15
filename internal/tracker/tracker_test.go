package tracker

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"yourspotify-extended/internal/auth"
	"yourspotify-extended/internal/config"
	"yourspotify-extended/internal/db"
	"yourspotify-extended/internal/db/dbtest"
	"yourspotify-extended/internal/spotify"
)

func ptr[T any](v T) *T { return &v }

func state(trackID string, durationMs, progressMs int, playing bool) *spotify.PlaybackState {
	return &spotify.PlaybackState{
		IsPlaying: playing, ProgressMs: ptr(progressMs), CurrentlyPlayingType: "track",
		Item: &spotify.Track{ID: trackID, DurationMs: durationMs},
	}
}

func TestSkipStateTrackChange(t *testing.T) {
	s := &skipState{}
	t0 := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	iv := 10 * time.Second
	if ev := s.observe(t0, state("a", 200_000, 5_000, true), iv); len(ev) != 0 {
		t.Fatalf("unexpected events %v", ev)
	}
	s.observe(t0.Add(10*time.Second), state("a", 200_000, 15_000, true), iv)
	s.observe(t0.Add(20*time.Second), state("a", 200_000, 25_000, true), iv)
	// skipped at ~30 s: next poll shows track b
	ev := s.observe(t0.Add(30*time.Second), state("b", 180_000, 2_000, true), iv)
	if len(ev) != 1 {
		t.Fatalf("want 1 event, got %d", len(ev))
	}
	e := ev[0]
	if e.TrackID != "a" || !e.Skipped || e.EndReason != "track_change" {
		t.Fatalf("event %+v", e)
	}
	if e.ProgressMs != 30_000 { // 25 s seen + half of the 10 s gap
		t.Fatalf("progress %d", e.ProgressMs)
	}
	if !e.StartedAt.Equal(t0.Add(-5 * time.Second)) {
		t.Fatalf("started %v", e.StartedAt)
	}
	// b plays to the end, then c starts: not a skip
	s.observe(t0.Add(200*time.Second), state("b", 180_000, 172_000, true), iv)
	ev = s.observe(t0.Add(210*time.Second), state("c", 180_000, 3_000, true), iv)
	if len(ev) != 1 || ev[0].TrackID != "b" || ev[0].Skipped {
		t.Fatalf("b should be complete: %+v", ev)
	}
}

func TestSkipStateRestartAndStop(t *testing.T) {
	s := &skipState{}
	t0 := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	iv := 10 * time.Second
	s.observe(t0, state("a", 100_000, 90_000, true), iv)
	// repeat one: same track, progress back at the start
	ev := s.observe(t0.Add(15*time.Second), state("a", 100_000, 4_000, true), iv)
	if len(ev) != 1 || ev[0].EndReason != "restart" || ev[0].Skipped {
		t.Fatalf("restart: %+v", ev)
	}
	// paused, nothing for a long time → stopped, not a skip
	s.observe(t0.Add(20*time.Second), state("a", 100_000, 9_000, false), iv)
	if ev := s.observe(t0.Add(10*time.Minute), nil, iv); len(ev) != 0 {
		t.Fatalf("too early: %+v", ev)
	}
	ev = s.observe(t0.Add(40*time.Minute), nil, iv)
	if len(ev) != 1 || ev[0].EndReason != "stopped" || ev[0].Skipped || ev[0].ProgressMs != 9_000 {
		t.Fatalf("stopped: %+v", ev)
	}
}

// Podcasts are recorded too (since "keep everything"), as item type episode;
// ads are still ignored.
func TestSkipStateEpisodesAndAds(t *testing.T) {
	s := &skipState{}
	st := state("ep", 1_000_000, 1_000, true)
	st.CurrentlyPlayingType = "episode"
	if ev := s.observe(time.Now(), st, time.Second); len(ev) != 0 || s.cur == nil || s.cur.ItemType != "episode" {
		t.Fatalf("episode must be recorded: %+v", s.cur)
	}
	ad := &skipState{}
	st = state("x", 30_000, 1_000, true)
	st.CurrentlyPlayingType = "ad"
	if ad.observe(time.Now(), st, time.Second); ad.cur != nil {
		t.Fatal("ads must be ignored")
	}
}

func TestSkipStateStartReasonAndDetails(t *testing.T) {
	s := &skipState{}
	t0 := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	iv := 10 * time.Second
	liked := &spotify.Context{Type: "collection", URI: "spotify:user:me:collection"}
	mood := &spotify.Context{Type: "playlist", URI: "spotify:playlist:mood"}
	at := func(id string, progress int, playing bool, c *spotify.Context) *spotify.PlaybackState {
		st := state(id, 200_000, progress, playing)
		st.Context, st.RepeatState, st.ShuffleState = c, "off", true
		st.Device = &spotify.Device{ID: ptr("d1"), Name: "Handy", Type: "Smartphone", VolumePercent: ptr(70)}
		st.Raw = json.RawMessage(`{"item":{"id":"` + id + `"}}`)
		return st
	}
	s.observe(t0, at("a", 1_000, true, liked), iv)
	if s.cur.StartReason != "first" || s.cur.DeviceType != "Smartphone" || *s.cur.VolumePercent != 70 || s.cur.ContextType != "collection" {
		t.Fatalf("first: %+v", s.cur)
	}
	// paused 20 s
	s.observe(t0.Add(10*time.Second), at("a", 11_000, false, liked), iv)
	s.observe(t0.Add(30*time.Second), at("a", 11_000, false, liked), iv)
	s.observe(t0.Add(40*time.Second), at("a", 15_000, true, liked), iv)
	ev := s.observe(t0.Add(50*time.Second), at("b", 1_000, true, liked), iv) // skip a
	if len(ev) != 1 || !ev[0].Skipped || ev[0].PausedMs != 20_000 || ev[0].Polls != 4 || string(ev[0].StateStart) != `{"item":{"id":"a"}}` {
		t.Fatalf("a: %+v", ev)
	}
	if s.cur.StartReason != "after_skip" {
		t.Fatalf("b start %s", s.cur.StartReason)
	}
	s.observe(t0.Add(250*time.Second), at("b", 195_000, true, liked), iv)
	s.observe(t0.Add(260*time.Second), at("c", 1_000, true, liked), iv) // b ran to the end
	if s.cur.StartReason != "trackdone" {
		t.Fatalf("c start %s", s.cur.StartReason)
	}
	s.observe(t0.Add(270*time.Second), at("d", 1_000, true, mood), iv) // switched to a playlist
	if s.cur.StartReason != "context_change" || s.cur.ContextURI != "spotify:playlist:mood" {
		t.Fatalf("d start %+v", s.cur)
	}
	ev = []PlaybackEvent{s.finish("interrupted", t0.Add(280*time.Second), 0)}
	if ev[0].Skipped || ev[0].EndReason != "interrupted" {
		t.Fatalf("interrupted %+v", ev[0])
	}
	s.observe(t0.Add(281*time.Second), at("e", 1_000, true, mood), iv)
	if s.cur.StartReason != "first" {
		t.Fatalf("after interrupt %s", s.cur.StartReason)
	}
}

// fakeSpotify serves recently-played, albums and artists.
func fakeSpotify(t *testing.T, calls *int32) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(calls, 1)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/api/token":
			io.WriteString(w, `{"access_token":"new","expires_in":3600,"scope":"user-read-recently-played"}`)
		case r.URL.Path == "/v1/me/player/recently-played":
			io.WriteString(w, `{"items":[
				{"played_at":"2026-12-01T10:03:30Z","context":{"type":"playlist","uri":"spotify:playlist:p1"},"track":{"id":"t1","name":"One","duration_ms":210000,"uri":"spotify:track:t1",
				 "album":{"id":"al1","name":"Album","artists":[{"id":"ar1"}],"images":[],"release_date":"2020"},
				 "artists":[{"id":"ar1","name":"A"},{"id":"ar2","name":"B"}]}},
				{"played_at":"2026-12-01T10:00:00Z","track":{"id":"t2","name":"Two","duration_ms":180000,
				 "album":{"id":"al1"},"artists":[{"id":"ar3","name":"C"}]}},
				{"played_at":"2026-12-01T09:00:00Z","track":{"id":"t3","name":"NoArtist","duration_ms":1000,"album":{"id":"al1"},"artists":[]}}
			],"next":null}`)
		case strings.HasPrefix(r.URL.Path, "/v1/albums/"):
			id := strings.TrimPrefix(r.URL.Path, "/v1/albums/")
			json.NewEncoder(w).Encode(map[string]any{"id": id, "name": "Album " + id, "artists": []any{map[string]string{"id": "ar1"}},
				"images": []any{}, "release_date": "2020-01-01", "copyrights": []any{}})
		case strings.HasPrefix(r.URL.Path, "/v1/artists/"):
			id := strings.TrimPrefix(r.URL.Path, "/v1/artists/")
			json.NewEncoder(w).Encode(map[string]any{"id": id, "name": "Artist " + id, "genres": []string{"pop"}, "images": []any{}})
		default:
			t.Errorf("unexpected request %s", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
}

func TestSyncUser(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	var calls int32
	srv := fakeSpotify(t, &calls)
	defer srv.Close()

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	sp := spotify.New("id", "secret", &auth.TokenStore{Pool: pool, Log: log}, nil)
	sp.SetBaseURLs(srv.URL+"/v1", srv.URL)
	exp := time.Now().Add(time.Hour)
	last := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	s := db.DefaultSettings()
	s.BlacklistedArtists = []string{"ar3"}
	u := &db.User{ID: db.NewID(), SpotifyID: "sp", Username: "n", Settings: s, AccessToken: "tok",
		RefreshToken: "ref", TokenExpiresAt: &exp, LastTimestamp: &last}
	if err := db.InsertUser(ctx, pool, u); err != nil {
		t.Fatal(err)
	}
	tr := New(&config.Config{PollInterval: time.Minute}, pool, sp, log)
	n, err := tr.SyncUser(ctx, u)
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("want 2 new plays (no-artist item skipped), got %d", n)
	}
	var blacklisted bool
	if err := pool.QueryRow(ctx, `SELECT blacklisted FROM plays WHERE track_id = 't2'`).Scan(&blacklisted); err != nil || !blacklisted {
		t.Fatalf("t2 must be blacklisted (primary artist ar3): %v %v", blacklisted, err)
	}
	var ctxType, ctxURI *string
	if err := pool.QueryRow(ctx, `SELECT context_type, context_uri FROM plays WHERE track_id = 't1'`).Scan(&ctxType, &ctxURI); err != nil ||
		ctxType == nil || *ctxType != "playlist" || *ctxURI != "spotify:playlist:p1" {
		t.Fatalf("context %v %v %v", ctxType, ctxURI, err)
	}
	var raw int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM recent_plays_raw WHERE item ? 'track'`).Scan(&raw); err != nil || raw != 3 {
		t.Fatalf("raw items (also the one without artist): %d %v", raw, err)
	}
	var artists []string
	if err := pool.QueryRow(ctx, `SELECT artist_ids FROM plays WHERE track_id = 't1'`).Scan(&artists); err != nil || len(artists) != 2 {
		t.Fatalf("artists %v %v", artists, err)
	}
	var nArtists, nAlbums int
	pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM artists), (SELECT count(*) FROM albums)`).Scan(&nArtists, &nAlbums)
	if nArtists != 3 || nAlbums != 1 {
		t.Fatalf("catalog: artists=%d albums=%d", nArtists, nAlbums)
	}
	// second sync: same items are duplicates
	u2, _ := db.GetUser(ctx, pool, u.ID)
	if u2.LastTimestamp == nil || !u2.LastTimestamp.After(last) {
		t.Fatalf("last timestamp not updated: %v", u2.LastTimestamp)
	}
	if u2.FirstListenedAt == nil || !u2.FirstListenedAt.Equal(time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)) {
		t.Fatalf("first listened: %v", u2.FirstListenedAt)
	}
	before := atomic.LoadInt32(&calls)
	n, err = tr.SyncUser(ctx, u2)
	if err != nil || n != 0 {
		t.Fatalf("second sync: n=%d err=%v", n, err)
	}
	if got := atomic.LoadInt32(&calls) - before; got != 1 {
		t.Fatalf("second sync should only call recently-played, made %d calls", got)
	}
}

func TestBackfillContext(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	u := &db.User{ID: db.NewID(), SpotifyID: "sp", Username: "n", Settings: db.DefaultSettings()}
	if err := db.InsertUser(ctx, pool, u); err != nil {
		t.Fatal(err)
	}
	t0 := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	var plays []db.Play
	for i, id := range []string{"a", "b", "c", "d"} {
		plays = append(plays, db.Play{UserID: u.ID, TrackID: id, AlbumID: "al", PrimaryArtistID: "ar", ArtistIDs: []string{"ar"},
			PlayedAt: t0.Add(time.Duration(i) * 4 * time.Minute), DurationMs: 200000, Source: "live"})
	}
	if _, err := db.InsertPlays(ctx, pool, plays); err != nil {
		t.Fatal(err)
	}
	ev := func(track string, start time.Time, uri, typ any) {
		if _, err := pool.Exec(ctx, `INSERT INTO playback_events (user_id, track_id, started_at, ended_at, progress_ms, duration_ms,
			skipped, end_reason, context_uri, context_type) VALUES ($1, $2, $3, $3::timestamptz + interval '200 seconds', 200000, 200000, false, 'track_change', $4, $5)`,
			u.ID, track, start, uri, typ); err != nil {
			t.Fatal(err)
		}
	}
	// played_at of a play lies within its playback (start .. end + 90 s)
	ev("a", t0.Add(-3*time.Minute), "spotify:playlist:mood", "playlist")
	ev("b", t0.Add(4*time.Minute-time.Minute), nil, nil)                          // no context: none
	ev("c", t0.Add(8*time.Minute-time.Minute), "spotify:user:sp:collection", nil) // old row without type
	ev("d", t0.Add(time.Hour), "spotify:playlist:x", "playlist")                  // other time: no match
	if err := BackfillContext(ctx, pool, u.ID, t0.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	rows, _ := pool.Query(ctx, `SELECT track_id, coalesce(context_type, '-') || ' ' || coalesce(context_uri, '-') FROM plays`)
	for rows.Next() {
		var id, v string
		rows.Scan(&id, &v)
		got[id] = v
	}
	rows.Close()
	want := map[string]string{"a": "playlist spotify:playlist:mood", "b": "none -", "c": "collection spotify:user:sp:collection", "d": "- -"}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: got %q want %q", k, got[k], v)
		}
	}
}
