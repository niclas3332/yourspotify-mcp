package httpapi

import (
	"encoding/csv"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"yourspotify-extended/internal/db"
	"yourspotify-extended/internal/playlists"
)

// registerLibrary adds the routes for playlist backups, cleanup, rediscover
// and the listening calendar (new, see docs/api-aufraeumen-backup.md).
func (a *API) registerLibrary() {
	rt := a.Router
	rt.Handle("GET /api/backups", Logged, a.backupList)
	rt.Handle("POST /api/backups/run", Logged, a.backupRun)
	rt.Handle("GET /api/backups/{playlistId}", Logged, a.backupVersions)
	rt.Handle("GET /api/backups/{playlistId}/versions/{versionId}", Logged, a.backupVersion)
	rt.Handle("POST /api/backups/{playlistId}/versions/{versionId}/restore", Logged, a.backupRestore)
	rt.Handle("GET /api/backups/{playlistId}/versions/{versionId}/export", Logged, a.backupExport)

	rt.Handle("GET /api/cleanup/sources", Logged, a.cleanupSources)
	rt.Handle("GET /api/cleanup/actions", Logged, a.cleanupActions)
	rt.Handle("POST /api/cleanup/actions/{id}/undo", Logged, a.cleanupUndo)
	rt.Handle("GET /api/cleanup/{sourceId}/tracks", Logged, a.cleanupTracks)
	rt.Handle("POST /api/cleanup/{sourceId}/apply", Logged, a.cleanupApply)
	rt.Handle("POST /api/cleanup/{sourceId}/dedupe", Logged, a.cleanupDedupe)

	rt.Handle("GET /api/rediscover", LoggedOrGuest, a.rediscover)
	rt.Handle("GET /api/calendar", LoggedOrGuest, a.calendar)

	rt.Handle("GET /api/sources", LoggedOrGuest, a.sources)
	rt.Handle("GET /api/sources/detail", LoggedOrGuest, a.sourceDetail)
	rt.Handle("GET /api/track/{id}/sources", LoggedOrGuest, a.trackSources)

	rt.Handle("GET /api/spotify-top", LoggedOrGuest, a.spotifyTop)
}

func playlistsError(err error) error {
	var ms *playlists.MissingScopesError
	switch {
	case errors.As(err, &ms):
		return Errorf(http.StatusBadRequest, "MISSING_SCOPES", "%s", strings.Join(ms.Missing, " "))
	case errors.Is(err, playlists.ErrNotFound):
		return NotFound("playlist or backup not found")
	case errors.Is(err, playlists.ErrNotWritable):
		return Errorf(http.StatusBadRequest, "NOT_WRITABLE", "this playlist cannot be changed")
	case errors.Is(err, playlists.ErrAlreadyUndone):
		return Errorf(http.StatusBadRequest, "ALREADY_UNDONE", "this action was already undone")
	case playlists.IsBadRequest(err):
		return BadRequest("%v", err)
	}
	return spotifyError(err)
}

func pathInt(r *http.Request, name string) (int64, error) {
	v, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil || v <= 0 {
		return 0, NotFound("%s not found", name)
	}
	return v, nil
}

// ---------- backups ----------

func (a *API) backupList(w http.ResponseWriter, r *http.Request) error {
	o, err := a.Playlists.List(r.Context(), Me(r).User)
	if err != nil {
		return playlistsError(err)
	}
	return OK(w, o)
}

func (a *API) backupRun(w http.ResponseWriter, r *http.Request) error {
	u := Me(r).User
	if err := playlistsError(a.Playlists.CheckRead(u)); err != nil {
		return err
	}
	code := "BACKUP_STARTED"
	if !a.Playlists.StartUser(u) {
		code = "BACKUP_RUNNING"
	}
	WriteJSON(w, http.StatusAccepted, map[string]string{"code": code})
	return nil
}

func (a *API) backupVersions(w http.ResponseWriter, r *http.Request) error {
	h, err := a.Playlists.Versions(r.Context(), Me(r).User, r.PathValue("playlistId"))
	if err != nil {
		return playlistsError(err)
	}
	return OK(w, h)
}

func (a *API) backupVersion(w http.ResponseWriter, r *http.Request) error {
	vid, err := pathInt(r, "versionId")
	if err != nil {
		return err
	}
	d, err := a.Playlists.VersionDetail(r.Context(), Me(r).User, r.PathValue("playlistId"), vid)
	if err != nil {
		return playlistsError(err)
	}
	return OK(w, d)
}

func (a *API) backupRestore(w http.ResponseWriter, r *http.Request) error {
	vid, err := pathInt(r, "versionId")
	if err != nil {
		return err
	}
	var body struct {
		Mode string `json:"mode"`
	}
	if err := DecodeJSON(r, &body); err != nil {
		return err
	}
	if body.Mode != "new" && body.Mode != "readd" {
		return BadRequest("mode must be new or readd")
	}
	p, n, err := a.Playlists.Restore(playlists.WithLang(r.Context(), Lang(r)), Me(r).User, r.PathValue("playlistId"), vid, body.Mode)
	if err != nil {
		return playlistsError(err)
	}
	if body.Mode == "new" {
		return OK(w, map[string]any{"playlist": p})
	}
	return OK(w, map[string]int{"added": n})
}

func (a *API) backupExport(w http.ResponseWriter, r *http.Request) error {
	vid, err := pathInt(r, "versionId")
	if err != nil {
		return err
	}
	format, err := QueryEnum(r, "format", "csv", "csv", "json")
	if err != nil {
		return err
	}
	rows, name, err := a.Playlists.Export(playlists.WithLang(r.Context(), Lang(r)), Me(r).User, r.PathValue("playlistId"), vid)
	if err != nil {
		return playlistsError(err)
	}
	file := name + "." + format
	ascii := strings.Map(func(c rune) rune {
		if c < 32 || c > 126 || c == '"' || c == '\\' {
			return '_'
		}
		return c
	}, file)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"; filename*=UTF-8''%s`, ascii, url.PathEscape(file)))
	if format == "json" {
		return OK(w, rows)
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"position", "added_at", "track", "artists", "album", "duration_ms", "uri"})
	for _, row := range rows {
		added := ""
		if row.AddedAt != nil {
			added = row.AddedAt.UTC().Format(time.RFC3339)
		}
		_ = cw.Write([]string{strconv.Itoa(row.Position), added, row.Track, row.Artists, row.Album,
			strconv.Itoa(row.DurationMs), row.URI})
	}
	cw.Flush()
	return cw.Error()
}

// ---------- cleanup ----------

func (a *API) cleanupSources(w http.ResponseWriter, r *http.Request) error {
	list, err := a.Playlists.Sources(r.Context(), Me(r).User)
	if err != nil {
		return playlistsError(err)
	}
	return OK(w, list)
}

func (a *API) cleanupTracks(w http.ResponseWriter, r *http.Request) error {
	list, err := a.Playlists.Tracks(r.Context(), Me(r).User, r.PathValue("sourceId"))
	if err != nil {
		return playlistsError(err)
	}
	return OK(w, list)
}

func (a *API) cleanupApply(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		TrackIDs []string           `json:"trackIds"`
		Archive  *playlists.Archive `json:"archive"`
	}
	if err := DecodeJSON(r, &body); err != nil {
		return err
	}
	if len(body.TrackIDs) == 0 || len(body.TrackIDs) > 10000 {
		return BadRequest("trackIds: 1 to 10000 ids expected")
	}
	if body.Archive != nil {
		body.Archive.CreateName = strings.TrimSpace(body.Archive.CreateName)
		if (body.Archive.PlaylistID == "") == (body.Archive.CreateName == "") {
			return BadRequest("archive needs either playlistId or createName")
		}
		if len([]rune(body.Archive.CreateName)) > 100 {
			return BadRequest("createName: at most 100 characters")
		}
	}
	res, err := a.Playlists.Apply(playlists.WithLang(r.Context(), Lang(r)), Me(r).User, r.PathValue("sourceId"), body.TrackIDs, body.Archive)
	if err != nil {
		return playlistsError(err)
	}
	return OK(w, res)
}

func (a *API) cleanupDedupe(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		TrackIDs []string `json:"trackIds"`
	}
	if err := DecodeJSON(r, &body); err != nil {
		return err
	}
	if len(body.TrackIDs) == 0 || len(body.TrackIDs) > 10000 {
		return BadRequest("trackIds: 1 to 10000 ids expected")
	}
	n, err := a.Playlists.Dedupe(r.Context(), Me(r).User, r.PathValue("sourceId"), body.TrackIDs)
	if err != nil {
		return playlistsError(err)
	}
	return OK(w, map[string]int{"fixed": n})
}

func (a *API) cleanupActions(w http.ResponseWriter, r *http.Request) error {
	list, err := a.Playlists.Actions(r.Context(), Me(r).User)
	if err != nil {
		return playlistsError(err)
	}
	return OK(w, list)
}

func (a *API) cleanupUndo(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "id")
	if err != nil {
		return err
	}
	n, err := a.Playlists.Undo(r.Context(), Me(r).User, id)
	if err != nil {
		return playlistsError(err)
	}
	return OK(w, map[string]int{"restored": n})
}

// ---------- rediscover, calendar ----------

func (a *API) rediscover(w http.ResponseWriter, r *http.Request) error {
	days, err := QueryInt(r, "days", false, 90, 1, 3650)
	if err != nil {
		return err
	}
	minPlays, err := QueryInt(r, "minPlays", false, 5, 1, 100000)
	if err != nil {
		return err
	}
	nb, err := QueryInt(r, "nb", false, 50, 1, 100)
	if err != nil {
		return err
	}
	offset, err := QueryInt(r, "offset", false, 0, 0, 1000000)
	if err != nil {
		return err
	}
	return sendRaw(w)(a.Stats.Rediscover(r.Context(), Me(r).User, time.Now().AddDate(0, 0, -days), minPlays, nb, offset))
}

func (a *API) calendar(w http.ResponseWriter, r *http.Request) error {
	year, err := QueryInt(r, "year", false, 0, 1970, 3000)
	if err != nil {
		return err
	}
	c, err := a.Stats.Calendar(r.Context(), Me(r).User, year, time.Now())
	if err != nil {
		return err
	}
	return OK(w, c)
}

// ---------- listening sources ----------

func (a *API) sources(w http.ResponseWriter, r *http.Request) error {
	start, err := QueryTime(r, "start", false, time.Unix(0, 0))
	if err != nil {
		return err
	}
	end, err := QueryTime(r, "end", false, time.Now().Add(time.Minute))
	if err != nil {
		return err
	}
	split, err := QueryEnum(r, "split", "month", "day", "week", "month", "year")
	if err != nil {
		return err
	}
	nb, err := QueryInt(r, "nb", false, 30, 1, 200)
	if err != nil {
		return err
	}
	u := Me(r).User
	a.resolveContextNames(r, u)
	rep, err := a.Stats.Sources(r.Context(), u, start, end, split, nb)
	if err != nil {
		return err
	}
	return OK(w, rep)
}

// sourceDetail is GET /api/sources/detail?uri=<source uri>: plays, songs and
// skips of one source (uri as in /api/sources: context URI, "collection", "none").
func (a *API) sourceDetail(w http.ResponseWriter, r *http.Request) error {
	key := r.URL.Query().Get("uri")
	if key == "" || len(key) > 200 {
		return BadRequest("uri is required")
	}
	start, err := QueryTime(r, "start", false, time.Unix(0, 0))
	if err != nil {
		return err
	}
	end, err := QueryTime(r, "end", false, time.Now().Add(time.Minute))
	if err != nil {
		return err
	}
	split, err := QueryEnum(r, "split", "month", "day", "week", "month", "year")
	if err != nil {
		return err
	}
	nb, err := QueryInt(r, "nb", false, 100, 1, 500)
	if err != nil {
		return err
	}
	u := Me(r).User
	a.resolveContextNames(r, u)
	d, err := a.Stats.SourceDetail(r.Context(), u, key, start, end, split, nb)
	if err != nil {
		return err
	}
	return OK(w, d)
}

func (a *API) trackSources(w http.ResponseWriter, r *http.Request) error {
	u := Me(r).User
	a.resolveContextNames(r, u)
	rep, err := a.Stats.TrackSources(r.Context(), u, r.PathValue("id"))
	if err != nil {
		return err
	}
	return OK(w, rep)
}

// resolveContextNames fetches the names of played playlists that are not in
// the user's library and marks the generated liked songs playlist (max 5 s).
func (a *API) resolveContextNames(r *http.Request, u *db.User) {
	if a.Playlists != nil {
		a.Playlists.ResolveQuick(r.Context(), u)
	}
}

// ---------- Spotify top lists ----------

func (a *API) spotifyTop(w http.ResponseWriter, r *http.Request) error {
	kind, err := QueryEnum(r, "kind", "tracks", playlists.TopKinds...)
	if err != nil {
		return err
	}
	rng, err := QueryEnum(r, "range", "short_term", playlists.TopRanges...)
	if err != nil {
		return err
	}
	snap, err := QueryInt(r, "snapshot", false, 0, 0, 1<<62)
	if err != nil {
		return err
	}
	h, err := a.Playlists.TopHistory(r.Context(), Me(r).User, kind, rng, int64(snap))
	if err != nil {
		return playlistsError(err)
	}
	return OK(w, h)
}
