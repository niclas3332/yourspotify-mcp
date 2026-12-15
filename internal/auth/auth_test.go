package auth

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"yourspotify-extended/internal/config"
	"yourspotify-extended/internal/db"
	"yourspotify-extended/internal/db/dbtest"
	"yourspotify-extended/internal/spotify"
)

type fakeSpotify struct {
	srv  *httptest.Server
	meID string
}

func newFake(t *testing.T) *fakeSpotify {
	f := &fakeSpotify{meID: "spotify-user-1"}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/token":
			r.ParseForm()
			if r.Form.Get("code") != "good-code" {
				w.WriteHeader(400)
				io.WriteString(w, `{"error":"invalid_grant"}`)
				return
			}
			io.WriteString(w, `{"access_token":"at","refresh_token":"rt","expires_in":3600,"scope":"user-read-private user-read-playback-state"}`)
		case "/v1/me":
			io.WriteString(w, `{"id":"`+f.meID+`","display_name":"Display `+f.meID+`"}`)
		default:
			t.Errorf("unexpected %s", r.URL.Path)
		}
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func setup(t *testing.T) (*Service, *fakeSpotify) {
	pool := dbtest.New(t)
	f := newFake(t)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg := &config.Config{BaseURL: "http://localhost:8080", SessionKey: strings.Repeat("k", 32)}
	sp := spotify.New("cid", "secret", &TokenStore{Pool: pool, Log: log}, nil)
	sp.SetBaseURLs(f.srv.URL+"/v1", f.srv.URL)
	return New(cfg, pool, sp, log), f
}

// login runs /api/oauth/spotify and the callback; returns the final response.
func login(t *testing.T, s *Service, next, code string, tamperState bool) *http.Response {
	t.Helper()
	rec := httptest.NewRecorder()
	s.HandleLogin(rec, httptest.NewRequest("GET", "/api/oauth/spotify?next="+url.QueryEscape(next), nil))
	res := rec.Result()
	if res.StatusCode != http.StatusFound {
		t.Fatalf("login status %d", res.StatusCode)
	}
	loc, _ := url.Parse(res.Header.Get("Location"))
	state := loc.Query().Get("state")
	if loc.Query().Get("redirect_uri") != "http://localhost:8080/api/oauth/spotify/callback" {
		t.Fatalf("redirect_uri %q", loc.Query().Get("redirect_uri"))
	}
	if !strings.Contains(loc.Query().Get("scope"), "user-read-playback-state") {
		t.Fatalf("scope %q", loc.Query().Get("scope"))
	}
	if tamperState {
		state = "x" + state
	}
	req := httptest.NewRequest("GET", "/api/oauth/spotify/callback?code="+code+"&state="+state, nil)
	for _, c := range res.Cookies() {
		req.AddCookie(c)
	}
	rec = httptest.NewRecorder()
	s.HandleCallback(rec, req)
	return rec.Result()
}

func sessionCookie(res *http.Response) *http.Cookie {
	for _, c := range res.Cookies() {
		if c.Name == SessionCookie && c.Value != "" {
			return c
		}
	}
	return nil
}

func TestLoginCreatesAdminAndSession(t *testing.T) {
	s, _ := setup(t)
	res := login(t, s, "/oauth/authorize?client_id=x", "good-code", false)
	if res.StatusCode != http.StatusFound || res.Header.Get("Location") != "/oauth/authorize?client_id=x" {
		t.Fatalf("status %d location %q", res.StatusCode, res.Header.Get("Location"))
	}
	c := sessionCookie(res)
	if c == nil || !c.HttpOnly {
		t.Fatalf("session cookie missing: %v", res.Cookies())
	}
	u, err := db.GetUserBySpotifyID(context.Background(), s.pool, "spotify-user-1")
	if err != nil {
		t.Fatal(err)
	}
	if !u.Admin || u.RefreshToken != "rt" || !strings.Contains(u.Scopes, "user-read-playback-state") || u.LastTimestamp == nil {
		t.Fatalf("user %+v", u)
	}
	req := httptest.NewRequest("GET", "/api/me", nil)
	req.AddCookie(c)
	id, err := s.Resolve(req, false)
	if err != nil || id == nil || id.User.ID != u.ID || id.Guest {
		t.Fatalf("resolve: %+v %v", id, err)
	}
	// logout invalidates the session
	rec := httptest.NewRecorder()
	s.Logout(rec, req)
	if id, _ := s.Resolve(req, false); id != nil {
		t.Fatal("session still valid after logout")
	}
}

func TestLoginRejectsBadStateAndOpenRedirect(t *testing.T) {
	s, _ := setup(t)
	res := login(t, s, "/", "good-code", true)
	if !strings.HasPrefix(res.Header.Get("Location"), "/login?error=state_mismatch") || sessionCookie(res) != nil {
		t.Fatalf("tampered state accepted: %q", res.Header.Get("Location"))
	}
	res = login(t, s, "//evil.example/x", "good-code", false)
	if res.Header.Get("Location") != "/" {
		t.Fatalf("open redirect: %q", res.Header.Get("Location"))
	}
	res = login(t, s, "/", "bad-code", false)
	if !strings.HasPrefix(res.Header.Get("Location"), "/login?error=exchange") {
		t.Fatalf("bad code: %q", res.Header.Get("Location"))
	}
}

func TestRegistrationsDisabled(t *testing.T) {
	s, f := setup(t)
	login(t, s, "/", "good-code", false) // first user (admin)
	if err := db.SaveGlobalPreferences(context.Background(), s.pool, db.GlobalPreferences{AllowRegistrations: false, AllowAffinity: true}); err != nil {
		t.Fatal(err)
	}
	f.meID = "spotify-user-2"
	res := login(t, s, "/", "good-code", false)
	if res.Header.Get("Location") != "/registrations-disabled" {
		t.Fatalf("location %q", res.Header.Get("Location"))
	}
	// existing users can still log in
	f.meID = "spotify-user-1"
	if res := login(t, s, "/", "good-code", false); sessionCookie(res) == nil {
		t.Fatal("existing user could not log in")
	}
}

func TestPublicToken(t *testing.T) {
	s, _ := setup(t)
	login(t, s, "/", "good-code", false)
	if _, err := s.pool.Exec(context.Background(), `UPDATE users SET public_token = 'pub'`); err != nil {
		t.Fatal(err)
	}
	id, err := s.Resolve(httptest.NewRequest("GET", "/api/me?token=pub", nil), true)
	if err != nil || id == nil || !id.Guest {
		t.Fatalf("guest: %+v %v", id, err)
	}
	if id, _ := s.Resolve(httptest.NewRequest("GET", "/api/me?token=pub", nil), false); id != nil {
		t.Fatal("public token must not work without allowGuest")
	}
}

func TestAdminViewAs(t *testing.T) {
	s, f := setup(t)
	login(t, s, "/", "good-code", false) // admin
	admin, _ := db.GetUserBySpotifyID(context.Background(), s.pool, "spotify-user-1")
	f.meID = "spotify-user-2"
	res := login(t, s, "/", "good-code", false) // normal user
	userCookie := sessionCookie(res)
	other, _ := db.GetUserBySpotifyID(context.Background(), s.pool, "spotify-user-2")
	f.meID = "spotify-user-1"
	adminCookie := sessionCookie(login(t, s, "/", "good-code", false))

	req := func(c *http.Cookie, target string) *http.Request {
		r := httptest.NewRequest("GET", "/api/me?viewAs="+target, nil)
		r.AddCookie(c)
		return r
	}
	// admin sees the other account read-only
	id, err := s.Resolve(req(adminCookie, other.ID), true)
	if err != nil || id == nil || id.User.ID != other.ID || !id.Guest || id.ViewedBy == nil || id.ViewedBy.ID != admin.ID {
		t.Fatalf("admin view: %+v %v", id, err)
	}
	// only on guest-capable routes
	if id, _ := s.Resolve(req(adminCookie, other.ID), false); id == nil || id.User.ID != admin.ID || id.Guest {
		t.Fatalf("viewAs must be ignored without allowGuest: %+v", id)
	}
	// a normal user cannot view the admin: falls back to own account
	if id, _ := s.Resolve(req(userCookie, admin.ID), true); id == nil || id.User.ID != other.ID || id.Guest || id.ViewedBy != nil {
		t.Fatalf("non-admin view: %+v", id)
	}
	// unknown target or no session
	if id, _ := s.Resolve(req(adminCookie, "doesnotexist"), true); id == nil || id.User.ID != admin.ID || id.Guest {
		t.Fatalf("unknown target: %+v", id)
	}
	if id, _ := s.Resolve(httptest.NewRequest("GET", "/api/me?viewAs="+other.ID, nil), true); id != nil {
		t.Fatalf("no session: %+v", id)
	}
}
