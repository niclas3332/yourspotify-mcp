package stats_test

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"yourspotify-extended/internal/db"
	"yourspotify-extended/internal/db/dbtest"
	"yourspotify-extended/internal/stats"
)

var ctx = context.Background()

// fixture: artists ar1, ar2, ar3; albums al1 (2015, ar1), al2 (1999, ar2);
// tracks t1 (al1, [ar1]), t2 (al1, [ar1, ar2]), t3 (al2, [ar2]), t4 (al2, [ar3, ar1]).
func setup(t *testing.T) (*stats.Service, *pgxpool.Pool, *db.User) {
	t.Helper()
	pool := dbtest.New(t)
	err := db.UpsertArtists(ctx, pool, []db.Artist{
		{ID: "ar1", Name: "Alpha 100%"}, {ID: "ar2", Name: "Beta_x"}, {ID: "ar3", Name: "Gamma"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.UpsertAlbums(ctx, pool, []db.Album{
		{ID: "al1", Name: "First Album", ArtistIDs: []string{"ar1"}, ReleaseDate: "2015-03-01"},
		{ID: "al2", Name: "Second Album", ArtistIDs: []string{"ar2"}, ReleaseDate: "1999"},
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.UpsertTracks(ctx, pool, []db.Track{
		{ID: "t1", Name: "Song One", AlbumID: "al1", ArtistIDs: []string{"ar1"}, DurationMs: 200000},
		{ID: "t2", Name: "Song Two", AlbumID: "al1", ArtistIDs: []string{"ar1", "ar2"}, DurationMs: 100000},
		{ID: "t3", Name: "Third", AlbumID: "al2", ArtistIDs: []string{"ar2"}, DurationMs: 300000},
		{ID: "t4", Name: "Fourth", AlbumID: "al2", ArtistIDs: []string{"ar3", "ar1"}, DurationMs: 60000},
	}); err != nil {
		t.Fatal(err)
	}
	u := newUser(t, pool, "u1")
	return stats.New(pool, "Europe/Paris"), pool, u
}

func newUser(t *testing.T, pool *pgxpool.Pool, spotifyID string) *db.User {
	t.Helper()
	u := &db.User{ID: db.NewID(), SpotifyID: spotifyID, Username: spotifyID, Settings: db.DefaultSettings()}
	if err := db.InsertUser(ctx, pool, u); err != nil {
		t.Fatal(err)
	}
	return u
}

var trackInfo = map[string]struct {
	album   string
	artists []string
	dur     int
}{
	"t1": {"al1", []string{"ar1"}, 200000},
	"t2": {"al1", []string{"ar1", "ar2"}, 100000},
	"t3": {"al2", []string{"ar2"}, 300000},
	"t4": {"al2", []string{"ar3", "ar1"}, 60000},
}

func play(t *testing.T, pool *pgxpool.Pool, u *db.User, track string, at time.Time) {
	t.Helper()
	ti := trackInfo[track]
	_, err := db.InsertPlays(ctx, pool, []db.Play{{UserID: u.ID, TrackID: track, AlbumID: ti.album,
		PrimaryArtistID: ti.artists[0], ArtistIDs: ti.artists, PlayedAt: at, DurationMs: ti.dur, Source: "live"}})
	if err != nil {
		t.Fatal(err)
	}
}

func utc(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return t
}

// decode returns a function that parses a (json, error) result.
func decode(t *testing.T) func(json.RawMessage, error) any {
	return func(raw json.RawMessage, err error) any {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		var v any
		if err := json.Unmarshal(raw, &v); err != nil {
			t.Fatalf("invalid JSON %s: %v", raw, err)
		}
		return v
	}
}

func ids(t *testing.T, v any, key string) []any {
	t.Helper()
	var out []any
	for _, x := range v.([]any) {
		out = append(out, x.(map[string]any)[key])
	}
	return out
}

func TestBucketsTimezoneAndBounds(t *testing.T) {
	s, pool, u := setup(t)
	// 23:30 UTC on Jan 3 = Jan 4 00:30 in Paris (UTC+1) = Jan 3 18:30 in New York.
	play(t, pool, u, "t1", utc("2026-01-03T23:30:00Z"))
	play(t, pool, u, "t2", utc("2026-01-03T10:00:00Z"))
	play(t, pool, u, "t1", utc("2026-01-05T12:00:00Z"))
	play(t, pool, u, "t3", utc("2026-01-10T00:00:00Z")) // exactly at end: excluded
	play(t, pool, u, "t3", utc("2026-01-01T00:00:00Z")) // exactly at start: excluded
	start, end := utc("2026-01-01T00:00:00Z"), utc("2026-01-10T00:00:00Z")

	got := decode(t)(s.SongsPer(ctx, u, start, end, stats.SplitDay))
	want := []any{
		map[string]any{"_id": map[string]any{"year": 2026.0, "month": 1.0, "day": 3.0}, "count": 1.0, "differents": 1.0},
		map[string]any{"_id": map[string]any{"year": 2026.0, "month": 1.0, "day": 4.0}, "count": 1.0, "differents": 1.0},
		map[string]any{"_id": map[string]any{"year": 2026.0, "month": 1.0, "day": 5.0}, "count": 1.0, "differents": 1.0},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Paris day buckets:\n got %v\nwant %v", got, want)
	}

	// Mongo $week: 2026-01-03 (Saturday) is week 0, Sunday 2026-01-04 starts week 1.
	got = decode(t)(s.SongsPer(ctx, u, start, end, stats.SplitWeek))
	want = []any{
		map[string]any{"_id": map[string]any{"year": 2026.0, "week": 0.0}, "count": 1.0, "differents": 1.0},
		map[string]any{"_id": map[string]any{"year": 2026.0, "week": 1.0}, "count": 2.0, "differents": 1.0},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("week buckets:\n got %v\nwant %v", got, want)
	}

	ny := "America/New_York"
	u.Settings.Timezone = &ny
	got = decode(t)(s.SongsPer(ctx, u, start, end, stats.SplitDay))
	if days := ids(t, got, "_id"); len(days) != 2 || days[0].(map[string]any)["day"] != 3.0 {
		t.Fatalf("New York day buckets: %v", got)
	}
	hours := decode(t)(s.TimePerHourOfDay(ctx, u, start, end))
	if !reflect.DeepEqual(ids(t, hours, "_id"), []any{5.0, 7.0, 18.0}) {
		t.Fatalf("New York hours: %v", hours)
	}

	got = decode(t)(s.SongsPer(ctx, u, start, end, stats.SplitAll))
	want = []any{map[string]any{"_id": nil, "count": 3.0, "differents": 2.0}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("all: %v", got)
	}
	got = decode(t)(s.SongsPer(ctx, u, utc("2020-01-01T00:00:00Z"), utc("2020-02-01T00:00:00Z"), stats.SplitAll))
	if len(got.([]any)) != 0 {
		t.Fatalf("empty range must give [], got %v", got)
	}
	n, err := s.ListenedTo(ctx, u, start, end)
	if err != nil || n != 3 {
		t.Fatalf("listened_to = %d, %v (total over the range)", n, err)
	}
	got = decode(t)(s.TimePer(ctx, u, start, end, stats.SplitMonth))
	want = []any{map[string]any{"_id": map[string]any{"year": 2026.0, "month": 1.0}, "count": 500000.0}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("time_per: %v", got)
	}
	u.Settings.Timezone = nil
	got = decode(t)(s.SongsPer(ctx, u, start, end, stats.SplitHour))
	if first := got.([]any)[0].(map[string]any)["_id"]; !reflect.DeepEqual(first, map[string]any{"year": 2026.0, "month": 1.0, "day": 3.0, "hour": 11.0}) {
		t.Fatalf("hour bucket: %v", first)
	}
}

func TestRatiosAndArtistsPer(t *testing.T) {
	s, pool, u := setup(t)
	play(t, pool, u, "t1", utc("2026-02-01T10:00:00Z"))
	play(t, pool, u, "t2", utc("2026-02-01T11:00:00Z"))
	play(t, pool, u, "t3", utc("2026-02-01T12:00:00Z"))
	start, end := utc("2026-01-01T00:00:00Z"), utc("2026-03-01T00:00:00Z")

	got := decode(t)(s.AlbumDateRatio(ctx, u, start, end, stats.SplitAll))
	row := got.([]any)[0].(map[string]any)
	if row["count"] != 3.0 || row["totalYear"] != (2015.0*2+1999)/3 {
		t.Fatalf("album_date_ratio: %v", row)
	}
	got = decode(t)(s.FeatRatio(ctx, u, start, end, stats.SplitAll))
	row = got.([]any)[0].(map[string]any)
	if row["1"] != 2.0 || row["2"] != 1.0 || row["totalPeople"] != 4.0 || row["average"] != 4.0/3 {
		t.Fatalf("feat_ratio: %v", row)
	}
	got = decode(t)(s.DifferentArtistsPer(ctx, u, start, end, stats.SplitAll))
	row = got.([]any)[0].(map[string]any)
	if row["differents"] != 2.0 || !reflect.DeepEqual(row["counts"], []any{2.0, 1.0}) ||
		row["artists"].([]any)[0].(map[string]any)["id"] != "ar1" {
		t.Fatalf("different_artists_per: %v", row)
	}
	got = decode(t)(s.MostListened(ctx, u, start, end, stats.SplitDay))
	row = got.([]any)[0].(map[string]any)
	tr := row["tracks"].([]any)[0].(map[string]any)
	if len(row["tracks"].([]any)) != 3 || tr["album"].(map[string]any)["id"] != "al1" {
		t.Fatalf("most_listened: %v", row)
	}
}

func TestMetricSwitch(t *testing.T) {
	s, pool, u := setup(t)
	// Count and duration disagree: ar3 has 3 x 60 s = 180 s, ar2 1 x 300 s.
	for i := 0; i < 3; i++ {
		play(t, pool, u, "t4", utc("2026-02-01T10:00:00Z").Add(time.Duration(i)*time.Hour))
	}
	play(t, pool, u, "t3", utc("2026-02-02T10:00:00Z"))
	start, end := utc("2026-01-01T00:00:00Z"), utc("2026-03-01T00:00:00Z")

	u.Settings.MetricUsed = "number"
	best := decode(t)(s.Best(ctx, stats.KindArtist, u, start, end, 10, 0))
	if got := ids(t, best, "_id"); !reflect.DeepEqual(got, []any{"ar3", "ar2"}) {
		t.Fatalf("number: %v", got)
	}
	first := best.([]any)[0].(map[string]any)
	if first["total_count"] != 4.0 || first["total_duration_ms"] != 480000.0 || first["differents"] != 1.0 ||
		first["artist"].(map[string]any)["id"] != "ar3" || first["track"].(map[string]any)["id"] != "t4" {
		t.Fatalf("top artist fields: %v", first)
	}
	per := decode(t)(s.MostListenedArtist(ctx, u, start, end, stats.SplitAll))
	if c := per.([]any)[0].(map[string]any)["counts"]; !reflect.DeepEqual(c, []any{3.0, 1.0}) {
		t.Fatalf("most_listened_artist number: %v", c)
	}

	u.Settings.MetricUsed = "duration"
	best = decode(t)(s.Best(ctx, stats.KindArtist, u, start, end, 10, 0))
	if got := ids(t, best, "_id"); !reflect.DeepEqual(got, []any{"ar2", "ar3"}) {
		t.Fatalf("duration: %v", got)
	}
	per = decode(t)(s.MostListenedArtist(ctx, u, start, end, stats.SplitAll))
	if c := per.([]any)[0].(map[string]any)["counts"]; !reflect.DeepEqual(c, []any{300000.0, 180000.0}) {
		t.Fatalf("most_listened_artist duration: %v", c)
	}
	// Unknown metric: getTrackSumType counts, getTrackSortType sorts by duration.
	u.Settings.MetricUsed = "other"
	best = decode(t)(s.Best(ctx, stats.KindArtist, u, start, end, 1, 1))
	if got := ids(t, best, "_id"); !reflect.DeepEqual(got, []any{"ar3"}) {
		t.Fatalf("unknown metric with offset: %v", got)
	}
	hours := decode(t)(s.TimePerHourOfDay(ctx, u, start, end))
	if c := hours.([]any)[0].(map[string]any)["count"]; c != 2.0 { // 11:00 Paris: t4 + t3
		t.Fatalf("unknown metric counts: %v", hours)
	}
}

func TestSessions(t *testing.T) {
	s, pool, u := setup(t)
	base := utc("2026-03-01T10:00:00Z")
	// subtract = played_at - (prev.played_at + prev.duration), in ms.
	play(t, pool, u, "t1", base)
	play(t, pool, u, "t2", base.Add(5*time.Minute))  // subtract = 300000 - 200000 = 100000
	play(t, pool, u, "t3", base.Add(20*time.Minute)) // subtract = 900000 - 100000 = 800000 > 600000: new session
	play(t, pool, u, "t4", base.Add(21*time.Minute)) // subtract = 60000 - 300000 = -240000
	play(t, pool, u, "t1", base.Add(40*time.Minute)) // subtract = 1140000 - 60000 > threshold: new session
	got := decode(t)(s.Sessions(ctx, u, base.Add(-time.Hour), base.Add(time.Hour)))
	list := got.([]any)
	if len(list) != 3 {
		t.Fatalf("sessions: %v", got)
	}
	first := list[0].(map[string]any)
	dist := first["distanceToLast"].(map[string]any)["distance"].([]any)
	if first["sessionLength"] != 300000.0 || len(dist) != 2 || dist[0].(map[string]any)["subtract"] != 600001.0 ||
		dist[1].(map[string]any)["subtract"] != 100000.0 || first["_id"] != u.ID {
		t.Fatalf("first session: %v", first)
	}
	info := dist[0].(map[string]any)["info"].(map[string]any)
	if info["played_at"] != "2026-03-01T10:00:00.000Z" || info["id"] != "t1" || info["durationMs"] != 200000.0 {
		t.Fatalf("info: %v", info)
	}
	if _, ok := first["full_tracks"].(map[string]any)["t2"]; !ok {
		t.Fatalf("full_tracks: %v", first["full_tracks"])
	}
	second := list[1].(map[string]any)
	if second["sessionLength"] != 60000.0 {
		t.Fatalf("second session: %v", second)
	}
}

func TestCollaborative(t *testing.T) {
	s, pool, u := setup(t)
	other := newUser(t, pool, "u2")
	silent := newUser(t, pool, "u3")
	at := utc("2026-04-01T10:00:00Z")
	play(t, pool, u, "t1", at)
	play(t, pool, u, "t1", at.Add(time.Hour))
	play(t, pool, u, "t3", at.Add(2*time.Hour))
	play(t, pool, u, "t2", at.Add(3*time.Hour))
	play(t, pool, other, "t3", at)
	play(t, pool, other, "t1", at.Add(time.Hour))
	start, end := at.Add(-time.Hour), at.Add(time.Hour*24)

	got := decode(t)(s.Collaborative(ctx, stats.KindTrack, []string{u.ID, other.ID}, start, end, stats.ModeMinima, 50))
	list := got.([]any)
	// t1: 2/4 and 1/2 -> minima 0.5; t3: 1/4 and 1/2 -> 0.25; t2: 1/4 and 0 -> 0.
	if got := ids(t, got, "_id"); !reflect.DeepEqual(got, []any{"t1", "t3", "t2"}) {
		t.Fatalf("order: %v", got)
	}
	first := list[0].(map[string]any)
	if first["minima"] != 0.5 || first["average_percents"] != 0.5 || first[u.ID] != 2.0 || first["total_"+other.ID] != 2.0 ||
		first["percent_"+u.ID] != 0.5 || first["track"].(map[string]any)["id"] != "t1" || first["artist"].(map[string]any)["id"] != "ar1" {
		t.Fatalf("t1: %v", first)
	}
	got = decode(t)(s.Collaborative(ctx, stats.KindTrack, []string{u.ID, other.ID}, start, end, stats.ModeAverage, 1))
	if len(got.([]any)) != 1 {
		t.Fatalf("limit: %v", got)
	}
	// A user without plays must not fail (fix): percent 0.
	got = decode(t)(s.Collaborative(ctx, stats.KindArtist, []string{u.ID, silent.ID}, start, end, stats.ModeAverage, 50))
	first = got.([]any)[0].(map[string]any)
	if first["_id"] != "ar1" || first["percent_"+silent.ID] != 0.0 || first["average_percents"] != 0.375 {
		t.Fatalf("silent user: %v", first)
	}
	got = decode(t)(s.Collaborative(ctx, stats.KindAlbum, []string{u.ID, other.ID}, start, end, stats.ModeAverage, 50))
	if got := ids(t, got, "_id"); !reflect.DeepEqual(got, []any{"al1", "al2"}) {
		t.Fatalf("albums: %v", got)
	}
}

func TestRankAndCatalog(t *testing.T) {
	s, pool, u := setup(t)
	at := utc("2026-05-01T10:00:00Z")
	for i, tr := range []string{"t1", "t1", "t1", "t2", "t2", "t3", "t4"} {
		play(t, pool, u, tr, at.Add(time.Duration(i)*time.Hour))
	}
	got := decode(t)(s.Rank(ctx, stats.KindTrack, u, "t2"))
	want := map[string]any{"_id": 1.0, "index": 1.0, "isMax": false, "isMin": false, "results": []any{
		map[string]any{"id": "t1", "count": 3.0}, map[string]any{"id": "t2", "count": 2.0}, map[string]any{"id": "t3", "count": 1.0}}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("rank t2: %v", got)
	}
	got = decode(t)(s.Rank(ctx, stats.KindTrack, u, "t4")).(map[string]any)
	if got.(map[string]any)["isMin"] != true || got.(map[string]any)["index"] != 3.0 {
		t.Fatalf("rank t4: %v", got)
	}
	got = decode(t)(s.Rank(ctx, stats.KindTrack, u, "nope")).(map[string]any)
	if got.(map[string]any)["index"] != -1.0 || len(got.(map[string]any)["results"].([]any)) != 3 {
		t.Fatalf("rank unknown: %v", got)
	}

	art := decode(t)(s.ArtistStats(ctx, u, "ar1")).(map[string]any)
	// ar1 plays: t1 x3, t2 x2 (t4 has primary artist ar3).
	if art["total"].(map[string]any)["count"] != 5.0 || art["total"].(map[string]any)["differents"] != 2.0 {
		t.Fatalf("artist total: %v", art["total"])
	}
	fl := art["firstLast"].(map[string]any)
	if fl["first"].(map[string]any)["id"] != "t1" || fl["last"].(map[string]any)["id"] != "t2" ||
		fl["first"].(map[string]any)["track"].(map[string]any)["album"].(map[string]any)["id"] != "al1" {
		t.Fatalf("artist firstLast: %v", fl)
	}
	if ml := art["mostListened"].([]any); len(ml) != 2 || ml[0].(map[string]any)["_id"] != "t1" {
		t.Fatalf("mostListened: %v", ml)
	}
	if am := art["albumMostListened"].([]any); len(am) != 1 || !reflect.DeepEqual(am[0].(map[string]any)["_id"], []any{"al1"}) {
		t.Fatalf("albumMostListened: %v", am)
	}
	if bp := art["bestPeriod"].([]any); len(bp) != 1 || bp[0].(map[string]any)["total"] != 5.0 {
		t.Fatalf("bestPeriod: %v", bp)
	}
	never, err := s.ArtistStats(ctx, u, "ar2") // primary artist of t3, which was played
	if err != nil || string(never) == string(stats.NeverListened) {
		t.Fatalf("ar2 stats: %s %v", never, err)
	}
	missing, err := s.ArtistStats(ctx, u, "unknown")
	if err != nil || missing != nil {
		t.Fatalf("unknown artist: %s %v", missing, err)
	}

	other := newUser(t, pool, "u2")
	for name, fn := range map[string]func() (json.RawMessage, error){
		"artist": func() (json.RawMessage, error) { return s.ArtistStats(ctx, other, "ar1") },
		"album":  func() (json.RawMessage, error) { return s.AlbumStats(ctx, other, "al1") },
		"track":  func() (json.RawMessage, error) { return s.TrackStats(ctx, other, "t1") },
	} {
		raw, err := fn()
		if err != nil || string(raw) != string(stats.NeverListened) {
			t.Fatalf("%s never listened: %s %v", name, raw, err)
		}
	}

	alb := decode(t)(s.AlbumStats(ctx, u, "al1")).(map[string]any)
	if tr := alb["tracks"].([]any); len(tr) != 2 || tr[0].(map[string]any)["count"] != 3.0 {
		t.Fatalf("album tracks: %v", alb)
	}
	if ar := alb["artists"].([]any); len(ar) != 1 || ar[0].(map[string]any)["id"] != "ar1" {
		t.Fatalf("album artists: %v", alb["artists"])
	}
	trk := decode(t)(s.TrackStats(ctx, u, "t1")).(map[string]any)
	if trk["total"].(map[string]any)["count"] != 3.0 || len(trk["recentHistory"].([]any)) != 3 ||
		trk["artist"].(map[string]any)["id"] != "ar1" || trk["album"].(map[string]any)["id"] != "al1" {
		t.Fatalf("track stats: %v", trk)
	}
	items := decode(t)(s.Items(ctx, stats.KindTrack, []string{"t3", "x", "t1"}))
	if got := ids(t, items, "id"); !reflect.DeepEqual(got, []any{"t3", "t1"}) {
		t.Fatalf("items: %v", got)
	}
}

func TestSearchAndBlacklist(t *testing.T) {
	s, pool, u := setup(t)
	at := utc("2026-06-01T10:00:00Z")
	play(t, pool, u, "t1", at)
	play(t, pool, u, "t2", at.Add(time.Hour))
	play(t, pool, u, "t3", at.Add(2*time.Hour))

	artists, tracks, albums, err := s.Search(ctx, u, "song")
	if err != nil {
		t.Fatal(err)
	}
	if got := ids(t, decode(t)(tracks, nil), "id"); len(got) != 2 {
		t.Fatalf("tracks: %v", got)
	}
	if string(artists) != "[]" || string(albums) != "[]" {
		t.Fatalf("artists %s albums %s", artists, albums)
	}
	tr := decode(t)(tracks, nil).([]any)[0].(map[string]any)
	if tr["full_album"].(map[string]any)["id"] != "al1" || len(tr["full_artists"].([]any)) == 0 {
		t.Fatalf("track doc: %v", tr)
	}
	// Wildcards are literal: "100%" matches only "Alpha 100%", "a_x" only "Beta_x".
	got := decode(t)(s.SearchArtists(ctx, u, "100%"))
	if ids := ids(t, got, "id"); !reflect.DeepEqual(ids, []any{"ar1"}) {
		t.Fatalf("100%%: %v", ids)
	}
	got = decode(t)(s.SearchArtists(ctx, u, "a_x"))
	if ids := ids(t, got, "id"); !reflect.DeepEqual(ids, []any{"ar2"}) {
		t.Fatalf("a_x: %v", ids)
	}
	got = decode(t)(s.SearchArtists(ctx, u, "gamma")) // never played
	if len(got.([]any)) != 0 {
		t.Fatalf("unplayed artist found: %v", got)
	}

	if err := s.SetArtistBlacklisted(ctx, u, "ar1", true); err != nil {
		t.Fatal(err)
	}
	cur, _ := db.GetUser(ctx, pool, u.ID)
	if !reflect.DeepEqual(cur.Settings.BlacklistedArtists, []string{"ar1"}) {
		t.Fatalf("settings: %v", cur.Settings.BlacklistedArtists)
	}
	n, _ := s.ListenedTo(ctx, u, at.Add(-time.Hour), at.Add(time.Hour*5))
	if n != 1 { // t1 and t2 have ar1 as first artist
		t.Fatalf("after blacklist: %d plays", n)
	}
	hist := decode(t)(s.History(ctx, u, nil, nil, 20, 0))
	if got := ids(t, hist, "id"); !reflect.DeepEqual(got, []any{"t3"}) {
		t.Fatalf("history after blacklist: %v", got)
	}
	if err := s.SetArtistBlacklisted(ctx, u, "ar1", false); err != nil {
		t.Fatal(err)
	}
	n, _ = s.ListenedTo(ctx, u, at.Add(-time.Hour), at.Add(time.Hour*5))
	cur, _ = db.GetUser(ctx, pool, u.ID)
	if n != 3 || len(cur.Settings.BlacklistedArtists) != 0 {
		t.Fatalf("after unblacklist: %d plays, %v", n, cur.Settings.BlacklistedArtists)
	}
	hist = decode(t)(s.History(ctx, u, nil, nil, 2, 1))
	h0 := hist.([]any)[0].(map[string]any)
	if h0["id"] != "t2" || len(hist.([]any)) != 2 || len(h0["track"].(map[string]any)["full_artists"].([]any)) != 2 {
		t.Fatalf("history page: %v", hist)
	}
}

func TestBestOfHour(t *testing.T) {
	s, pool, u := setup(t)
	at := utc("2026-07-01T08:00:00Z") // 10:00 Paris (summer time)
	play(t, pool, u, "t1", at)
	play(t, pool, u, "t1", at.Add(24*time.Hour))
	play(t, pool, u, "t3", at.Add(48*time.Hour))
	play(t, pool, u, "t2", at.Add(time.Hour))
	got := decode(t)(s.BestOfHour(ctx, stats.KindTrack, u, at.Add(-time.Hour), at.Add(72*time.Hour)))
	list := got.([]any)
	h := list[0].(map[string]any)
	if len(list) != 2 || h["hour"] != 10.0 || h["_id"] != 10.0 || h["total"] != 3.0 ||
		!reflect.DeepEqual(h["items"], []any{map[string]any{"itemId": "t1", "total": 2.0}, map[string]any{"itemId": "t3", "total": 1.0}}) {
		t.Fatalf("hour repartition: %v", got)
	}
	if _, ok := h["full_items"].(map[string]any)["t3"]; !ok {
		t.Fatalf("full_items: %v", h["full_items"])
	}
}
