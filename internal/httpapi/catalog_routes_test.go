package httpapi

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"yourspotify-extended/internal/auth"
	"yourspotify-extended/internal/config"
	"yourspotify-extended/internal/db"
	"yourspotify-extended/internal/db/dbtest"
	"yourspotify-extended/internal/spotify"
	"yourspotify-extended/internal/stats"
)

// A song or artist that was never played is not in the catalog (only played
// items are stored). The song and artist pages load it from Spotify once.
func TestPagesLoadUnplayedItems(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg := &config.Config{SessionKey: testSessionKey, DefaultTimezone: "Europe/Paris"}
	exp := time.Now().Add(time.Hour)
	u := &db.User{ID: db.NewID(), SpotifyID: "s1", Username: "me", Settings: db.DefaultSettings(),
		AccessToken: "access", RefreshToken: "refresh", TokenExpiresAt: &exp}
	if err := db.InsertUser(ctx, pool, u); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO sessions (token_hash, user_id, expires_at) VALUES ($1, $2, $3)`,
		auth.HashToken(testSessionKey, "tok"), u.ID, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}

	var calls []string
	fsrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/tracks/nh":
			_, _ = w.Write([]byte(`{"id": "nh", "name": "Song of Thanks", "uri": "spotify:track:nh", "duration_ms": 1000,
				"album": {"id": "aln", "name": "Arrival", "artists": [{"id": "arn"}]}, "artists": [{"id": "arn", "name": "Omer"}]}`))
		case "/v1/albums/aln":
			_, _ = w.Write([]byte(`{"id": "aln", "name": "Arrival", "artists": [{"id": "arn"}]}`))
		case "/v1/artists/arn":
			_, _ = w.Write([]byte(`{"id": "arn", "name": "Omer"}`))
		case "/v1/artists/ara":
			_, _ = w.Write([]byte(`{"id": "ara", "name": "Featured"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error": {"status": 404, "message": "Not found"}}`))
		}
	}))
	defer fsrv.Close()
	sp := spotify.New("id", "secret", &auth.TokenStore{Pool: pool, Log: log}, nil)
	sp.SetBaseURLs(fsrv.URL+"/v1", fsrv.URL)

	mux := http.NewServeMux()
	authSvc := auth.New(cfg, pool, sp, log)
	a := &API{Router: &Router{Mux: mux, Auth: authSvc, Pool: pool, Log: log}, Cfg: cfg, Pool: pool,
		Spotify: sp, Auth: authSvc, Stats: stats.New(pool, cfg.DefaultTimezone), Log: log}
	a.registerCatalog()
	srv := httptest.NewServer(mux)
	defer srv.Close()

	status, v := call(t, srv, "GET", "/api/track/nh/stats", true)
	if m, ok := v.(map[string]any); status != 200 || !ok || m["code"] != "NEVER_LISTENED" {
		t.Fatalf("stats of an unplayed track: %d %v", status, v)
	}
	status, v = call(t, srv, "GET", "/api/track/nh", true)
	if list, ok := v.([]any); status != 200 || !ok || len(list) != 1 || list[0].(map[string]any)["name"] != "Song of Thanks" {
		t.Fatalf("track: %d %v", status, v)
	}
	if status, v = call(t, srv, "GET", "/api/album/aln", true); status != 200 {
		t.Fatalf("album stored with the track: %d %v", status, v)
	}
	if status, v = call(t, srv, "GET", "/api/artist/arn", true); status != 200 {
		t.Fatalf("artist stored with the track: %d %v", status, v)
	}
	status, v = call(t, srv, "GET", "/api/track/nh/rank", true)
	if m, ok := v.(map[string]any); status != 200 || !ok || m["index"] != float64(-1) {
		t.Fatalf("rank of an unplayed track: %d %v", status, v)
	}
	if got := strings.Join(calls, " "); got != "/v1/tracks/nh /v1/albums/aln /v1/artists/arn" {
		t.Fatalf("Spotify is asked once: %s", got)
	}

	// Unknown at Spotify: 404 as before, nothing stored.
	if status, _ := call(t, srv, "GET", "/api/track/zz/stats", true); status != 404 {
		t.Fatalf("unknown track: %d", status)
	}
	// Several ids (rank neighbours): no Spotify requests.
	calls = nil
	if status, _ := call(t, srv, "GET", "/api/track/yy,xx", true); status != 404 || len(calls) != 0 {
		t.Fatalf("several ids: %d %v", status, calls)
	}

	// Artist (e.g. featured artist of a Spotify top track).
	status, v = call(t, srv, "GET", "/api/artist/ara/stats", true)
	if m, ok := v.(map[string]any); status != 200 || !ok || m["code"] != "NEVER_LISTENED" {
		t.Fatalf("stats of an unplayed artist: %d %v", status, v)
	}
	status, v = call(t, srv, "GET", "/api/artist/ara", true)
	if list, ok := v.([]any); status != 200 || !ok || len(list) != 1 || list[0].(map[string]any)["name"] != "Featured" {
		t.Fatalf("artist: %d %v", status, v)
	}
	if got := strings.Join(calls, " "); got != "/v1/artists/ara" {
		t.Fatalf("Spotify is asked once for the artist: %s", got)
	}
}
