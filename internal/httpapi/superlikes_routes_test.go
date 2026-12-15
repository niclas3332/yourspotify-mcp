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
)

func newSuperlikesServer(t *testing.T) *httptest.Server {
	t.Helper()
	ctx := context.Background()
	pool := dbtest.New(t)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	cfg := &config.Config{SessionKey: testSessionKey, DefaultTimezone: "Europe/Paris", BaseURL: srv.URL}
	u := &db.User{ID: db.NewID(), SpotifyID: "s1", Username: "Niclas", Settings: db.DefaultSettings()}
	if err := db.InsertUser(ctx, pool, u); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO sessions (token_hash, user_id, expires_at) VALUES ($1, $2, $3)`,
		auth.HashToken(testSessionKey, "tok"), u.ID, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO tracks (id, name, uri) VALUES ('t1', 'Track One', 'spotify:track:t1')`); err != nil {
		t.Fatal(err)
	}
	authSvc := auth.New(cfg, pool, nil, log)
	a := &API{Router: &Router{Mux: mux, Auth: authSvc, Pool: pool, Log: log}, Cfg: cfg, Pool: pool, Auth: authSvc, Log: log}
	a.registerSuperlikes()
	return srv
}

func TestSuperlikeRoutes(t *testing.T) {
	srv := newSuperlikesServer(t)
	status := func(method, path, body string) int {
		t.Helper()
		var r io.Reader
		if body != "" {
			r = strings.NewReader(body)
		}
		code, _ := send(t, method, srv.URL+path, "application/json", r)
		return code
	}
	getJSON := func(path string, v any) {
		t.Helper()
		resp, body := get(t, srv.URL+path, true)
		if resp.StatusCode != 200 {
			t.Fatalf("GET %s: %d %s", path, resp.StatusCode, body)
		}
		if err := json.Unmarshal([]byte(body), v); err != nil {
			t.Fatal(err)
		}
	}

	if resp, _ := get(t, srv.URL+"/api/track/t1/local", false); resp.StatusCode != 401 {
		t.Fatalf("without session: %d", resp.StatusCode)
	}
	for i := 0; i < 2; i++ {
		if c := status("POST", "/api/track/t1/superlike", ""); c != 204 {
			t.Fatalf("superlike: %d", c)
		}
	}
	if c := status("POST", "/api/track/t1/context", `{"name":" Suff / Party "}`); c != 200 {
		t.Fatalf("add context: %d", c)
	}
	if c := status("POST", "/api/track/t1/context", `{"name":""}`); c != 400 {
		t.Fatalf("empty context: %d", c)
	}

	var local struct {
		Superlikes int               `json:"superlikes"`
		Contexts   []db.TrackContext `json:"contexts"`
	}
	getJSON("/api/track/t1/local", &local)
	if local.Superlikes != 2 || len(local.Contexts) != 1 || local.Contexts[0].Name != "Suff / Party" {
		t.Fatalf("local: %+v", local)
	}

	var ranking []db.Superlike
	getJSON("/api/superlikes?start=2000-01-01T00:00:00.000Z", &ranking)
	if len(ranking) != 1 || ranking[0].Count != 2 || ranking[0].Name != "Track One" ||
		len(ranking[0].Sources) != 1 || ranking[0].Sources[0] != (db.SuperlikeSource{Source: "Web-UI", Count: 2}) {
		t.Fatalf("ranking: %+v", ranking)
	}
	var contexts []db.TrackContext
	getJSON("/api/contexts", &contexts)
	if len(contexts) != 1 || contexts[0].Count != 1 {
		t.Fatalf("contexts: %+v", contexts)
	}
	var tracks []db.Superlike
	getJSON("/api/contexts/tracks?name=suff%20%2F%20party", &tracks)
	if len(tracks) != 1 || tracks[0].TrackID != "t1" {
		t.Fatalf("context tracks: %+v", tracks)
	}

	if c := status("DELETE", "/api/track/t1/superlike", ""); c != 204 {
		t.Fatalf("remove superlike: %d", c)
	}
	if c := status("DELETE", "/api/track/t1/context?name=SUFF%20%2F%20PARTY", ""); c != 204 {
		t.Fatalf("remove context: %d", c)
	}
	if c := status("DELETE", "/api/track/t1/context?name=Suff%20%2F%20Party", ""); c != 404 {
		t.Fatalf("remove context twice: %d", c)
	}
	getJSON("/api/track/t1/local", &local)
	if local.Superlikes != 1 || len(local.Contexts) != 0 {
		t.Fatalf("local after remove: %+v", local)
	}
}
