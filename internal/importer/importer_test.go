package importer

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"yourspotify-extended/internal/auth"
	"yourspotify-extended/internal/config"
	"yourspotify-extended/internal/db"
	"yourspotify-extended/internal/db/dbtest"
	"yourspotify-extended/internal/spotify"
)

func track(id, name string) map[string]any {
	return map[string]any{"id": id, "name": name, "duration_ms": 200000, "uri": "spotify:track:" + id,
		"album":   map[string]any{"id": "al1", "name": "Al", "artists": []any{map[string]string{"id": "ar1"}}},
		"artists": []any{map[string]string{"id": "ar1", "name": "Artist"}}}
}

func fakeSpotify(t *testing.T, searches *[]string) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasPrefix(r.URL.Path, "/v1/tracks/"):
			id := strings.TrimPrefix(r.URL.Path, "/v1/tracks/")
			if id == "gone" {
				w.WriteHeader(404)
				io.WriteString(w, `{"error":{"status":404,"message":"not found"}}`)
				return
			}
			json.NewEncoder(w).Encode(track(id, "Track "+id))
		case r.URL.Path == "/v1/search":
			q := r.URL.Query().Get("q")
			*searches = append(*searches, q)
			items := []any{}
			if strings.Contains(q, "track:Cafe") || strings.Contains(q, "track:Song  artist") {
				items = append(items, track("s1", "Song"))
			}
			json.NewEncoder(w).Encode(map[string]any{"tracks": map[string]any{"items": items}})
		case strings.HasPrefix(r.URL.Path, "/v1/albums/"):
			io.WriteString(w, `{"id":"al1","name":"Al","artists":[{"id":"ar1"}],"images":[]}`)
		case strings.HasPrefix(r.URL.Path, "/v1/artists/"):
			io.WriteString(w, `{"id":"ar1","name":"Artist","genres":[],"images":[]}`)
		default:
			t.Errorf("unexpected %s", r.URL.Path)
		}
	}))
}

func setup(t *testing.T) (*Service, *db.User, *[]string) {
	pool := dbtest.New(t)
	searches := &[]string{}
	srv := fakeSpotify(t, searches)
	t.Cleanup(srv.Close)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	sp := spotify.New("id", "secret", &auth.TokenStore{Pool: pool, Log: log}, nil)
	sp.SetBaseURLs(srv.URL+"/v1", srv.URL)
	exp := time.Now().Add(time.Hour)
	u := &db.User{ID: db.NewID(), SpotifyID: "x", Username: "u", Settings: db.DefaultSettings(),
		AccessToken: "a", RefreshToken: "r", TokenExpiresAt: &exp}
	if err := db.InsertUser(context.Background(), pool, u); err != nil {
		t.Fatal(err)
	}
	return New(&config.Config{ImportDir: t.TempDir()}, pool, sp, log), u, searches
}

func write(t *testing.T, dir, name, content string) string {
	p := filepath.Join(dir, name)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func wait(t *testing.T, s *Service, userID, id string) State {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		list, err := s.List(context.Background(), userID)
		if err != nil {
			t.Fatal(err)
		}
		for _, st := range list {
			if st.ID == id && st.Status != "progress" {
				return st
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("import did not finish")
	return State{}
}

func TestFullPrivacyImport(t *testing.T) {
	s, u, _ := setup(t)
	id := db.NewID()
	f := write(t, s.Dir(id), "a.json", `[
		{"ts":"2020-01-01T10:00:00Z","ms_played":120000,"spotify_track_uri":"spotify:track:t1","master_metadata_track_name":"One","master_metadata_album_artist_name":"A"},
		{"ts":"2020-01-01T10:00:30Z","ms_played":120000,"spotify_track_uri":"spotify:track:t2","master_metadata_track_name":"Two","master_metadata_album_artist_name":"A"},
		{"ts":"2020-01-01T11:00:00Z","ms_played":10000,"spotify_track_uri":"spotify:track:t3","master_metadata_track_name":"Short","master_metadata_album_artist_name":"A"},
		{"ts":"2020-01-01T12:00:00Z","ms_played":900000,"spotify_track_uri":null,"master_metadata_track_name":null,"master_metadata_album_artist_name":null},
		{"ts":"2020-01-01T13:00:00Z","ms_played":60000,"spotify_track_uri":"spotify:track:gone","master_metadata_track_name":"Gone","master_metadata_album_artist_name":"A"},
		{"ts":"2020-01-02T10:00:00Z","ms_played":60000,"spotify_track_uri":"spotify:track:t1","master_metadata_track_name":"One","master_metadata_album_artist_name":"A"}
	]`)
	if err := s.Start(context.Background(), u, TypeFullPrivacy, id, []string{f}); err != nil {
		t.Fatal(err)
	}
	st := wait(t, s, u.ID, id)
	if st.Status != "success" || st.Total != 6 || st.Current != 6 {
		t.Fatalf("state %+v", st)
	}
	var n int
	s.pool.QueryRow(context.Background(), `SELECT count(*) FROM plays WHERE user_id = $1 AND source = 'full-privacy'`, u.ID).Scan(&n)
	// t1, (t2 is within 60 s of t1 in the same batch → dropped like the original), t1 next day
	if n != 2 {
		t.Fatalf("want 2 plays, got %d", n)
	}
	if _, err := os.Stat(f); !os.IsNotExist(err) {
		t.Fatalf("files must be removed after success")
	}
	// importing the same file again adds nothing
	id2 := db.NewID()
	f2 := write(t, s.Dir(id2), "a.json", `[{"ts":"2020-01-01T10:00:20Z","ms_played":120000,"spotify_track_uri":"spotify:track:t1","master_metadata_track_name":"One","master_metadata_album_artist_name":"A"}]`)
	if err := s.Start(context.Background(), u, TypeFullPrivacy, id2, []string{f2}); err != nil {
		t.Fatal(err)
	}
	wait(t, s, u.ID, id2)
	s.pool.QueryRow(context.Background(), `SELECT count(*) FROM plays WHERE user_id = $1`, u.ID).Scan(&n)
	if n != 2 {
		t.Fatalf("duplicate within 60 s was stored: %d", n)
	}
}

func TestPrivacyImportSearch(t *testing.T) {
	s, u, searches := setup(t)
	id := db.NewID()
	f := write(t, s.Dir(id), "StreamingHistory0.json", `[
		{"endTime":"2019-05-01 08:30","artistName":"Artíst","trackName":"Café","msPlayed":200000},
		{"endTime":"2019-05-01 09:30","artistName":"X","trackName":"Song (Remix)","msPlayed":200000},
		{"endTime":"2019-05-01 10:30","artistName":"X","trackName":"Unknown","msPlayed":200000}
	]`)
	if err := s.Start(context.Background(), u, TypePrivacy, id, []string{f}); err != nil {
		t.Fatal(err)
	}
	if st := wait(t, s, u.ID, id); st.Status != "success" {
		t.Fatalf("state %+v", st)
	}
	var playedAt time.Time
	var n int
	s.pool.QueryRow(context.Background(), `SELECT count(*), min(played_at) FROM plays WHERE user_id = $1`, u.ID).Scan(&n, &playedAt)
	if n != 2 || !playedAt.Equal(time.Date(2019, 5, 1, 8, 30, 0, 0, time.UTC)) {
		t.Fatalf("n=%d first=%v", n, playedAt)
	}
	want := []string{"track:Cafe artist:Artist", "track:Song (Remix) artist:X", "track:Song  artist:X",
		"track:Unknown artist:X", "track:Unknown artist:X"}
	if strings.Join(*searches, "|") != strings.Join(want, "|") {
		t.Fatalf("searches %q", *searches)
	}
}

func TestInvalidFiles(t *testing.T) {
	s, u, _ := setup(t)
	id := db.NewID()
	f := write(t, s.Dir(id), "x.json", `{"not":"an array"}`)
	if err := s.Start(context.Background(), u, TypePrivacy, id, []string{f}); err != ErrInitFailed {
		t.Fatalf("want ErrInitFailed, got %v", err)
	}
	if !s.CanImport(u.ID) {
		t.Fatal("lock not released")
	}
}

func TestStreamingHistoryKeepsEverything(t *testing.T) {
	s, u, _ := setup(t)
	ctx := context.Background()
	content := `[
		{"ts":"2024-03-01T10:00:00Z","ms_played":8000,"spotify_track_uri":"spotify:track:t9","master_metadata_track_name":"Short","master_metadata_album_artist_name":"A","master_metadata_album_album_name":"Al","platform":"android","conn_country":"DE","reason_start":"trackdone","reason_end":"fwdbtn","shuffle":true,"skipped":true,"offline":false,"incognito_mode":false,"extra_field":"kept"},
		{"ts":"2024-03-01T11:00:00Z","ms_played":900000,"spotify_track_uri":null,"episode_name":"Folge 1","episode_show_name":"Podcast","spotify_episode_uri":"spotify:episode:e1","reason_start":"clickrow","reason_end":"endplay"},
		{"ts":"2024-03-01T12:00:00Z","ms_played":150000,"spotify_track_uri":"spotify:track:t8","master_metadata_track_name":"Long","master_metadata_album_artist_name":"A","reason_start":"clickrow","reason_end":"trackdone","skipped":false}
	]`
	for i := 0; i < 2; i++ { // the second import of the same file adds nothing
		id := db.NewID()
		f := write(t, s.Dir(id), "Streaming_History_Audio_2024.json", content)
		if err := s.Start(ctx, u, TypeFullPrivacy, id, []string{f}); err != nil {
			t.Fatal(err)
		}
		if st := wait(t, s, u.ID, id); st.Status != "success" {
			t.Fatalf("state %+v", st)
		}
	}
	var n, plays int
	s.pool.QueryRow(ctx, `SELECT count(*) FROM streaming_history WHERE user_id = $1`, u.ID).Scan(&n)
	s.pool.QueryRow(ctx, `SELECT count(*) FROM plays WHERE user_id = $1`, u.ID).Scan(&plays)
	if n != 3 || plays != 1 {
		t.Fatalf("history %d plays %d (only the 150 s track is a play)", n, plays)
	}
	var typ, trackID, reasonEnd, platform, extra string
	var skipped, shuffle bool
	if err := s.pool.QueryRow(ctx, `SELECT item_type, track_id, reason_end, platform, skipped, shuffle, raw->>'extra_field'
		FROM streaming_history WHERE ms_played = 8000`).Scan(&typ, &trackID, &reasonEnd, &platform, &skipped, &shuffle, &extra); err != nil {
		t.Fatal(err)
	}
	if typ != "track" || trackID != "t9" || reasonEnd != "fwdbtn" || platform != "android" || !skipped || !shuffle || extra != "kept" {
		t.Fatalf("short entry %s %s %s %s %v %v %s", typ, trackID, reasonEnd, platform, skipped, shuffle, extra)
	}
	var show, episode string
	if err := s.pool.QueryRow(ctx, `SELECT item_type, show_name, episode_name FROM streaming_history WHERE uri = 'spotify:episode:e1'`).
		Scan(&typ, &show, &episode); err != nil || typ != "episode" || show != "Podcast" || episode != "Folge 1" {
		t.Fatalf("episode %s %s %s %v", typ, show, episode, err)
	}

	// privacy: the search match is linked to the entry
	id := db.NewID()
	f := write(t, s.Dir(id), "StreamingHistory0.json", `[
		{"endTime":"2019-05-01 08:30","artistName":"Artíst","trackName":"Café","msPlayed":200000},
		{"endTime":"2019-05-01 08:31","artistName":"Artíst","trackName":"Café","msPlayed":3000}]`)
	if err := s.Start(ctx, u, TypePrivacy, id, []string{f}); err != nil {
		t.Fatal(err)
	}
	wait(t, s, u.ID, id)
	var linked, unlinked int
	s.pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE track_id = 's1'), count(*) FILTER (WHERE track_id IS NULL)
		FROM streaming_history WHERE format = 'privacy'`).Scan(&linked, &unlinked)
	if linked != 1 || unlinked != 1 {
		t.Fatalf("privacy linked %d unlinked %d", linked, unlinked)
	}
}
