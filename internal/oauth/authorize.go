package oauth

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"yourspotify-extended/internal/auth"
	"yourspotify-extended/internal/db"
	"yourspotify-extended/internal/httpapi"
)

// authzRequest are the parameters of /oauth/authorize.
type authzRequest struct {
	ResponseType        string
	ClientID            string
	RedirectURI         string
	CodeChallenge       string
	CodeChallengeMethod string
	State               string
	Scope               string
	Resource            string

	client *client
}

func parseAuthz(v url.Values) authzRequest {
	return authzRequest{
		ResponseType:        v.Get("response_type"),
		ClientID:            v.Get("client_id"),
		RedirectURI:         v.Get("redirect_uri"),
		CodeChallenge:       v.Get("code_challenge"),
		CodeChallengeMethod: v.Get("code_challenge_method"),
		State:               v.Get("state"),
		Scope:               v.Get("scope"),
		Resource:            v.Get("resource"),
	}
}

func (a *authzRequest) values() url.Values {
	v := url.Values{}
	set := func(k, val string) {
		if val != "" {
			v.Set(k, val)
		}
	}
	set("response_type", a.ResponseType)
	set("client_id", a.ClientID)
	set("redirect_uri", a.RedirectURI)
	set("code_challenge", a.CodeChallenge)
	set("code_challenge_method", a.CodeChallengeMethod)
	set("state", a.State)
	set("scope", a.Scope)
	set("resource", a.Resource)
	return v
}

// authzError is a failed authorization request. Before the redirect URI is
// validated it is shown as HTML page (page = true, text message), afterwards
// it is sent to the client's redirect URI (code, description).
type authzError struct {
	page        bool
	status      int
	message     text
	code        string
	description string
}

// sameResource compares resource indicators, ignoring a trailing slash.
func sameResource(a, b string) bool {
	return strings.TrimRight(a, "/") == strings.TrimRight(b, "/")
}

// check validates the request and loads the client.
func (s *Server) check(ctx context.Context, a *authzRequest) (*authzError, error) {
	if a.ClientID == "" {
		return &authzError{page: true, status: http.StatusBadRequest,
			message: text{"Der Parameter client_id fehlt.", "The parameter client_id is missing."}}, nil
	}
	c, err := s.getClient(ctx, a.ClientID)
	if errors.Is(err, db.ErrNotFound) {
		return &authzError{page: true, status: http.StatusBadRequest,
			message: text{"Unbekannter Client. Bitte die Verbindung im MCP-Client neu einrichten.", "Unknown client. Please set up the connection in the MCP client again."}}, nil
	}
	if err != nil {
		return nil, err
	}
	a.client = c
	if a.RedirectURI == "" && len(c.RedirectURIs) == 1 {
		a.RedirectURI = c.RedirectURIs[0]
	}
	if !c.hasRedirectURI(a.RedirectURI) {
		return &authzError{page: true, status: http.StatusBadRequest,
			message: text{"Die redirect_uri ist für diesen Client nicht registriert.", "The redirect_uri is not registered for this client."}}, nil
	}
	if a.ResponseType != "code" {
		return &authzError{code: "unsupported_response_type", description: "response_type must be code"}, nil
	}
	if a.CodeChallenge == "" || a.CodeChallengeMethod != "S256" {
		return &authzError{code: "invalid_request", description: "PKCE with code_challenge_method=S256 is required"}, nil
	}
	if len(a.CodeChallenge) < 43 || len(a.CodeChallenge) > 128 {
		return &authzError{code: "invalid_request", description: "invalid code_challenge"}, nil
	}
	if a.Resource != "" && !sameResource(a.Resource, s.ResourceURL()) {
		return &authzError{code: "invalid_target", description: "unknown resource, expected " + s.ResourceURL()}, nil
	}
	return nil, nil
}

// fail shows the error page or redirects with the error.
func (s *Server) fail(w http.ResponseWriter, r *http.Request, a *authzRequest, e *authzError, status int) {
	if e.page {
		s.page(w, r, e.status, txtNoConnection, e.message)
		return
	}
	s.redirect(w, r, a, url.Values{"error": {e.code}, "error_description": {e.description}}, status)
}

// redirect sends the user back to the client's redirect URI with params,
// state and iss (RFC 9207).
func (s *Server) redirect(w http.ResponseWriter, r *http.Request, a *authzRequest, params url.Values, status int) {
	u, err := url.Parse(a.RedirectURI)
	if err != nil {
		s.page(w, r, http.StatusBadRequest, txtNoConnection, text{"Ungültige redirect_uri.", "Invalid redirect_uri."})
		return
	}
	q := u.Query()
	for k, v := range params {
		q[k] = v
	}
	if a.State != "" {
		q.Set("state", a.State)
	}
	q.Set("iss", s.cfg.BaseURL)
	u.RawQuery = q.Encode()
	http.Redirect(w, r, u.String(), status)
}

// handleAuthorize starts the authorization: login (Spotify), admin check,
// consent page.
func (s *Server) handleAuthorize(w http.ResponseWriter, r *http.Request) {
	a := parseAuthz(r.URL.Query())
	e, err := s.check(r.Context(), &a)
	if err != nil {
		s.log.Error("oauth authorize", "err", err)
		s.page(w, r, http.StatusInternalServerError, txtError, txtInternal)
		return
	}
	if e != nil {
		s.fail(w, r, &a, e, http.StatusFound)
		return
	}
	id, err := s.auth.Resolve(r, false)
	if err != nil {
		s.log.Error("oauth authorize: resolve session", "err", err)
		s.page(w, r, http.StatusInternalServerError, txtError, txtInternal)
		return
	}
	if id == nil {
		http.Redirect(w, r, auth.LoginURL(r.URL.RequestURI()), http.StatusFound)
		return
	}
	if !id.User.Admin {
		s.page(w, r, http.StatusForbidden, txtForbidden, txtAdminsOnly)
		return
	}
	cookie, _ := r.Cookie(auth.SessionCookie)
	lang := httpapi.Lang(r)
	name := a.client.Name
	if name == "" {
		name = text{"Unbenannter Client", "Unnamed client"}.in(lang)
	}
	s.render(w, http.StatusOK, "consent", map[string]any{
		"Lang":         lang,
		"Title":        consentTexts[lang].Title,
		"T":            consentTexts[lang],
		"ClientName":   name,
		"RedirectHost": redirectHost(a.RedirectURI),
		"UserName":     id.User.Username,
		"Fields":       a.values(),
		"CSRF":         s.csrfToken(cookie.Value, &a, time.Now().Add(consentTTL).Unix(), auth.RandomToken(16)),
	})
}

// handleConsent is the form POST of the consent page.
func (s *Server) handleConsent(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxFormBytes)
	if err := r.ParseForm(); err != nil {
		s.page(w, r, http.StatusBadRequest, text{"Ungültige Anfrage", "Invalid request"},
			text{"Das Formular konnte nicht gelesen werden.", "The form could not be read."})
		return
	}
	a := parseAuthz(r.PostForm)
	e, err := s.check(r.Context(), &a)
	if err != nil {
		s.log.Error("oauth consent", "err", err)
		s.page(w, r, http.StatusInternalServerError, txtError, txtInternal)
		return
	}
	if e != nil {
		s.fail(w, r, &a, e, http.StatusSeeOther)
		return
	}
	id, err := s.auth.Resolve(r, false)
	if err != nil {
		s.log.Error("oauth consent: resolve session", "err", err)
		s.page(w, r, http.StatusInternalServerError, txtError, txtInternal)
		return
	}
	if id == nil {
		http.Redirect(w, r, auth.LoginURL("/oauth/authorize?"+a.values().Encode()), http.StatusSeeOther)
		return
	}
	if !id.User.Admin {
		s.page(w, r, http.StatusForbidden, txtForbidden, txtAdminsOnly)
		return
	}
	cookie, err := r.Cookie(auth.SessionCookie)
	if err != nil || !s.checkCSRF(cookie.Value, &a, r.PostForm.Get("csrf")) {
		s.page(w, r, http.StatusBadRequest, text{"Anfrage abgelaufen", "Request expired"},
			text{"Die Bestätigung ist abgelaufen oder ungültig. Bitte die Verbindung im MCP-Client erneut starten.",
				"The confirmation has expired or is invalid. Please start the connection in the MCP client again."})
		return
	}
	if r.PostForm.Get("action") != "allow" {
		s.log.Info("oauth consent denied", "client_id", a.ClientID, "user", id.User.ID)
		s.redirect(w, r, &a, url.Values{"error": {"access_denied"}, "error_description": {"the user denied the request"}}, http.StatusSeeOther)
		return
	}
	code := auth.RandomToken(32)
	_, err = s.pool.Exec(r.Context(), `INSERT INTO oauth_codes (code_hash, client_id, user_id, redirect_uri,
		code_challenge, scope, resource, expires_at) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		s.hash(code), a.ClientID, id.User.ID, a.RedirectURI, a.CodeChallenge, ScopeMCP, a.Resource, time.Now().Add(codeTTL))
	if err != nil {
		s.log.Error("oauth consent: store code", "err", err)
		s.redirect(w, r, &a, url.Values{"error": {"server_error"}}, http.StatusSeeOther)
		return
	}
	s.log.Info("oauth consent granted", "client_id", a.ClientID, "user", id.User.ID)
	s.redirect(w, r, &a, url.Values{"code": {code}}, http.StatusSeeOther)
}

// csrfToken binds the consent form to the session cookie and the request:
// nonce.expiry.HMAC(session, nonce, expiry, client, redirect URI, challenge, resource).
func (s *Server) csrfToken(session string, a *authzRequest, exp int64, nonce string) string {
	e := strconv.FormatInt(exp, 10)
	return nonce + "." + e + "." + s.csrfMAC(session, a, e, nonce)
}

func (s *Server) csrfMAC(session string, a *authzRequest, exp, nonce string) string {
	m := hmac.New(sha256.New, []byte(s.cfg.SessionKey))
	for _, p := range []string{"oauth-consent", session, nonce, exp, a.ClientID, a.RedirectURI, a.CodeChallenge, a.Resource, a.State} {
		m.Write([]byte(p))
		m.Write([]byte{0})
	}
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

func (s *Server) checkCSRF(session string, a *authzRequest, token string) bool {
	parts := strings.Split(token, ".")
	if len(parts) != 3 || session == "" {
		return false
	}
	exp, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil || time.Now().Unix() > exp {
		return false
	}
	want := s.csrfMAC(session, a, parts[1], parts[0])
	return hmac.Equal([]byte(want), []byte(parts[2]))
}

// ---------- HTML ----------

// text is a user-visible text in German and English.
type text struct{ de, en string }

// in returns the text in lang ("de" or "en", see httpapi.Lang).
func (t text) in(lang string) string {
	if lang == "de" {
		return t.de
	}
	return t.en
}

var (
	txtNoConnection = text{"Verbindung nicht möglich", "Connection not possible"}
	txtError        = text{"Fehler", "Error"}
	txtInternal     = text{"Interner Fehler, bitte später erneut versuchen.", "Internal error, please try again later."}
	txtForbidden    = text{"Keine Berechtigung", "No permission"}
	txtAdminsOnly   = text{"Nur Admins können MCP-Clients verbinden.", "Only admins can connect MCP clients."}
)

// consentText are the texts of the consent page.
type consentText struct {
	Title, Wants, Redirect, SignedInAs, MayDo string
	Abilities                                 []string
	Revoke, Deny, Allow                       string
}

var consentTexts = map[string]consentText{
	"de": {
		Title:      "MCP-Client verbinden",
		Wants:      "möchte auf dein Your-Spotify-Konto zugreifen.",
		Redirect:   "Weiterleitung",
		SignedInAs: "Angemeldet als",
		MayDo:      "Der Client darf dann:",
		Abilities:  []string{"deine Hörstatistiken lesen,", "Playlists und Lieblingssongs lesen und ändern,", "die Wiedergabe steuern."},
		Revoke:     "Du kannst den Zugriff jederzeit in den Einstellungen widerrufen.",
		Deny:       "Ablehnen",
		Allow:      "Erlauben",
	},
	"en": {
		Title:      "Connect MCP client",
		Wants:      "wants to access your Your Spotify account.",
		Redirect:   "Redirect",
		SignedInAs: "Signed in as",
		MayDo:      "The client can then:",
		Abilities:  []string{"read your listening statistics,", "read and change playlists and liked songs,", "control playback."},
		Revoke:     "You can revoke access at any time in the settings.",
		Deny:       "Deny",
		Allow:      "Allow",
	},
}

// page shows a message page in the language of the request.
func (s *Server) page(w http.ResponseWriter, r *http.Request, status int, title, message text) {
	lang := httpapi.Lang(r)
	s.render(w, status, "message", map[string]any{"Lang": lang, "Title": title.in(lang), "Message": message.in(lang)})
}

func (s *Server) render(w http.ResponseWriter, status int, name string, data map[string]any) {
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'")
	h.Set("X-Frame-Options", "DENY")
	w.WriteHeader(status)
	if err := s.tmpl.ExecuteTemplate(w, name, data); err != nil {
		s.log.Error("oauth: render page", "template", name, "err", err)
	}
}

const pagesTemplate = `{{define "head"}}<!DOCTYPE html>
<html lang="{{.Lang}}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="referrer" content="no-referrer">
<title>{{.Title}} · Your Spotify</title>
<style>
:root { color-scheme: light dark; --bg: #f4f5f7; --card: #fff; --text: #16181d; --muted: #5f6672; --border: #e1e4e8; --accent: #1db954; --accent-text: #fff; }
@media (prefers-color-scheme: dark) { :root { --bg: #0f1115; --card: #181b21; --text: #eceef2; --muted: #9aa1ad; --border: #2a2f38; } }
* { box-sizing: border-box; }
body { margin: 0; min-height: 100vh; display: flex; align-items: center; justify-content: center; padding: 24px;
  background: var(--bg); color: var(--text); font: 15px/1.5 system-ui, -apple-system, "Segoe UI", Roboto, sans-serif; }
.card { width: 100%; max-width: 440px; background: var(--card); border: 1px solid var(--border); border-radius: 14px; padding: 28px; }
.brand { display: flex; align-items: center; gap: 10px; color: var(--muted); font-size: 13px; margin-bottom: 18px; }
.dot { width: 10px; height: 10px; border-radius: 50%; background: var(--accent); }
h1 { font-size: 20px; margin: 0 0 12px; }
p { margin: 0 0 12px; color: var(--muted); }
strong { color: var(--text); }
dl { margin: 16px 0; padding: 14px 16px; border: 1px solid var(--border); border-radius: 10px; display: grid; grid-template-columns: auto 1fr; gap: 6px 14px; }
dt { color: var(--muted); }
dd { margin: 0; word-break: break-all; }
ul { margin: 0 0 16px; padding-left: 20px; color: var(--muted); }
.actions { display: flex; gap: 10px; margin-top: 20px; }
button { flex: 1; padding: 11px 14px; border-radius: 10px; font: inherit; font-weight: 600; cursor: pointer; border: 1px solid var(--border); background: transparent; color: var(--text); }
button.primary { background: var(--accent); border-color: var(--accent); color: var(--accent-text); }
button:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }
</style>
</head>
<body>
<main class="card">
<div class="brand"><span class="dot"></span>Your Spotify</div>
{{end}}
{{define "foot"}}</main>
</body>
</html>
{{end}}
{{define "message"}}{{template "head" .}}
<h1>{{.Title}}</h1>
<p>{{.Message}}</p>
{{template "foot"}}{{end}}
{{define "consent"}}{{template "head" .}}
<h1>{{.Title}}</h1>
<p><strong>{{.ClientName}}</strong> {{.T.Wants}}</p>
<dl>
<dt>Client</dt><dd>{{.ClientName}}</dd>
<dt>{{.T.Redirect}}</dt><dd>{{.RedirectHost}}</dd>
<dt>{{.T.SignedInAs}}</dt><dd>{{.UserName}}</dd>
</dl>
<p>{{.T.MayDo}}</p>
<ul>
{{range .T.Abilities}}<li>{{.}}</li>
{{end}}</ul>
<p>{{.T.Revoke}}</p>
<form method="post" action="/oauth/authorize">
{{range $k, $v := .Fields}}<input type="hidden" name="{{$k}}" value="{{index $v 0}}">
{{end}}<input type="hidden" name="csrf" value="{{.CSRF}}">
<div class="actions">
<button type="submit" name="action" value="deny">{{.T.Deny}}</button>
<button type="submit" name="action" value="allow" class="primary">{{.T.Allow}}</button>
</div>
</form>
{{template "foot"}}{{end}}`
