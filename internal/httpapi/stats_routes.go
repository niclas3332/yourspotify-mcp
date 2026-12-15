package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"yourspotify-extended/internal/db"
	"yourspotify-extended/internal/spotify"
	"yourspotify-extended/internal/stats"
)

// registerStats adds /api/spotify/* (stats, play, playlists). Paths, query
// parameters and answers follow your_spotify (routes/spotify.ts).
func (a *API) registerStats() {
	rt := a.Router
	st := a.Stats
	rt.Handle("GET /api/spotify/gethistory", LoggedOrGuest, a.history)
	rt.Handle("GET /api/spotify/listened_to", LoggedOrGuest, a.listenedTo)

	perSplit := map[string]func(context.Context, *db.User, time.Time, time.Time, stats.TimeSplit) (json.RawMessage, error){
		"most_listened":         st.MostListened,
		"most_listened_artist":  st.MostListenedArtist,
		"best_artists_per":      st.MostListenedArtist, // same query as most_listened_artist in your_spotify
		"songs_per":             st.SongsPer,
		"time_per":              st.TimePer,
		"album_date_ratio":      st.AlbumDateRatio,
		"feat_ratio":            st.FeatRatio,
		"different_artists_per": st.DifferentArtistsPer,
	}
	for name, fn := range perSplit {
		rt.Handle("GET /api/spotify/"+name, LoggedOrGuest, splitRoute(fn))
	}
	rt.Handle("GET /api/spotify/time_per_hour_of_day", LoggedOrGuest, func(w http.ResponseWriter, r *http.Request) error {
		start, end, err := queryInterval(r)
		if err != nil {
			return err
		}
		return sendRaw(w)(st.TimePerHourOfDay(r.Context(), Me(r).User, start, end))
	})

	kinds := map[string]stats.ItemKind{"songs": stats.KindTrack, "albums": stats.KindAlbum, "artists": stats.KindArtist}
	for name, kind := range kinds {
		rt.Handle("GET /api/spotify/top/"+name, LoggedOrGuest, func(w http.ResponseWriter, r *http.Request) error {
			start, end, err := queryInterval(r)
			if err != nil {
				return err
			}
			nb, err := QueryInt(r, "nb", true, 0, 1, 30)
			if err != nil {
				return err
			}
			offset, err := QueryInt(r, "offset", false, 0, 0, 1<<30)
			if err != nil {
				return err
			}
			return sendRaw(w)(st.Best(r.Context(), kind, Me(r).User, start, end, nb, offset))
		})
		rt.Handle("GET /api/spotify/top/hour-repartition/"+name, LoggedOrGuest, func(w http.ResponseWriter, r *http.Request) error {
			start, end, err := queryInterval(r)
			if err != nil {
				return err
			}
			return sendRaw(w)(st.BestOfHour(r.Context(), kind, Me(r).User, start, end))
		})
		rt.Handle("GET /api/spotify/collaborative/top/"+name, Affinity, func(w http.ResponseWriter, r *http.Request) error {
			return a.collaborative(w, r, kind)
		})
	}
	rt.Handle("GET /api/spotify/top/sessions", LoggedOrGuest, func(w http.ResponseWriter, r *http.Request) error {
		start, end, err := queryInterval(r)
		if err != nil {
			return err
		}
		return sendRaw(w)(st.Sessions(r.Context(), Me(r).User, start, end))
	})

	rt.Handle("POST /api/spotify/play", Logged, a.play)
	rt.Handle("GET /api/spotify/playlists", Logged, a.playlists)
	rt.Handle("POST /api/spotify/playlist/create", Logged, a.createPlaylist)
}

// sendRaw returns a function that sends a JSON answer or the error.
func sendRaw(w http.ResponseWriter) func(json.RawMessage, error) error {
	return func(raw json.RawMessage, err error) error {
		if err != nil {
			return err
		}
		if raw == nil {
			raw = json.RawMessage("null")
		}
		return OK(w, raw)
	}
}

// queryInterval reads start (required) and end (default now).
func queryInterval(r *http.Request) (time.Time, time.Time, error) {
	start, err := QueryTime(r, "start", true, time.Time{})
	if err != nil {
		return start, start, err
	}
	end, err := QueryTime(r, "end", false, time.Now())
	return start, end, err
}

func queryTimeSplit(r *http.Request) (stats.TimeSplit, error) {
	v, err := QueryEnum(r, "timeSplit", "day", stats.TimeSplits...)
	return stats.TimeSplit(v), err
}

func splitRoute(fn func(context.Context, *db.User, time.Time, time.Time, stats.TimeSplit) (json.RawMessage, error)) HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		start, end, err := queryInterval(r)
		if err != nil {
			return err
		}
		ts, err := queryTimeSplit(r)
		if err != nil {
			return err
		}
		return sendRaw(w)(fn(r.Context(), Me(r).User, start, end, ts))
	}
}

func (a *API) history(w http.ResponseWriter, r *http.Request) error {
	// number: max 20 like the original; at least 1 (0 made Mongo fail).
	number, err := QueryInt(r, "number", true, 0, 1, 20)
	if err != nil {
		return err
	}
	offset, err := QueryInt(r, "offset", true, 0, 0, 1<<30)
	if err != nil {
		return err
	}
	var start, end *time.Time
	if r.URL.Query().Get("start") != "" && r.URL.Query().Get("end") != "" {
		s, err := QueryTime(r, "start", true, time.Time{})
		if err != nil {
			return err
		}
		e, err := QueryTime(r, "end", true, time.Time{})
		if err != nil {
			return err
		}
		start, end = &s, &e
	}
	return sendRaw(w)(a.Stats.History(r.Context(), Me(r).User, start, end, number, offset))
}

func (a *API) listenedTo(w http.ResponseWriter, r *http.Request) error {
	start, end, err := queryInterval(r)
	if err != nil {
		return err
	}
	n, err := a.Stats.ListenedTo(r.Context(), Me(r).User, start, end)
	if err != nil {
		return err
	}
	return OK(w, map[string]int64{"count": n})
}

func (a *API) collaborative(w http.ResponseWriter, r *http.Request, kind stats.ItemKind) error {
	start, end, err := queryInterval(r)
	if err != nil {
		return err
	}
	if _, err := queryTimeSplit(r); err != nil {
		return err
	}
	q := r.URL.Query()
	others := append(q["otherIds[]"], q["otherIds"]...) // axios sends otherIds[]=...
	if len(others) == 0 {
		return BadRequest("otherIds: at least one user id expected")
	}
	mode, err := QueryEnum(r, "mode", "", stats.ModeAverage, stats.ModeMinima)
	if err != nil {
		return err
	}
	if mode == "" {
		return BadRequest("mode is required")
	}
	users := append([]string{Me(r).User.ID}, others...)
	return sendRaw(w)(a.Stats.Collaborative(r.Context(), kind, users, start, end, mode, 50))
}

func (a *API) play(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		ID   string `json:"id"`
		Type string `json:"type"` // "track" (default) or "artist" (plays the artist)
	}
	if err := DecodeJSON(r, &body); err != nil {
		return err
	}
	if body.ID == "" {
		return BadRequest("id is required")
	}
	ctx, uid := r.Context(), Me(r).User.ID
	var opts spotify.PlayOptions
	switch body.Type {
	case "artist":
		opts.ContextURI = "spotify:artist:" + spotify.IDFromURI(body.ID)
	case "", "track":
		// The id may be a version that is not playable in the account's
		// country (liked songs, playlists, backups): Spotify relinks it to
		// the playable version with market=from_token.
		uri := ""
		t, err := a.Spotify.PlayableTrack(ctx, uid, body.ID)
		if err == nil {
			if t.IsPlayable != nil && !*t.IsPlayable {
				WriteJSON(w, http.StatusBadRequest, map[string]any{"status": 400, "message": "track not playable in the account's country",
					"reason": "NOT_PLAYABLE", "code": "NOT_PLAYABLE"})
				return nil
			}
			uri = t.URI
		}
		if uri == "" {
			if dbErr := a.Pool.QueryRow(ctx, `SELECT uri FROM tracks WHERE id = $1`, body.ID).Scan(&uri); dbErr != nil && spotify.IsStatus(err, 404) {
				return BadRequest("unknown track")
			}
		}
		if uri == "" {
			uri = spotify.TrackURI(body.ID)
		}
		opts.URIs = []string{uri}
	default:
		return BadRequest("type must be track or artist")
	}
	err := a.Spotify.Play(ctx, uid, "", opts)
	var se *spotify.Error
	if errors.As(err, &se) {
		// The original answers 400 with the Spotify error object; the client
		// reads "reason" (NO_ACTIVE_DEVICE, PREMIUM_REQUIRED).
		code := se.Reason
		if code == "" {
			code = "SPOTIFY_ERROR"
		}
		WriteJSON(w, http.StatusBadRequest, map[string]any{"status": se.Status, "message": se.Message, "reason": se.Reason, "code": code})
		return nil
	}
	if err != nil {
		return spotifyError(err)
	}
	w.WriteHeader(http.StatusOK)
	return nil
}

func (a *API) playlists(w http.ResponseWriter, r *http.Request) error {
	u := Me(r).User
	all, err := a.Spotify.MyPlaylists(r.Context(), u.ID)
	if err != nil {
		return spotifyError(err)
	}
	out := make([]spotify.SimplePlaylist, 0, len(all))
	for _, p := range all {
		if p.Owner.ID == u.SpotifyID {
			out = append(out, p)
		}
	}
	return OK(w, out)
}
