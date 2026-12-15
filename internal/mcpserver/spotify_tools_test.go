package mcpserver_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"yourspotify-extended/internal/auth"
	"yourspotify-extended/internal/db"
)

// fakeSpotify is a minimal Spotify Web API for the tool tests.
type fakeSpotify struct {
	mu       sync.Mutex
	searches []string // offsets
	added    []map[string]any
}

func (f *fakeSpotify) handler(t *testing.T) http.Handler {
	mux := http.NewServeMux()
	writeJSON := func(w http.ResponseWriter, status int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(v)
	}
	mux.HandleFunc("GET /search", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer spotify-access" {
			writeJSON(w, 401, map[string]any{"error": map[string]any{"status": 401, "message": "bad token"}})
			return
		}
		off := r.URL.Query().Get("offset")
		f.mu.Lock()
		f.searches = append(f.searches, off)
		f.mu.Unlock()
		n := 10
		next := any("https://api.spotify.com/v1/search?offset=next")
		if off == "10" { // second page is the last one
			n, next = 5, nil
		}
		items := []map[string]any{}
		for i := 0; i < n; i++ {
			items = append(items, map[string]any{
				"id": fmt.Sprintf("tr%s%d", off, i), "name": fmt.Sprintf("Song %s-%d", off, i), "duration_ms": 200000,
				"uri":     fmt.Sprintf("spotify:track:tr%s%d", off, i),
				"artists": []map[string]any{{"id": "a1", "name": "Band"}}, "album": map[string]any{"name": "LP"},
			})
		}
		writeJSON(w, 200, map[string]any{"tracks": map[string]any{"items": items, "total": 15, "limit": 10, "next": next}})
	})
	playlist := func(id, owner string, collab bool) map[string]any {
		return map[string]any{"id": id, "name": "List " + id, "uri": "spotify:playlist:" + id, "collaborative": collab,
			"owner": map[string]any{"id": owner, "display_name": owner}, "items": map[string]any{"total": 3}}
	}
	mux.HandleFunc("GET /playlists/{id}", func(w http.ResponseWriter, r *http.Request) {
		switch r.PathValue("id") {
		case "mine1":
			writeJSON(w, 200, playlist("mine1", "sp_admin", false))
		case "foreign1":
			writeJSON(w, 200, playlist("foreign1", "someone", false))
		default:
			writeJSON(w, 404, map[string]any{"error": map[string]any{"status": 404, "message": "Resource not found"}})
		}
	})
	mux.HandleFunc("POST /playlists/{id}/items", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		body["playlist"] = r.PathValue("id")
		f.mu.Lock()
		f.added = append(f.added, body)
		f.mu.Unlock()
		writeJSON(w, 201, map[string]any{"snapshot_id": "snap1"})
	})
	mux.HandleFunc("GET /me/player", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{
			"is_playing": true, "progress_ms": 65000, "shuffle_state": true, "repeat_state": "off",
			"currently_playing_type": "track",
			"device":                 map[string]any{"id": "dev1", "name": "Laptop", "type": "Computer", "is_active": true, "volume_percent": 40},
			"context":                map[string]any{"type": "playlist", "uri": "spotify:playlist:mine1"},
			"item": map[string]any{"id": "t1", "name": "Track One", "duration_ms": 180000, "uri": "spotify:track:t1",
				"artists": []map[string]any{{"id": "ar1", "name": "Artist One"}}, "album": map[string]any{"name": "Album One"}},
		})
	})
	mux.HandleFunc("PUT /me/player/play", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 404, map[string]any{"error": map[string]any{"status": 404, "message": "Player command failed: No active device found", "reason": "NO_ACTIVE_DEVICE"}})
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected Spotify request %s %s", r.Method, r.URL)
		writeJSON(w, 500, map[string]any{})
	})
	return mux
}

func TestSpotifyTools(t *testing.T) {
	f := &fakeSpotify{}
	fs := httptest.NewServer(f.handler(t))
	defer fs.Close()
	e := newEnv(t, fs.URL)
	_, access, _ := e.authorize(e.session(e.admin.ID))
	s := e.mcpSession(access)

	// search pages in steps of 10 up to the limit
	res := mustOK(t, s, "search", map[string]any{"query": "song", "limit": 15})
	tracks := res["tracks"].([]any)
	if len(tracks) != 15 || tracks[0].(map[string]any)["uri"] != "spotify:track:tr00" || tracks[0].(map[string]any)["duration"] != "3:20" {
		t.Fatalf("search: %v", res)
	}
	if strings.Join(f.searches, ",") != "0,10" {
		t.Fatalf("search offsets: %v", f.searches)
	}

	// add to own playlist
	res = mustOK(t, s, "add_to_playlist", map[string]any{"playlist": "spotify:playlist:mine1",
		"uris": []string{"t1", "spotify:track:t2", "https://open.spotify.com/track/t3?si=abc"}, "position": 0})
	if res["added"] != 3.0 || len(f.added) != 1 {
		t.Fatalf("add: %v %v", res, f.added)
	}
	got := f.added[0]
	if fmt.Sprint(got["uris"]) != "[spotify:track:t1 spotify:track:t2 spotify:track:t3]" || got["position"] != 0.0 || got["playlist"] != "mine1" {
		t.Fatalf("add request: %v", got)
	}
	// foreign playlist is refused before writing
	if _, isErr, text := call(t, s, "add_to_playlist", map[string]any{"playlist": "foreign1", "uris": []string{"t1"}}); !isErr || !strings.Contains(text, "owned by someone") {
		t.Fatalf("foreign playlist: %v %s", isErr, text)
	}
	if _, isErr, text := call(t, s, "add_to_playlist", map[string]any{"playlist": "mine1", "uris": []string{"not a uri!"}}); !isErr || !strings.Contains(text, "not a Spotify track") {
		t.Fatalf("bad uri: %v %s", isErr, text)
	}
	if len(f.added) != 1 {
		t.Fatalf("unexpected writes: %v", f.added)
	}

	// now playing
	np := mustOK(t, s, "now_playing", nil)
	if np["is_playing"] != true || np["progress"] != "1:05" || np["track"].(map[string]any)["name"] != "Track One" ||
		np["device"].(map[string]any)["name"] != "Laptop" || np["context"].(map[string]any)["uri"] != "spotify:playlist:mine1" {
		t.Fatalf("now playing: %v", np)
	}

	// Spotify errors become clear tool errors
	if _, isErr, text := call(t, s, "play", map[string]any{"uris": []string{"t1"}}); !isErr || !strings.Contains(text, "No active Spotify device") {
		t.Fatalf("no device: %v %s", isErr, text)
	}

	// missing scopes: tell the user to reconnect Spotify
	if _, err := e.pool.Exec(context.Background(), `UPDATE users SET scopes = $2 WHERE id = $1`, e.admin.ID, auth.OriginalScopes); err != nil {
		t.Fatal(err)
	}
	if _, isErr, text := call(t, s, "liked_songs", nil); !isErr || !strings.Contains(text, "user-library-read") || !strings.Contains(text, "reconnect Spotify") {
		t.Fatalf("missing scope: %v %s", isErr, text)
	}

	// Spotify tokens gone (refresh token revoked): log in again
	if err := db.ClearSpotifyTokens(context.Background(), e.pool, e.admin.ID); err != nil {
		t.Fatal(err)
	}
	if _, isErr, text := call(t, s, "search", map[string]any{"query": "x"}); !isErr || !strings.Contains(text, "log in again") {
		t.Fatalf("relogin: %v %s", isErr, text)
	}
}
