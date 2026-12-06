package oauth

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"yourspotify-mcp/internal/db"
)

// The consent and message pages follow Accept-Language: German for "de…",
// else English; without the header they stay German.
func TestAuthorizePagesLanguage(t *testing.T) {
	e := newTestServer(t)
	ctx := context.Background()
	session := func(admin bool) *http.Cookie {
		t.Helper()
		u := &db.User{ID: db.NewID(), SpotifyID: db.NewID(), Username: "niclas", Admin: admin, Settings: db.DefaultSettings()}
		if err := db.InsertUser(ctx, e.s.pool, u); err != nil {
			t.Fatal(err)
		}
		rec := httptest.NewRecorder()
		if err := e.s.auth.CreateSession(ctx, rec, u.ID); err != nil {
			t.Fatal(err)
		}
		return rec.Result().Cookies()[0]
	}
	admin, user := session(true), session(false)

	code, m, _ := e.post(t, "/oauth/register", "application/json", `{"redirect_uris":["https://a.example/cb"],"client_name":"Lang Client"}`, nil)
	if code != http.StatusCreated {
		t.Fatalf("register: %d %v", code, m)
	}
	params := url.Values{"response_type": {"code"}, "client_id": {m["client_id"].(string)}, "redirect_uri": {"https://a.example/cb"},
		"code_challenge": {strings.Repeat("a", 43)}, "code_challenge_method": {"S256"}, "state": {"s"}}

	get := func(query string, cookie *http.Cookie, acceptLanguage string) (int, string) {
		t.Helper()
		req, _ := http.NewRequest(http.MethodGet, e.base+"/oauth/authorize?"+query, nil)
		if cookie != nil {
			req.AddCookie(cookie)
		}
		if acceptLanguage != "" {
			req.Header.Set("Accept-Language", acceptLanguage)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}

	cases := []struct {
		name, query    string
		cookie         *http.Cookie
		acceptLanguage string
		status         int
		want, notWant  []string
	}{
		{"consent en", params.Encode(), admin, "en-US,en;q=0.9,de;q=0.8", http.StatusOK,
			[]string{`<html lang="en">`, "<title>Connect MCP client · Your Spotify</title>", "<strong>Lang Client</strong> wants to access your Your Spotify account.",
				"<dt>Redirect</dt><dd>a.example</dd>", "<dt>Signed in as</dt><dd>niclas</dd>", "<li>control playback.</li>",
				">Deny</button>", ">Allow</button>"},
			[]string{"Erlauben", "Ablehnen", "verbinden"}},
		{"consent de", params.Encode(), admin, "de-DE,de;q=0.9", http.StatusOK,
			[]string{`<html lang="de">`, "<h1>MCP-Client verbinden</h1>", "<strong>Lang Client</strong> möchte auf dein Your-Spotify-Konto zugreifen.",
				"<dt>Weiterleitung</dt><dd>a.example</dd>", ">Ablehnen</button>", ">Erlauben</button>"},
			[]string{"Allow"}},
		{"consent without header", params.Encode(), admin, "", http.StatusOK,
			[]string{`<html lang="de">`, "<h1>MCP-Client verbinden</h1>", ">Erlauben</button>"}, nil},
		{"missing client_id en", "", nil, "en", http.StatusBadRequest,
			[]string{`<html lang="en">`, "<h1>Connection not possible</h1>", "<p>The parameter client_id is missing.</p>"}, nil},
		{"missing client_id de", "", nil, "de", http.StatusBadRequest,
			[]string{`<html lang="de">`, "<h1>Verbindung nicht möglich</h1>", "<p>Der Parameter client_id fehlt.</p>"}, nil},
		{"not admin en", params.Encode(), user, "en-GB", http.StatusForbidden,
			[]string{`<html lang="en">`, "<h1>No permission</h1>", "<p>Only admins can connect MCP clients.</p>"}, nil},
		{"not admin de", params.Encode(), user, "de-AT", http.StatusForbidden,
			[]string{"<h1>Keine Berechtigung</h1>", "<p>Nur Admins können MCP-Clients verbinden.</p>"}, nil},
	}
	for _, c := range cases {
		status, body := get(c.query, c.cookie, c.acceptLanguage)
		if status != c.status {
			t.Fatalf("%s: status %d, want %d:\n%s", c.name, status, c.status, body)
		}
		for _, s := range c.want {
			if !strings.Contains(body, s) {
				t.Fatalf("%s: misses %q:\n%s", c.name, s, body)
			}
		}
		for _, s := range c.notWant {
			if strings.Contains(body, s) {
				t.Fatalf("%s: contains %q:\n%s", c.name, s, body)
			}
		}
	}
}
