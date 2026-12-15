package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"yourspotify-extended/internal/auth"
	"yourspotify-extended/internal/config"
	"yourspotify-extended/internal/db"
	"yourspotify-extended/internal/db/dbtest"
	"yourspotify-extended/internal/stats"
)

const testSessionKey = "0123456789abcdef0123456789abcdef"

// newStatsServer starts the stats, catalog and skips routes on a test
// database with one user (session cookie "tok", public token "pub") and a
// small catalog.
func newStatsServer(t *testing.T) (*httptest.Server, *db.User, *db.User) {
	t.Helper()
	ctx := context.Background()
	pool := dbtest.New(t)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg := &config.Config{SessionKey: testSessionKey, DefaultTimezone: "Europe/Paris"}

	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(db.UpsertArtists(ctx, pool, []db.Artist{{ID: "ar1", Name: "Alpha"}, {ID: "ar2", Name: "Beta"}}))
	must(db.UpsertAlbums(ctx, pool, []db.Album{{ID: "al1", Name: "Album", ArtistIDs: []string{"ar1"}, ReleaseDate: "2020"}}))
	must(db.UpsertTracks(ctx, pool, []db.Track{
		{ID: "t1", Name: "Song", AlbumID: "al1", ArtistIDs: []string{"ar1"}, DurationMs: 200000, URI: "spotify:track:t1"},
		{ID: "t2", Name: "Other song", AlbumID: "al1", ArtistIDs: []string{"ar2", "ar1"}, DurationMs: 100000},
	}))
	pub := "pub"
	u := &db.User{ID: db.NewID(), SpotifyID: "s1", Username: "me", Settings: db.DefaultSettings(), PublicToken: &pub}
	must(db.InsertUser(ctx, pool, u))
	friend := &db.User{ID: db.NewID(), SpotifyID: "s2", Username: "friend", Settings: db.DefaultSettings()}
	must(db.InsertUser(ctx, pool, friend))
	at := time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC)
	var plays []db.Play
	for i, tr := range []string{"t1", "t1", "t2"} {
		ar := []string{"ar1"}
		if tr == "t2" {
			ar = []string{"ar2", "ar1"}
		}
		plays = append(plays, db.Play{UserID: u.ID, TrackID: tr, AlbumID: "al1", PrimaryArtistID: ar[0], ArtistIDs: ar,
			PlayedAt: at.Add(time.Duration(i) * time.Hour), DurationMs: 200000, Source: "live"})
	}
	plays = append(plays, db.Play{UserID: friend.ID, TrackID: "t1", AlbumID: "al1", PrimaryArtistID: "ar1",
		ArtistIDs: []string{"ar1"}, PlayedAt: at, DurationMs: 200000, Source: "live"})
	_, err := db.InsertPlays(ctx, pool, plays)
	must(err)
	_, err = pool.Exec(ctx, `INSERT INTO sessions (token_hash, user_id, expires_at) VALUES ($1, $2, $3)`,
		auth.HashToken(testSessionKey, "tok"), u.ID, time.Now().Add(time.Hour))
	must(err)

	mux := http.NewServeMux()
	authSvc := auth.New(cfg, pool, nil, log)
	a := &API{
		Router: &Router{Mux: mux, Auth: authSvc, Pool: pool, Log: log},
		Cfg:    cfg, Pool: pool, Auth: authSvc, Stats: stats.New(pool, cfg.DefaultTimezone), Log: log,
	}
	a.registerStats()
	a.registerCatalog()
	a.registerSkips()
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, u, friend
}

func call(t *testing.T, srv *httptest.Server, method, path string, cookie bool) (int, any) {
	t.Helper()
	req, err := http.NewRequest(method, srv.URL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	if cookie {
		req.AddCookie(&http.Cookie{Name: auth.SessionCookie, Value: "tok"})
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	var v any
	if len(body) > 0 {
		if err := json.Unmarshal(body, &v); err != nil {
			t.Fatalf("%s %s: invalid JSON %q", method, path, body)
		}
	}
	return resp.StatusCode, v
}

func TestStatsRoutesResolve(t *testing.T) {
	srv, _, friend := newStatsServer(t)
	rng := "start=2026-01-01T00:00:00.000Z&end=2026-02-01T00:00:00.000Z"
	// Every route answers 200 and the JSON type of the original.
	arrays := []string{
		"/api/spotify/gethistory?number=20&offset=0",
		"/api/spotify/gethistory?number=5&offset=1&" + rng,
		"/api/spotify/most_listened?timeSplit=day&" + rng,
		"/api/spotify/most_listened_artist?timeSplit=week&" + rng,
		"/api/spotify/best_artists_per?" + rng,
		"/api/spotify/songs_per?timeSplit=all&" + rng,
		"/api/spotify/time_per?timeSplit=hour&" + rng,
		"/api/spotify/album_date_ratio?timeSplit=month&" + rng,
		"/api/spotify/feat_ratio?timeSplit=year&" + rng,
		"/api/spotify/different_artists_per?timeSplit=day&" + rng,
		"/api/spotify/time_per_hour_of_day?" + rng,
		"/api/spotify/top/songs?nb=10&" + rng,
		"/api/spotify/top/artists?nb=1&offset=0&" + rng,
		"/api/spotify/top/albums?nb=30&" + rng,
		"/api/spotify/top/hour-repartition/songs?" + rng,
		"/api/spotify/top/hour-repartition/albums?" + rng,
		"/api/spotify/top/hour-repartition/artists?" + rng,
		"/api/spotify/top/sessions?" + rng,
		"/api/spotify/collaborative/top/songs?mode=minima&otherIds[]=" + friend.ID + "&" + rng,
		"/api/spotify/collaborative/top/albums?mode=average&otherIds=" + friend.ID + "&" + rng,
		"/api/spotify/collaborative/top/artists?mode=average&otherIds[]=" + friend.ID + "&" + rng,
		"/api/artist/ar1",
		"/api/artist/ar1,ar2",
		"/api/album/al1",
		"/api/track/t1,t2",
		"/api/artist/search/alph",
	}
	for _, p := range arrays {
		status, v := call(t, srv, "GET", p, true)
		if _, ok := v.([]any); status != 200 || !ok {
			t.Errorf("GET %s: %d %v", p, status, v)
		}
	}
	objects := map[string]string{ // path -> key that must exist
		"/api/spotify/listened_to?" + rng:   "count",
		"/api/artist/ar1/stats":             "dayRepartition",
		"/api/artist/ar1/rank":              "index",
		"/api/album/al1/stats":              "tracks",
		"/api/album/al1/rank":               "isMax",
		"/api/track/t1/stats":               "recentHistory",
		"/api/track/t1/rank":                "results",
		"/api/search/song":                  "tracks",
		"/api/skips":                        "totals",
		"/api/skips?nb=100&offset=0&" + rng: "estimated",
	}
	for p, key := range objects {
		status, v := call(t, srv, "GET", p, true)
		m, ok := v.(map[string]any)
		if status != 200 || !ok || m[key] == nil {
			t.Errorf("GET %s: %d %v", p, status, v)
		}
	}
	if status, v := call(t, srv, "GET", "/api/spotify/listened_to?"+rng, true); v.(map[string]any)["count"] != 3.0 {
		t.Errorf("listened_to: %d %v", status, v)
	}
	if _, v := call(t, srv, "GET", "/api/search/song", true); len(v.(map[string]any)["tracks"].([]any)) != 2 {
		t.Errorf("search: %v", v)
	}
}

func TestStatsRoutesErrors(t *testing.T) {
	srv, _, _ := newStatsServer(t)
	rng := "start=2026-01-01T00:00:00.000Z&end=2026-02-01T00:00:00.000Z"
	cases := map[string]int{
		"/api/spotify/top/songs?nb=31&" + rng:                           400,
		"/api/spotify/top/songs?nb=0&" + rng:                            400,
		"/api/spotify/top/songs?" + rng:                                 400,
		"/api/spotify/top/songs?nb=5&offset=-1&" + rng:                  400,
		"/api/spotify/songs_per?timeSplit=decade&" + rng:                400,
		"/api/spotify/songs_per?end=2026-02-01T00:00:00Z":               400, // start required
		"/api/spotify/songs_per?start=yesterday":                        400,
		"/api/spotify/gethistory?number=21&offset=0":                    400,
		"/api/spotify/gethistory?number=5":                              400,
		"/api/spotify/collaborative/top/songs?mode=minima&" + rng:       400, // otherIds missing
		"/api/spotify/collaborative/top/songs?mode=x&otherIds=a&" + rng: 400,
		"/api/artist/unknown":                                           404,
		"/api/artist/unknown/stats":                                     404,
		"/api/album/unknown/rank":                                       404,
		"/api/track/t1/other":                                           404,
		"/api/search/ab":                                                400,
		"/api/artist/search/ab":                                         400,
		"/api/skips?nb=101":                                             400,
	}
	for p, want := range cases {
		if status, v := call(t, srv, "GET", p, true); status != want {
			t.Errorf("GET %s: %d, want %d (%v)", p, status, want, v)
		}
	}
	if status, _ := call(t, srv, "GET", "/api/spotify/songs_per?"+rng, false); status != 401 {
		t.Errorf("without login: %d", status)
	}
}

func TestStatsRoutesGuestAndBlacklist(t *testing.T) {
	srv, _, friend := newStatsServer(t)
	rng := "start=2026-01-01T00:00:00.000Z&end=2026-02-01T00:00:00.000Z"
	// Guest (public token): read routes yes, logged/affinity routes no.
	if status, v := call(t, srv, "GET", "/api/spotify/top/songs?nb=5&token=pub&"+rng, false); status != 200 || len(v.([]any)) != 2 {
		t.Errorf("guest top: %d %v", status, v)
	}
	if status, _ := call(t, srv, "POST", "/api/artist/blacklist/ar1?token=pub", false); status != 401 {
		t.Errorf("guest blacklist: %d", status)
	}
	if status, _ := call(t, srv, "GET", "/api/spotify/collaborative/top/songs?mode=minima&otherIds="+friend.ID+"&token=pub&"+rng, false); status != 401 {
		t.Errorf("guest affinity: %d", status)
	}

	if status, _ := call(t, srv, "POST", "/api/artist/blacklist/ar1", true); status != 204 {
		t.Fatalf("blacklist: %d", status)
	}
	if _, v := call(t, srv, "GET", "/api/spotify/listened_to?"+rng, true); v.(map[string]any)["count"] != 1.0 {
		t.Errorf("after blacklist: %v", v)
	}
	if status, _ := call(t, srv, "POST", "/api/artist/unblacklist/ar1", true); status != 204 {
		t.Fatalf("unblacklist: %d", status)
	}
	if _, v := call(t, srv, "GET", "/api/spotify/listened_to?"+rng, true); v.(map[string]any)["count"] != 3.0 {
		t.Errorf("after unblacklist: %v", v)
	}
	// Artist two-segment dispatch: "search" is a search, stats/rank win first (Express order).
	if status, v := call(t, srv, "GET", "/api/artist/search/beta", true); status != 200 || len(v.([]any)) != 1 {
		t.Errorf("artist search: %d %v", status, v)
	}
	if status, _ := call(t, srv, "GET", "/api/artist/search/stats", true); status != 404 {
		t.Errorf("artist search/stats should be stats of artist 'search': %d", status)
	}
}

// TestRegisterAllRoutes checks that all REST routes register together
// without ServeMux pattern conflicts (it panics on conflicts).
func TestRegisterAllRoutes(t *testing.T) {
	mux := http.NewServeMux()
	a := &API{Router: &Router{Mux: mux}}
	a.Register()
	mux.Handle("/api/", http.NotFoundHandler()) // catch-all of serve.go
}
