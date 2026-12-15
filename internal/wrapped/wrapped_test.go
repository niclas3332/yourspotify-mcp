package wrapped_test

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"yourspotify-extended/internal/db"
	"yourspotify-extended/internal/db/dbtest"
	"yourspotify-extended/internal/wrapped"
)

func TestCleanPath(t *testing.T) {
	ok := map[string]string{
		"index.html": "index.html", "./app.js": "app.js", "/img/a.svg": "img/a.svg",
		`img\b.png`: "img/b.png", "a/../b.css": "b.css", "  fonts/x.woff2 ": "fonts/x.woff2",
	}
	for in, want := range ok {
		if got, err := wrapped.CleanPath(in); err != nil || got != want {
			t.Errorf("CleanPath(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"", "..", "../x.html", "a/../../x.js", ".env", "a/.git/config", "a\x00.js", "a?b.js", strings.Repeat("a", 201) + ".js"} {
		if got, err := wrapped.CleanPath(in); err == nil {
			t.Errorf("CleanPath(%q) = %q, want error", in, got)
		}
	}
}

func TestNormalizeFiles(t *testing.T) {
	files, err := wrapped.NormalizeFiles([]wrapped.File{
		{Path: "index.html", Data: []byte("a")}, {Path: "./index.html", Data: []byte("b")}, {Path: "Logo.SVG", Data: []byte("<svg/>")},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 || string(files[0].Data) != "b" || files[1].ContentType != "image/svg+xml" ||
		files[0].ContentType != "text/html; charset=utf-8" {
		t.Fatalf("files: %+v", files)
	}
	var ie *wrapped.InputError
	if _, err := wrapped.NormalizeFiles([]wrapped.File{{Path: "run.exe"}}); !errors.As(err, &ie) || !strings.Contains(ie.Msg, ".exe") {
		t.Fatalf("exe: %v", err)
	}
	big := make([]byte, wrapped.MaxTotalBytes/2+1)
	if _, err := wrapped.NormalizeFiles([]wrapped.File{{Path: "a.png", Data: big}, {Path: "b.png", Data: big}}); !errors.As(err, &ie) {
		t.Fatalf("too large: %v", err)
	}
}

func zipOf(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(content)) //nolint:errcheck
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestReadZip(t *testing.T) {
	// zipped folder: the folder is removed, system files are skipped
	files, err := wrapped.ReadZip(zipOf(t, map[string]string{
		"wrapped/index.html": "<title> Mein &amp; Jahr </title>", "wrapped/js/app.js": "x",
		"__MACOSX/wrapped/._index.html": "junk", "wrapped/.DS_Store": "junk",
	}))
	if err != nil {
		t.Fatal(err)
	}
	paths := map[string]bool{}
	for _, f := range files {
		paths[f.Path] = true
	}
	if len(files) != 2 || !paths["index.html"] || !paths["js/app.js"] {
		t.Fatalf("paths: %v", paths)
	}
	if got := wrapped.TitleOf(files); got != "Mein & Jahr" {
		t.Fatalf("title %q", got)
	}
	// index.html at the root: paths stay
	files, err = wrapped.ReadZip(zipOf(t, map[string]string{"index.html": "", "a/b.css": ""}))
	if err != nil || len(files) != 2 {
		t.Fatalf("root: %v %v", files, err)
	}
	if _, err := wrapped.ReadZip([]byte("no zip")); err == nil {
		t.Fatal("invalid zip accepted")
	}
	// unpacked size is limited while reading (zip bomb)
	bomb := zipOf(t, map[string]string{"index.html": strings.Repeat("0", wrapped.MaxTotalBytes+10)})
	if _, err := wrapped.ReadZip(bomb); err == nil || !strings.Contains(err.Error(), "MB") {
		t.Fatalf("bomb: %v", err)
	}
}

func TestViewToken(t *testing.T) {
	s := wrapped.New(nil, "key-0123456789abcdef0123456789abcdef", "https://x.example")
	now := time.Now()
	tok := s.ViewToken("abc123", now)
	if id, ok := s.CheckViewToken(tok, now); !ok || id != "abc123" {
		t.Fatalf("valid token rejected: %q %v", id, ok)
	}
	if _, ok := s.CheckViewToken(tok, now.Add(wrapped.ViewTTL+time.Minute)); ok {
		t.Fatal("expired token accepted")
	}
	parts := strings.Split(tok, ".")
	if _, ok := s.CheckViewToken("other."+parts[1]+"."+parts[2], now); ok {
		t.Fatal("token for another id accepted")
	}
	other := wrapped.New(nil, "another-key-0123456789abcdef012345", "https://x.example")
	if _, ok := other.CheckViewToken(tok, now); ok {
		t.Fatal("token of another key accepted")
	}
	for _, bad := range []string{"", "a.b", "a.1.x", "a.x.y.z"} {
		if _, ok := s.CheckViewToken(bad, now); ok {
			t.Fatalf("%q accepted", bad)
		}
	}
}

func TestSaveListShareDelete(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	s := wrapped.New(pool, "key-0123456789abcdef0123456789abcdef", "https://music.example")
	users := make([]*db.User, 2)
	for i, name := range []string{"me", "other"} {
		users[i] = &db.User{ID: db.NewID(), SpotifyID: "sp_" + name, Username: name, Settings: db.DefaultSettings()}
		if err := db.InsertUser(ctx, pool, users[i]); err != nil {
			t.Fatal(err)
		}
	}
	me, other := users[0].ID, users[1].ID
	var ie *wrapped.InputError

	if _, err := s.Save(ctx, me, "", wrapped.Meta{Title: "x"}, []wrapped.File{{Path: "app.js"}}, false); !errors.As(err, &ie) ||
		!strings.Contains(ie.Msg, "index.html") {
		t.Fatalf("missing index: %v", err)
	}
	if _, err := s.Save(ctx, me, "", wrapped.Meta{}, []wrapped.File{{Path: "index.html"}}, false); !errors.As(err, &ie) {
		t.Fatalf("missing title: %v", err)
	}
	if _, err := s.Save(ctx, me, "", wrapped.Meta{Title: "x", CoverURL: "http://insecure.example/a.png"},
		[]wrapped.File{{Path: "index.html"}}, false); !errors.As(err, &ie) {
		t.Fatalf("http cover: %v", err)
	}
	if _, err := s.Save(ctx, me, "", wrapped.Meta{Title: "x", PeriodFrom: "2026-12-31", PeriodTo: "2026-01-01"},
		[]wrapped.File{{Path: "index.html"}}, false); !errors.As(err, &ie) {
		t.Fatalf("period order: %v", err)
	}

	w, err := s.Save(ctx, me, "", wrapped.Meta{Title: "Wrapped 2026", Summary: "Dein Jahr", PeriodFrom: "2026-01-01",
		PeriodTo: "2026-12-04", CoverURL: "https://i.scdn.co/image/x", CreatedBy: "Claude"},
		[]wrapped.File{{Path: "index.html", Data: []byte("<h1>hi</h1>")}, {Path: "app.js", Data: []byte("1")}}, false)
	if err != nil {
		t.Fatal(err)
	}
	if w.Title != "Wrapped 2026" || w.FileCount != 2 || w.SizeBytes != 12 || w.Shared || w.CreatedBy != "Claude" ||
		*w.PeriodFrom != "2026-01-01" || *w.PeriodTo != "2026-12-04" {
		t.Fatalf("saved: %+v", w)
	}

	// update: keep existing files, replace one, title stays
	w2, err := s.Save(ctx, me, w.ID, wrapped.Meta{Summary: "Neu"}, []wrapped.File{{Path: "style.css", Data: []byte("a{}")}}, true)
	if err != nil {
		t.Fatal(err)
	}
	if w2.Title != "Wrapped 2026" || w2.Summary != "Neu" || w2.FileCount != 3 {
		t.Fatalf("keep update: %+v", w2)
	}
	// update without keep: all files replaced
	w3, err := s.Save(ctx, me, w.ID, wrapped.Meta{}, []wrapped.File{{Path: "index.html", Data: []byte("v2")}}, false)
	if err != nil || w3.FileCount != 1 {
		t.Fatalf("replace update: %+v %v", w3, err)
	}
	f, _, err := s.File(ctx, w.ID, "index.html")
	if err != nil || string(f.Data) != "v2" || f.ContentType != "text/html; charset=utf-8" {
		t.Fatalf("file: %+v %v", f, err)
	}
	// another user can neither update nor read it
	if _, err := s.Save(ctx, other, w.ID, wrapped.Meta{}, []wrapped.File{{Path: "index.html"}}, false); !errors.Is(err, wrapped.ErrNotFound) {
		t.Fatalf("foreign update: %v", err)
	}
	if _, err := s.Get(ctx, other, w.ID); !errors.Is(err, wrapped.ErrNotFound) {
		t.Fatalf("foreign get: %v", err)
	}
	if list, _ := s.List(ctx, other); len(list) != 0 {
		t.Fatalf("foreign list: %v", list)
	}

	// share on, token stays when turned on again, off removes it
	sh, err := s.SetShared(ctx, me, w.ID, true)
	if err != nil || !sh.Shared || !strings.HasPrefix(sh.ShareURL, "https://music.example/w/") {
		t.Fatalf("share: %+v %v", sh, err)
	}
	sh2, _ := s.SetShared(ctx, me, w.ID, true)
	if sh2.ShareURL != sh.ShareURL {
		t.Fatal("share link changed on second enable")
	}
	token := strings.TrimPrefix(sh.ShareURL, "https://music.example/w/")
	info, err := s.GetShared(ctx, token)
	if err != nil || info.ID != w.ID || info.Owner != "me" {
		t.Fatalf("shared: %+v %v", info, err)
	}
	if _, err := s.SetShared(ctx, other, w.ID, false); !errors.Is(err, wrapped.ErrNotFound) {
		t.Fatalf("foreign unshare: %v", err)
	}
	if off, err := s.SetShared(ctx, me, w.ID, false); err != nil || off.Shared {
		t.Fatalf("unshare: %+v %v", off, err)
	}
	if _, err := s.GetShared(ctx, token); !errors.Is(err, wrapped.ErrNotFound) {
		t.Fatalf("old token still works: %v", err)
	}

	if list, _ := s.List(ctx, me); len(list) != 1 {
		t.Fatalf("list: %v", list)
	}
	if err := s.Delete(ctx, other, w.ID); !errors.Is(err, wrapped.ErrNotFound) {
		t.Fatalf("foreign delete: %v", err)
	}
	if err := s.Delete(ctx, me, w.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.File(ctx, w.ID, "index.html"); !errors.Is(err, wrapped.ErrNotFound) {
		t.Fatalf("file after delete: %v", err)
	}
}
