package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"yourspotify-extended/internal/db"
	"yourspotify-extended/internal/spotify"
)

// Version is set at build time (-ldflags "-X yourspotify-extended/internal/httpapi.Version=...").
var Version = "dev"

func (a *API) registerUser() {
	rt := a.Router
	rt.Handle("GET /api/oauth/spotify", Public, func(w http.ResponseWriter, r *http.Request) error {
		a.Auth.HandleLogin(w, r)
		return nil
	})
	rt.Handle("GET /api/oauth/spotify/callback", Public, func(w http.ResponseWriter, r *http.Request) error {
		a.Auth.HandleCallback(w, r)
		return nil
	})
	rt.Handle("POST /api/logout", Public, func(w http.ResponseWriter, r *http.Request) error {
		a.Auth.Logout(w, r)
		return nil
	})
	rt.Handle("GET /api/oauth/spotify/me", Logged, a.spotifyMe)
	rt.Handle("GET /api/me", Optional, a.me)
	rt.Handle("POST /api/settings", Logged, a.saveSettings)
	rt.Handle("POST /api/generate-public-token", Logged, a.generatePublicToken)
	rt.Handle("POST /api/delete-public-token", Logged, a.deletePublicToken)
	rt.Handle("GET /api/accounts", LoggedOrGuest, a.accounts)
	rt.Handle("PUT /api/admin/{id}", Admin, a.setAdmin)
	rt.Handle("DELETE /api/account/{id}", Admin, a.deleteAccount)
	rt.Handle("PUT /api/rename", Logged, a.rename)
	rt.Handle("GET /api/version", Public, func(w http.ResponseWriter, r *http.Request) error {
		return OK(w, map[string]any{"update": false, "version": Version})
	})
	rt.Handle("GET /api/global/preferences", Public, func(w http.ResponseWriter, r *http.Request) error {
		p, err := db.GetGlobalPreferences(r.Context(), a.Pool)
		if err != nil {
			return err
		}
		return OK(w, p)
	})
	rt.Handle("POST /api/global/preferences", Admin, a.saveGlobalPreferences)
}

func ms(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.UnixMilli()
}

// UserJSON is the user object of /api/me (your_spotify shape + new fields).
func UserJSON(u *db.User, guest bool) map[string]any {
	m := map[string]any{
		"_id":             u.ID,
		"id":              u.ID,
		"username":        u.Username,
		"admin":           u.Admin,
		"spotifyId":       u.SpotifyID,
		"expiresIn":       ms(u.TokenExpiresAt),
		"lastTimestamp":   ms(u.LastTimestamp),
		"settings":        u.Settings,
		"publicToken":     u.PublicToken,
		"firstListenedAt": u.FirstListenedAt,
	}
	if !guest {
		missing := spotify.MissingScopes(u.Scopes)
		if missing == nil {
			missing = []string{}
		}
		m["missingScopes"] = missing
		m["hasSpotifyToken"] = u.RefreshToken != "" || u.AccessToken != ""
	}
	return m
}

func (a *API) me(w http.ResponseWriter, r *http.Request) error {
	id := Me(r)
	if id == nil {
		return OK(w, map[string]any{"status": false})
	}
	out := map[string]any{"status": true, "user": UserJSON(id.User, id.Guest), "guest": id.Guest}
	if id.ViewedBy != nil {
		out["viewedBy"] = map[string]string{"id": id.ViewedBy.ID, "username": id.ViewedBy.Username}
	}
	return OK(w, out)
}

func (a *API) spotifyMe(w http.ResponseWriter, r *http.Request) error {
	m, err := a.Spotify.Me(r.Context(), Me(r).User.ID)
	if err != nil {
		return spotifyError(err)
	}
	return OK(w, m)
}

// spotifyError maps Spotify client errors to API errors.
func spotifyError(err error) error {
	var se *spotify.Error
	switch {
	case errors.Is(err, spotify.ErrNoToken), errors.Is(err, spotify.ErrRevoked):
		return Errorf(http.StatusBadRequest, "SPOTIFY_RELOGIN", "please log in with Spotify again")
	case errors.As(err, &se):
		code := se.Reason
		if code == "" {
			code = "SPOTIFY_ERROR"
		}
		status := se.Status
		if status < 400 || status >= 500 {
			status = http.StatusBadGateway
		}
		return &Error{Status: status, Code: code, Message: se.Message}
	}
	return err
}

func (a *API) saveSettings(w http.ResponseWriter, r *http.Request) error {
	// Same body as your_spotify; null removes timezone/dateFormat.
	var body map[string]any
	if err := DecodeJSON(r, &body); err != nil {
		return err
	}
	u := Me(r).User
	s := u.Settings
	for k, v := range body {
		switch k {
		case "historyLine":
			switch x := v.(type) {
			case bool:
				s.HistoryLine = x
			case string:
				s.HistoryLine = x == "true"
			}
		case "preferredStatsPeriod":
			x, _ := v.(string)
			if !oneOf(x, "day", "week", "month", "year") {
				return BadRequest("preferredStatsPeriod: day, week, month or year")
			}
			s.PreferredStatsPeriod = x
		case "nbElements":
			x, ok := v.(float64)
			if !ok || x < 5 || x > 50 {
				return BadRequest("nbElements: 5 to 50")
			}
			s.NbElements = int(x)
		case "metricUsed":
			x, _ := v.(string)
			if !oneOf(x, "number", "duration") {
				return BadRequest("metricUsed: number or duration")
			}
			s.MetricUsed = x
		case "darkMode":
			x, _ := v.(string)
			if !oneOf(x, "follow", "dark", "light") {
				return BadRequest("darkMode: follow, dark or light")
			}
			s.DarkMode = x
		case "timezone":
			if v == nil {
				s.Timezone = nil
				continue
			}
			x, _ := v.(string)
			if _, err := time.LoadLocation(x); err != nil || x == "" {
				return BadRequest("timezone: unknown timezone %q", x)
			}
			s.Timezone = &x
		case "dateFormat":
			if v == nil {
				s.DateFormat = "default"
				continue
			}
			x, _ := v.(string)
			if x == "" || len(x) > 32 {
				return BadRequest("dateFormat: invalid")
			}
			s.DateFormat = x
		case "skipTracking":
			x, ok := v.(bool)
			if !ok {
				return BadRequest("skipTracking: boolean expected")
			}
			s.SkipTracking = &x
		case "token":
			// public token parameter of your_spotify, ignored
		}
	}
	if err := db.SaveSettings(r.Context(), a.Pool, u.ID, s); err != nil {
		return err
	}
	return NoContent(w)
}

func oneOf(v string, values ...string) bool {
	for _, x := range values {
		if v == x {
			return true
		}
	}
	return false
}

func (a *API) generatePublicToken(w http.ResponseWriter, r *http.Request) error {
	token := newUUID()
	if _, err := a.Pool.Exec(r.Context(), `UPDATE users SET public_token = $2 WHERE id = $1`, Me(r).User.ID, token); err != nil {
		return err
	}
	return OK(w, token)
}

func (a *API) deletePublicToken(w http.ResponseWriter, r *http.Request) error {
	if _, err := a.Pool.Exec(r.Context(), `UPDATE users SET public_token = NULL WHERE id = $1`, Me(r).User.ID); err != nil {
		return err
	}
	return NoContent(w)
}

func (a *API) accounts(w http.ResponseWriter, r *http.Request) error {
	users, err := db.ListUsers(r.Context(), a.Pool)
	if err != nil {
		return err
	}
	out := make([]map[string]any, 0, len(users))
	for _, u := range users {
		out = append(out, map[string]any{"id": u.ID, "username": u.Username, "admin": u.Admin, "firstListenedAt": u.FirstListenedAt})
	}
	return OK(w, out)
}

func (a *API) setAdmin(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Status *bool `json:"status"`
	}
	if err := DecodeJSON(r, &body); err != nil {
		return err
	}
	if body.Status == nil {
		return BadRequest("status is required")
	}
	id := r.PathValue("id")
	return db.InTx(r.Context(), a.Pool, func(tx pgx.Tx) error {
		var admins int
		if err := tx.QueryRow(r.Context(), `SELECT count(*) FROM users WHERE admin`).Scan(&admins); err != nil {
			return err
		}
		if !*body.Status && admins < 2 {
			return Errorf(http.StatusBadRequest, "CANNOT_HAVE_ZERO_ADMIN", "at least one admin is required")
		}
		tag, err := tx.Exec(r.Context(), `UPDATE users SET admin = $2 WHERE id = $1`, id, *body.Status)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return NotFound("user not found")
		}
		return NoContent(w)
	})
}

func (a *API) deleteAccount(w http.ResponseWriter, r *http.Request) error {
	id := r.PathValue("id")
	err := db.InTx(r.Context(), a.Pool, func(tx pgx.Tx) error {
		var u struct{ admin bool }
		if err := tx.QueryRow(r.Context(), `SELECT admin FROM users WHERE id = $1`, id).Scan(&u.admin); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return NotFound("user not found")
			}
			return err
		}
		if u.admin {
			var admins int
			if err := tx.QueryRow(r.Context(), `SELECT count(*) FROM users WHERE admin`).Scan(&admins); err != nil {
				return err
			}
			if admins < 2 {
				return Errorf(http.StatusBadRequest, "CANNOT_HAVE_ZERO_ADMIN", "cannot delete the last admin")
			}
		}
		if _, err := tx.Exec(r.Context(), `DELETE FROM users WHERE id = $1`, id); err != nil {
			return err
		}
		return deleteOrphans(r.Context(), tx)
	})
	if err != nil {
		return err
	}
	return NoContent(w)
}

// deleteOrphans removes tracks without plays, albums without tracks and
// artists without albums and tracks (as deleteUser in your_spotify).
func deleteOrphans(ctx context.Context, q db.Querier) error {
	stmts := []string{
		`DELETE FROM tracks t WHERE NOT EXISTS (SELECT 1 FROM plays p WHERE p.track_id = t.id)
			AND NOT EXISTS (SELECT 1 FROM playback_events e WHERE e.track_id = t.id)`,
		`DELETE FROM albums a WHERE NOT EXISTS (SELECT 1 FROM tracks t WHERE t.album_id = a.id)`,
		`DELETE FROM artists ar WHERE NOT EXISTS (SELECT 1 FROM albums a WHERE ar.id = ANY (a.artist_ids))
			AND NOT EXISTS (SELECT 1 FROM tracks t WHERE ar.id = ANY (t.artist_ids))`,
	}
	for _, s := range stmts {
		if _, err := q.Exec(ctx, s); err != nil {
			return err
		}
	}
	return nil
}

func (a *API) rename(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		NewName string `json:"newName"`
	}
	if err := DecodeJSON(r, &body); err != nil {
		return err
	}
	name := strings.TrimSpace(body.NewName)
	if n := len([]rune(name)); n < 2 || n > 64 {
		return BadRequest("newName: 2 to 64 characters")
	}
	if _, err := a.Pool.Exec(r.Context(), `UPDATE users SET username = $2 WHERE id = $1`, Me(r).User.ID, name); err != nil {
		return err
	}
	return NoContent(w)
}

func (a *API) saveGlobalPreferences(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		AllowRegistrations *bool `json:"allowRegistrations"`
		AllowAffinity      *bool `json:"allowAffinity"`
	}
	if err := DecodeJSON(r, &body); err != nil {
		return err
	}
	p, err := db.GetGlobalPreferences(r.Context(), a.Pool)
	if err != nil {
		return err
	}
	if body.AllowRegistrations != nil {
		p.AllowRegistrations = *body.AllowRegistrations
	}
	if body.AllowAffinity != nil {
		p.AllowAffinity = *body.AllowAffinity
	}
	if err := db.SaveGlobalPreferences(r.Context(), a.Pool, p); err != nil {
		return err
	}
	return OK(w, p)
}
