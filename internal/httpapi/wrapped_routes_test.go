package httpapi

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"yourspotify-extended/internal/auth"
	"yourspotify-extended/internal/config"
	"yourspotify-extended/internal/db"
	"yourspotify-extended/internal/db/dbtest"
	"yourspotify-extended/internal/wrapped"
)

// newWrappedServer starts the Wrapped routes. separate: Wrapped content on its
// own origin (WRAPPED_URL = the same server under "localhost").
func newWrappedServer(t *testing.T, separate bool) *httptest.Server {
	t.Helper()
	ctx := context.Background()
	pool := dbtest.New(t)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	cfg := &config.Config{SessionKey: testSessionKey, DefaultTimezone: "Europe/Paris", BaseURL: srv.URL}
	if separate {
		cfg.WrappedURL = strings.Replace(srv.URL, "127.0.0.1", "localhost", 1)
	}
	u := &db.User{ID: db.NewID(), SpotifyID: "s1", Username: "Niclas", Settings: db.DefaultSettings()}
	if err := db.InsertUser(ctx, pool, u); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO sessions (token_hash, user_id, expires_at) VALUES ($1, $2, $3)`,
		auth.HashToken(testSessionKey, "tok"), u.ID, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	authSvc := auth.New(cfg, pool, nil, log)
	a := &API{Router: &Router{Mux: mux, Auth: authSvc, Pool: pool, Log: log}, Cfg: cfg, Pool: pool, Auth: authSvc,
		Wrapped: wrapped.New(pool, cfg.SessionKey, cfg.BaseURL), Log: log}
	a.registerWrapped()
	return srv
}

// get fetches a URL (with the session cookie when cookie is true).
func get(t *testing.T, url string, cookie bool) (*http.Response, string) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, url, nil)
	if cookie {
		req.AddCookie(&http.Cookie{Name: auth.SessionCookie, Value: "tok"})
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp, string(b)
}

func send(t *testing.T, method, url, contentType string, body io.Reader) (int, map[string]any) {
	t.Helper()
	req, _ := http.NewRequest(method, url, body)
	req.AddCookie(&http.Cookie{Name: auth.SessionCookie, Value: "tok"})
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var m map[string]any
	b, _ := io.ReadAll(resp.Body)
	_ = json.Unmarshal(b, &m)
	return resp.StatusCode, m
}

func uploadZip(t *testing.T, srv *httptest.Server, id string, files map[string]string) (int, map[string]any) {
	t.Helper()
	var zbuf bytes.Buffer
	zw := zip.NewWriter(&zbuf)
	for name, content := range files {
		w, _ := zw.Create(name)
		w.Write([]byte(content)) //nolint:errcheck
	}
	zw.Close()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	if id != "" {
		mw.WriteField("id", id) //nolint:errcheck
	}
	fw, _ := mw.CreateFormFile("file", "my-wrapped.zip")
	fw.Write(zbuf.Bytes()) //nolint:errcheck
	mw.Close()
	return send(t, http.MethodPost, srv.URL+"/api/wrapped/upload", mw.FormDataContentType(), &body)
}

func TestWrappedRoutes(t *testing.T) {
	srv := newWrappedServer(t, false)

	if resp, _ := get(t, srv.URL+"/api/wrapped", false); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("list without login: %d", resp.StatusCode)
	}
	status, w := uploadZip(t, srv, "", map[string]string{
		"site/index.html": `<html><head><title>Mein Jahr</title><link rel="stylesheet" href="css/a.css"></head></html>`,
		"site/css/a.css":  "body{}",
	})
	if status != 200 || w["title"] != "Mein Jahr" || w["createdBy"] != "ZIP-Upload" || w["fileCount"] != 2.0 || w["shared"] != false {
		t.Fatalf("upload: %d %v", status, w)
	}
	id := w["id"].(string)
	if status, m := uploadZip(t, srv, "", map[string]string{"a.css": "x"}); status != 400 || !strings.Contains(m["message"].(string), "index.html") {
		t.Fatalf("upload without index: %d %v", status, m)
	}

	resp, body := get(t, srv.URL+"/api/wrapped", true)
	if resp.StatusCode != 200 || !strings.Contains(body, id) {
		t.Fatalf("list: %d %s", resp.StatusCode, body)
	}
	resp, body = get(t, srv.URL+"/api/wrapped/"+id, true)
	var detail struct {
		ViewURL string `json:"viewUrl"`
		Files   []struct {
			Path string `json:"path"`
		} `json:"files"`
	}
	if err := json.Unmarshal([]byte(body), &detail); err != nil || resp.StatusCode != 200 || len(detail.Files) != 2 ||
		!strings.HasPrefix(detail.ViewURL, "/wrapped-view/") || !strings.HasSuffix(detail.ViewURL, "/index.html") {
		t.Fatalf("detail: %d %s", resp.StatusCode, body)
	}

	// sandboxed content
	resp, body = get(t, srv.URL+detail.ViewURL, false)
	csp := resp.Header.Get("Content-Security-Policy")
	if resp.StatusCode != 200 || !strings.Contains(body, "Mein Jahr") || !strings.HasPrefix(csp, "sandbox allow-scripts") ||
		strings.Contains(csp, "allow-same-origin") || !strings.Contains(csp, "frame-ancestors 'self'") ||
		resp.Header.Get("Referrer-Policy") != "no-referrer" || resp.Header.Get("Content-Type") != "text/html; charset=utf-8" {
		t.Fatalf("content: %d %v %s", resp.StatusCode, resp.Header, body)
	}
	base := strings.TrimSuffix(srv.URL+detail.ViewURL, "index.html")
	if resp, body = get(t, base+"css/a.css", false); resp.StatusCode != 200 || body != "body{}" ||
		resp.Header.Get("Content-Type") != "text/css; charset=utf-8" {
		t.Fatalf("asset: %d %v", resp.StatusCode, resp.Header)
	}
	if resp, _ = get(t, base+"missing.js", false); resp.StatusCode != 404 {
		t.Fatalf("missing asset: %d", resp.StatusCode)
	}
	if resp, _ = get(t, base, false); resp.StatusCode != 200 {
		t.Fatalf("folder -> index.html: %d", resp.StatusCode)
	}
	tampered := strings.Replace(detail.ViewURL, id, db.NewID(), 1)
	if resp, _ = get(t, srv.URL+tampered, false); resp.StatusCode != 403 {
		t.Fatalf("tampered token: %d", resp.StatusCode)
	}

	// replace by upload keeps id and title
	status, w = uploadZip(t, srv, id, map[string]string{"index.html": "<p>v2</p>"})
	if status != 200 || w["id"] != id || w["title"] != "Mein Jahr" || w["fileCount"] != 1.0 {
		t.Fatalf("replace: %d %v", status, w)
	}

	// share page
	status, w = send(t, http.MethodPost, srv.URL+"/api/wrapped/"+id+"/share", "application/json", strings.NewReader(`{"enabled":true}`))
	shareURL, _ := w["shareUrl"].(string)
	if status != 200 || w["shared"] != true || !strings.HasPrefix(shareURL, srv.URL+"/w/") {
		t.Fatalf("share on: %d %v", status, w)
	}
	resp, body = get(t, shareURL, false)
	src := regexp.MustCompile(`<iframe src="([^"]+)"`).FindStringSubmatch(body)
	if resp.StatusCode != 200 || src == nil || !strings.Contains(body, `<meta property="og:title" content="Mein Jahr">`) ||
		!strings.Contains(body, `sandbox="allow-scripts`) || strings.Contains(body, "allow-same-origin") ||
		resp.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("share page: %d %s", resp.StatusCode, body)
	}
	if resp, body = get(t, srv.URL+src[1], false); resp.StatusCode != 200 || body != "<p>v2</p>" {
		t.Fatalf("shared content: %d %s", resp.StatusCode, body)
	}
	status, _ = send(t, http.MethodPost, srv.URL+"/api/wrapped/"+id+"/share", "application/json", strings.NewReader(`{"enabled":false}`))
	if resp, _ = get(t, shareURL, false); status != 200 || resp.StatusCode != 404 {
		t.Fatalf("share off: %d %d", status, resp.StatusCode)
	}

	if status, _ = send(t, http.MethodDelete, srv.URL+"/api/wrapped/"+id, "", nil); status != 204 {
		t.Fatalf("delete: %d", status)
	}
	if resp, _ = get(t, srv.URL+"/api/wrapped/"+id, true); resp.StatusCode != 404 {
		t.Fatalf("after delete: %d", resp.StatusCode)
	}
	if resp, _ = get(t, srv.URL+detail.ViewURL, false); resp.StatusCode != 404 {
		t.Fatalf("content after delete: %d", resp.StatusCode)
	}
}

// With WRAPPED_URL the content runs on its own origin with allow-same-origin
// and is not served on the origin of the app.
func TestWrappedRoutesSeparateOrigin(t *testing.T) {
	srv := newWrappedServer(t, true)
	wrappedURL := strings.Replace(srv.URL, "127.0.0.1", "localhost", 1)

	status, w := uploadZip(t, srv, "", map[string]string{"index.html": "<title>Jahr</title><p>hi</p>"})
	if status != 200 {
		t.Fatalf("upload: %d %v", status, w)
	}
	id := w["id"].(string)
	_, body := get(t, srv.URL+"/api/wrapped/"+id, true)
	var detail struct {
		ViewURL string `json:"viewUrl"`
	}
	if err := json.Unmarshal([]byte(body), &detail); err != nil || !strings.HasPrefix(detail.ViewURL, wrappedURL+"/wrapped-view/") {
		t.Fatalf("detail: %s", body)
	}

	resp, body := get(t, detail.ViewURL, false)
	csp := resp.Header.Get("Content-Security-Policy")
	if resp.StatusCode != 200 || !strings.Contains(body, "hi") || !strings.Contains(csp, "allow-same-origin") ||
		!strings.Contains(csp, "frame-ancestors "+srv.URL+";") {
		t.Fatalf("content on wrapped origin: %d %s %s", resp.StatusCode, csp, body)
	}
	appPath := strings.TrimPrefix(detail.ViewURL, wrappedURL)
	if resp, _ = get(t, srv.URL+appPath, false); resp.StatusCode != 404 {
		t.Fatalf("content on app origin: %d", resp.StatusCode)
	}

	status, w = send(t, http.MethodPost, srv.URL+"/api/wrapped/"+id+"/share", "application/json", strings.NewReader(`{"enabled":true}`))
	if status != 200 {
		t.Fatalf("share on: %d %v", status, w)
	}
	resp, body = get(t, w["shareUrl"].(string), false)
	if resp.StatusCode != 200 || !strings.Contains(body, `<iframe src="`+wrappedURL+"/wrapped-view/") ||
		!strings.Contains(body, "allow-same-origin") ||
		!strings.Contains(resp.Header.Get("Content-Security-Policy"), "frame-src "+wrappedURL+";") {
		t.Fatalf("share page: %d %v %s", resp.StatusCode, resp.Header, body)
	}
}

// The share page follows Accept-Language: German for "de…", else English;
// without the header it is English.
func TestWrappedSharePageLanguage(t *testing.T) {
	srv := newWrappedServer(t, false)
	status, w := uploadZip(t, srv, "", map[string]string{"index.html": "<title>Jahr</title><p>hi</p>"})
	if status != 200 {
		t.Fatalf("upload: %d %v", status, w)
	}
	id := w["id"].(string)
	status, w = send(t, http.MethodPost, srv.URL+"/api/wrapped/"+id+"/share", "application/json", strings.NewReader(`{"enabled":true}`))
	if status != 200 {
		t.Fatalf("share on: %d %v", status, w)
	}
	shareURL := w["shareUrl"].(string)

	page := func(acceptLanguage string) (int, string) {
		t.Helper()
		req, _ := http.NewRequest(http.MethodGet, shareURL, nil)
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

	for header, want := range map[string][]string{
		"en-US,en;q=0.9": {`<html lang="en">`, `<meta property="og:description" content="A music recap by Niclas">`},
		"de-DE,de;q=0.9": {`<html lang="de">`, `<meta property="og:description" content="Ein Musik-Rückblick von Niclas">`},
		"":               {`<html lang="en">`, `<meta property="og:description" content="A music recap by Niclas">`},
	} {
		code, body := page(header)
		for _, s := range want {
			if code != 200 || !strings.Contains(body, s) {
				t.Fatalf("shared, Accept-Language %q: %d, misses %q:\n%s", header, code, s, body)
			}
		}
	}

	status, _ = send(t, http.MethodPost, srv.URL+"/api/wrapped/"+id+"/share", "application/json", strings.NewReader(`{"enabled":false}`))
	if status != 200 {
		t.Fatalf("share off: %d", status)
	}
	for header, want := range map[string][]string{
		"en-US,en;q=0.9": {`<html lang="en">`, "<h1>Not found</h1>", "This link is invalid or has been disabled."},
		"de-DE,de;q=0.9": {`<html lang="de">`, "<h1>Nicht gefunden</h1>", "Dieser Link ist ungültig oder wurde deaktiviert."},
		"":               {`<html lang="en">`, "<h1>Not found</h1>"},
	} {
		code, body := page(header)
		for _, s := range want {
			if code != 404 || !strings.Contains(body, s) {
				t.Fatalf("not shared, Accept-Language %q: %d, misses %q:\n%s", header, code, s, body)
			}
		}
	}
}
