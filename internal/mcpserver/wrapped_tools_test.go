package mcpserver_test

import (
	"context"
	"encoding/base64"
	"strings"
	"testing"

	"yourspotify-extended/internal/db"
)

func TestWrappedTools(t *testing.T) {
	e := newEnv(t, "")
	_, access, _ := e.authorize(e.session(e.admin.ID))
	s := e.mcpSession(access)

	if _, isErr, text := call(t, s, "save_wrapped", map[string]any{"title": "x", "files": []any{map[string]any{"path": "app.js", "content": "1"}}}); !isErr || !strings.Contains(text, "index.html") {
		t.Fatalf("missing index.html: %v %s", isErr, text)
	}
	if _, isErr, text := call(t, s, "save_wrapped", map[string]any{"title": "x", "files": []any{
		map[string]any{"path": "index.html", "content": "x"}, map[string]any{"path": "a.png", "content": "%%%", "encoding": "base64"}}}); !isErr || !strings.Contains(text, "base64") {
		t.Fatalf("bad base64: %v %s", isErr, text)
	}
	png := base64.StdEncoding.EncodeToString([]byte{0x89, 'P', 'N', 'G'})
	res := mustOK(t, s, "save_wrapped", map[string]any{
		"title": "Wrapped 2026", "summary": "Dein Jahr", "period_from": "2026-01-01", "period_to": "2026-12-04",
		"cover_image_url": "https://i.scdn.co/image/abc",
		"files": []any{
			map[string]any{"path": "index.html", "content": "<h1>2026</h1><script src=\"app.js\"></script>"},
			map[string]any{"path": "app.js", "content": "console.log(1)"},
			map[string]any{"path": "img/a.png", "content": png, "encoding": "base64"},
		},
	})
	w := res["wrapped"].(map[string]any)
	id := w["id"].(string)
	if w["title"] != "Wrapped 2026" || w["fileCount"] != 3.0 || w["createdBy"] != "Test Client" || w["shared"] != false ||
		w["app_url"] != e.base+"/wrapped/"+id || w["coverUrl"] != "https://i.scdn.co/image/abc" {
		t.Fatalf("save: %v", res)
	}

	list := mustOK(t, s, "list_wrapped", nil)
	if l := list["wrapped"].([]any); len(l) != 1 || l[0].(map[string]any)["id"] != id {
		t.Fatalf("list: %v", list)
	}
	got := mustOK(t, s, "get_wrapped", map[string]any{"id": id, "include_content": true})
	files := map[string]map[string]any{}
	for _, f := range got["files"].([]any) {
		m := f.(map[string]any)
		files[m["path"].(string)] = m
	}
	if files["app.js"]["content"] != "console.log(1)" || files["img/a.png"]["omitted"] != "binary file" || files["img/a.png"]["size"] != 4.0 {
		t.Fatalf("get: %v", got)
	}

	// update one file, keep the others; the title stays
	res = mustOK(t, s, "save_wrapped", map[string]any{"id": id, "keep_existing_files": true,
		"files": []any{map[string]any{"path": "app.js", "content": "console.log(2)"}}})
	if w := res["wrapped"].(map[string]any); w["fileCount"] != 3.0 || w["title"] != "Wrapped 2026" {
		t.Fatalf("update: %v", res)
	}
	if _, isErr, text := call(t, s, "get_wrapped", map[string]any{"id": "nope"}); !isErr || !strings.Contains(text, "list_wrapped") {
		t.Fatalf("unknown id: %v %s", isErr, text)
	}
}

func TestImageURLs(t *testing.T) {
	e := newEnv(t, "")
	e.seed(e.admin.ID)
	ctx := context.Background()
	w640, w300, w64 := 640, 300, 64
	if err := db.UpsertAlbums(ctx, e.pool, []db.Album{{ID: "al1", Name: "Album One", ArtistIDs: []string{"ar1"}, Images: []db.Image{
		{URL: "https://img/640", Width: &w640}, {URL: "https://img/300", Width: &w300}, {URL: "https://img/64", Width: &w64}}}}); err != nil {
		t.Fatal(err)
	}
	if err := db.UpsertArtists(ctx, e.pool, []db.Artist{{ID: "ar1", Name: "Artist One", Images: []db.Image{{URL: "https://img/artist", Width: &w640}}}}); err != nil {
		t.Fatal(err)
	}
	_, access, _ := e.authorize(e.session(e.admin.ID))
	s := e.mcpSession(access)
	day := map[string]any{"from": "2026-11-10", "to": "2026-11-10"}
	if tr := mustOK(t, s, "top_tracks", day)["tracks"].([]any)[0].(map[string]any); tr["image_url"] != "https://img/300" {
		t.Fatalf("track image: %v", tr)
	}
	if al := mustOK(t, s, "top_albums", day)["albums"].([]any)[0].(map[string]any); al["image_url"] != "https://img/300" {
		t.Fatalf("album image: %v", al)
	}
	for _, a := range mustOK(t, s, "top_artists", day)["artists"].([]any) {
		a := a.(map[string]any)
		if a["artist_id"] == "ar1" && a["image_url"] != "https://img/artist" {
			t.Fatalf("artist image: %v", a)
		}
		if a["artist_id"] == "ar2" && a["image_url"] != nil {
			t.Fatalf("artist without image: %v", a)
		}
	}
	sum := mustOK(t, s, "listening_summary", day)
	if tr := sum["top_tracks"].([]any)[0].(map[string]any); tr["image_url"] != "https://img/300" {
		t.Fatalf("summary image: %v", tr)
	}
	ts := mustOK(t, s, "track_stats", map[string]any{"id": "t1"})
	if ts["track"].(map[string]any)["image_url"] != "https://img/300" {
		t.Fatalf("track stats image: %v", ts)
	}
	as := mustOK(t, s, "artist_stats", map[string]any{"id": "ar1"})
	if as["artist"].(map[string]any)["image_url"] != "https://img/artist" ||
		as["top_tracks"].([]any)[0].(map[string]any)["image_url"] != "https://img/300" {
		t.Fatalf("artist stats images: %v", as)
	}
	lib := mustOK(t, s, "search_my_library", map[string]any{"query": "one"})
	if lib["albums"].([]any)[0].(map[string]any)["image_url"] != "https://img/300" {
		t.Fatalf("library image: %v", lib)
	}
}
