package spotify

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type memStore struct {
	mu      sync.Mutex
	access  string
	refresh string
	exp     time.Time
	revoked bool
	saved   int
}

func (m *memStore) LoadToken(ctx context.Context, userID string) (string, string, time.Time, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.access, m.refresh, m.exp, nil
}

func (m *memStore) SaveToken(ctx context.Context, userID string, t Token) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.access, m.exp = t.AccessToken, t.ExpiresAt
	if t.RefreshToken != "" {
		m.refresh = t.RefreshToken
	}
	m.saved++
	return nil
}

func (m *memStore) TokenRevoked(ctx context.Context, userID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.revoked = true
	m.access, m.refresh = "", ""
	return nil
}

func TestRetryAfter429AndRefreshOn401(t *testing.T) {
	var meCalls, tokenCalls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/token":
			atomic.AddInt32(&tokenCalls, 1)
			io.WriteString(w, `{"access_token":"fresh","refresh_token":"rotated","expires_in":3600}`)
		case "/v1/me":
			n := atomic.AddInt32(&meCalls, 1)
			switch {
			case n == 1:
				w.WriteHeader(401) // stale token → refresh
			case n == 2:
				w.Header().Set("Retry-After", "1")
				w.WriteHeader(429)
				io.WriteString(w, `{"error":{"status":429,"message":"Too many requests"}}`)
			default:
				if r.Header.Get("Authorization") != "Bearer fresh" {
					t.Errorf("auth header %q", r.Header.Get("Authorization"))
				}
				io.WriteString(w, `{"id":"me"}`)
			}
		}
	}))
	defer srv.Close()
	st := &memStore{access: "old", refresh: "ref", exp: time.Now().Add(time.Hour)}
	var observed int32
	c := New("id", "secret", st, func(string, int, time.Duration) { atomic.AddInt32(&observed, 1) })
	c.SetBaseURLs(srv.URL+"/v1", srv.URL)
	start := time.Now()
	me, err := c.Me(context.Background(), "u")
	if err != nil || me.ID != "me" {
		t.Fatalf("me=%+v err=%v", me, err)
	}
	if time.Since(start) < time.Second {
		t.Fatal("Retry-After not respected")
	}
	if tokenCalls != 1 || st.refresh != "rotated" || st.saved != 1 {
		t.Fatalf("token calls %d refresh %q saved %d", tokenCalls, st.refresh, st.saved)
	}
	if observed < 4 {
		t.Fatalf("observer called %d times", observed)
	}
}

func TestRevokedRefreshToken(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(400)
		io.WriteString(w, `{"error":"invalid_grant","error_description":"Refresh token revoked"}`)
	}))
	defer srv.Close()
	st := &memStore{access: "old", refresh: "ref", exp: time.Now().Add(-time.Hour)}
	c := New("id", "secret", st, nil)
	c.SetBaseURLs(srv.URL+"/v1", srv.URL)
	_, err := c.Me(context.Background(), "u")
	if !errors.Is(err, ErrRevoked) || !st.revoked {
		t.Fatalf("err=%v revoked=%v", err, st.revoked)
	}
	if _, err := c.Me(context.Background(), "u"); !errors.Is(err, ErrNoToken) {
		t.Fatalf("second call: %v", err)
	}
}

func TestErrorReasonAndHelpers(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(404)
		io.WriteString(w, `{"error":{"status":404,"message":"Player command failed: No active device found","reason":"NO_ACTIVE_DEVICE"}}`)
	}))
	defer srv.Close()
	c := New("id", "secret", &memStore{access: "a", refresh: "r", exp: time.Now().Add(time.Hour)}, nil)
	c.SetBaseURLs(srv.URL+"/v1", srv.URL)
	err := c.Play(context.Background(), "u", "", PlayOptions{})
	var se *Error
	if !errors.As(err, &se) || se.Reason != "NO_ACTIVE_DEVICE" || !IsStatus(err, 404) {
		t.Fatalf("err %v", err)
	}
	if TrackURI("abc") != "spotify:track:abc" || TrackURI("https://open.spotify.com/track/xyz?si=1") != "spotify:track:xyz" {
		t.Fatal("TrackURI")
	}
	if IDFromURI("spotify:playlist:p1") != "p1" || IDFromURI("https://open.spotify.com/album/a1") != "a1" {
		t.Fatal("IDFromURI")
	}
	if endpointLabel("GET", "/playlists/37i9dQZF1DXcBWIGoYBM5M/items") != "GET /playlists/{id}/items" {
		t.Fatal(endpointLabel("GET", "/playlists/37i9dQZF1DXcBWIGoYBM5M/items"))
	}
	if got := MissingScopes("user-read-private"); len(got) != len(Scopes)-1 {
		t.Fatalf("missing %v", got)
	}
}
