package telemetry

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"runtime"
	"testing"

	"yourspotify-extended/internal/db"
	"yourspotify-extended/internal/db/dbtest"
)

// receiver is a fake endpoint that stores the bodies it gets.
func receiver(t *testing.T, status int) (*httptest.Server, *[]Payload, *[]*http.Request) {
	t.Helper()
	var got []Payload
	var reqs []*http.Request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var p Payload
		if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
			t.Errorf("decode body: %v", err)
		}
		got = append(got, p)
		reqs = append(reqs, r)
		w.WriteHeader(status)
	}))
	t.Cleanup(srv.Close)
	return srv, &got, &reqs
}

func newSender(pool db.Querier, url string) *Sender {
	s := New(pool, "1.2.0", slog.New(slog.NewTextHandler(io.Discard, nil)))
	s.url = url
	return s
}

func TestSendEmptyInstallation(t *testing.T) {
	pool := dbtest.New(t)
	srv, got, reqs := receiver(t, http.StatusOK)
	if err := newSender(pool, srv.URL).Send(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(*got) != 1 {
		t.Fatalf("requests: %d", len(*got))
	}
	p := (*got)[0]
	if !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(p.ID) {
		t.Errorf("id %q is not 64 hex characters", p.ID)
	}
	want := Payload{App: "yourspotify-mcp", ID: p.ID, Version: "1.2.0", Arch: runtime.GOARCH}
	if p != want {
		t.Errorf("payload %+v, want %+v", p, want)
	}
	r := (*reqs)[0]
	if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/json" {
		t.Errorf("request %s %q", r.Method, r.Header.Get("Content-Type"))
	}
	if ua := r.Header.Get("User-Agent"); ua != "yourspotify-mcp/1.2.0" {
		t.Errorf("user agent %q", ua)
	}
}

func TestSendUsedInstallation(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	u := &db.User{ID: db.NewID(), SpotifyID: "x", Username: "x", Admin: true, Settings: db.DefaultSettings()}
	if err := db.InsertUser(ctx, pool, u); err != nil {
		t.Fatal(err)
	}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	srv, got, _ := receiver(t, http.StatusOK)
	s := newSender(pool, srv.URL)

	// A user, but only old plays and an old MCP use.
	exec(`INSERT INTO plays (user_id, track_id, album_id, primary_artist_id, played_at, duration_ms, source)
		VALUES ($1, 't1', 'a1', 'r1', now() - interval '8 days', 1000, 'spotify')`, u.ID)
	exec(`INSERT INTO oauth_clients (id, redirect_uris) VALUES ('c1', '{https://a.example/cb}')`)
	exec(`INSERT INTO oauth_grants (id, client_id, user_id, last_used_at) VALUES ('g1', 'c1', $1, now() - interval '8 days')`, u.ID)
	if err := s.Send(ctx); err != nil {
		t.Fatal(err)
	}
	if p := (*got)[0]; !p.HasUsers || p.Active7d || p.MCP7d {
		t.Errorf("old usage: %+v", p)
	}

	// Recent play and recent MCP use.
	exec(`INSERT INTO plays (user_id, track_id, album_id, primary_artist_id, played_at, duration_ms, source)
		VALUES ($1, 't1', 'a1', 'r1', now() - interval '1 day', 1000, 'spotify')`, u.ID)
	exec(`UPDATE oauth_grants SET last_used_at = now() - interval '1 day'`)
	if err := s.Send(ctx); err != nil {
		t.Fatal(err)
	}
	p := (*got)[1]
	if !p.HasUsers || !p.Active7d || !p.MCP7d {
		t.Errorf("recent usage: %+v", p)
	}
	if p.ID != (*got)[0].ID {
		t.Errorf("id changed between sends: %q, %q", (*got)[0].ID, p.ID)
	}
}

func TestSendEndpointDown(t *testing.T) {
	pool := dbtest.New(t)
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close() // nothing listens there any more
	if err := newSender(pool, url).Send(context.Background()); err == nil {
		t.Fatal("no error for an unreachable endpoint")
	}
}

func TestSendEndpointError(t *testing.T) {
	pool := dbtest.New(t)
	srv, _, _ := receiver(t, http.StatusInternalServerError)
	if err := newSender(pool, srv.URL).Send(context.Background()); err == nil {
		t.Fatal("no error for status 500")
	}
}
