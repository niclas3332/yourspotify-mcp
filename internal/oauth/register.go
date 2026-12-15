package oauth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"yourspotify-extended/internal/auth"
	"yourspotify-extended/internal/db"
)

// client is a registered OAuth client.
type client struct {
	ID           string
	SecretHash   *string
	Name         string
	RedirectURIs []string
	AuthMethod   string // none, client_secret_post, client_secret_basic
}

func (c *client) public() bool { return c.AuthMethod == "none" }

func (c *client) hasRedirectURI(u string) bool {
	for _, r := range c.RedirectURIs {
		if r == u {
			return true
		}
	}
	return false
}

func (s *Server) getClient(ctx context.Context, id string) (*client, error) {
	var c client
	err := s.pool.QueryRow(ctx, `SELECT id, secret_hash, name, redirect_uris, token_endpoint_auth_method
		FROM oauth_clients WHERE id = $1`, id).Scan(&c.ID, &c.SecretHash, &c.Name, &c.RedirectURIs, &c.AuthMethod)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, db.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// oauthErr is an error answer of the token, registration and revocation endpoints.
type oauthErr struct {
	Status      int    `json:"-"`
	Code        string `json:"error"`
	Description string `json:"error_description,omitempty"`
}

func (e *oauthErr) Error() string { return e.Code + ": " + e.Description }

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeOAuthErr(w http.ResponseWriter, e *oauthErr) {
	status := e.Status
	if status == 0 {
		status = http.StatusBadRequest
	}
	writeJSON(w, status, e)
}

// validateRedirectURI allows https URIs and http URIs on loopback hosts
// (native clients such as Claude Code), without fragment.
func validateRedirectURI(raw string) error {
	if raw == "" || len(raw) > 2000 {
		return errors.New("redirect URI empty or too long")
	}
	if strings.Contains(raw, "#") {
		return fmt.Errorf("redirect URI %q must not contain a fragment", raw)
	}
	u, err := url.Parse(raw)
	if err != nil || !u.IsAbs() || u.Host == "" {
		return fmt.Errorf("redirect URI %q is not an absolute URL", raw)
	}
	if u.User != nil {
		return fmt.Errorf("redirect URI %q must not contain user info", raw)
	}
	switch u.Scheme {
	case "https":
		return nil
	case "http":
		if isLoopback(u.Hostname()) {
			return nil
		}
		return fmt.Errorf("redirect URI %q: http is only allowed for localhost, 127.0.0.1 and [::1]", raw)
	default:
		return fmt.Errorf("redirect URI %q: scheme must be https (or http for localhost)", raw)
	}
}

func isLoopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && (ip.Equal(net.IPv4(127, 0, 0, 1)) || ip.Equal(net.IPv6loopback))
}

// redirectHost returns the host of a redirect URI for display.
func redirectHost(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return u.Host
}

type registerRequest struct {
	RedirectURIs            []string `json:"redirect_uris"`
	ClientName              string   `json:"client_name"`
	TokenEndpointAuthMethod string   `json:"token_endpoint_auth_method"`
	GrantTypes              []string `json:"grant_types"`
	ResponseTypes           []string `json:"response_types"`
	Scope                   string   `json:"scope"`
}

// handleRegister is dynamic client registration (RFC 7591). Registration is
// open; only admin users can authorize a client afterwards.
func (s *Server) handleRegister(w http.ResponseWriter, r *http.Request) {
	var req registerRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxFormBytes))
	if err := dec.Decode(&req); err != nil {
		writeOAuthErr(w, &oauthErr{Code: "invalid_client_metadata", Description: "invalid JSON body"})
		return
	}
	if e := validateRegistration(&req); e != nil {
		writeOAuthErr(w, e)
		return
	}
	c := client{ID: auth.RandomToken(18), Name: req.ClientName, RedirectURIs: req.RedirectURIs, AuthMethod: req.TokenEndpointAuthMethod}
	secret := ""
	if !c.public() {
		secret = auth.RandomToken(32)
		h := s.hash(secret)
		c.SecretHash = &h
	}
	var created time.Time
	err := s.pool.QueryRow(r.Context(), `INSERT INTO oauth_clients (id, secret_hash, name, redirect_uris, token_endpoint_auth_method)
		VALUES ($1, $2, $3, $4, $5) RETURNING created_at`, c.ID, c.SecretHash, c.Name, c.RedirectURIs, c.AuthMethod).Scan(&created)
	if err != nil {
		s.log.Error("oauth: register client", "err", err)
		writeOAuthErr(w, &oauthErr{Status: http.StatusInternalServerError, Code: "server_error"})
		return
	}
	s.log.Info("oauth client registered", "client_id", c.ID, "name", c.Name, "redirect_uris", c.RedirectURIs)
	resp := map[string]any{
		"client_id":                  c.ID,
		"client_id_issued_at":        created.Unix(),
		"client_name":                c.Name,
		"redirect_uris":              c.RedirectURIs,
		"grant_types":                []string{"authorization_code", "refresh_token"},
		"response_types":             []string{"code"},
		"token_endpoint_auth_method": c.AuthMethod,
		"scope":                      ScopeMCP,
	}
	if secret != "" {
		resp["client_secret"] = secret
		resp["client_secret_expires_at"] = 0
	}
	writeJSON(w, http.StatusCreated, resp)
}

func validateRegistration(req *registerRequest) *oauthErr {
	if len(req.RedirectURIs) == 0 {
		return &oauthErr{Code: "invalid_redirect_uri", Description: "redirect_uris is required"}
	}
	if len(req.RedirectURIs) > maxRedirectURIs {
		return &oauthErr{Code: "invalid_redirect_uri", Description: fmt.Sprintf("at most %d redirect_uris allowed", maxRedirectURIs)}
	}
	for _, u := range req.RedirectURIs {
		if err := validateRedirectURI(u); err != nil {
			return &oauthErr{Code: "invalid_redirect_uri", Description: err.Error()}
		}
	}
	req.ClientName = strings.TrimSpace(req.ClientName)
	if utf8.RuneCountInString(req.ClientName) > 200 || strings.IndexFunc(req.ClientName, unicode.IsControl) >= 0 {
		return &oauthErr{Code: "invalid_client_metadata", Description: "client_name must have at most 200 characters and no control characters"}
	}
	switch req.TokenEndpointAuthMethod {
	case "":
		req.TokenEndpointAuthMethod = "none"
	case "none", "client_secret_post", "client_secret_basic":
	default:
		return &oauthErr{Code: "invalid_client_metadata", Description: "token_endpoint_auth_method must be none, client_secret_post or client_secret_basic"}
	}
	for _, g := range req.GrantTypes {
		if g != "authorization_code" && g != "refresh_token" {
			return &oauthErr{Code: "invalid_client_metadata", Description: fmt.Sprintf("unsupported grant type %q", g)}
		}
	}
	for _, rt := range req.ResponseTypes {
		if rt != "code" {
			return &oauthErr{Code: "invalid_client_metadata", Description: fmt.Sprintf("unsupported response type %q", rt)}
		}
	}
	return nil
}
