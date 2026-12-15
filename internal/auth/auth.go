// Package auth handles the login with Spotify, web sessions, public share
// tokens and the identity of a request.
package auth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"yourspotify-extended/internal/config"
	"yourspotify-extended/internal/db"
	"yourspotify-extended/internal/metrics"
	"yourspotify-extended/internal/spotify"
)

const (
	// SessionCookie holds the web session token.
	SessionCookie = "ys_session"
	oauthCookie   = "ys_oauth"
	sessionTTL    = 90 * 24 * time.Hour
)

// OriginalScopes are the scopes of tokens migrated from your_spotify.
const OriginalScopes = "user-read-private user-read-email user-read-recently-played user-modify-playback-state playlist-modify-private playlist-modify-public"

// Service bundles login and session handling.
type Service struct {
	cfg     *config.Config
	pool    *pgxpool.Pool
	spotify *spotify.Client
	log     *slog.Logger

	// OnLogin is called after a successful Spotify login (e.g. tracker kick).
	OnLogin func(userID string)
}

// New creates the auth service.
func New(cfg *config.Config, pool *pgxpool.Pool, sp *spotify.Client, log *slog.Logger) *Service {
	return &Service{cfg: cfg, pool: pool, spotify: sp, log: log}
}

// HashToken returns the keyed hash under which a secret token is stored.
// Used for sessions and OAuth tokens.
func HashToken(key, token string) string {
	m := hmac.New(sha256.New, []byte(key))
	m.Write([]byte(token))
	return hex.EncodeToString(m.Sum(nil))
}

// RandomToken returns n random bytes, base64url encoded.
func RandomToken(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

// ---------- identity ----------

// Identity is the user of a request.
type Identity struct {
	User  *db.User
	Guest bool // true: read-only access (public share token or admin view)
	// ViewedBy is the admin who views User's account read-only (?viewAs=).
	ViewedBy *db.User
}

type ctxKey struct{}

// WithIdentity stores the identity in the context.
func WithIdentity(ctx context.Context, id *Identity) context.Context {
	return context.WithValue(ctx, ctxKey{}, id)
}

// FromContext returns the identity of the request or nil.
func FromContext(ctx context.Context) *Identity {
	id, _ := ctx.Value(ctxKey{}).(*Identity)
	return id
}

// Resolve finds the identity of a request. With allowGuest, a public token
// in ?token= is checked first (as in your_spotify), then ?viewAs= (an admin
// views another account read-only), then the session cookie.
// Returns nil when nobody is logged in.
func (s *Service) Resolve(r *http.Request, allowGuest bool) (*Identity, error) {
	ctx := r.Context()
	if allowGuest {
		if target := r.URL.Query().Get("viewAs"); target != "" {
			if id, err := s.resolveViewAs(r, target); id != nil || err != nil {
				return id, err
			}
		}
		if t := r.URL.Query().Get("token"); t != "" {
			u, err := db.GetUserByPublicToken(ctx, s.pool, t)
			if err == nil {
				// The owner itself opening a share link stays a normal user.
				if sid := s.sessionUserID(r); sid == u.ID {
					return &Identity{User: u}, nil
				}
				return &Identity{User: u, Guest: true}, nil
			}
			if !errors.Is(err, db.ErrNotFound) {
				return nil, err
			}
		}
	}
	uid := s.sessionUserID(r)
	if uid == "" {
		return nil, nil
	}
	u, err := db.GetUser(ctx, s.pool, uid)
	if errors.Is(err, db.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &Identity{User: u}, nil
}

// APIKeyPrefix starts every API key (helps to recognize leaked keys).
const APIKeyPrefix = "ysk_"

// NewAPIKey returns a new random API key and the part of it shown in the UI.
func NewAPIKey() (key, shown string) {
	key = APIKeyPrefix + RandomToken(32)
	return key, key[:len(APIKeyPrefix)+8]
}

// ResolveAPIKey finds the user of an "Authorization: Bearer ysk_…" header.
// Returns nil when the header is missing, not an API key or the key is
// unknown or revoked. API keys are only accepted on the routes for other
// programs (/api/ext/v1), never instead of a session.
func (s *Service) ResolveAPIKey(r *http.Request) (*Identity, error) {
	key, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || !strings.HasPrefix(key, APIKeyPrefix) {
		return nil, nil
	}
	uid, err := db.APIKeyOwner(r.Context(), s.pool, HashToken(s.cfg.SessionKey, strings.TrimSpace(key)))
	if errors.Is(err, db.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	u, err := db.GetUser(r.Context(), s.pool, uid)
	if errors.Is(err, db.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &Identity{User: u}, nil
}

// resolveViewAs returns the read-only identity of target when the session
// belongs to an admin. Returns nil (no error) when the view is not allowed or
// target does not exist; the caller then falls back to the normal session.
func (s *Service) resolveViewAs(r *http.Request, target string) (*Identity, error) {
	uid := s.sessionUserID(r)
	if uid == "" || uid == target {
		return nil, nil
	}
	admin, err := db.GetUser(r.Context(), s.pool, uid)
	if errors.Is(err, db.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !admin.Admin {
		return nil, nil
	}
	u, err := db.GetUser(r.Context(), s.pool, target)
	if errors.Is(err, db.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &Identity{User: u, Guest: true, ViewedBy: admin}, nil
}

// sessionUserID returns the user id of a valid session cookie or "".
func (s *Service) sessionUserID(r *http.Request) string {
	c, err := r.Cookie(SessionCookie)
	if err != nil || c.Value == "" {
		return ""
	}
	var uid string
	var lastSeen time.Time
	err = s.pool.QueryRow(r.Context(), `SELECT user_id, last_seen_at FROM sessions
		WHERE token_hash = $1 AND expires_at > now()`, HashToken(s.cfg.SessionKey, c.Value)).Scan(&uid, &lastSeen)
	if err != nil {
		return ""
	}
	if time.Since(lastSeen) > time.Hour {
		_, _ = s.pool.Exec(r.Context(), `UPDATE sessions SET last_seen_at = now() WHERE token_hash = $1`,
			HashToken(s.cfg.SessionKey, c.Value))
	}
	return uid
}

// CreateSession starts a session for the user and sets the cookie.
func (s *Service) CreateSession(ctx context.Context, w http.ResponseWriter, userID string) error {
	token := RandomToken(32)
	_, err := s.pool.Exec(ctx, `INSERT INTO sessions (token_hash, user_id, expires_at) VALUES ($1, $2, $3)`,
		HashToken(s.cfg.SessionKey, token), userID, time.Now().Add(sessionTTL))
	if err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{
		Name: SessionCookie, Value: token, Path: "/", HttpOnly: true, Secure: s.cfg.SecureCookies,
		SameSite: http.SameSiteLaxMode, MaxAge: int(sessionTTL.Seconds()),
	})
	return nil
}

// Logout ends the session of the request and clears the cookie.
func (s *Service) Logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(SessionCookie); err == nil {
		_, _ = s.pool.Exec(r.Context(), `DELETE FROM sessions WHERE token_hash = $1`, HashToken(s.cfg.SessionKey, c.Value))
	}
	http.SetCookie(w, &http.Cookie{Name: SessionCookie, Value: "", Path: "/", HttpOnly: true,
		Secure: s.cfg.SecureCookies, SameSite: http.SameSiteLaxMode, MaxAge: -1})
	w.WriteHeader(http.StatusNoContent)
}

// ---------- login with Spotify ----------

type oauthState struct {
	State string `json:"s"`
	Next  string `json:"n"`
}

// safeNext only allows local paths ("/x", not "//host").
func safeNext(next string) string {
	if next == "" || !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") || strings.HasPrefix(next, "/\\") {
		return "/"
	}
	return next
}

// LoginURL returns the local URL that starts the Spotify login and returns to next.
func LoginURL(next string) string {
	return "/api/oauth/spotify?next=" + url.QueryEscape(safeNext(next))
}

// HandleLogin redirects to Spotify. ?next= is the local path to return to.
func (s *Service) HandleLogin(w http.ResponseWriter, r *http.Request) {
	st := oauthState{State: RandomToken(24), Next: safeNext(r.URL.Query().Get("next"))}
	b, _ := json.Marshal(st)
	http.SetCookie(w, &http.Cookie{
		Name: oauthCookie, Value: base64.RawURLEncoding.EncodeToString(b), Path: "/api/oauth",
		HttpOnly: true, Secure: s.cfg.SecureCookies, SameSite: http.SameSiteLaxMode, MaxAge: 600,
	})
	http.Redirect(w, r, s.spotify.AuthURL(st.State, s.cfg.SpotifyRedirectURI()), http.StatusFound)
}

// HandleCallback finishes the Spotify login: creates or updates the user,
// stores the tokens, starts a session and redirects to "next".
func (s *Service) HandleCallback(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	fail := func(reason string, err error) {
		metrics.Logins.WithLabelValues(reason).Inc()
		if err != nil {
			s.log.Warn("spotify login failed", "reason", reason, "err", err)
		}
		http.Redirect(w, r, "/login?error="+url.QueryEscape(reason), http.StatusFound)
	}
	c, err := r.Cookie(oauthCookie)
	if err != nil {
		fail("state_missing", nil)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: oauthCookie, Value: "", Path: "/api/oauth", MaxAge: -1})
	raw, err := base64.RawURLEncoding.DecodeString(c.Value)
	var st oauthState
	if err != nil || json.Unmarshal(raw, &st) != nil || st.State == "" ||
		!hmac.Equal([]byte(st.State), []byte(r.URL.Query().Get("state"))) {
		fail("state_mismatch", nil)
		return
	}
	if e := r.URL.Query().Get("error"); e != "" {
		fail("spotify_"+e, nil)
		return
	}
	tok, err := s.spotify.Exchange(ctx, r.URL.Query().Get("code"), s.cfg.SpotifyRedirectURI())
	if err != nil {
		fail("exchange", err)
		return
	}
	me, err := s.spotify.MeWithToken(ctx, tok.AccessToken)
	if err != nil {
		fail("me", err)
		return
	}
	scopes := tok.Scope
	if scopes == "" {
		scopes = strings.Join(spotify.Scopes, " ")
	}
	var userID string
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		// Serialize first-user/registration checks.
		if _, err := tx.Exec(ctx, `LOCK TABLE users IN SHARE ROW EXCLUSIVE MODE`); err != nil {
			return err
		}
		u, err := db.GetUserBySpotifyID(ctx, tx, me.ID)
		switch {
		case err == nil:
			userID = u.ID
			return db.UpdateSpotifyTokens(ctx, tx, u.ID, tok.AccessToken, tok.RefreshToken, tok.ExpiresAt, scopes)
		case !errors.Is(err, db.ErrNotFound):
			return err
		}
		prefs, err := db.GetGlobalPreferences(ctx, tx)
		if err != nil {
			return err
		}
		n, err := db.CountUsers(ctx, tx)
		if err != nil {
			return err
		}
		if !prefs.AllowRegistrations && n > 0 {
			return errRegistrationsDisabled
		}
		name := me.DisplayName
		if name == "" {
			name = me.ID
		}
		last := time.Now().Add(-24 * time.Hour)
		nu := &db.User{
			ID: db.NewID(), SpotifyID: me.ID, Username: name, Admin: n == 0,
			Settings: db.DefaultSettings(), AccessToken: tok.AccessToken, RefreshToken: tok.RefreshToken,
			TokenExpiresAt: &tok.ExpiresAt, Scopes: scopes, LastTimestamp: &last,
		}
		userID = nu.ID
		return db.InsertUser(ctx, tx, nu)
	})
	if errors.Is(err, errRegistrationsDisabled) {
		metrics.Logins.WithLabelValues("registrations_disabled").Inc()
		http.Redirect(w, r, "/registrations-disabled", http.StatusFound)
		return
	}
	if err != nil {
		fail("database", err)
		return
	}
	if err := s.CreateSession(ctx, w, userID); err != nil {
		fail("session", err)
		return
	}
	metrics.Logins.WithLabelValues("ok").Inc()
	if s.OnLogin != nil {
		s.OnLogin(userID)
	}
	http.Redirect(w, r, safeNext(st.Next), http.StatusFound)
}

var errRegistrationsDisabled = errors.New("registrations disabled")

// ---------- token store for the Spotify client ----------

// TokenStore stores Spotify tokens in the users table.
type TokenStore struct {
	Pool *pgxpool.Pool
	Log  *slog.Logger
}

// LoadToken implements spotify.TokenStore.
func (t *TokenStore) LoadToken(ctx context.Context, userID string) (string, string, time.Time, error) {
	var access, refresh string
	var exp *time.Time
	err := t.Pool.QueryRow(ctx, `SELECT coalesce(access_token, ''), coalesce(refresh_token, ''), token_expires_at
		FROM users WHERE id = $1`, userID).Scan(&access, &refresh, &exp)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", time.Time{}, db.ErrNotFound
	}
	var e time.Time
	if exp != nil {
		e = *exp
	}
	return access, refresh, e, err
}

// SaveToken implements spotify.TokenStore.
func (t *TokenStore) SaveToken(ctx context.Context, userID string, tok spotify.Token) error {
	return db.UpdateSpotifyTokens(ctx, t.Pool, userID, tok.AccessToken, tok.RefreshToken, tok.ExpiresAt, tok.Scope)
}

// TokenRevoked implements spotify.TokenStore.
func (t *TokenStore) TokenRevoked(ctx context.Context, userID string) error {
	t.Log.Warn("spotify refresh token revoked, user must log in again", "user", userID)
	return db.ClearSpotifyTokens(ctx, t.Pool, userID)
}
