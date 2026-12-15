package httpapi

import (
	"net/http"
	"strings"

	"yourspotify-extended/internal/auth"
	"yourspotify-extended/internal/db"
)

// registerExt adds the API key management (settings page) and the read API
// for other programs under /api/ext/v1 (see docs/api-keys.md).
func (a *API) registerExt() {
	rt := a.Router
	rt.Handle("GET /api/api-keys", Logged, a.apiKeyList)
	rt.Handle("POST /api/api-keys", Logged, a.apiKeyCreate)
	rt.Handle("DELETE /api/api-keys/{id}", Logged, a.apiKeyRevoke)

	rt.Handle("GET /api/ext/v1/playlists", APIKey, a.extPlaylists)
	rt.Handle("GET /api/ext/v1/playlists/{playlistId}", APIKey, a.extPlaylist)
	rt.Handle("POST /api/ext/v1/backups/run", APIKey, a.backupRun)
}

func (a *API) apiKeyList(w http.ResponseWriter, r *http.Request) error {
	list, err := db.ListAPIKeys(r.Context(), a.Pool, Me(r).User.ID)
	if err != nil {
		return err
	}
	return OK(w, list)
}

func (a *API) apiKeyCreate(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Name string `json:"name"`
	}
	if err := DecodeJSON(r, &body); err != nil {
		return err
	}
	name := strings.TrimSpace(body.Name)
	if name == "" || len([]rune(name)) > 100 {
		return BadRequest("name: 1 to 100 characters expected")
	}
	key, shown := auth.NewAPIKey()
	k, err := db.InsertAPIKey(r.Context(), a.Pool, Me(r).User.ID, name, shown, auth.HashToken(a.Cfg.SessionKey, key))
	if err != nil {
		return err
	}
	// The key itself is only sent here, once.
	return OK(w, map[string]any{"key": key, "apiKey": k})
}

func (a *API) apiKeyRevoke(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "id")
	if err != nil {
		return err
	}
	ok, err := db.RevokeAPIKey(r.Context(), a.Pool, Me(r).User.ID, id)
	if err != nil {
		return err
	}
	if !ok {
		return NotFound("API key not found")
	}
	return NoContent(w)
}

func (a *API) extPlaylists(w http.ResponseWriter, r *http.Request) error {
	list, err := a.Playlists.ExtPlaylists(r.Context(), Me(r).User)
	if err != nil {
		return playlistsError(err)
	}
	return OK(w, list)
}

func (a *API) extPlaylist(w http.ResponseWriter, r *http.Request) error {
	d, err := a.Playlists.ExtPlaylistTracks(r.Context(), Me(r).User, r.PathValue("playlistId"))
	if err != nil {
		return playlistsError(err)
	}
	return OK(w, d)
}
