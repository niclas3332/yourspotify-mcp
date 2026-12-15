package oauth

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"yourspotify-extended/internal/auth"
	"yourspotify-extended/internal/db"
	"yourspotify-extended/internal/metrics"
)

const (
	accessPrefix  = "ysa_"
	refreshPrefix = "ysr_"
)

type tokenResponse struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
	RefreshToken string `json:"refresh_token"`
	Scope        string `json:"scope"`
}

// authenticateClient reads the client credentials (client_secret_basic or
// form fields) and checks the secret of confidential clients.
func (s *Server) authenticateClient(ctx context.Context, r *http.Request) (*client, *oauthErr, error) {
	id, secret, basic := r.BasicAuth()
	if basic {
		var err1, err2 error
		id, err1 = url.QueryUnescape(id)
		secret, err2 = url.QueryUnescape(secret)
		if err1 != nil || err2 != nil {
			return nil, &oauthErr{Status: http.StatusUnauthorized, Code: "invalid_client", Description: "malformed basic credentials"}, nil
		}
	} else {
		id, secret = r.PostForm.Get("client_id"), r.PostForm.Get("client_secret")
	}
	if id == "" {
		return nil, &oauthErr{Status: http.StatusUnauthorized, Code: "invalid_client", Description: "client_id is required"}, nil
	}
	c, err := s.getClient(ctx, id)
	if errors.Is(err, db.ErrNotFound) {
		return nil, &oauthErr{Status: http.StatusUnauthorized, Code: "invalid_client", Description: "unknown client"}, nil
	}
	if err != nil {
		return nil, nil, err
	}
	if !c.public() {
		if secret == "" || c.SecretHash == nil || subtle.ConstantTimeCompare([]byte(s.hash(secret)), []byte(*c.SecretHash)) != 1 {
			return nil, &oauthErr{Status: http.StatusUnauthorized, Code: "invalid_client", Description: "client authentication failed"}, nil
		}
	}
	return c, nil, nil
}

// handleToken is the token endpoint (authorization_code and refresh_token).
func (s *Server) handleToken(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxFormBytes)
	if err := r.ParseForm(); err != nil {
		writeOAuthErr(w, &oauthErr{Code: "invalid_request", Description: "form-encoded body expected"})
		return
	}
	grantType := r.PostForm.Get("grant_type")
	if grantType != "authorization_code" && grantType != "refresh_token" {
		writeOAuthErr(w, &oauthErr{Code: "unsupported_grant_type", Description: "grant_type must be authorization_code or refresh_token"})
		return
	}
	ctx := r.Context()
	c, oe, err := s.authenticateClient(ctx, r)
	if err == nil && oe == nil {
		var resp *tokenResponse
		if grantType == "authorization_code" {
			resp, oe, err = s.exchangeCode(ctx, c, r.PostForm)
		} else {
			resp, oe, err = s.refresh(ctx, c, r.PostForm)
		}
		if err == nil && oe == nil {
			metrics.OAuthTokens.WithLabelValues(grantType).Inc()
			writeJSON(w, http.StatusOK, resp)
			return
		}
	}
	if err != nil {
		s.log.Error("oauth token", "grant_type", grantType, "err", err)
		writeOAuthErr(w, &oauthErr{Status: http.StatusInternalServerError, Code: "server_error"})
		return
	}
	if oe.Code == "invalid_client" {
		if _, _, basic := r.BasicAuth(); basic {
			w.Header().Set("WWW-Authenticate", `Basic realm="oauth"`)
		}
	}
	s.log.Info("oauth token rejected", "grant_type", grantType, "error", oe.Code, "description", oe.Description)
	writeOAuthErr(w, oe)
}

// grantIDForCode derives the grant id from the code hash, so a reused code
// can revoke the grant that was created with it (oauth_codes has no grant
// reference).
func (s *Server) grantIDForCode(codeHash string) string {
	return auth.HashToken(s.cfg.SessionKey, "grant:"+codeHash)[:24]
}

// verifyPKCE checks S256: BASE64URL(SHA256(verifier)) == challenge.
func verifyPKCE(verifier, challenge string) bool {
	if len(verifier) < 43 || len(verifier) > 128 {
		return false
	}
	for _, ch := range verifier {
		if !(ch >= 'A' && ch <= 'Z' || ch >= 'a' && ch <= 'z' || ch >= '0' && ch <= '9' || strings.ContainsRune("-._~", ch)) {
			return false
		}
	}
	sum := sha256.Sum256([]byte(verifier))
	return subtle.ConstantTimeCompare([]byte(base64.RawURLEncoding.EncodeToString(sum[:])), []byte(challenge)) == 1
}

func (s *Server) exchangeCode(ctx context.Context, c *client, form url.Values) (*tokenResponse, *oauthErr, error) {
	code := form.Get("code")
	if code == "" {
		return nil, &oauthErr{Code: "invalid_request", Description: "code is required"}, nil
	}
	codeHash := s.hash(code)
	var resp *tokenResponse
	var oe *oauthErr
	err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		var clientID, userID, redirectURI, challenge, scope, resource string
		var expires time.Time
		var used *time.Time
		err := tx.QueryRow(ctx, `SELECT client_id, user_id, redirect_uri, code_challenge, scope, resource, expires_at, used_at
			FROM oauth_codes WHERE code_hash = $1 FOR UPDATE`, codeHash).
			Scan(&clientID, &userID, &redirectURI, &challenge, &scope, &resource, &expires, &used)
		if errors.Is(err, pgx.ErrNoRows) {
			oe = &oauthErr{Code: "invalid_grant", Description: "unknown authorization code"}
			return nil
		}
		if err != nil {
			return err
		}
		grantID := s.grantIDForCode(codeHash)
		switch {
		case used != nil:
			// Code replay: revoke everything that was issued with this code.
			if _, err := tx.Exec(ctx, `UPDATE oauth_grants SET revoked_at = now() WHERE id = $1 AND revoked_at IS NULL`, grantID); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `DELETE FROM oauth_tokens WHERE grant_id = $1`, grantID); err != nil {
				return err
			}
			s.log.Warn("oauth: authorization code reused, grant revoked", "client_id", clientID, "grant", grantID)
			oe = &oauthErr{Code: "invalid_grant", Description: "authorization code already used"}
			return nil
		case time.Now().After(expires):
			oe = &oauthErr{Code: "invalid_grant", Description: "authorization code expired"}
			return nil
		case clientID != c.ID:
			oe = &oauthErr{Code: "invalid_grant", Description: "authorization code was issued to another client"}
			return nil
		case form.Get("redirect_uri") != "" && form.Get("redirect_uri") != redirectURI:
			oe = &oauthErr{Code: "invalid_grant", Description: "redirect_uri does not match"}
			return nil
		case form.Get("redirect_uri") == "" && len(c.RedirectURIs) != 1:
			oe = &oauthErr{Code: "invalid_request", Description: "redirect_uri is required"}
			return nil
		case !verifyPKCE(form.Get("code_verifier"), challenge):
			oe = &oauthErr{Code: "invalid_grant", Description: "PKCE verification failed"}
			return nil
		case form.Get("resource") != "" && !sameResource(form.Get("resource"), s.ResourceURL()):
			oe = &oauthErr{Code: "invalid_target", Description: "unknown resource"}
			return nil
		}
		if _, err := tx.Exec(ctx, `UPDATE oauth_codes SET used_at = now() WHERE code_hash = $1`, codeHash); err != nil {
			return err
		}
		if resource == "" {
			resource = s.ResourceURL()
		}
		if _, err := tx.Exec(ctx, `INSERT INTO oauth_grants (id, client_id, user_id, scope, resource) VALUES ($1, $2, $3, $4, $5)`,
			grantID, c.ID, userID, scope, resource); err != nil {
			return err
		}
		resp, err = s.issueTokens(ctx, tx, grantID, scope)
		return err
	})
	if err != nil {
		return nil, nil, err
	}
	return resp, oe, nil
}

func (s *Server) refresh(ctx context.Context, c *client, form url.Values) (*tokenResponse, *oauthErr, error) {
	token := form.Get("refresh_token")
	if token == "" {
		return nil, &oauthErr{Code: "invalid_request", Description: "refresh_token is required"}, nil
	}
	tokenHash := s.hash(token)
	var resp *tokenResponse
	var oe *oauthErr
	err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		var grantID, clientID, scope string
		var expires time.Time
		var used, revoked *time.Time
		err := tx.QueryRow(ctx, `SELECT t.grant_id, t.expires_at, t.used_at, g.client_id, g.scope, g.revoked_at
			FROM oauth_tokens t JOIN oauth_grants g ON g.id = t.grant_id
			WHERE t.token_hash = $1 AND t.kind = 'refresh' FOR UPDATE OF t, g`, tokenHash).
			Scan(&grantID, &expires, &used, &clientID, &scope, &revoked)
		if errors.Is(err, pgx.ErrNoRows) {
			oe = &oauthErr{Code: "invalid_grant", Description: "unknown refresh token"}
			return nil
		}
		if err != nil {
			return err
		}
		switch {
		case revoked != nil:
			oe = &oauthErr{Code: "invalid_grant", Description: "authorization was revoked"}
			return nil
		case clientID != c.ID:
			oe = &oauthErr{Code: "invalid_grant", Description: "refresh token was issued to another client"}
			return nil
		case used != nil:
			// Refresh token replay (RFC 9700 4.14.2): revoke the whole grant.
			if _, err := tx.Exec(ctx, `UPDATE oauth_grants SET revoked_at = now() WHERE id = $1`, grantID); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `DELETE FROM oauth_tokens WHERE grant_id = $1`, grantID); err != nil {
				return err
			}
			s.log.Warn("oauth: refresh token reused, grant revoked", "client_id", clientID, "grant", grantID)
			oe = &oauthErr{Code: "invalid_grant", Description: "refresh token already used, authorization revoked"}
			return nil
		case time.Now().After(expires):
			oe = &oauthErr{Code: "invalid_grant", Description: "refresh token expired"}
			return nil
		}
		if sc := form.Get("scope"); sc != "" {
			for _, x := range strings.Fields(sc) {
				if !strings.Contains(" "+scope+" ", " "+x+" ") {
					oe = &oauthErr{Code: "invalid_scope", Description: "scope exceeds the original grant"}
					return nil
				}
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE oauth_tokens SET used_at = now() WHERE token_hash = $1`, tokenHash); err != nil {
			return err
		}
		resp, err = s.issueTokens(ctx, tx, grantID, scope)
		return err
	})
	if err != nil {
		return nil, nil, err
	}
	return resp, oe, nil
}

// issueTokens creates a new access and refresh token for the grant.
func (s *Server) issueTokens(ctx context.Context, tx pgx.Tx, grantID, scope string) (*tokenResponse, error) {
	access := accessPrefix + auth.RandomToken(32)
	refresh := refreshPrefix + auth.RandomToken(32)
	now := time.Now()
	_, err := tx.Exec(ctx, `INSERT INTO oauth_tokens (token_hash, grant_id, kind, expires_at)
		VALUES ($1, $2, 'access', $3), ($4, $2, 'refresh', $5)`,
		s.hash(access), grantID, now.Add(accessTTL), s.hash(refresh), now.Add(refreshTTL))
	if err != nil {
		return nil, err
	}
	return &tokenResponse{AccessToken: access, TokenType: "Bearer", ExpiresIn: int(accessTTL.Seconds()), RefreshToken: refresh, Scope: scope}, nil
}

// handleRevoke is token revocation (RFC 7009). Revoking a refresh token
// revokes the whole grant; revoking an access token deletes only that token.
// Unknown tokens are answered with 200.
func (s *Server) handleRevoke(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxFormBytes)
	if err := r.ParseForm(); err != nil {
		writeOAuthErr(w, &oauthErr{Code: "invalid_request", Description: "form-encoded body expected"})
		return
	}
	token := r.PostForm.Get("token")
	if token == "" {
		writeOAuthErr(w, &oauthErr{Code: "invalid_request", Description: "token is required"})
		return
	}
	ctx := r.Context()
	// Client credentials are optional: holding the token is enough to revoke
	// it. When given, they must be valid and match the token's client.
	var c *client
	if _, _, basic := r.BasicAuth(); basic || r.PostForm.Get("client_id") != "" {
		var oe *oauthErr
		var err error
		c, oe, err = s.authenticateClient(ctx, r)
		if err != nil {
			s.log.Error("oauth revoke", "err", err)
			writeOAuthErr(w, &oauthErr{Status: http.StatusInternalServerError, Code: "server_error"})
			return
		}
		if oe != nil {
			writeOAuthErr(w, oe)
			return
		}
	}
	var grantID, kind, clientID string
	err := s.pool.QueryRow(ctx, `SELECT t.grant_id, t.kind, g.client_id FROM oauth_tokens t
		JOIN oauth_grants g ON g.id = t.grant_id WHERE t.token_hash = $1`, s.hash(token)).Scan(&grantID, &kind, &clientID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && c != nil && c.ID != clientID) {
		w.WriteHeader(http.StatusOK)
		return
	}
	if err == nil {
		if kind == "refresh" {
			_, err = s.revokeGrant(ctx, grantID, "")
		} else {
			_, err = s.pool.Exec(ctx, `DELETE FROM oauth_tokens WHERE token_hash = $1`, s.hash(token))
		}
	}
	if err != nil {
		s.log.Error("oauth revoke", "err", err)
		writeOAuthErr(w, &oauthErr{Status: http.StatusInternalServerError, Code: "server_error"})
		return
	}
	w.WriteHeader(http.StatusOK)
}
