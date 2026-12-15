package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path"
	"strings"
	"sync"
	"time"

	"yourspotify-extended/internal/auth"
	"yourspotify-extended/internal/config"
	"yourspotify-extended/internal/db"
	"yourspotify-extended/internal/httpapi"
	"yourspotify-extended/internal/importer"
	"yourspotify-extended/internal/mcpserver"
	"yourspotify-extended/internal/metrics"
	"yourspotify-extended/internal/oauth"
	"yourspotify-extended/internal/playlists"
	"yourspotify-extended/internal/spotify"
	"yourspotify-extended/internal/stats"
	"yourspotify-extended/internal/telemetry"
	"yourspotify-extended/internal/tracker"
	"yourspotify-extended/internal/wrapped"
	"yourspotify-extended/web"
)

func serve(ctx context.Context, cfg *config.Config, log *slog.Logger) error {
	if err := cfg.ValidateServe(); err != nil {
		return err
	}
	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := db.Migrate(ctx, pool); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	metrics.RegisterPool(pool)

	sp := spotify.New(cfg.SpotifyClientID, cfg.SpotifyClientSecret, &auth.TokenStore{Pool: pool, Log: log}, metrics.ObserveSpotify)
	authSvc := auth.New(cfg, pool, sp, log)
	statsSvc := stats.New(pool, cfg.DefaultTimezone)
	imp := importer.New(cfg, pool, sp, log)
	trk := tracker.New(cfg, pool, sp, log)
	authSvc.OnLogin = trk.Kick
	pls := playlists.New(pool, sp, log, cfg.PlaylistBackupInterval)
	oauthSrv := oauth.New(cfg, pool, authSvc, log)
	wrp := wrapped.New(pool, cfg.SessionKey, cfg.BaseURL)

	mux := http.NewServeMux()
	rt := &httpapi.Router{Mux: mux, Auth: authSvc, Pool: pool, Log: log}
	api := &httpapi.API{Router: rt, Cfg: cfg, Pool: pool, Spotify: sp, Auth: authSvc, Stats: statsSvc, Importer: imp, Tracker: trk, Playlists: pls, Wrapped: wrp, Log: log}
	api.Register()
	oauthSrv.Register(mux)
	oauthSrv.RegisterAPI(rt)

	mcpHandler := mcpserver.New(mcpserver.Deps{Cfg: cfg, Pool: pool, Spotify: sp, Stats: statsSvc, Playlists: pls, Wrapped: wrp, Log: log})
	mux.Handle("/mcp", oauthSrv.Protect(mcpHandler))

	mux.Handle("GET /metrics", metrics.Handler(cfg.MetricsToken))
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		if err := pool.Ping(ctx); err != nil {
			http.Error(w, "database unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Write([]byte("ok")) //nolint:errcheck
	})
	mux.Handle("/api/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		httpapi.WriteJSON(w, http.StatusNotFound, &httpapi.Error{Code: "NOT_FOUND", Message: "unknown API route"})
	}))
	mux.Handle("/", spaHandler(web.Dist()))

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           securityHeaders(wrappedHostOnly(cfg.WrappedHost(), blockCrossOriginWrites(mux))),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	var wg sync.WaitGroup
	bg, cancelBG := context.WithCancel(ctx)
	defer cancelBG()
	if err := imp.FixRunningAtStart(ctx); err != nil {
		log.Warn("reset running imports", "err", err)
	}
	wg.Add(1)
	go func() { defer wg.Done(); trk.Run(bg) }()
	if cfg.SkipTracker {
		wg.Add(1)
		go func() { defer wg.Done(); trk.RunSkipTracker(bg) }()
	}
	go oauthSrv.Cleanup(bg)
	wg.Add(1)
	go func() { defer wg.Done(); pls.Run(bg) }()
	if cfg.Telemetry {
		wg.Add(1)
		go func() { defer wg.Done(); telemetry.New(pool, httpapi.Version, log).Run(bg) }()
	}

	errc := make(chan error, 1)
	go func() {
		log.Info("listening", "addr", cfg.HTTPAddr, "base_url", cfg.BaseURL, "wrapped_url", cfg.WrappedURL)
		errc <- srv.ListenAndServe()
	}()
	select {
	case err := <-errc:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
	}
	log.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
	cancelBG()
	wg.Wait()
	return nil
}

// securityHeaders sets headers for every answer.
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		// Wrapped content is shown in an iframe of the app (CSP frame-ancestors 'self').
		if !strings.HasPrefix(r.URL.Path, "/mcp") && !strings.HasPrefix(r.URL.Path, "/.well-known/") &&
			!strings.HasPrefix(r.URL.Path, "/wrapped-view/") {
			h.Set("X-Frame-Options", "DENY")
		}
		next.ServeHTTP(w, r)
	})
}

// wrappedHostOnly answers only Wrapped content on the Wrapped host
// (WRAPPED_URL): no web UI, API, MCP or OAuth on that origin.
func wrappedHostOnly(host string, next http.Handler) http.Handler {
	if host == "" {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.EqualFold(r.Host, host) && !strings.HasPrefix(r.URL.Path, "/wrapped-view/") {
			http.NotFound(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// blockCrossOriginWrites rejects changing API requests (POST, PUT, PATCH,
// DELETE) that a browser sends from another origin. The session cookie is
// SameSite=Lax, so a page on another subdomain of the same site (e.g. the
// Wrapped host) would otherwise send it along.
func blockCrossOriginWrites(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
		default:
			if strings.HasPrefix(r.URL.Path, "/api/") && !sameOriginRequest(r) {
				httpapi.WriteJSON(w, http.StatusForbidden, &httpapi.Error{Code: "CROSS_ORIGIN", Message: "request from another origin blocked"})
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// sameOriginRequest: Sec-Fetch-Site (all current browsers), else the Origin
// header against the requested host. Requests without both headers come
// from no browser (curl, scripts) and are allowed.
func sameOriginRequest(r *http.Request) bool {
	if s := r.Header.Get("Sec-Fetch-Site"); s != "" {
		return s == "same-origin" || s == "none"
	}
	if o := r.Header.Get("Origin"); o != "" {
		u, err := url.Parse(o)
		return err == nil && u.Host != "" && strings.EqualFold(u.Host, r.Host)
	}
	return true
}

// spaHandler serves the built web UI; unknown paths get index.html
// (client-side routing). Hashed assets are cached for a year.
func spaHandler(dist fs.FS) http.Handler {
	files := http.FileServer(http.FS(dist))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if p == "" {
			p = "index.html"
		}
		if st, err := fs.Stat(dist, p); err != nil || st.IsDir() {
			index, err := fs.ReadFile(dist, "index.html")
			if err != nil {
				http.Error(w, "web UI not built", http.StatusNotFound)
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-cache")
			w.Write(index) //nolint:errcheck
			return
		}
		if strings.HasPrefix(p, "assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		files.ServeHTTP(w, r)
	})
}

// healthcheck is used by the Docker HEALTHCHECK.
func healthcheck(cfg *config.Config) error {
	addr := cfg.HTTPAddr
	if strings.HasPrefix(addr, ":") {
		addr = "127.0.0.1" + addr
	}
	c := &http.Client{Timeout: 5 * time.Second}
	resp, err := c.Get("http://" + addr + "/api/health")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintln(os.Stderr, "status", resp.StatusCode)
		return fmt.Errorf("unhealthy: %d", resp.StatusCode)
	}
	return nil
}
