package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestBlockCrossOriginWrites(t *testing.T) {
	h := blockCrossOriginWrites(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	cases := []struct {
		name, method, path string
		headers            map[string]string
		want               int
	}{
		{"same origin fetch", "POST", "/api/wrapped/x/share", map[string]string{"Sec-Fetch-Site": "same-origin"}, 204},
		{"other subdomain", "POST", "/api/wrapped/x/share", map[string]string{"Sec-Fetch-Site": "same-site"}, 403},
		{"other site", "DELETE", "/api/wrapped/x", map[string]string{"Sec-Fetch-Site": "cross-site"}, 403},
		{"typed URL", "POST", "/api/logout", map[string]string{"Sec-Fetch-Site": "none"}, 204},
		{"read from other site", "GET", "/api/me", map[string]string{"Sec-Fetch-Site": "cross-site"}, 204},
		{"origin header same host", "POST", "/api/x", map[string]string{"Origin": "https://music.example"}, 204},
		{"origin header other host", "POST", "/api/x", map[string]string{"Origin": "https://wrapped.example"}, 403},
		{"opaque origin", "POST", "/api/x", map[string]string{"Origin": "null"}, 403},
		{"no browser", "POST", "/api/x", nil, 204},
		{"outside api", "POST", "/oauth/token", map[string]string{"Sec-Fetch-Site": "cross-site"}, 204},
	}
	for _, c := range cases {
		req := httptest.NewRequest(c.method, "https://music.example"+c.path, nil)
		for k, v := range c.headers {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != c.want {
			t.Errorf("%s: got %d, want %d", c.name, rec.Code, c.want)
		}
	}
}

func TestWrappedHostOnly(t *testing.T) {
	h := wrappedHostOnly("wrapped.example", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	cases := []struct {
		url  string
		want int
	}{
		{"https://wrapped.example/wrapped-view/tok/index.html", 204},
		{"https://wrapped.example/", 404},
		{"https://wrapped.example/api/me", 404},
		{"https://wrapped.example/mcp", 404},
		{"https://Wrapped.Example/w/abc", 404},
		{"https://music.example/", 204},
		{"https://music.example/api/me", 204},
	}
	for _, c := range cases {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", c.url, nil))
		if rec.Code != c.want {
			t.Errorf("%s: got %d, want %d", c.url, rec.Code, c.want)
		}
	}
	if wrappedHostOnly("", http.NotFoundHandler()) == nil {
		t.Fatal("nil handler")
	}
}
