package httpapi

import (
	"net/http"
	"time"
)

// registerSkips adds the skip report routes (new feature).
func (a *API) registerSkips() {
	// GET /api/skips?start&end&nb&offset: measured skips (skip tracker) and
	// estimated early ends (plays history). start/end default to all time.
	a.Router.Handle("GET /api/skips", LoggedOrGuest, func(w http.ResponseWriter, r *http.Request) error {
		start, err := QueryTime(r, "start", false, time.Unix(0, 0))
		if err != nil {
			return err
		}
		end, err := QueryTime(r, "end", false, time.Now().Add(time.Minute))
		if err != nil {
			return err
		}
		nb, err := QueryInt(r, "nb", false, 50, 1, 100)
		if err != nil {
			return err
		}
		offset, err := QueryInt(r, "offset", false, 0, 0, 1<<30)
		if err != nil {
			return err
		}
		rep, err := a.Stats.SkipReport(r.Context(), Me(r).User, start, end, nb, offset)
		if err != nil {
			return err
		}
		return OK(w, rep)
	})
}
