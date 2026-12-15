package httpapi

import (
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	"yourspotify-extended/internal/auth"
	"yourspotify-extended/internal/config"
	"yourspotify-extended/internal/importer"
	"yourspotify-extended/internal/playlists"
	"yourspotify-extended/internal/spotify"
	"yourspotify-extended/internal/stats"
	"yourspotify-extended/internal/tracker"
	"yourspotify-extended/internal/wrapped"
)

// API holds the dependencies of all REST routes.
type API struct {
	Router   *Router
	Cfg      *config.Config
	Pool     *pgxpool.Pool
	Spotify  *spotify.Client
	Auth     *auth.Service
	Stats    *stats.Service
	Importer *importer.Service
	Tracker  *tracker.Tracker
	// Playlists runs playlist backups and cleanups.
	Playlists *playlists.Service
	// Wrapped stores the AI-made Wrapped pages.
	Wrapped *wrapped.Service
	Log     *slog.Logger
}

// Register adds all REST routes to the router.
func (a *API) Register() {
	a.registerUser()       // user_routes.go: login, me, settings, accounts, admin, preferences
	a.registerImport()     // import_routes.go: data export imports
	a.registerStats()      // stats_routes.go: /api/spotify/* (stats, play, playlists)
	a.registerCatalog()    // catalog_routes.go: artist/album/track pages, search, blacklist
	a.registerSkips()      // skips_routes.go: skip report (new)
	a.registerLibrary()    // library_routes.go: backups, cleanup, rediscover, calendar (new)
	a.registerWrapped()    // wrapped_routes.go: Wrapped pages, sandboxed content, share page (new)
	a.registerSuperlikes() // superlikes_routes.go: local superlikes and song contexts (new)
	a.registerExt()        // ext_routes.go: API keys and read API for other programs (new)
}
