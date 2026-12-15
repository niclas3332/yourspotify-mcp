// Package httpapi is the REST API for the web UI. Routes and answers follow
// your_spotify (docs/your_spotify-inventar.md), mounted under /api.
package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"yourspotify-extended/internal/auth"
	"yourspotify-extended/internal/db"
	"yourspotify-extended/internal/metrics"
)

// Access says who may call a route.
type Access int

const (
	Public        Access = iota // everybody
	Optional                    // identity resolved if present (guest allowed), may be nil
	LoggedOrGuest               // session or public token (?token=)
	Logged                      // session only
	Admin                       // session of an admin
	Affinity                    // session + global preference allowAffinity
	APIKey                      // API key (Authorization: Bearer ysk_…), only for /api/ext/v1
)

// HandlerFunc is a route handler. A returned *Error is sent as JSON; any
// other error becomes 500 and is logged.
type HandlerFunc func(w http.ResponseWriter, r *http.Request) error

// Error is an API error, sent as {"code": ..., "message": ...}.
type Error struct {
	Status  int    `json:"-"`
	Code    string `json:"code"`
	Message string `json:"message,omitempty"`
}

func (e *Error) Error() string { return fmt.Sprintf("%d %s: %s", e.Status, e.Code, e.Message) }

// Errorf builds an API error.
func Errorf(status int, code, format string, args ...any) *Error {
	return &Error{Status: status, Code: code, Message: fmt.Sprintf(format, args...)}
}

// BadRequest is a 400 with code MALFORMED.
func BadRequest(format string, args ...any) *Error {
	return Errorf(http.StatusBadRequest, "MALFORMED", format, args...)
}

// NotFound is a 404.
func NotFound(format string, args ...any) *Error {
	return Errorf(http.StatusNotFound, "NOT_FOUND", format, args...)
}

// Router wraps http.ServeMux with access control, error handling and metrics.
type Router struct {
	Mux  *http.ServeMux
	Auth *auth.Service
	Pool db.Querier
	Log  *slog.Logger
}

// Handle registers a route. pattern uses the Go 1.22 ServeMux syntax,
// e.g. "GET /api/spotify/top/songs".
func (rt *Router) Handle(pattern string, access Access, h HandlerFunc) {
	route := pattern
	rt.Mux.Handle(pattern, rt.wrap(route, access, h))
}

func (rt *Router) wrap(route string, access Access, h HandlerFunc) http.Handler {
	method := "ANY"
	if i := strings.IndexByte(route, ' '); i > 0 {
		method, route = route[:i], route[i+1:]
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		defer func() {
			metrics.HTTPRequests.WithLabelValues(route, method, strconv.Itoa(sw.status)).Inc()
			metrics.HTTPDuration.WithLabelValues(route, method).Observe(time.Since(start).Seconds())
		}()
		if err := rt.authorize(sw, r, access, h); err != nil {
			rt.sendError(sw, r, err)
		}
	})
}

func (rt *Router) authorize(w http.ResponseWriter, r *http.Request, access Access, h HandlerFunc) error {
	if access == Public {
		return h(w, r)
	}
	if access == APIKey {
		id, err := rt.Auth.ResolveAPIKey(r)
		if err != nil {
			return err
		}
		if id == nil {
			return Errorf(http.StatusUnauthorized, "INVALID_API_KEY", "valid API key required (Authorization: Bearer ysk_…)")
		}
		return h(w, r.WithContext(auth.WithIdentity(r.Context(), id)))
	}
	id, err := rt.Auth.Resolve(r, access == Optional || access == LoggedOrGuest)
	if err != nil {
		return err
	}
	switch access {
	case LoggedOrGuest:
		if id == nil {
			return Errorf(http.StatusUnauthorized, "NOT_LOGGED", "login required")
		}
	case Logged, Admin, Affinity:
		if id == nil || id.Guest {
			return Errorf(http.StatusUnauthorized, "NOT_LOGGED", "login required")
		}
		if access == Admin && !id.User.Admin {
			return Errorf(http.StatusForbidden, "NOT_ADMIN", "admin required")
		}
		if access == Affinity {
			p, err := db.GetGlobalPreferences(r.Context(), rt.Pool)
			if err != nil {
				return err
			}
			if !p.AllowAffinity {
				return Errorf(http.StatusUnauthorized, "AFFINITY_NOT_ALLOWED", "affinity is disabled")
			}
		}
	}
	if id != nil {
		r = r.WithContext(auth.WithIdentity(r.Context(), id))
	}
	return h(w, r)
}

func (rt *Router) sendError(w http.ResponseWriter, r *http.Request, err error) {
	var apiErr *Error
	if errors.As(err, &apiErr) {
		WriteJSON(w, apiErr.Status, apiErr)
		return
	}
	if r.Context().Err() != nil {
		return // client went away
	}
	rt.Log.Error("request failed", "method", r.Method, "path", r.URL.Path, "err", err)
	WriteJSON(w, http.StatusInternalServerError, &Error{Code: "UNKNOWN", Message: "internal error"})
}

type statusWriter struct {
	http.ResponseWriter
	status int
	wrote  bool
}

func (s *statusWriter) WriteHeader(code int) {
	if !s.wrote {
		s.status, s.wrote = code, true
	}
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusWriter) Write(b []byte) (int, error) {
	s.wrote = true
	return s.ResponseWriter.Write(b)
}

func (s *statusWriter) Flush() {
	if f, ok := s.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// WriteJSON sends v as JSON.
func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// OK sends v with status 200.
func OK(w http.ResponseWriter, v any) error {
	WriteJSON(w, http.StatusOK, v)
	return nil
}

// NoContent sends 204.
func NoContent(w http.ResponseWriter) error {
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// Me returns the identity of the request (never nil behind LoggedOrGuest and stricter).
func Me(r *http.Request) *auth.Identity {
	return auth.FromContext(r.Context())
}

// DecodeJSON reads a JSON body (max 1 MiB) into v.
func DecodeJSON(r *http.Request, v any) error {
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20))
	if err := dec.Decode(v); err != nil {
		return BadRequest("invalid JSON body: %v", err)
	}
	return nil
}

// ---------- query parameters ----------

// ParseTime accepts RFC 3339 / ISO 8601 (as sent by the web UI) and Unix milliseconds.
func ParseTime(s string) (time.Time, error) {
	if ms, err := strconv.ParseInt(s, 10, 64); err == nil {
		return time.UnixMilli(ms), nil
	}
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05.000Z07:00", "2006-01-02"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("invalid date %q", s)
}

// QueryTime reads a date parameter. Missing: def (zero def + required = error).
func QueryTime(r *http.Request, name string, required bool, def time.Time) (time.Time, error) {
	v := r.URL.Query().Get(name)
	if v == "" {
		if required {
			return time.Time{}, BadRequest("%s is required", name)
		}
		return def, nil
	}
	t, err := ParseTime(v)
	if err != nil {
		return time.Time{}, BadRequest("%s: %v", name, err)
	}
	return t, nil
}

// QueryInt reads an integer parameter within [min, max]. Missing: def, or an
// error when required.
func QueryInt(r *http.Request, name string, required bool, def, min, max int) (int, error) {
	v := r.URL.Query().Get(name)
	if v == "" {
		if required {
			return 0, BadRequest("%s is required", name)
		}
		return def, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < min || n > max {
		return 0, BadRequest("%s: integer between %d and %d expected", name, min, max)
	}
	return n, nil
}

// QueryEnum reads a parameter that must be one of values (missing: def).
func QueryEnum(r *http.Request, name, def string, values ...string) (string, error) {
	v := r.URL.Query().Get(name)
	if v == "" {
		return def, nil
	}
	for _, ok := range values {
		if v == ok {
			return v, nil
		}
	}
	return "", BadRequest("%s: one of %s expected", name, strings.Join(values, ", "))
}
