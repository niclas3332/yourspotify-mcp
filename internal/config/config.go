// Package config reads the configuration from environment variables.
package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds all settings of the app. Secrets come from the .env file of
// the container, normal values from the Unraid template.
type Config struct {
	HTTPAddr    string // HTTP_ADDR, default :8080
	BaseURL     string // BASE_URL, public URL without trailing slash, e.g. https://music.example.com
	DatabaseURL string // DATABASE_URL

	// WrappedURL is a separate origin for the content of Wrapped pages
	// (WRAPPED_URL, e.g. https://music-wrapped.example.com). There the pages
	// may keep their own origin (sandbox with allow-same-origin), so embedded
	// players like Spotify work. Empty: content under BASE_URL with an
	// opaque origin.
	WrappedURL string

	SpotifyClientID     string // SPOTIFY_CLIENT_ID
	SpotifyClientSecret string // SPOTIFY_CLIENT_SECRET

	// SessionKey signs nothing by itself; it is mixed into token hashes so a
	// database dump alone does not allow to forge sessions.
	SessionKey string // SESSION_KEY (min. 32 characters)

	MetricsToken string // METRICS_TOKEN, empty = /metrics disabled (404)

	DefaultTimezone string // TIMEZONE, default Europe/Paris (same default as your_spotify)

	MongoURI string // MONGO_URI, only for "app import-mongo"

	PollInterval     time.Duration // POLL_INTERVAL, recently-played, default 120s
	SkipPollInterval time.Duration // SKIP_POLL_INTERVAL, currently-playing, default 10s
	SkipTracker      bool          // SKIP_TRACKER, default true

	PlaylistBackupInterval time.Duration // PLAYLIST_BACKUP_INTERVAL, default 6h

	ImportDir string // IMPORT_DIR, uploaded Spotify data exports, default /tmp/imports

	// Telemetry sends a usage ping once a day (internal/telemetry). Off when
	// TELEMETRY is missing; the Unraid template sets it to true.
	Telemetry bool // TELEMETRY, default false

	SecureCookies bool // derived: BaseURL starts with https
}

// Load reads the environment. Missing required values are reported together.
func Load() (*Config, error) {
	c := &Config{
		HTTPAddr:            env("HTTP_ADDR", ":8080"),
		BaseURL:             strings.TrimRight(env("BASE_URL", "http://localhost:8080"), "/"),
		DatabaseURL:         os.Getenv("DATABASE_URL"),
		WrappedURL:          strings.TrimRight(os.Getenv("WRAPPED_URL"), "/"),
		SpotifyClientID:     os.Getenv("SPOTIFY_CLIENT_ID"),
		SpotifyClientSecret: os.Getenv("SPOTIFY_CLIENT_SECRET"),
		SessionKey:          os.Getenv("SESSION_KEY"),
		MetricsToken:        os.Getenv("METRICS_TOKEN"),
		DefaultTimezone:     env("TIMEZONE", "Europe/Paris"),
		MongoURI:            os.Getenv("MONGO_URI"),
		ImportDir:           env("IMPORT_DIR", "/tmp/imports"),
	}
	var errs []error
	var err error
	if c.PollInterval, err = duration("POLL_INTERVAL", 120*time.Second); err != nil {
		errs = append(errs, err)
	}
	if c.SkipPollInterval, err = duration("SKIP_POLL_INTERVAL", 10*time.Second); err != nil {
		errs = append(errs, err)
	}
	if c.SkipTracker, err = boolean("SKIP_TRACKER", true); err != nil {
		errs = append(errs, err)
	}
	if c.Telemetry, err = boolean("TELEMETRY", false); err != nil {
		errs = append(errs, err)
	}
	if c.PlaylistBackupInterval, err = duration("PLAYLIST_BACKUP_INTERVAL", 6*time.Hour); err != nil {
		errs = append(errs, err)
	}
	if _, err := time.LoadLocation(c.DefaultTimezone); err != nil {
		errs = append(errs, fmt.Errorf("TIMEZONE: %w", err))
	}
	if u, err := url.Parse(c.BaseURL); err != nil || u.Scheme == "" || u.Host == "" {
		errs = append(errs, fmt.Errorf("BASE_URL: absolute URL expected, got %q", c.BaseURL))
	}
	if c.WrappedURL != "" {
		w, err := url.Parse(c.WrappedURL)
		b, _ := url.Parse(c.BaseURL)
		switch {
		case err != nil || w.Scheme == "" || w.Host == "" || (w.Path != "" && w.Path != "/"):
			errs = append(errs, fmt.Errorf("WRAPPED_URL: absolute URL without path expected, got %q", c.WrappedURL))
		case b != nil && strings.EqualFold(w.Host, b.Host):
			errs = append(errs, errors.New("WRAPPED_URL must use another host than BASE_URL"))
		}
	}
	c.SecureCookies = strings.HasPrefix(c.BaseURL, "https://")
	return c, errors.Join(errs...)
}

// ValidateServe checks the values that "app serve" needs.
func (c *Config) ValidateServe() error {
	var errs []error
	if c.DatabaseURL == "" {
		errs = append(errs, errors.New("DATABASE_URL is missing"))
	}
	if c.SpotifyClientID == "" || c.SpotifyClientSecret == "" {
		errs = append(errs, errors.New("SPOTIFY_CLIENT_ID and SPOTIFY_CLIENT_SECRET are required"))
	}
	if len(c.SessionKey) < 32 {
		errs = append(errs, errors.New("SESSION_KEY must have at least 32 characters"))
	}
	return errors.Join(errs...)
}

// WrappedHost is the host (with port) of WRAPPED_URL, "" when not set.
func (c *Config) WrappedHost() string {
	if c.WrappedURL == "" {
		return ""
	}
	u, err := url.Parse(c.WrappedURL)
	if err != nil {
		return ""
	}
	return strings.ToLower(u.Host)
}

// SpotifyRedirectURI is the callback registered in the Spotify dashboard.
// Same path as your_spotify, so the existing redirect URI keeps working.
func (c *Config) SpotifyRedirectURI() string {
	return c.BaseURL + "/api/oauth/spotify/callback"
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func duration(key string, def time.Duration) (time.Duration, error) {
	v := os.Getenv(key)
	if v == "" {
		return def, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("%s: positive duration expected (e.g. 120s), got %q", key, v)
	}
	return d, nil
}

func boolean(key string, def bool) (bool, error) {
	v := os.Getenv(key)
	if v == "" {
		return def, nil
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return false, fmt.Errorf("%s: true or false expected, got %q", key, v)
	}
	return b, nil
}
