package httpapi

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"
	"yourspotify-extended/internal/db"
)

func (a *API) registerSuperlikes() {
	a.Router.Handle("GET /api/superlikes", Logged, func(w http.ResponseWriter, r *http.Request) error {
		u := Me(r).User
		end := time.Now()
		start := end.AddDate(0, 0, -30)
		if v := r.URL.Query().Get("start"); v != "" {
			if t, e := time.Parse(time.RFC3339, v); e == nil {
				start = t
			}
		}
		if v := r.URL.Query().Get("end"); v != "" {
			if t, e := time.Parse(time.RFC3339, v); e == nil {
				end = t
			}
		}
		lim := 20
		if v := r.URL.Query().Get("limit"); v != "" {
			if n, e := strconv.Atoi(v); e == nil && n > 0 && n <= 100 {
				lim = n
			}
		}
		rows, e := db.ListSuperlikes(r.Context(), a.Pool, u.ID, start, end, lim)
		if e != nil {
			return e
		}
		return OK(w, rows)
	})
	a.Router.Handle("GET /api/track/{id}/local", Logged, func(w http.ResponseWriter, r *http.Request) error {
		uid, id := Me(r).User.ID, r.PathValue("id")
		n, e := db.CountSuperlikes(r.Context(), a.Pool, uid, id)
		if e != nil {
			return e
		}
		rows, e := db.ListTrackContexts(r.Context(), a.Pool, uid, id)
		if e != nil {
			return e
		}
		return OK(w, map[string]any{"superlikes": n, "contexts": rows})
	})
	a.Router.Handle("GET /api/contexts", Logged, func(w http.ResponseWriter, r *http.Request) error {
		rows, e := db.ListContexts(r.Context(), a.Pool, Me(r).User.ID)
		if e != nil {
			return e
		}
		return OK(w, rows)
	})
	a.Router.Handle("GET /api/contexts/tracks", Logged, func(w http.ResponseWriter, r *http.Request) error {
		name := r.URL.Query().Get("name")
		if strings.TrimSpace(name) == "" {
			return BadRequest("name is required")
		}
		rows, e := db.TracksByContext(r.Context(), a.Pool, Me(r).User.ID, name, 100)
		if e != nil {
			return e
		}
		return OK(w, rows)
	})
	a.Router.Handle("POST /api/track/{id}/superlike", Logged, func(w http.ResponseWriter, r *http.Request) error {
		if e := db.AddSuperlike(r.Context(), a.Pool, Me(r).User.ID, r.PathValue("id"), "Web-UI"); e != nil {
			return e
		}
		return NoContent(w)
	})
	a.Router.Handle("DELETE /api/track/{id}/superlike", Logged, func(w http.ResponseWriter, r *http.Request) error {
		ok, e := db.RemoveSuperlike(r.Context(), a.Pool, Me(r).User.ID, r.PathValue("id"))
		if e != nil {
			return e
		}
		if !ok {
			return NotFound("no superlike")
		}
		return NoContent(w)
	})
	a.Router.Handle("POST /api/track/{id}/context", Logged, func(w http.ResponseWriter, r *http.Request) error {
		var in struct {
			Name string `json:"name"`
		}
		if e := json.NewDecoder(r.Body).Decode(&in); e != nil || strings.TrimSpace(in.Name) == "" {
			return BadRequest("name is required")
		}
		c, e := db.AddTrackContext(r.Context(), a.Pool, Me(r).User.ID, r.PathValue("id"), in.Name)
		if e != nil {
			return e
		}
		return OK(w, c)
	})
	a.Router.Handle("DELETE /api/track/{id}/context", Logged, func(w http.ResponseWriter, r *http.Request) error {
		name := r.URL.Query().Get("name")
		ok, e := db.RemoveTrackContext(r.Context(), a.Pool, Me(r).User.ID, r.PathValue("id"), name)
		if e != nil {
			return e
		}
		if !ok {
			return NotFound("context assignment not found")
		}
		return NoContent(w)
	})
}
