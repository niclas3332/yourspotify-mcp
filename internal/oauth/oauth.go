// Package oauth is the OAuth 2.1 authorization server for MCP clients
// (ChatGPT, Claude): metadata, dynamic client registration, authorize
// (login with Spotify), token, and the bearer check for /mcp.
//
// Tokens and codes are opaque random strings. Only auth.HashToken(SESSION_KEY,
// value) is stored. One authorization of a client by a user is a grant; all
// tokens belong to a grant, revoking the grant revokes all its tokens.
package oauth

import (
	"context"
	"errors"
	"fmt"
	"html/template"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	mcpauth "github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/oauthex"

	"yourspotify-extended/internal/auth"
	"yourspotify-extended/internal/config"
	"yourspotify-extended/internal/db"
	"yourspotify-extended/internal/httpapi"
)

const (
	codeTTL    = 10 * time.Minute
	accessTTL  = time.Hour
	refreshTTL = 90 * 24 * time.Hour
	consentTTL = 15 * time.Minute

	// ScopeMCP is the only scope: full access to the MCP tools.
	ScopeMCP = "mcp"

	maxRedirectURIs  = 10
	maxFormBytes     = 64 << 10
	lastUsedInterval = time.Minute
)

// Server is the authorization server.
type Server struct {
	cfg  *config.Config
	pool *pgxpool.Pool
	auth *auth.Service
	log  *slog.Logger
	tmpl *template.Template
}

// New creates the authorization server.
func New(cfg *config.Config, pool *pgxpool.Pool, authSvc *auth.Service, log *slog.Logger) *Server {
	return &Server{cfg: cfg, pool: pool, auth: authSvc, log: log, tmpl: template.Must(template.New("pages").Parse(pagesTemplate))}
}

// ResourceURL is the protected resource (RFC 8707 / RFC 9728): BASE_URL + "/mcp".
func (s *Server) ResourceURL() string { return s.cfg.BaseURL + "/mcp" }

// ResourceMetadataURL is the URL of the protected resource metadata of /mcp.
func (s *Server) ResourceMetadataURL() string {
	return s.cfg.BaseURL + "/.well-known/oauth-protected-resource/mcp"
}

func (s *Server) hash(token string) string { return auth.HashToken(s.cfg.SessionKey, token) }

// Register adds /.well-known/* and /oauth/* to the mux.
func (s *Server) Register(mux *http.ServeMux) {
	prm := cors(mcpauth.ProtectedResourceMetadataHandler(&oauthex.ProtectedResourceMetadata{
		Resource:               s.ResourceURL(),
		AuthorizationServers:   []string{s.cfg.BaseURL},
		BearerMethodsSupported: []string{"header"},
		ScopesSupported:        []string{ScopeMCP},
		ResourceName:           "Your Spotify",
	}))
	mux.Handle("/.well-known/oauth-protected-resource", prm)
	mux.Handle("/.well-known/oauth-protected-resource/mcp", prm)

	asm := cors(http.HandlerFunc(s.handleMetadata))
	for _, p := range []string{
		"/.well-known/oauth-authorization-server",
		"/.well-known/oauth-authorization-server/mcp",
		"/.well-known/openid-configuration",
		"/.well-known/openid-configuration/mcp",
		"/mcp/.well-known/openid-configuration",
		"/mcp/.well-known/oauth-authorization-server",
	} {
		mux.Handle(p, asm)
	}

	mux.HandleFunc("GET /oauth/authorize", s.handleAuthorize)
	mux.HandleFunc("POST /oauth/authorize", s.handleConsent)
	mux.Handle("/oauth/token", cors(postOnly(s.handleToken)))
	mux.Handle("/oauth/register", cors(postOnly(s.handleRegister)))
	mux.Handle("/oauth/revoke", cors(postOnly(s.handleRevoke)))
}

// handleMetadata serves the authorization server metadata (RFC 8414).
func (s *Server) handleMetadata(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, OPTIONS")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	b := s.cfg.BaseURL
	authMethods := []string{"none", "client_secret_post", "client_secret_basic"}
	writeJSON(w, http.StatusOK, map[string]any{
		"issuer":                                         b,
		"authorization_endpoint":                         b + "/oauth/authorize",
		"token_endpoint":                                 b + "/oauth/token",
		"registration_endpoint":                          b + "/oauth/register",
		"revocation_endpoint":                            b + "/oauth/revoke",
		"response_types_supported":                       []string{"code"},
		"response_modes_supported":                       []string{"query"},
		"grant_types_supported":                          []string{"authorization_code", "refresh_token"},
		"code_challenge_methods_supported":               []string{"S256"},
		"token_endpoint_auth_methods_supported":          authMethods,
		"revocation_endpoint_auth_methods_supported":     authMethods,
		"scopes_supported":                               []string{ScopeMCP},
		"authorization_response_iss_parameter_supported": true,
	})
}

// cors allows any origin without credentials (browser based MCP clients
// such as MCP Inspector) and answers preflight requests.
func cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Access-Control-Allow-Origin", "*")
		h.Set("Access-Control-Expose-Headers", "WWW-Authenticate, Mcp-Session-Id, Mcp-Protocol-Version")
		if r.Method == http.MethodOptions {
			h.Set("Access-Control-Allow-Methods", "GET, POST, DELETE, OPTIONS")
			if req := r.Header.Get("Access-Control-Request-Headers"); req != "" {
				h.Set("Access-Control-Allow-Headers", req)
			} else {
				h.Set("Access-Control-Allow-Headers", "Authorization, Content-Type, Accept, Mcp-Session-Id, Mcp-Protocol-Version, Last-Event-ID")
			}
			h.Set("Access-Control-Max-Age", "86400")
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func postOnly(h http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", "POST, OPTIONS")
			writeJSON(w, http.StatusMethodNotAllowed, oauthErr{Code: "invalid_request", Description: "POST required"})
			return
		}
		h(w, r)
	})
}

// ---------- bearer check for /mcp ----------

// Protect checks the bearer token of /mcp requests and puts the identity
// (auth.WithIdentity) into the request context. The token info (user id,
// grant id) is also available via the go-sdk (auth.TokenInfoFromContext and
// mcp.RequestExtra.TokenInfo). Only admin users may use the MCP server.
func (s *Server) Protect(next http.Handler) http.Handler {
	bearer := mcpauth.RequireBearerToken(s.verifyToken, &mcpauth.RequireBearerTokenOptions{
		ResourceMetadataURL: s.ResourceMetadataURL(),
		Scopes:              []string{ScopeMCP},
	})
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ti := mcpauth.TokenInfoFromContext(r.Context())
		if ti == nil || ti.UserID == "" {
			http.Error(w, "no token info", http.StatusInternalServerError)
			return
		}
		u, err := db.GetUser(r.Context(), s.pool, ti.UserID)
		if errors.Is(err, db.ErrNotFound) {
			w.Header().Set("WWW-Authenticate", fmt.Sprintf(`Bearer error="invalid_token", resource_metadata=%q`, s.ResourceMetadataURL()))
			http.Error(w, "user no longer exists", http.StatusUnauthorized)
			return
		}
		if err != nil {
			s.log.Error("mcp: load user", "err", err)
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		if !u.Admin {
			http.Error(w, "only admin users can use the MCP server", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r.WithContext(auth.WithIdentity(r.Context(), &auth.Identity{User: u})))
	})
	return cors(bearer(inner))
}

// verifyToken implements the go-sdk TokenVerifier for our opaque access tokens.
func (s *Server) verifyToken(ctx context.Context, token string, _ *http.Request) (*mcpauth.TokenInfo, error) {
	var grantID, userID, scope string
	var exp time.Time
	var lastUsed *time.Time
	err := s.pool.QueryRow(ctx, `SELECT g.id, g.user_id, g.scope, t.expires_at, g.last_used_at
		FROM oauth_tokens t JOIN oauth_grants g ON g.id = t.grant_id
		WHERE t.token_hash = $1 AND t.kind = 'access' AND t.expires_at > now() AND g.revoked_at IS NULL`,
		s.hash(token)).Scan(&grantID, &userID, &scope, &exp, &lastUsed)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("%w: unknown, expired or revoked access token", mcpauth.ErrInvalidToken)
	}
	if err != nil {
		s.log.Error("oauth: verify token", "err", err)
		return nil, errors.New("token check failed")
	}
	if lastUsed == nil || time.Since(*lastUsed) > lastUsedInterval {
		if _, err := s.pool.Exec(ctx, `UPDATE oauth_grants SET last_used_at = now() WHERE id = $1`, grantID); err != nil {
			s.log.Warn("oauth: update last_used_at", "err", err)
		}
	}
	return &mcpauth.TokenInfo{
		Scopes:     strings.Fields(scope),
		Expiration: exp,
		UserID:     userID,
		Extra:      map[string]any{"grant_id": grantID},
	}, nil
}

// ---------- REST API for the settings page ----------

// Connection is an active MCP client authorization, shown in the settings.
type Connection struct {
	ID           string     `json:"id"`
	ClientName   string     `json:"clientName"`
	RedirectHost string     `json:"redirectHost"`
	CreatedAt    time.Time  `json:"createdAt"`
	LastUsedAt   *time.Time `json:"lastUsedAt"`
}

// RegisterAPI adds the REST routes for the settings page (MCP connections).
func (s *Server) RegisterAPI(rt *httpapi.Router) {
	rt.Handle("GET /api/mcp/connections", httpapi.Logged, func(w http.ResponseWriter, r *http.Request) error {
		list, err := s.connections(r.Context(), httpapi.Me(r).User.ID)
		if err != nil {
			return err
		}
		return httpapi.OK(w, list)
	})
	rt.Handle("DELETE /api/mcp/connections/{id}", httpapi.Logged, func(w http.ResponseWriter, r *http.Request) error {
		ok, err := s.revokeGrant(r.Context(), r.PathValue("id"), httpapi.Me(r).User.ID)
		if err != nil {
			return err
		}
		if !ok {
			return httpapi.NotFound("connection not found")
		}
		return httpapi.NoContent(w)
	})
}

// connections returns the active grants of the user, newest first. A grant
// is active when it is not revoked and still has a valid token.
func (s *Server) connections(ctx context.Context, userID string) ([]Connection, error) {
	rows, err := s.pool.Query(ctx, `SELECT g.id, c.name, c.redirect_uris, g.created_at, g.last_used_at
		FROM oauth_grants g JOIN oauth_clients c ON c.id = g.client_id
		WHERE g.user_id = $1 AND g.revoked_at IS NULL
		  AND EXISTS (SELECT 1 FROM oauth_tokens t WHERE t.grant_id = g.id AND t.expires_at > now()
		              AND (t.kind = 'access' OR t.used_at IS NULL))
		ORDER BY g.created_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Connection{}
	for rows.Next() {
		var c Connection
		var uris []string
		if err := rows.Scan(&c.ID, &c.ClientName, &uris, &c.CreatedAt, &c.LastUsedAt); err != nil {
			return nil, err
		}
		if len(uris) > 0 {
			c.RedirectHost = redirectHost(uris[0])
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// revokeGrant revokes a grant of the user and deletes its tokens. userID ""
// means any user. Returns false when there is no such active grant.
func (s *Server) revokeGrant(ctx context.Context, grantID, userID string) (bool, error) {
	var ok bool
	err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE oauth_grants SET revoked_at = now()
			WHERE id = $1 AND ($2 = '' OR user_id = $2) AND revoked_at IS NULL`, grantID, userID)
		if err != nil {
			return err
		}
		ok = tag.RowsAffected() > 0
		_, err = tx.Exec(ctx, `DELETE FROM oauth_tokens WHERE grant_id = $1`, grantID)
		return err
	})
	return ok, err
}

// ---------- cleanup ----------

// Cleanup deletes expired codes and tokens periodically until ctx ends.
func (s *Server) Cleanup(ctx context.Context) {
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		if err := s.cleanupOnce(ctx); err != nil && ctx.Err() == nil {
			s.log.Warn("oauth cleanup", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (s *Server) cleanupOnce(ctx context.Context) error {
	for _, q := range []string{
		`DELETE FROM oauth_codes WHERE expires_at < now()`,
		`DELETE FROM oauth_tokens WHERE expires_at < now()`,
		`DELETE FROM oauth_grants WHERE revoked_at < now() - interval '30 days'`,
	} {
		if _, err := s.pool.Exec(ctx, q); err != nil {
			return err
		}
	}
	return nil
}
