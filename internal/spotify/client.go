// Package spotify is a small Spotify Web API client: OAuth (authorization
// code flow), per-user token refresh and the endpoints the app needs.
//
// Endpoints follow the Development Mode rules since 2026-03-09: no batch
// fetches (GET /tracks?ids=...), playlist routes use /items, library writes
// use /me/library with URIs, search returns at most 10 results per page.
package spotify

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	accountsURL = "https://accounts.spotify.com"
	apiURL      = "https://api.spotify.com/v1"
)

// Scopes requested at login: the your_spotify scopes plus the ones for the
// MCP tools and the skip tracker.
var Scopes = []string{
	"user-read-private",
	"user-read-email",
	"user-read-recently-played",
	"user-modify-playback-state",
	"playlist-modify-private",
	"playlist-modify-public",
	"playlist-read-private",
	"playlist-read-collaborative",
	"user-library-read",
	"user-library-modify",
	"user-read-playback-state",
	"user-read-currently-playing",
	"user-top-read",
}

// HasScopes reports whether the space separated granted scopes contain all wanted scopes.
func HasScopes(granted string, wanted ...string) bool {
	set := map[string]bool{}
	for _, s := range strings.Fields(granted) {
		set[s] = true
	}
	for _, w := range wanted {
		if !set[w] {
			return false
		}
	}
	return true
}

// MissingScopes returns the scopes of Scopes that are not in granted.
func MissingScopes(granted string) []string {
	var out []string
	for _, s := range Scopes {
		if !HasScopes(granted, s) {
			out = append(out, s)
		}
	}
	return out
}

// Token is the result of a code exchange or refresh.
type Token struct {
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token"` // empty when not rotated
	Scope        string    `json:"scope"`
	ExpiresIn    int       `json:"expires_in"`
	ExpiresAt    time.Time `json:"-"`
}

// TokenStore loads and saves the tokens of a user.
type TokenStore interface {
	// LoadToken returns the current tokens of the user.
	LoadToken(ctx context.Context, userID string) (access, refresh string, expiresAt time.Time, err error)
	// SaveToken stores refreshed tokens (refresh may be empty = unchanged).
	SaveToken(ctx context.Context, userID string, t Token) error
	// TokenRevoked is called when Spotify rejects the refresh token.
	TokenRevoked(ctx context.Context, userID string) error
}

// Observer receives one call per HTTP request (for metrics).
type Observer func(endpoint string, status int, d time.Duration)

// Client talks to Spotify. Safe for concurrent use.
type Client struct {
	clientID, clientSecret string
	http                   *http.Client
	store                  TokenStore
	observe                Observer

	mu      sync.Mutex
	userMu  map[string]*sync.Mutex // serializes token refresh per user
	apiBase string
	accBase string
}

// New creates a client.
func New(clientID, clientSecret string, store TokenStore, observe Observer) *Client {
	if observe == nil {
		observe = func(string, int, time.Duration) {}
	}
	return &Client{
		clientID: clientID, clientSecret: clientSecret, store: store, observe: observe,
		http:    &http.Client{Timeout: 30 * time.Second},
		userMu:  map[string]*sync.Mutex{},
		apiBase: apiURL, accBase: accountsURL,
	}
}

// SetBaseURLs points the client to a test server.
func (c *Client) SetBaseURLs(api, accounts string) { c.apiBase, c.accBase = api, accounts }

// Error is a non-2xx answer of the Spotify API.
type Error struct {
	Status  int
	Message string
	Reason  string // e.g. NO_ACTIVE_DEVICE, PREMIUM_REQUIRED, QUOTA_EXCEEDED
}

func (e *Error) Error() string {
	if e.Reason != "" {
		return fmt.Sprintf("spotify: %d %s (%s)", e.Status, e.Message, e.Reason)
	}
	return fmt.Sprintf("spotify: %d %s", e.Status, e.Message)
}

// ErrNoToken means the user has no Spotify tokens (must log in again).
var ErrNoToken = errors.New("spotify: user has no token, login with Spotify required")

// ErrRevoked means Spotify rejected the refresh token.
var ErrRevoked = errors.New("spotify: refresh token revoked, login with Spotify required")

// IsStatus reports whether err is a Spotify error with the given status.
func IsStatus(err error, status int) bool {
	var e *Error
	return errors.As(err, &e) && e.Status == status
}

// AuthURL returns the Spotify authorize URL.
func (c *Client) AuthURL(state, redirectURI string) string {
	q := url.Values{
		"response_type": {"code"},
		"client_id":     {c.clientID},
		"scope":         {strings.Join(Scopes, " ")},
		"redirect_uri":  {redirectURI},
		"state":         {state},
	}
	return c.accBase + "/authorize?" + q.Encode()
}

// Exchange trades an authorization code for tokens.
func (c *Client) Exchange(ctx context.Context, code, redirectURI string) (Token, error) {
	return c.tokenRequest(ctx, url.Values{
		"grant_type":   {"authorization_code"},
		"code":         {code},
		"redirect_uri": {redirectURI},
	})
}

func (c *Client) refresh(ctx context.Context, refreshToken string) (Token, error) {
	return c.tokenRequest(ctx, url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {refreshToken},
	})
}

func (c *Client) tokenRequest(ctx context.Context, form url.Values) (Token, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.accBase+"/api/token", strings.NewReader(form.Encode()))
	if err != nil {
		return Token{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(c.clientID+":"+c.clientSecret)))
	start := time.Now()
	resp, err := c.http.Do(req)
	if err != nil {
		c.observe("token", 0, time.Since(start))
		return Token{}, err
	}
	defer resp.Body.Close()
	c.observe("token", resp.StatusCode, time.Since(start))
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		var e struct {
			Error       string `json:"error"`
			Description string `json:"error_description"`
		}
		_ = json.Unmarshal(body, &e)
		if e.Error == "invalid_grant" {
			return Token{}, ErrRevoked
		}
		return Token{}, &Error{Status: resp.StatusCode, Message: strings.TrimSpace(e.Error + " " + e.Description)}
	}
	var t Token
	if err := json.Unmarshal(body, &t); err != nil {
		return Token{}, err
	}
	t.ExpiresAt = time.Now().Add(time.Duration(t.ExpiresIn) * time.Second)
	return t, nil
}

func (c *Client) lockUser(userID string) func() {
	c.mu.Lock()
	m := c.userMu[userID]
	if m == nil {
		m = &sync.Mutex{}
		c.userMu[userID] = m
	}
	c.mu.Unlock()
	m.Lock()
	return m.Unlock
}

// accessToken returns a valid access token, refreshing it 2 minutes before expiry.
func (c *Client) accessToken(ctx context.Context, userID string, force bool) (string, error) {
	unlock := c.lockUser(userID)
	defer unlock()
	access, refresh, exp, err := c.store.LoadToken(ctx, userID)
	if err != nil {
		return "", err
	}
	if refresh == "" && access == "" {
		return "", ErrNoToken
	}
	if !force && access != "" && time.Now().Before(exp.Add(-2*time.Minute)) {
		return access, nil
	}
	if refresh == "" {
		return "", ErrNoToken
	}
	t, err := c.refresh(ctx, refresh)
	if errors.Is(err, ErrRevoked) {
		_ = c.store.TokenRevoked(ctx, userID)
		return "", err
	}
	if err != nil {
		return "", fmt.Errorf("refresh token: %w", err)
	}
	if err := c.store.SaveToken(ctx, userID, t); err != nil {
		return "", err
	}
	return t.AccessToken, nil
}

// Do calls the API for the user. path starts with "/" (e.g. "/me"); body is
// marshalled as JSON when not nil; out is filled from the JSON answer when
// not nil. Retries on 429 (Retry-After), on 5xx and once on 401 with a fresh token.
func (c *Client) Do(ctx context.Context, userID, method, path string, query url.Values, body, out any) error {
	var payload []byte
	if body != nil {
		var err error
		if payload, err = json.Marshal(body); err != nil {
			return err
		}
	}
	endpoint := endpointLabel(method, path)
	forceRefresh, refreshed := false, false
	for attempt := 0; ; attempt++ {
		token, err := c.accessToken(ctx, userID, forceRefresh)
		if err != nil {
			return err
		}
		forceRefresh = false
		u := c.apiBase + path
		if len(query) > 0 {
			u += "?" + query.Encode()
		}
		var rd io.Reader
		if payload != nil {
			rd = bytes.NewReader(payload)
		}
		req, err := http.NewRequestWithContext(ctx, method, u, rd)
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+token)
		if payload != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		start := time.Now()
		resp, err := c.http.Do(req)
		if err != nil {
			c.observe(endpoint, 0, time.Since(start))
			if attempt < 2 && ctx.Err() == nil {
				if err := sleep(ctx, time.Second); err != nil {
					return err
				}
				continue
			}
			return err
		}
		data, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
		resp.Body.Close()
		c.observe(endpoint, resp.StatusCode, time.Since(start))

		switch {
		case resp.StatusCode == http.StatusUnauthorized && !refreshed:
			// Token rejected before its expiry: refresh once and retry.
			forceRefresh, refreshed = true, true
			continue
		case resp.StatusCode == http.StatusTooManyRequests && attempt < 5:
			wait := time.Second
			if s, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && s > 0 {
				wait = time.Duration(s) * time.Second
			}
			if wait > 2*time.Minute {
				return parseError(resp.StatusCode, data)
			}
			if err := sleep(ctx, wait); err != nil {
				return err
			}
			continue
		case resp.StatusCode >= 500 && attempt < 3:
			if err := sleep(ctx, time.Duration(attempt+1)*time.Second); err != nil {
				return err
			}
			continue
		case resp.StatusCode >= 300:
			return parseError(resp.StatusCode, data)
		}
		if out != nil && len(bytes.TrimSpace(data)) > 0 {
			if err := json.Unmarshal(data, out); err != nil {
				return fmt.Errorf("spotify %s: decode answer: %w", endpoint, err)
			}
		}
		return nil
	}
}

func parseError(status int, data []byte) error {
	var e struct {
		Error struct {
			Status  int    `json:"status"`
			Message string `json:"message"`
			Reason  string `json:"reason"`
		} `json:"error"`
	}
	_ = json.Unmarshal(data, &e)
	msg := e.Error.Message
	if msg == "" {
		msg = http.StatusText(status)
	}
	return &Error{Status: status, Message: msg, Reason: e.Error.Reason}
}

func sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// endpointLabel replaces ids in the path so metrics labels stay small,
// e.g. "GET /playlists/{id}/items".
func endpointLabel(method, path string) string {
	parts := strings.Split(path, "/")
	for i, p := range parts {
		if i > 0 && len(p) >= 16 && !strings.ContainsAny(p, "-_") && p != "recently-played" && p != "currently-playing" {
			parts[i] = "{id}"
		}
	}
	return method + " " + strings.Join(parts, "/")
}
