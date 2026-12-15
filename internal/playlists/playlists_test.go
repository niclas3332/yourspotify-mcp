package playlists

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"yourspotify-extended/internal/auth"
	"yourspotify-extended/internal/db"
	"yourspotify-extended/internal/db/dbtest"
	"yourspotify-extended/internal/spotify"
)

var ctx = context.Background()

// fakeSpotify keeps liked songs and playlists in memory and applies writes.
type fakeSpotify struct {
	mu      sync.Mutex
	liked   []string // newest first
	lists   map[string]*fakeList
	order   []string
	created int
	calls   []string
	top     map[string][]string // "tracks/short_term" → ids in rank order
	// relinked: stored id → id playable in the market (returned with a market)
	relinked map[string]string
	// unplayable: ids not playable in the market (is_playable false)
	unplayable map[string]bool
}

// listTrack is a track of a list as returned with the request's market.
func (f *fakeSpotify) listTrack(id string, q url.Values) map[string]any {
	play, ok := f.relinked[id]
	if !ok || q.Get("market") == "" {
		t := track(id)
		if q.Get("market") != "" {
			t["is_playable"] = !f.unplayable[id]
		}
		return t
	}
	t := track(play)
	t["linked_from"] = map[string]any{"id": id, "uri": "spotify:track:" + id}
	return t
}

type fakeList struct {
	id, name, owner string
	collab          bool
	desc            string
	tracks          []string
	snap            int
}

func track(id string) map[string]any {
	return map[string]any{"id": id, "name": "Song " + id, "uri": "spotify:track:" + id, "duration_ms": 180000, "type": "track",
		"album":   map[string]any{"id": "al-" + id, "name": "Album " + id, "images": []any{map[string]any{"url": "https://img/" + id, "width": 640}}},
		"artists": []any{map[string]any{"id": "ar-" + id, "name": "Artist " + id}}}
}

func (f *fakeSpotify) meta(l *fakeList) map[string]any {
	return map[string]any{"id": l.id, "name": l.name, "description": l.desc, "collaborative": l.collab,
		"snapshot_id": l.id + "-" + strconv.Itoa(l.snap), "owner": map[string]any{"id": l.owner, "display_name": l.owner},
		"items": map[string]any{"total": len(l.tracks)}, "images": []any{}}
}

func page(items []any, offset, limit, total int) map[string]any {
	var next any
	if offset+limit < total {
		next = "more"
	}
	return map[string]any{"items": items, "total": total, "next": next}
}

func uriIDs(uris []string) []string {
	out := make([]string, len(uris))
	for i, u := range uris {
		out[i] = strings.TrimPrefix(u, "spotify:track:")
	}
	return out
}

func (f *fakeSpotify) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, r.Method+" "+r.URL.Path)
	w.Header().Set("Content-Type", "application/json")
	q := r.URL.Query()
	offset, _ := strconv.Atoi(q.Get("offset"))
	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit == 0 {
		limit = 20
	}
	path := strings.TrimPrefix(r.URL.Path, "/v1")
	parts := strings.Split(strings.Trim(path, "/"), "/")
	enc := json.NewEncoder(w)
	switch {
	case r.Method == "GET" && path == "/me":
		enc.Encode(map[string]any{"id": "me", "country": "PH"})
	case r.Method == "GET" && path == "/me/tracks":
		var items []any
		for i := offset; i < len(f.liked) && i < offset+limit; i++ {
			items = append(items, map[string]any{"added_at": time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, -i).Format(time.RFC3339), "track": f.listTrack(f.liked[i], q)})
		}
		enc.Encode(page(items, offset, limit, len(f.liked)))
	case (r.Method == "PUT" || r.Method == "DELETE") && path == "/me/library":
		ids := uriIDs(strings.Split(q.Get("uris"), ","))
		if r.Method == "PUT" {
			f.liked = append(ids, f.liked...)
		} else {
			drop := map[string]bool{}
			for _, id := range ids {
				drop[id] = true
			}
			var keep []string
			for _, id := range f.liked {
				if !drop[id] {
					keep = append(keep, id)
				}
			}
			f.liked = keep
		}
	case r.Method == "GET" && strings.HasPrefix(path, "/me/top/"):
		key := strings.TrimPrefix(path, "/me/top/") + "/" + q.Get("time_range")
		var items []any
		for _, id := range f.top[key] {
			if strings.HasPrefix(key, "tracks") {
				items = append(items, track(id))
			} else {
				items = append(items, map[string]any{"id": id, "name": "Artist " + id, "uri": "spotify:artist:" + id,
					"images": []any{map[string]any{"url": "https://img/a/" + id}}})
			}
		}
		enc.Encode(map[string]any{"items": items, "next": nil})
	case r.Method == "GET" && path == "/me/playlists":
		var items []any
		for i := offset; i < len(f.order) && i < offset+limit; i++ {
			items = append(items, f.meta(f.lists[f.order[i]]))
		}
		enc.Encode(page(items, offset, limit, len(f.order)))
	case r.Method == "POST" && path == "/me/playlists":
		var body struct{ Name string }
		json.NewDecoder(r.Body).Decode(&body)
		f.created++
		l := &fakeList{id: fmt.Sprintf("new%d", f.created), name: body.Name, owner: "me"}
		f.lists[l.id] = l
		f.order = append(f.order, l.id)
		enc.Encode(f.meta(l))
	case len(parts) >= 2 && parts[0] == "playlists":
		l := f.lists[parts[1]]
		if l == nil {
			w.WriteHeader(404)
			io.WriteString(w, `{"error":{"status":404,"message":"not found"}}`)
			return
		}
		if len(parts) == 2 {
			enc.Encode(f.meta(l))
			return
		}
		switch r.Method {
		case "GET":
			if l.owner != "me" && !l.collab {
				w.WriteHeader(403)
				io.WriteString(w, `{"error":{"status":403,"message":"forbidden"}}`)
				return
			}
			var items []any
			for i := offset; i < len(l.tracks) && i < offset+limit; i++ {
				items = append(items, map[string]any{"added_at": "2025-06-01T00:00:00Z", "item": f.listTrack(l.tracks[i], q)})
			}
			enc.Encode(page(items, offset, limit, len(l.tracks)))
		case "POST":
			var body struct {
				URIs     []string `json:"uris"`
				Position *int     `json:"position"`
			}
			json.NewDecoder(r.Body).Decode(&body)
			ids := uriIDs(body.URIs)
			if body.Position == nil {
				l.tracks = append(l.tracks, ids...)
			} else {
				p := *body.Position
				l.tracks = append(l.tracks[:p], append(ids, l.tracks[p:]...)...)
			}
			l.snap++
			enc.Encode(map[string]string{"snapshot_id": "x"})
		case "DELETE":
			var body struct {
				Items []struct{ URI string } `json:"items"`
			}
			json.NewDecoder(r.Body).Decode(&body)
			drop := map[string]bool{}
			for _, it := range body.Items {
				drop[strings.TrimPrefix(it.URI, "spotify:track:")] = true
			}
			var keep []string
			for _, id := range l.tracks {
				if !drop[id] {
					keep = append(keep, id)
				}
			}
			l.tracks = keep
			l.snap++
			enc.Encode(map[string]string{"snapshot_id": "x"})
		}
	default:
		w.WriteHeader(404)
		io.WriteString(w, `{"error":{"status":404,"message":"unexpected `+r.Method+" "+path+`"}}`)
	}
}

func setup(t *testing.T) (*Service, *fakeSpotify, *db.User) {
	t.Helper()
	pool := dbtest.New(t)
	f := &fakeSpotify{lists: map[string]*fakeList{}}
	add := func(l *fakeList) { f.lists[l.id] = l; f.order = append(f.order, l.id) }
	f.liked = []string{"l1", "l2", "l3", "l4", "l5"}
	for i := 6; i <= 60; i++ { // more than one page of 50
		f.liked = append(f.liked, fmt.Sprintf("x%d", i))
	}
	add(&fakeList{id: "mine", name: "Meine Liste", owner: "me", tracks: []string{"a", "b", "a", "c", "d", "b"}})
	add(&fakeList{id: "theirs", name: "Fremde Liste", owner: "someone", tracks: []string{"z"}})
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	sp := spotify.New("id", "secret", &auth.TokenStore{Pool: pool, Log: log}, nil)
	sp.SetBaseURLs(srv.URL+"/v1", srv.URL)
	exp := time.Now().Add(time.Hour)
	u := &db.User{ID: db.NewID(), SpotifyID: "me", Username: "Me", Settings: db.DefaultSettings(),
		AccessToken: "a", RefreshToken: "r", TokenExpiresAt: &exp, Scopes: strings.Join(spotify.Scopes, " ")}
	if err := db.InsertUser(ctx, pool, u); err != nil {
		t.Fatal(err)
	}
	return New(pool, sp, log, time.Hour), f, u
}

func TestBackupVersionsAndDiff(t *testing.T) {
	s, f, u := setup(t)
	n, err := s.BackupUser(ctx, u)
	if err != nil || n != 2 {
		t.Fatalf("first backup: %d %v", n, err)
	}
	o, err := s.List(ctx, u)
	if err != nil {
		t.Fatal(err)
	}
	if len(o.Playlists) != 3 || o.Playlists[0].ID != LikedID || o.Playlists[0].TrackCount != 60 || o.Playlists[1].ID != "mine" {
		t.Fatalf("overview %+v", o.Playlists)
	}
	if o.Playlists[2].Readable || o.Playlists[2].Versions != 0 || o.Playlists[1].Versions != 1 {
		t.Fatalf("foreign playlist must be metadata only: %+v", o.Playlists[2])
	}

	// nothing changed → no new versions, no item fetch
	f.calls = nil
	if n, err := s.BackupUser(ctx, u); err != nil || n != 0 {
		t.Fatalf("second backup: %d %v", n, err)
	}
	for _, c := range f.calls {
		if strings.HasSuffix(c, "/items") {
			t.Fatalf("unchanged playlist was fetched: %v", f.calls)
		}
	}

	// change liked songs deep inside (total changes) and the playlist
	f.liked = append(f.liked[:30], f.liked[31:]...) // remove x31
	f.lists["mine"].tracks = append(f.lists["mine"].tracks, "e")
	f.lists["mine"].snap++
	delete(f.lists, "theirs")
	f.order = []string{"mine"}
	if n, err := s.BackupUser(ctx, u); err != nil || n != 2 {
		t.Fatalf("third backup: %d %v", n, err)
	}
	h, err := s.Versions(ctx, u, LikedID)
	if err != nil || len(h.Versions) != 2 || h.Versions[0].Removed != 1 || h.Versions[0].Added != 0 || !h.Versions[1].First {
		t.Fatalf("liked versions %+v %v", h, err)
	}
	d, err := s.VersionDetail(ctx, u, LikedID, h.Versions[0].ID)
	if err != nil || len(d.Removed) != 1 || d.Removed[0].ID != "x31" || d.Removed[0].Name != "Song x31" || len(d.Tracks) != 59 {
		t.Fatalf("detail %+v %v", d.Removed, err)
	}
	o, _ = s.List(ctx, u)
	for _, b := range o.Playlists {
		if b.ID == "theirs" && !b.Deleted {
			t.Fatal("removed playlist must be marked deleted")
		}
	}

	// restore: re-add the removed liked song, and restore the playlist as a new one
	if _, n, err := s.Restore(ctx, u, LikedID, h.Versions[0].ID, "readd"); err != nil || n != 1 || f.liked[0] != "x31" {
		t.Fatalf("readd: %d %v %v", n, err, f.liked[:2])
	}
	mh, _ := s.Versions(ctx, u, "mine")
	p, _, err := s.Restore(ctx, u, "mine", mh.Versions[1].ID, "new")
	if err != nil || p == nil || !strings.HasPrefix(p.Name, "Meine Liste (Backup ") {
		t.Fatalf("restore new: %+v %v", p, err)
	}
	if got := strings.Join(f.lists[p.ID].tracks, ","); got != "a,b,a,c,d,b" {
		t.Fatalf("restored tracks %s", got)
	}
}

func TestCleanupApplyUndoDedupe(t *testing.T) {
	s, f, u := setup(t)
	pool := s.pool
	// plays and skips for l2: played before, skipped twice in liked context
	_, err := db.InsertPlays(ctx, pool, []db.Play{{UserID: u.ID, TrackID: "l2", AlbumID: "al-l2", PrimaryArtistID: "ar-l2",
		ArtistIDs: []string{"ar-l2"}, PlayedAt: time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC), DurationMs: 180000, Source: "live"}})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		_, err := pool.Exec(ctx, `INSERT INTO playback_events (user_id, track_id, started_at, ended_at, progress_ms, duration_ms, skipped, end_reason, context_uri)
			VALUES ($1, 'l2', now(), now(), 5000, 180000, true, 'track_change', 'spotify:user:me:collection')`, u.ID)
		if err != nil {
			t.Fatal(err)
		}
	}
	src, err := s.Sources(ctx, u)
	if err != nil || len(src) != 2 || src[0].ID != LikedID || src[1].ID != "mine" {
		t.Fatalf("sources %+v %v", src, err)
	}
	list, err := s.Tracks(ctx, u, LikedID)
	if err != nil || len(list.Tracks) != 60 {
		t.Fatalf("tracks %v", err)
	}
	l2 := list.Tracks[1]
	if l2.Track.ID != "l2" || l2.Plays != 1 || l2.PlaysSinceAdded != 0 || l2.ContextSkips != 2 || l2.Skips != 2 || l2.LastPlayedAt == nil {
		t.Fatalf("l2 stats %+v", l2)
	}
	if list.SkipTrackerSince == nil {
		t.Fatal("skipTrackerSince missing")
	}

	// move l2 and l4 into a new archive
	res, err := s.Apply(ctx, u, LikedID, []string{"l2", "spotify:track:l4"}, &Archive{CreateName: "Ablage – Lieblingssongs"})
	if err != nil || res.Archived != 2 || res.Removed != 2 || res.Archive == nil {
		t.Fatalf("apply %+v %v", res, err)
	}
	if got := strings.Join(f.lists[res.Archive.ID].tracks, ","); got != "l2,l4" {
		t.Fatalf("archive %s", got)
	}
	if f.liked[1] != "l3" || len(f.liked) != 58 {
		t.Fatalf("liked after %v", f.liked[:4])
	}
	// a second apply into the same archive does not add duplicates
	if _, err := s.Apply(ctx, u, LikedID, []string{"l1"}, &Archive{PlaylistID: res.Archive.ID}); err != nil {
		t.Fatal(err)
	}
	acts, err := s.Actions(ctx, u)
	if err != nil || len(acts) != 2 || len(acts[1].Tracks) != 2 || acts[1].Archive == nil {
		t.Fatalf("actions %+v %v", acts, err)
	}
	if n, err := s.Undo(ctx, u, acts[1].ID); err != nil || n != 2 {
		t.Fatalf("undo %d %v", n, err)
	}
	if got := strings.Join(f.lists[res.Archive.ID].tracks, ","); got != "l1" {
		t.Fatalf("archive after undo %s", got)
	}
	liked := strings.Join(f.liked[:3], ",")
	if !strings.Contains(liked, "l2") || !strings.Contains(liked, "l4") {
		t.Fatalf("liked after undo %v", f.liked[:4])
	}
	if _, err := s.Undo(ctx, u, acts[1].ID); err != ErrAlreadyUndone {
		t.Fatalf("second undo: %v", err)
	}

	// playlist: move c out, undo puts it back at its position
	res, err = s.Apply(ctx, u, "mine", []string{"c"}, nil)
	if err != nil || res.Archive != nil || strings.Join(f.lists["mine"].tracks, ",") != "a,b,a,d,b" {
		t.Fatalf("apply playlist %+v %v %v", res, err, f.lists["mine"].tracks)
	}
	if _, err := s.Undo(ctx, u, res.ActionID); err != nil || strings.Join(f.lists["mine"].tracks, ",") != "a,b,a,c,d,b" {
		t.Fatalf("undo playlist %v %v", err, f.lists["mine"].tracks)
	}

	// duplicates: a at 0/2, b at 1/5
	list, err = s.Tracks(ctx, u, "mine")
	if err != nil {
		t.Fatalf("tracks: %v", err)
	}
	if list.Tracks[2].DuplicateOf == nil || *list.Tracks[2].DuplicateOf != 0 || list.Tracks[1].DuplicateOf != nil {
		t.Fatalf("duplicateOf %+v", list.Tracks)
	}
	if n, err := s.Dedupe(ctx, u, "mine", []string{"a", "b", "c"}); err != nil || n != 2 {
		t.Fatalf("dedupe %d %v", n, err)
	}
	if got := strings.Join(f.lists["mine"].tracks, ","); got != "a,b,c,d" {
		t.Fatalf("after dedupe %s", got)
	}

	// foreign playlists are rejected
	if _, err := s.Apply(ctx, u, "theirs", []string{"z"}, nil); err != ErrNotWritable {
		t.Fatalf("foreign: %v", err)
	}
	if _, err := s.Apply(ctx, u, LikedID, []string{"l3"}, &Archive{PlaylistID: "theirs"}); err != ErrNotWritable {
		t.Fatalf("foreign archive: %v", err)
	}
}

func TestMissingScopes(t *testing.T) {
	s, _, u := setup(t)
	u.Scopes = "user-read-private user-read-recently-played"
	_, err := s.BackupUser(ctx, u)
	ms, ok := err.(*MissingScopesError)
	if !ok || len(ms.Missing) != 3 {
		t.Fatalf("err %v", err)
	}
	if eligible(u) {
		t.Fatal("user without scopes must not be backed up automatically")
	}
}

func TestDiff(t *testing.T) {
	it := func(ids ...string) []item {
		out := make([]item, len(ids))
		for i, id := range ids {
			out[i] = item{ID: id}
		}
		return out
	}
	added, removed := diff(it("a", "b", "a", "c"), it("c", "a", "d", "d"))
	if strings.Join(added, ",") != "d,d" || strings.Join(removed, ",") != "a,b" {
		t.Fatalf("added %v removed %v", added, removed)
	}
}

func TestBackupMetaVersionAndWritable(t *testing.T) {
	s, f, u := setup(t)
	if _, err := s.BackupUser(ctx, u); err != nil {
		t.Fatal(err)
	}
	f.lists["mine"].desc = "neu"
	f.lists["mine"].snap++
	if n, err := s.BackupUser(ctx, u); err != nil || n != 1 {
		t.Fatalf("description change must give a version: %d %v", n, err)
	}
	h, _ := s.Versions(ctx, u, "mine")
	if len(h.Versions) != 2 || h.Versions[0].Added != 0 || h.Versions[0].Removed != 0 || !strings.Contains(strings.ReplaceAll(string(h.Versions[0].Meta), " ", ""), `"description":"neu"`) {
		t.Fatalf("versions %+v", h.Versions)
	}
	o, _ := s.List(ctx, u)
	w := map[string]bool{}
	for _, b := range o.Playlists {
		w[b.ID] = b.Writable
	}
	if !w[LikedID] || !w["mine"] || w["theirs"] {
		t.Fatalf("writable %v", w)
	}
}

func TestCleanupLikedElsewhere(t *testing.T) {
	s, _, u := setup(t)
	pool := s.pool
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO recent_plays_raw (user_id, played_at, track_id, item) VALUES ($1, '2026-01-01T00:00:00Z', 'l3', '{}')`, u.ID)
	ev := func(track, uri string, skipped bool) {
		exec(`INSERT INTO playback_events (user_id, track_id, started_at, ended_at, progress_ms, duration_ms, skipped, end_reason, context_uri)
			VALUES ($1, $2, now(), now(), 5000, 180000, $3, 'track_change', $4)`, u.ID, track, skipped, uri)
	}
	liked := "spotify:user:me:collection"
	ev("l3", liked, true)
	ev("l3", liked, true)
	ev("l3", liked, false)
	ev("l3", "spotify:playlist:mood", false)
	ev("l3", "spotify:playlist:mood", false)
	ev("l4", liked, true) // only skipped, never elsewhere
	ev("l4", liked, true)
	for i, c := range []string{liked, "spotify:playlist:mood", ""} {
		var typ, uri any = "none", nil // "": played without context
		if c != "" {
			typ, uri = "x", c
		}
		_, err := db.InsertPlays(ctx, pool, []db.Play{{UserID: u.ID, TrackID: "l5", AlbumID: "al", PrimaryArtistID: "ar", ArtistIDs: []string{"ar"},
			PlayedAt: time.Date(2026, 2, 1, i, 0, 0, 0, time.UTC), DurationMs: 1, Source: "live"}})
		if err != nil {
			t.Fatal(err)
		}
		exec(`UPDATE plays SET context_type = $2, context_uri = $3 WHERE track_id = 'l5' AND played_at = $1`,
			time.Date(2026, 2, 1, i, 0, 0, 0, time.UTC), typ, uri)
	}
	list, err := s.Tracks(ctx, u, LikedID)
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]CleanupTrack{}
	for _, tr := range list.Tracks {
		byID[tr.Track.ID] = tr
	}
	if l3 := byID["l3"]; !l3.LikedElsewhere || l3.OtherEvents != 2 || l3.OtherSkips != 0 || l3.ContextSkips != 2 {
		t.Fatalf("l3 %+v", l3)
	}
	if byID["l4"].LikedElsewhere {
		t.Fatal("l4 is only skipped")
	}
	if l5 := byID["l5"]; l5.SourcePlays != 1 || l5.OtherPlays != 2 || list.ContextSince == nil {
		t.Fatalf("l5 %+v", l5)
	}
}

func TestTopSnapshots(t *testing.T) {
	s, f, u := setup(t)
	f.top = map[string][]string{"tracks/short_term": {"a", "b", "c"}, "artists/long_term": {"x"}}
	if due, _ := s.topDue(ctx, u); !due {
		t.Fatal("must be due without snapshots")
	}
	if n, err := s.SnapshotTop(ctx, u); err != nil || n != 6 {
		t.Fatalf("first: %d %v", n, err)
	}
	if due, _ := s.topDue(ctx, u); due {
		t.Fatal("must not be due right after a check")
	}
	if n, err := s.SnapshotTop(ctx, u); err != nil || n != 0 {
		t.Fatalf("unchanged: %d %v", n, err)
	}
	f.top["tracks/short_term"] = []string{"c", "a", "d"}
	if n, err := s.SnapshotTop(ctx, u); err != nil || n != 1 {
		t.Fatalf("changed: %d %v", n, err)
	}
	h, err := s.TopHistory(ctx, u, "tracks", "short_term", 0)
	if err != nil || len(h.Snapshots) != 2 || len(h.Entries) != 3 || len(h.Dropped) != 1 {
		t.Fatalf("history %+v %v", h, err)
	}
	c, a, d := h.Entries[0], h.Entries[1], h.Entries[2]
	if c.ID != "c" || *c.PreviousRank != 3 || c.BestRank != 1 || c.Name != "Song c" || c.Image == nil ||
		len(c.Artists) != 1 || c.Artists[0] != (TopArtist{ID: "ar-c", Name: "Artist c"}) {
		t.Fatalf("c %+v", c)
	}
	if a.Rank != 2 || *a.PreviousRank != 1 || a.BestRank != 1 || d.PreviousRank != nil {
		t.Fatalf("a %+v d %+v", a, d)
	}
	if h.Dropped[0].ID != "b" || h.Dropped[0].Rank != 2 {
		t.Fatalf("dropped %+v", h.Dropped)
	}
	old, err := s.TopHistory(ctx, u, "tracks", "short_term", h.Snapshots[1].ID)
	if err != nil || old.Entries[0].ID != "a" || old.Entries[0].PreviousRank != nil || len(old.Dropped) != 0 {
		t.Fatalf("old %+v %v", old, err)
	}
	ar, _ := s.TopHistory(ctx, u, "artists", "long_term", 0)
	if len(ar.Entries) != 1 || ar.Entries[0].Name != "Artist x" || *ar.Entries[0].Image != "https://img/a/x" {
		t.Fatalf("artists %+v", ar.Entries)
	}
	empty, _ := s.TopHistory(ctx, u, "artists", "short_term", 0)
	if empty.Current == nil || len(empty.Entries) != 0 {
		t.Fatalf("empty list is still a snapshot: %+v", empty)
	}
	u.Scopes = "user-read-private"
	if _, err := s.SnapshotTop(ctx, u); err == nil {
		t.Fatal("missing scope must fail")
	}
}

// Some clients play the liked songs as a generated playlist "Liked Songs".
func TestLikedSongsAlias(t *testing.T) {
	s, f, u := setup(t)
	alias := "37i9dQZF1Fliked"
	f.lists[alias] = &fakeList{id: alias, name: "Liked Songs", owner: "me"} // not in /me/playlists
	f.lists["37i9dQZF1Fmix"] = &fakeList{id: "37i9dQZF1Fmix", name: "Daily Mix 1", owner: "spotify"}
	for _, uri := range []string{"spotify:playlist:" + alias, "spotify:playlist:" + alias, "spotify:playlist:37i9dQZF1Fmix"} {
		if _, err := s.pool.Exec(ctx, `INSERT INTO playback_events (user_id, track_id, started_at, ended_at, progress_ms, duration_ms,
			skipped, end_reason, context_uri, context_type) VALUES ($1, 'l2', now(), now(), 5000, 180000, true, 'track_change', $2, 'playlist')`,
			u.ID, uri); err != nil {
			t.Fatal(err)
		}
	}
	list, err := s.Tracks(ctx, u, LikedID)
	if err != nil {
		t.Fatal(err)
	}
	l2 := list.Tracks[1]
	if l2.Track.ID != "l2" || l2.ContextSkips != 2 || l2.OtherSkips != 1 {
		t.Fatalf("l2 %+v", l2)
	}
	var n int
	s.pool.QueryRow(ctx, `SELECT count(*) FROM playback_events WHERE context_type = 'collection' AND context_uri = $1`, "spotify:playlist:"+alias).Scan(&n)
	if n != 2 {
		t.Fatalf("alias events must become collection: %d", n)
	}
	var mixName string
	s.pool.QueryRow(ctx, `SELECT name FROM context_names WHERE uri = 'spotify:playlist:37i9dQZF1Fmix'`).Scan(&mixName)
	if mixName != "Daily Mix 1" {
		t.Fatalf("mix name %q", mixName)
	}
}

// Spotify relinks tracks that are not playable in the user's country: the
// cleanup shows and counts the playable id, backups and writes keep the
// stored id.
func TestCleanupRelinkedTracks(t *testing.T) {
	s, f, u := setup(t)
	f.relinked = map[string]string{"l2": "p2"}
	f.unplayable = map[string]bool{"l3": true}
	play := func(track string, h int) {
		t.Helper()
		if _, err := db.InsertPlays(ctx, s.pool, []db.Play{{UserID: u.ID, TrackID: track, AlbumID: "al", PrimaryArtistID: "ar",
			ArtistIDs: []string{"ar"}, PlayedAt: time.Date(2026, 3, 1, h, 0, 0, 0, time.UTC), DurationMs: 1, Source: "live"}}); err != nil {
			t.Fatal(err)
		}
	}
	play("p2", 1)
	play("p2", 2)
	play("l2", 3) // older play with the stored id
	if _, err := s.pool.Exec(ctx, `INSERT INTO playback_events (user_id, track_id, started_at, ended_at, progress_ms, duration_ms,
		skipped, end_reason, context_uri) VALUES ($1, 'p2', now(), now(), 5000, 180000, true, 'track_change', 'spotify:user:me:collection')`, u.ID); err != nil {
		t.Fatal(err)
	}
	list, err := s.Tracks(ctx, u, LikedID)
	if err != nil {
		t.Fatal(err)
	}
	l2 := list.Tracks[1]
	if l2.Track.ID != "p2" || l2.Track.URI != "spotify:track:p2" || l2.Plays != 3 || l2.ContextSkips != 1 || !l2.Playable {
		t.Fatalf("l2 %+v", l2)
	}
	if list.Tracks[2].Playable || list.Country == nil || *list.Country != "PH" {
		t.Fatalf("l3 must be unplayable, country PH: %+v %v", list.Tracks[2], list.Country)
	}
	var items string
	s.pool.QueryRow(ctx, `SELECT items::text FROM playlist_versions WHERE user_id = $1 AND playlist_id = 'liked'
		ORDER BY id DESC LIMIT 1`, u.ID).Scan(&items)
	if !strings.Contains(items, `"id": "l2"`) || !strings.Contains(items, `"play_id": "p2"`) {
		t.Fatalf("backup must keep the stored id: %s", items)
	}
	// the page sends the playable id; Spotify must get the stored one
	if _, err := s.Apply(ctx, u, LikedID, []string{"p2"}, nil); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(f.liked, "l2") {
		t.Fatalf("l2 not removed: %v", f.liked[:3])
	}
}
