package mcpserver_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// localSpotify answers the player and track lookups of the superlike and
// context tools; every other request (catalog fill) gets a 404.
func localSpotify() http.Handler {
	mux := http.NewServeMux()
	writeJSON := func(w http.ResponseWriter, status int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(v)
	}
	track := func(id, name string) map[string]any {
		return map[string]any{"id": id, "name": name, "type": "track", "duration_ms": 180000, "uri": "spotify:track:" + id,
			"artists": []map[string]any{{"id": "ar1", "name": "Artist One"}}, "album": map[string]any{"id": "al1", "name": "Album One"}}
	}
	mux.HandleFunc("GET /me/player", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"is_playing": true, "currently_playing_type": "track", "item": track("t1", "Track One")})
	})
	mux.HandleFunc("GET /tracks/{id}", func(w http.ResponseWriter, r *http.Request) {
		// t2old is relinked to the playable t2
		if id := r.PathValue("id"); id == "t2" || id == "t2old" {
			tr := track("t2", "Track Two")
			if id == "t2old" {
				tr["linked_from"] = map[string]any{"id": "t2old", "uri": "spotify:track:t2old"}
			}
			writeJSON(w, 200, tr)
			return
		}
		writeJSON(w, 404, map[string]any{"error": map[string]any{"status": 404, "message": "not found"}})
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 404, map[string]any{"error": map[string]any{"status": 404, "message": "not found"}})
	})
	return mux
}

func TestLocalTools(t *testing.T) {
	fs := httptest.NewServer(localSpotify())
	defer fs.Close()
	e := newEnv(t, fs.URL)
	_, access, _ := e.authorize(e.session(e.admin.ID))
	s := e.mcpSession(access)

	// without track: the currently playing song
	if res := mustOK(t, s, "superlike_track", nil); res["track_id"] != "t1" {
		t.Fatalf("superlike current: %v", res)
	}
	mustOK(t, s, "superlike_track", map[string]any{"track": "spotify:track:t1"})
	// relinked id is stored as the playable id
	if res := mustOK(t, s, "superlike_track", map[string]any{"track": "https://open.spotify.com/track/t2old?si=x"}); res["track_id"] != "t2" {
		t.Fatalf("superlike relinked: %v", res)
	}
	if _, isErr, text := call(t, s, "superlike_track", map[string]any{"track": "not an id!"}); !isErr || !strings.Contains(text, "track") {
		t.Fatalf("bad id: %v %s", isErr, text)
	}

	res := mustOK(t, s, "get_superlikes", map[string]any{"period": "today"})
	list := res["superlikes"].([]any)
	if len(list) != 2 {
		t.Fatalf("ranking: %v", res)
	}
	first := list[0].(map[string]any)
	if first["track_id"] != "t1" || first["count"] != 2.0 || first["uri"] != "spotify:track:t1" {
		t.Fatalf("ranking order: %v", res)
	}
	// source is the name of the OAuth client
	if src := first["sources"].([]any); len(src) != 1 || src[0].(map[string]any)["source"] != "Test Client" || src[0].(map[string]any)["count"] != 2.0 {
		t.Fatalf("sources: %v", first["sources"])
	}
	if _, isErr, _ := call(t, s, "get_superlikes", map[string]any{"limit": 101}); !isErr {
		t.Fatal("limit 101 accepted")
	}

	// remove takes back one like at a time
	mustOK(t, s, "remove_superlike", map[string]any{"track": "t1"})
	res = mustOK(t, s, "get_superlikes", map[string]any{"period": "today"})
	if c := res["superlikes"].([]any)[0].(map[string]any); c["count"] != 1.0 {
		t.Fatalf("after remove: %v", res)
	}
	mustOK(t, s, "remove_superlike", map[string]any{"track": "t1"})
	if _, isErr, text := call(t, s, "remove_superlike", map[string]any{"track": "t1"}); !isErr || !strings.Contains(text, "no superlike") {
		t.Fatalf("remove without like: %v %s", isErr, text)
	}

	// contexts: created on first use, names compare without case and spaces
	if res := mustOK(t, s, "add_track_context", map[string]any{"context": "Suff / Party"}); res["track_id"] != "t1" || res["context"] != "Suff / Party" {
		t.Fatalf("add context: %v", res)
	}
	if res := mustOK(t, s, "add_track_context", map[string]any{"context": "  suff / party ", "track": "t2"}); res["context"] != "Suff / Party" {
		t.Fatalf("same context: %v", res)
	}
	mustOK(t, s, "add_track_context", map[string]any{"context": "Arbeiten", "track": "t2"})
	if _, isErr, _ := call(t, s, "add_track_context", map[string]any{"context": " "}); !isErr {
		t.Fatal("empty context accepted")
	}

	res = mustOK(t, s, "get_track_contexts", nil)
	all := res["contexts"].([]any)
	if len(all) != 2 || all[0].(map[string]any)["name"] != "Arbeiten" || all[1].(map[string]any)["count"] != 2.0 {
		t.Fatalf("all contexts: %v", res)
	}
	res = mustOK(t, s, "get_track_contexts", map[string]any{"track": "t2"})
	if len(res["contexts"].([]any)) != 2 {
		t.Fatalf("track contexts: %v", res)
	}

	res = mustOK(t, s, "get_tracks_by_context", map[string]any{"context": "SUFF / PARTY"})
	tracks := res["tracks"].([]any)
	if len(tracks) != 2 || tracks[0].(map[string]any)["track_id"] != "t2" || tracks[1].(map[string]any)["uri"] != "spotify:track:t1" {
		t.Fatalf("tracks by context: %v", res)
	}

	mustOK(t, s, "remove_track_context", map[string]any{"context": "suff / party", "track": "t2"})
	if _, isErr, text := call(t, s, "remove_track_context", map[string]any{"context": "suff / party", "track": "t2"}); !isErr || !strings.Contains(text, "not assigned") {
		t.Fatalf("remove twice: %v %s", isErr, text)
	}
	res = mustOK(t, s, "get_tracks_by_context", map[string]any{"context": "Suff / Party"})
	if len(res["tracks"].([]any)) != 1 {
		t.Fatalf("after remove: %v", res)
	}
}
