package httpapi

import (
	"context"
	"encoding/json"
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
	"yourspotify-extended/internal/playlists"
)

func TestExtAPI(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	cfg := &config.Config{SessionKey: testSessionKey, DefaultTimezone: "Europe/Berlin", BaseURL: srv.URL}
	u := &db.User{ID: db.NewID(), SpotifyID: "me", Username: "Me", Settings: db.DefaultSettings()}
	if err := db.InsertUser(ctx, pool, u); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO sessions (token_hash, user_id, expires_at) VALUES ($1, $2, $3)`,
		auth.HashToken(testSessionKey, "tok"), u.ID, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO backup_tracks (id, uri, name, artists, album, duration_ms, isrc) VALUES
			('t1', 'spotify:track:t1', 'Song 1', '[{"id":"a1","name":"Artist 1"}]', '{"id":"al1","name":"Album 1","image":null}', 200000, 'DEUM71234567')`,
		`INSERT INTO playlist_backups (user_id, playlist_id, name, track_count) VALUES ('` + u.ID + `', 'liked', '', 1)`,
		`INSERT INTO playlist_versions (user_id, playlist_id, track_count, first, items) VALUES
			('` + u.ID + `', 'liked', 1, true, '[{"id":"t1","play_id":"t1b"}]')`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	authSvc := auth.New(cfg, pool, nil, log)
	a := &API{Router: &Router{Mux: mux, Auth: authSvc, Pool: pool, Log: log}, Cfg: cfg, Pool: pool, Auth: authSvc,
		Playlists: playlists.New(pool, nil, log, time.Hour), Log: log}
	a.registerExt()
	a.registerLibrary()

	code, created := send(t, "POST", srv.URL+"/api/api-keys", "application/json", strings.NewReader(`{"name":"wavehouse"}`))
	key, _ := created["key"].(string)
	if code != 200 || !strings.HasPrefix(key, auth.APIKeyPrefix) {
		t.Fatalf("create key: %d %v", code, created)
	}
	withKey := func(path, k string) (int, string) {
		t.Helper()
		req, _ := http.NewRequest("GET", srv.URL+path, nil)
		req.Header.Set("Authorization", "Bearer "+k)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}

	code, body := withKey("/api/ext/v1/playlists/liked", key)
	var d playlists.ExtPlaylistDetail
	if code != 200 || json.Unmarshal([]byte(body), &d) != nil || len(d.Tracks) != 1 ||
		d.Tracks[0].ISRC != "DEUM71234567" || d.Tracks[0].PlayID != "t1b" || d.Tracks[0].Name != "Song 1" {
		t.Fatalf("playlist: %d %s", code, body)
	}
	if code, body := withKey("/api/ext/v1/playlists", key); code != 200 || !strings.Contains(body, `"latestVersionId":`+jsonInt(d.VersionID)) {
		t.Fatalf("list: %d %s", code, body)
	}
	// a key is no session
	if code, _ := withKey("/api/backups", key); code != 401 {
		t.Fatalf("key on session route: %d", code)
	}
	var keys []db.APIKey
	_, listBody := get(t, srv.URL+"/api/api-keys", true)
	if json.Unmarshal([]byte(listBody), &keys) != nil || len(keys) != 1 {
		t.Fatalf("keys: %s", listBody)
	}
	if code, _ := send(t, "DELETE", srv.URL+"/api/api-keys/"+jsonInt(keys[0].ID), "", nil); code != 204 {
		t.Fatalf("revoke: %d", code)
	}
	if code, _ := withKey("/api/ext/v1/playlists", key); code != 401 {
		t.Fatalf("revoked key: %d", code)
	}
}

func jsonInt(v int64) string {
	b, _ := json.Marshal(v)
	return string(b)
}
