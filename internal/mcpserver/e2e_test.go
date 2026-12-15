package mcpserver_test

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"yourspotify-extended/internal/auth"
	"yourspotify-extended/internal/config"
	"yourspotify-extended/internal/db"
	"yourspotify-extended/internal/db/dbtest"
	"yourspotify-extended/internal/httpapi"
	"yourspotify-extended/internal/mcpserver"
	"yourspotify-extended/internal/oauth"
	"yourspotify-extended/internal/spotify"
)

const redirectURI = "https://client.example/cb"

type env struct {
	t       *testing.T
	pool    *pgxpool.Pool
	cfg     *config.Config
	base    string
	authSvc *auth.Service
	http    *http.Client // does not follow redirects
	admin   *db.User
}

func newEnv(t *testing.T, spotifyURL string) *env {
	t.Helper()
	pool := dbtest.New(t)
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))
	mux := http.NewServeMux()
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	cfg := &config.Config{BaseURL: ts.URL, SessionKey: strings.Repeat("k", 40), DefaultTimezone: "Europe/Berlin"}
	sp := spotify.New("id", "secret", &auth.TokenStore{Pool: pool, Log: log}, nil)
	if spotifyURL != "" {
		sp.SetBaseURLs(spotifyURL, spotifyURL)
	}
	authSvc := auth.New(cfg, pool, sp, log)
	srv := oauth.New(cfg, pool, authSvc, log)
	srv.Register(mux)
	srv.RegisterAPI(&httpapi.Router{Mux: mux, Auth: authSvc, Pool: pool, Log: log})
	mux.Handle("/mcp", srv.Protect(mcpserver.New(mcpserver.Deps{Cfg: cfg, Pool: pool, Spotify: sp, Log: log})))

	e := &env{t: t, pool: pool, cfg: cfg, base: ts.URL, authSvc: authSvc,
		http: &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	exp := time.Now().Add(time.Hour)
	e.admin = e.addUser("admin", true, strings.Join(spotify.Scopes, " "), &exp)
	return e
}

func (e *env) addUser(name string, admin bool, scopes string, tokenExp *time.Time) *db.User {
	e.t.Helper()
	u := &db.User{ID: db.NewID(), SpotifyID: "sp_" + name, Username: name, Admin: admin, Settings: db.DefaultSettings(),
		Scopes: scopes, AccessToken: "spotify-access", RefreshToken: "spotify-refresh", TokenExpiresAt: tokenExp}
	if err := db.InsertUser(context.Background(), e.pool, u); err != nil {
		e.t.Fatal(err)
	}
	return u
}

// session returns a session cookie for the user.
func (e *env) session(userID string) *http.Cookie {
	e.t.Helper()
	rec := httptest.NewRecorder()
	if err := e.authSvc.CreateSession(context.Background(), rec, userID); err != nil {
		e.t.Fatal(err)
	}
	return rec.Result().Cookies()[0]
}

func (e *env) do(method, path string, body io.Reader, contentType string, cookie *http.Cookie, hdr map[string]string) (*http.Response, []byte) {
	e.t.Helper()
	req, err := http.NewRequest(method, e.base+path, body)
	if err != nil {
		e.t.Fatal(err)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := e.http.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp, b
}

func (e *env) postForm(path string, form url.Values, cookie *http.Cookie) (*http.Response, map[string]any) {
	e.t.Helper()
	resp, b := e.do(http.MethodPost, path, strings.NewReader(form.Encode()), "application/x-www-form-urlencoded", cookie, nil)
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	return resp, m
}

func (e *env) register(name string) string {
	e.t.Helper()
	resp, b := e.do(http.MethodPost, "/oauth/register",
		strings.NewReader(`{"redirect_uris":["`+redirectURI+`"],"client_name":"`+name+`"}`), "application/json", nil, nil)
	if resp.StatusCode != http.StatusCreated {
		e.t.Fatalf("register: %d %s", resp.StatusCode, b)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		e.t.Fatal(err)
	}
	if _, ok := m["client_secret"]; ok {
		e.t.Fatal("public client must not get a secret")
	}
	return m["client_id"].(string)
}

func pkce() (verifier, challenge string) {
	verifier = auth.RandomToken(32)
	sum := sha256.Sum256([]byte(verifier))
	return verifier, base64.RawURLEncoding.EncodeToString(sum[:])
}

func (e *env) authzParams(clientID, challenge string) url.Values {
	return url.Values{
		"response_type": {"code"}, "client_id": {clientID}, "redirect_uri": {redirectURI},
		"code_challenge": {challenge}, "code_challenge_method": {"S256"}, "state": {"st4te"},
		"scope": {"mcp"}, "resource": {e.base + "/mcp"},
	}
}

var csrfRe = regexp.MustCompile(`name="csrf" value="([^"]+)"`)

// consent opens the consent page and allows it; returns the code.
func (e *env) consent(params url.Values, cookie *http.Cookie) string {
	e.t.Helper()
	resp, b := e.do(http.MethodGet, "/oauth/authorize?"+params.Encode(), nil, "", cookie, nil)
	if resp.StatusCode != http.StatusOK {
		e.t.Fatalf("authorize page: %d %s", resp.StatusCode, b)
	}
	page := string(b)
	for _, want := range []string{"Test Client", "client.example", "admin", "Allow", "Deny"} {
		if !strings.Contains(page, want) {
			e.t.Fatalf("consent page misses %q", want)
		}
	}
	m := csrfRe.FindStringSubmatch(page)
	if m == nil {
		e.t.Fatal("no csrf token on consent page")
	}
	form := url.Values{}
	for k, v := range params {
		form[k] = v
	}
	form.Set("csrf", m[1])
	form.Set("action", "allow")
	resp, b = e.do(http.MethodPost, "/oauth/authorize", strings.NewReader(form.Encode()), "application/x-www-form-urlencoded", cookie, nil)
	if resp.StatusCode != http.StatusSeeOther {
		e.t.Fatalf("consent post: %d %s", resp.StatusCode, b)
	}
	loc, err := url.Parse(resp.Header.Get("Location"))
	if err != nil || !strings.HasPrefix(loc.String(), redirectURI+"?") {
		e.t.Fatalf("redirect: %q", resp.Header.Get("Location"))
	}
	q := loc.Query()
	if q.Get("state") != "st4te" || q.Get("iss") != e.base || q.Get("code") == "" {
		e.t.Fatalf("redirect query: %v", q)
	}
	return q.Get("code")
}

// authorize runs DCR, consent and code exchange; returns client id and tokens.
func (e *env) authorize(cookie *http.Cookie) (clientID, access, refresh string) {
	e.t.Helper()
	clientID = e.register("Test Client")
	verifier, challenge := pkce()
	code := e.consent(e.authzParams(clientID, challenge), cookie)
	resp, m := e.postForm("/oauth/token", url.Values{"grant_type": {"authorization_code"}, "code": {code},
		"redirect_uri": {redirectURI}, "client_id": {clientID}, "code_verifier": {verifier}}, nil)
	if resp.StatusCode != http.StatusOK {
		e.t.Fatalf("token: %d %v", resp.StatusCode, m)
	}
	return clientID, m["access_token"].(string), m["refresh_token"].(string)
}

type bearer struct {
	mu    sync.Mutex
	token string
}

func (b *bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	b.mu.Lock()
	r.Header.Set("Authorization", "Bearer "+b.token)
	b.mu.Unlock()
	return http.DefaultTransport.RoundTrip(r)
}

func (e *env) mcpSession(token string) *mcp.ClientSession {
	e.t.Helper()
	c := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	s, err := c.Connect(context.Background(), &mcp.StreamableClientTransport{
		Endpoint: e.base + "/mcp", HTTPClient: &http.Client{Transport: &bearer{token: token}},
	}, nil)
	if err != nil {
		e.t.Fatalf("mcp connect: %v", err)
	}
	e.t.Cleanup(func() { s.Close() })
	return s
}

// call calls a tool and returns the decoded JSON result and the error flag.
func call(t *testing.T, s *mcp.ClientSession, name string, args map[string]any) (map[string]any, bool, string) {
	t.Helper()
	res, err := s.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	var text string
	if len(res.Content) > 0 {
		if tc, ok := res.Content[0].(*mcp.TextContent); ok {
			text = tc.Text
		}
	}
	var m map[string]any
	if !res.IsError {
		if err := json.Unmarshal([]byte(text), &m); err != nil {
			t.Fatalf("%s: decode %q: %v", name, text, err)
		}
	}
	return m, res.IsError, text
}

func mustOK(t *testing.T, s *mcp.ClientSession, name string, args map[string]any) map[string]any {
	t.Helper()
	m, isErr, text := call(t, s, name, args)
	if isErr {
		t.Fatalf("%s returned tool error: %s", name, text)
	}
	return m
}

// seed stores catalog data, 5 plays on 2026-11-10 (Berlin) in one session,
// one blacklisted play and one measured skip.
func (e *env) seed(userID string) {
	e.t.Helper()
	ctx := context.Background()
	if err := db.UpsertArtists(ctx, e.pool, []db.Artist{{ID: "ar1", Name: "Artist One"}, {ID: "ar2", Name: "Artist Two"}}); err != nil {
		e.t.Fatal(err)
	}
	if err := db.UpsertAlbums(ctx, e.pool, []db.Album{{ID: "al1", Name: "Album One", ArtistIDs: []string{"ar1"}}}); err != nil {
		e.t.Fatal(err)
	}
	if err := db.UpsertTracks(ctx, e.pool, []db.Track{
		{ID: "t1", Name: "Track One", AlbumID: "al1", ArtistIDs: []string{"ar1"}, DurationMs: 180000, URI: "spotify:track:t1"},
		{ID: "t2", Name: "Track Two", AlbumID: "al1", ArtistIDs: []string{"ar2", "ar1"}, DurationMs: 240000, URI: "spotify:track:t2"},
	}); err != nil {
		e.t.Fatal(err)
	}
	berlin, _ := time.LoadLocation("Europe/Berlin")
	at := func(h, m int) time.Time { return time.Date(2026, 11, 10, h, m, 0, 0, berlin) }
	p := func(track string, t time.Time, d int, bl bool) db.Play {
		artists := []string{"ar1"}
		if track == "t2" {
			artists = []string{"ar2", "ar1"}
		}
		return db.Play{UserID: userID, TrackID: track, AlbumID: "al1", PrimaryArtistID: artists[0], ArtistIDs: artists,
			PlayedAt: t, DurationMs: d, Blacklisted: bl, Source: "live"}
	}
	plays := []db.Play{
		p("t1", at(10, 3), 180000, false), p("t1", at(10, 6), 180000, false), p("t1", at(10, 9), 180000, false),
		p("t2", at(10, 13), 240000, false), p("t2", at(10, 17), 240000, false),
		p("t2", at(12, 0), 240000, true),
	}
	if n, err := db.InsertPlays(ctx, e.pool, plays); err != nil || n != len(plays) {
		e.t.Fatalf("insert plays: %d %v", n, err)
	}
	if _, err := e.pool.Exec(ctx, `INSERT INTO playback_events (user_id, track_id, started_at, ended_at, progress_ms,
		duration_ms, skipped, end_reason) VALUES ($1, 't1', $2, $3, 30000, 180000, true, 'skip')`,
		userID, at(10, 0), at(10, 1)); err != nil {
		e.t.Fatal(err)
	}
}

var allTools = []string{
	"listening_summary", "top_tracks", "top_artists", "top_albums", "listening_history", "track_stats",
	"artist_stats", "album_stats", "time_patterns", "sessions", "skip_report", "rediscover", "search_my_library", "listening_sources", "spotify_top_history",
	"search", "list_playlists", "get_playlist", "create_playlist", "update_playlist", "add_to_playlist",
	"remove_from_playlist", "reorder_playlist", "liked_songs", "save_tracks", "remove_saved_tracks",
	"now_playing", "devices", "play", "pause", "next", "previous", "queue_add",
	"superlike_track", "remove_superlike", "get_superlikes", "add_track_context", "remove_track_context", "get_track_contexts", "get_tracks_by_context",
	"save_wrapped", "list_wrapped", "get_wrapped",
}

func TestOAuthAndMCPEndToEnd(t *testing.T) {
	e := newEnv(t, "")
	e.seed(e.admin.ID)

	// discovery
	resp, b := e.do(http.MethodGet, "/.well-known/oauth-protected-resource/mcp", nil, "", nil, nil)
	var prm map[string]any
	_ = json.Unmarshal(b, &prm)
	if resp.StatusCode != 200 || prm["resource"] != e.base+"/mcp" || resp.Header.Get("Access-Control-Allow-Origin") != "*" {
		t.Fatalf("protected resource metadata: %d %s", resp.StatusCode, b)
	}
	for _, p := range []string{"/.well-known/oauth-authorization-server", "/.well-known/openid-configuration", "/.well-known/oauth-authorization-server/mcp"} {
		resp, b = e.do(http.MethodGet, p, nil, "", nil, nil)
		var asm map[string]any
		_ = json.Unmarshal(b, &asm)
		if resp.StatusCode != 200 || asm["issuer"] != e.base || asm["token_endpoint"] != e.base+"/oauth/token" {
			t.Fatalf("%s: %d %s", p, resp.StatusCode, b)
		}
	}
	resp, _ = e.do(http.MethodOptions, "/oauth/token", nil, "", nil, map[string]string{"Origin": "http://localhost:6274",
		"Access-Control-Request-Method": "POST", "Access-Control-Request-Headers": "content-type"})
	if resp.StatusCode != http.StatusNoContent || resp.Header.Get("Access-Control-Allow-Origin") != "*" {
		t.Fatalf("CORS preflight: %d %v", resp.StatusCode, resp.Header)
	}

	// 401 without token carries the resource metadata URL
	resp, _ = e.do(http.MethodPost, "/mcp", strings.NewReader(`{}`), "application/json", nil, nil)
	wa := resp.Header.Get("WWW-Authenticate")
	if resp.StatusCode != http.StatusUnauthorized || !strings.Contains(wa, `resource_metadata="`+e.base+`/.well-known/oauth-protected-resource/mcp"`) {
		t.Fatalf("no token: %d %q", resp.StatusCode, wa)
	}
	if !strings.Contains(resp.Header.Get("Access-Control-Expose-Headers"), "WWW-Authenticate") {
		t.Fatal("WWW-Authenticate not exposed via CORS")
	}

	// authorize without session -> login with Spotify, back to the same URL
	clientID := e.register("Test Client")
	verifier, challenge := pkce()
	params := e.authzParams(clientID, challenge)
	resp, _ = e.do(http.MethodGet, "/oauth/authorize?"+params.Encode(), nil, "", nil, nil)
	loc, _ := url.Parse(resp.Header.Get("Location"))
	if resp.StatusCode != http.StatusFound || loc.Path != "/api/oauth/spotify" || loc.Query().Get("next") != "/oauth/authorize?"+params.Encode() {
		t.Fatalf("login redirect: %d %q", resp.StatusCode, resp.Header.Get("Location"))
	}

	// wrong redirect URI -> HTML error page, no redirect
	bad := e.authzParams(clientID, challenge)
	bad.Set("redirect_uri", "https://evil.example/cb")
	resp, _ = e.do(http.MethodGet, "/oauth/authorize?"+bad.Encode(), nil, "", nil, nil)
	if resp.StatusCode != http.StatusBadRequest || resp.Header.Get("Location") != "" {
		t.Fatalf("bad redirect uri: %d", resp.StatusCode)
	}
	// missing PKCE -> redirect with error
	noPKCE := e.authzParams(clientID, "")
	noPKCE.Del("code_challenge")
	resp, _ = e.do(http.MethodGet, "/oauth/authorize?"+noPKCE.Encode(), nil, "", nil, nil)
	if l := resp.Header.Get("Location"); resp.StatusCode != http.StatusFound || !strings.Contains(l, "error=invalid_request") || !strings.Contains(l, "state=st4te") {
		t.Fatalf("missing pkce: %d %q", resp.StatusCode, l)
	}

	// logged in admin -> consent -> code
	cookie := e.session(e.admin.ID)
	code := e.consent(params, cookie)

	// wrong verifier is rejected without consuming the code
	r1, m := e.postForm("/oauth/token", url.Values{"grant_type": {"authorization_code"}, "code": {code},
		"redirect_uri": {redirectURI}, "client_id": {clientID}, "code_verifier": {strings.Repeat("a", 43)}}, nil)
	if r1.StatusCode != 400 || m["error"] != "invalid_grant" {
		t.Fatalf("wrong verifier: %d %v", r1.StatusCode, m)
	}
	r1, m = e.postForm("/oauth/token", url.Values{"grant_type": {"authorization_code"}, "code": {code},
		"redirect_uri": {redirectURI}, "client_id": {clientID}, "code_verifier": {verifier}}, nil)
	if r1.StatusCode != 200 || m["token_type"] != "Bearer" || m["scope"] != "mcp" || r1.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("token: %d %v", r1.StatusCode, m)
	}
	access, refresh := m["access_token"].(string), m["refresh_token"].(string)

	// MCP: initialize, tools/list, stats tool
	s := e.mcpSession(access)
	if got := s.InitializeResult().ServerInfo.Name; got != "yourspotify" {
		t.Fatalf("server name %q", got)
	}
	lt, err := s.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range lt.Tools {
		names = append(names, tool.Name)
		if tool.Description == "" || tool.Annotations == nil {
			t.Errorf("tool %s without description or annotations", tool.Name)
		}
		if strings.HasPrefix(tool.Name, "remove_") && (tool.Annotations.DestructiveHint == nil || !*tool.Annotations.DestructiveHint) {
			t.Errorf("tool %s must be destructive", tool.Name)
		}
	}
	for _, want := range allTools {
		if !slices.Contains(names, want) {
			t.Errorf("tool %s missing", want)
		}
	}
	if len(names) != len(allTools) {
		t.Errorf("tools: %v", names)
	}

	day := map[string]any{"from": "2026-11-10", "to": "2026-11-10"}
	sum := mustOK(t, s, "listening_summary", day)
	if sum["plays"] != 5.0 || sum["listening_minutes"] != 17.0 || sum["distinct_tracks"] != 2.0 || sum["distinct_artists"] != 2.0 {
		t.Fatalf("summary: %v", sum)
	}
	top := sum["top_tracks"].([]any)[0].(map[string]any)
	if top["name"] != "Track One" || top["plays"] != 3.0 || top["share_percent"] != 60.0 || top["artists"] != "Artist One" {
		t.Fatalf("top track: %v", top)
	}
	if prev := sum["previous_period"].(map[string]any); prev["plays"] != 0.0 {
		t.Fatalf("previous: %v", prev)
	}
	tt := mustOK(t, s, "top_tracks", map[string]any{"from": "2026-11-10", "to": "2026-11-10", "metric": "duration"})
	if first := tt["tracks"].([]any)[0].(map[string]any); first["name"] != "Track One" || first["minutes"] != 9.0 {
		t.Fatalf("top by duration: %v", tt)
	}
	if t2 := tt["tracks"].([]any)[1].(map[string]any); t2["artists"] != "Artist Two, Artist One" {
		t.Fatalf("artist names: %v", t2)
	}
	sess := mustOK(t, s, "sessions", map[string]any{"from": "2026-11-10", "to": "2026-11-10", "include_tracks": true})
	s0 := sess["sessions"].([]any)[0].(map[string]any)
	if s0["plays"] != 5.0 || s0["duration_minutes"] != 17.0 || s0["start"] != "2026-11-10 10:00" || len(s0["tracks"].([]any)) != 5 {
		t.Fatalf("sessions: %v", sess)
	}
	skips := mustOK(t, s, "skip_report", map[string]any{"from": "2026-11-10", "to": "2026-11-10", "min_events": 1})
	if ms := skips["measured"].(map[string]any); ms["events"] != 1.0 || ms["skips"] != 1.0 {
		t.Fatalf("skip report: %v", skips)
	}
	if est := skips["estimated"].(map[string]any); est["plays"] != 5.0 || est["estimated_early_ends"] != 0.0 {
		t.Fatalf("estimated: %v", skips)
	}
	ts := mustOK(t, s, "track_stats", map[string]any{"id": "spotify:track:t1"})
	if st := ts["stats"].(map[string]any); st["plays"] != 3.0 || st["rank"] != 1.0 || st["plays_by_hour"].([]any)[10] != 3.0 {
		t.Fatalf("track stats: %v", ts)
	}
	as := mustOK(t, s, "artist_stats", map[string]any{"id": "ar1"})
	if as["plays_including_features"] != 5.0 || as["stats"].(map[string]any)["plays"] != 3.0 {
		t.Fatalf("artist stats: %v", as)
	}
	mustOK(t, s, "album_stats", map[string]any{"id": "https://open.spotify.com/album/al1?si=x"})
	tp := mustOK(t, s, "time_patterns", map[string]any{"period": "all", "timeline": "month"})
	if h := tp["by_hour"].([]any)[10].(map[string]any); h["plays"] != 5.0 {
		t.Fatalf("time patterns: %v", tp)
	}
	hist := mustOK(t, s, "listening_history", map[string]any{"artist": "ar2", "limit": 1})
	if hist["count"] != 1.0 || hist["has_more"] != true || hist["plays"].([]any)[0].(map[string]any)["played_at"] != "2026-11-10 10:17" {
		t.Fatalf("history: %v", hist)
	}
	lib := mustOK(t, s, "search_my_library", map[string]any{"query": "track o"})
	if tr := lib["tracks"].([]any); len(tr) != 1 || tr[0].(map[string]any)["plays"] != 3.0 {
		t.Fatalf("library search: %v", lib)
	}
	mustOK(t, s, "search_my_library", map[string]any{"query": "100%_x"})
	red := mustOK(t, s, "rediscover", map[string]any{"days": 1, "min_plays": 2})
	if len(red["tracks"].([]any)) != 2 {
		t.Fatalf("rediscover: %v", red)
	}
	mustOK(t, s, "top_artists", map[string]any{"period": "all"})
	mustOK(t, s, "top_albums", map[string]any{"period": "year"})
	if _, isErr, text := call(t, s, "listening_summary", map[string]any{"period": "decade"}); !isErr || !strings.Contains(text, "period") {
		t.Fatalf("invalid period: %v %s", isErr, text)
	}

	// settings page: list connections
	resp, b = e.do(http.MethodGet, "/api/mcp/connections", nil, "", cookie, nil)
	var conns []map[string]any
	_ = json.Unmarshal(b, &conns)
	if resp.StatusCode != 200 || len(conns) != 1 || conns[0]["clientName"] != "Test Client" || conns[0]["redirectHost"] != "client.example" || conns[0]["lastUsedAt"] == nil {
		t.Fatalf("connections: %d %s", resp.StatusCode, b)
	}

	// refresh rotation
	r1, m = e.postForm("/oauth/token", url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refresh}, "client_id": {clientID}}, nil)
	if r1.StatusCode != 200 || m["refresh_token"] == refresh {
		t.Fatalf("refresh: %d %v", r1.StatusCode, m)
	}
	access2, refresh2 := m["access_token"].(string), m["refresh_token"].(string)
	s2 := e.mcpSession(access2)
	mustOK(t, s2, "listening_summary", day)

	// reuse of the old refresh token revokes the grant
	r1, m = e.postForm("/oauth/token", url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refresh}, "client_id": {clientID}}, nil)
	if r1.StatusCode != 400 || m["error"] != "invalid_grant" {
		t.Fatalf("refresh reuse: %d %v", r1.StatusCode, m)
	}
	resp, _ = e.do(http.MethodPost, "/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`), "application/json", nil,
		map[string]string{"Authorization": "Bearer " + access2, "Accept": "application/json, text/event-stream"})
	if resp.StatusCode != http.StatusUnauthorized || !strings.Contains(resp.Header.Get("WWW-Authenticate"), `error="invalid_token"`) {
		t.Fatalf("access after revocation: %d %q", resp.StatusCode, resp.Header.Get("WWW-Authenticate"))
	}
	r1, m = e.postForm("/oauth/token", url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refresh2}, "client_id": {clientID}}, nil)
	if r1.StatusCode != 400 || m["error"] != "invalid_grant" {
		t.Fatalf("new refresh after revocation: %d %v", r1.StatusCode, m)
	}
	resp, b = e.do(http.MethodGet, "/api/mcp/connections", nil, "", cookie, nil)
	if resp.StatusCode != 200 || strings.TrimSpace(string(b)) != "[]" {
		t.Fatalf("connections after revocation: %s", b)
	}
}

func TestCodeReuseRevokesGrant(t *testing.T) {
	e := newEnv(t, "")
	cookie := e.session(e.admin.ID)
	clientID := e.register("Test Client")
	verifier, challenge := pkce()
	code := e.consent(e.authzParams(clientID, challenge), cookie)
	form := url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {redirectURI},
		"client_id": {clientID}, "code_verifier": {verifier}}
	r, m := e.postForm("/oauth/token", form, nil)
	if r.StatusCode != 200 {
		t.Fatalf("token: %v", m)
	}
	access := m["access_token"].(string)
	r, m = e.postForm("/oauth/token", form, nil)
	if r.StatusCode != 400 || m["error"] != "invalid_grant" {
		t.Fatalf("reuse: %d %v", r.StatusCode, m)
	}
	resp, _ := e.do(http.MethodPost, "/mcp", strings.NewReader(`{}`), "application/json", nil, map[string]string{"Authorization": "Bearer " + access})
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("access token after code reuse: %d", resp.StatusCode)
	}
}

func TestNonAdminCannotAuthorize(t *testing.T) {
	e := newEnv(t, "")
	user := e.addUser("normal", false, "", nil)
	clientID := e.register("Test Client")
	_, challenge := pkce()
	params := e.authzParams(clientID, challenge)
	resp, b := e.do(http.MethodGet, "/oauth/authorize?"+params.Encode(), nil, "", e.session(user.ID), nil)
	if resp.StatusCode != http.StatusForbidden || !strings.Contains(string(b), "Only admins") {
		t.Fatalf("non-admin authorize: %d %s", resp.StatusCode, b)
	}
	// a forged consent POST without valid CSRF does not issue a code either
	form := url.Values{}
	for k, v := range params {
		form[k] = v
	}
	form.Set("action", "allow")
	form.Set("csrf", "x.9999999999.y")
	resp, _ = e.do(http.MethodPost, "/oauth/authorize", strings.NewReader(form.Encode()), "application/x-www-form-urlencoded", e.session(e.admin.ID), nil)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("forged consent: %d", resp.StatusCode)
	}

	// admin authorizes, then loses admin: the token is rejected with 403
	_, access, _ := e.authorize(e.session(e.admin.ID))
	if _, err := e.pool.Exec(context.Background(), `UPDATE users SET admin = false WHERE id = $1`, e.admin.ID); err != nil {
		t.Fatal(err)
	}
	resp, _ = e.do(http.MethodPost, "/mcp", strings.NewReader(`{}`), "application/json", nil, map[string]string{"Authorization": "Bearer " + access})
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("former admin: %d", resp.StatusCode)
	}
}

func TestDeleteConnection(t *testing.T) {
	e := newEnv(t, "")
	cookie := e.session(e.admin.ID)
	_, access, _ := e.authorize(cookie)
	other := e.addUser("other", true, "", nil)
	_, b := e.do(http.MethodGet, "/api/mcp/connections", nil, "", cookie, nil)
	var conns []map[string]any
	_ = json.Unmarshal(b, &conns)
	if len(conns) != 1 {
		t.Fatalf("connections: %s", b)
	}
	id := conns[0]["id"].(string)
	resp, _ := e.do(http.MethodDelete, "/api/mcp/connections/"+id, nil, "", e.session(other.ID), nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("delete foreign grant: %d", resp.StatusCode)
	}
	resp, _ = e.do(http.MethodDelete, "/api/mcp/connections/"+id, nil, "", cookie, nil)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("delete: %d", resp.StatusCode)
	}
	resp, _ = e.do(http.MethodPost, "/mcp", strings.NewReader(`{}`), "application/json", nil, map[string]string{"Authorization": "Bearer " + access})
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("access after delete: %d", resp.StatusCode)
	}
}
