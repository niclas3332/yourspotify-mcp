package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"yourspotify-extended/internal/auth"
	"yourspotify-extended/internal/config"
	"yourspotify-extended/internal/db"
	"yourspotify-extended/internal/db/dbtest"
	"yourspotify-extended/internal/spotify"
	"yourspotify-extended/internal/stats"
)

// fakeSpotify records the calls of the playlist and player routes.
type fakeSpotify struct {
	mu    sync.Mutex
	calls []string
	added map[string][]string // playlist id -> uris
	play  any
}

func (f *fakeSpotify) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, r.Method+" "+r.URL.Path)
	var body map[string]any
	_ = json.NewDecoder(r.Body).Decode(&body)
	w.Header().Set("Content-Type", "application/json")
	switch r.Method + " " + r.URL.Path {
	case "GET /v1/me/playlists":
		_, _ = w.Write([]byte(`{"items": [{"id": "p1", "name": "Mine", "owner": {"id": "s1"}}, null,
			{"id": "p2", "name": "Followed", "owner": {"id": "other"}}], "next": null}`))
	case "POST /v1/me/playlists":
		_, _ = w.Write([]byte(`{"id": "new", "name": "x", "owner": {"id": "s1"}}`))
	case "POST /v1/playlists/new/items", "POST /v1/playlists/p1/items":
		id := "new"
		if r.URL.Path == "/v1/playlists/p1/items" {
			id = "p1"
		}
		for _, u := range body["uris"].([]any) {
			f.added[id] = append(f.added[id], u.(string))
		}
		_, _ = w.Write([]byte(`{"snapshot_id": "s"}`))
	case "GET /v1/tracks/rl": // relinked: playable version has another id
		_, _ = w.Write([]byte(`{"id": "rlp", "uri": "spotify:track:rlp", "is_playable": true, "linked_from": {"id": "rl", "uri": "spotify:track:rl"}}`))
	case "GET /v1/tracks/np": // not available in the account's country
		_, _ = w.Write([]byte(`{"id": "np", "uri": "spotify:track:np", "is_playable": false}`))
	case "PUT /v1/me/player/play":
		if c, ok := body["context_uri"]; ok {
			f.play = c
			w.WriteHeader(http.StatusNoContent)
			return
		}
		f.play = body["uris"]
		if f.play.([]any)[0] == "spotify:track:t2" {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error": {"status": 404, "message": "No active device found", "reason": "NO_ACTIVE_DEVICE"}}`))
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func TestPlaylistAndPlayRoutes(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg := &config.Config{SessionKey: testSessionKey, DefaultTimezone: "Europe/Paris"}
	if err := db.UpsertArtists(ctx, pool, []db.Artist{{ID: "ar1", Name: "Alpha"}}); err != nil {
		t.Fatal(err)
	}
	if err := db.UpsertAlbums(ctx, pool, []db.Album{{ID: "al1", ArtistIDs: []string{"ar1"}}}); err != nil {
		t.Fatal(err)
	}
	if err := db.UpsertTracks(ctx, pool, []db.Track{
		{ID: "t1", AlbumID: "al1", ArtistIDs: []string{"ar1"}, URI: "spotify:track:t1"},
		{ID: "t2", AlbumID: "al1", ArtistIDs: []string{"ar1"}},
	}); err != nil {
		t.Fatal(err)
	}
	exp := time.Now().Add(time.Hour)
	u := &db.User{ID: db.NewID(), SpotifyID: "s1", Username: "me", Settings: db.DefaultSettings(),
		AccessToken: "access", RefreshToken: "refresh", TokenExpiresAt: &exp}
	if err := db.InsertUser(ctx, pool, u); err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC)
	if _, err := db.InsertPlays(ctx, pool, []db.Play{
		{UserID: u.ID, TrackID: "t2", AlbumID: "al1", PrimaryArtistID: "ar1", ArtistIDs: []string{"ar1"}, PlayedAt: at, DurationMs: 1, Source: "live"},
		{UserID: u.ID, TrackID: "t2", AlbumID: "al1", PrimaryArtistID: "ar1", ArtistIDs: []string{"ar1"}, PlayedAt: at.Add(time.Hour), DurationMs: 1, Source: "live"},
		{UserID: u.ID, TrackID: "t1", AlbumID: "al1", PrimaryArtistID: "ar1", ArtistIDs: []string{"ar1"}, PlayedAt: at.Add(2 * time.Hour), DurationMs: 1, Source: "live"},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO sessions (token_hash, user_id, expires_at) VALUES ($1, $2, $3)`,
		auth.HashToken(testSessionKey, "tok"), u.ID, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}

	fake := &fakeSpotify{added: map[string][]string{}}
	fsrv := httptest.NewServer(fake)
	defer fsrv.Close()
	sp := spotify.New("id", "secret", &auth.TokenStore{Pool: pool, Log: log}, nil)
	sp.SetBaseURLs(fsrv.URL+"/v1", fsrv.URL)

	mux := http.NewServeMux()
	authSvc := auth.New(cfg, pool, sp, log)
	a := &API{Router: &Router{Mux: mux, Auth: authSvc, Pool: pool, Log: log}, Cfg: cfg, Pool: pool,
		Spotify: sp, Auth: authSvc, Stats: stats.New(pool, cfg.DefaultTimezone), Log: log}
	a.registerStats()
	srv := httptest.NewServer(mux)
	defer srv.Close()

	post := func(path string, body any) (int, []byte) {
		t.Helper()
		b, _ := json.Marshal(body)
		req, _ := http.NewRequest("POST", srv.URL+path, bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(&http.Cookie{Name: auth.SessionCookie, Value: "tok"})
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		data, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, data
	}

	// Only own playlists are listed.
	status, v := call(t, srv, "GET", "/api/spotify/playlists", true)
	if list, ok := v.([]any); status != 200 || !ok || len(list) != 1 || list[0].(map[string]any)["id"] != "p1" {
		t.Fatalf("playlists: %d %v", status, v)
	}

	// top: new public playlist with the most played tracks; interval as Unix ms like the web UI.
	interval := map[string]any{"start": at.Add(-time.Hour).UnixMilli(), "end": at.Add(5 * time.Hour).UnixMilli()}
	if status, body := post("/api/spotify/playlist/create", map[string]any{"name": "Top", "type": "top", "interval": interval, "nb": 10}); status != 204 {
		t.Fatalf("create top: %d %s", status, body)
	}
	if got := fake.added["new"]; len(got) != 2 || got[0] != "spotify:track:t2" || got[1] != "spotify:track:t1" {
		t.Fatalf("top playlist tracks: %v", got)
	}
	// specific: append to an existing playlist, duplicates removed.
	if status, body := post("/api/spotify/playlist/create", map[string]any{"playlistId": "p1", "type": "specific", "songIds": []string{"t1", "t1", "t2"}}); status != 204 {
		t.Fatalf("append specific: %d %s", status, body)
	}
	if got := fake.added["p1"]; len(got) != 2 {
		t.Fatalf("specific tracks: %v", got)
	}
	// top-artist and affinity.
	if status, body := post("/api/spotify/playlist/create", map[string]any{"playlistId": "p1", "type": "top-artist", "artistId": "ar1", "nb": 1}); status != 204 {
		t.Fatalf("top-artist: %d %s", status, body)
	}
	if got := fake.added["p1"]; len(got) != 3 || got[2] != "spotify:track:t2" {
		t.Fatalf("top-artist tracks: %v", got)
	}
	if status, body := post("/api/spotify/playlist/create", map[string]any{"playlistId": "p1", "type": "affinity",
		"interval": interval, "nb": 5, "userIds": []string{u.ID}, "mode": "minima"}); status != 204 {
		t.Fatalf("affinity: %d %s", status, body)
	}
	// Validation like the original schemas.
	for _, body := range []map[string]any{
		{"type": "specific", "songIds": []string{"t1"}},                  // neither name nor playlistId
		{"name": "x", "type": "top", "nb": 5},                            // interval missing
		{"name": "x", "type": "affinity", "interval": interval, "nb": 5}, // userIds, mode missing
		{"name": "x", "type": "nope"},
	} {
		if status, data := post("/api/spotify/playlist/create", body); status != 400 {
			t.Errorf("%v: %d %s", body, status, data)
		}
	}
	if status, _ := post("/api/spotify/playlist/create", map[string]any{"name": "x", "type": "top-artist", "artistId": "none", "nb": 5}); status != 404 {
		t.Errorf("unknown artist: %d", status)
	}

	// play: track uri from the catalog; Spotify errors keep "reason" for the client.
	if status, body := post("/api/spotify/play", map[string]any{"id": "t1"}); status != 200 {
		t.Fatalf("play: %d %s", status, body)
	}
	status, body := post("/api/spotify/play", map[string]any{"id": "t2"})
	var e map[string]any
	_ = json.Unmarshal(body, &e)
	if status != 400 || e["reason"] != "NO_ACTIVE_DEVICE" {
		t.Fatalf("play error: %d %s", status, body)
	}
	if status, _ := post("/api/spotify/play", map[string]any{"id": "unknown"}); status != 400 {
		t.Fatalf("play unknown: %d", status)
	}

	// play: a relinked track plays the version playable in the account's country
	if status, body := post("/api/spotify/play", map[string]any{"id": "rl"}); status != 200 || fmt.Sprint(fake.play) != "[spotify:track:rlp]" {
		t.Fatalf("play relinked: %d %s %v", status, body, fake.play)
	}
	status, body = post("/api/spotify/play", map[string]any{"id": "np"})
	e = nil
	_ = json.Unmarshal(body, &e)
	if status != 400 || e["code"] != "NOT_PLAYABLE" {
		t.Fatalf("play not playable: %d %s", status, body)
	}
	if status, body := post("/api/spotify/play", map[string]any{"id": "ar1", "type": "artist"}); status != 200 || fake.play != "spotify:artist:ar1" {
		t.Fatalf("play artist: %d %s %v", status, body, fake.play)
	}
}
