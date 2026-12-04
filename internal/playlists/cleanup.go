package playlists

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"

	"yourspotify-mcp/internal/db"
	"yourspotify-mcp/internal/spotify"
)

// ErrAlreadyUndone is returned when an action was undone before.
var ErrAlreadyUndone = errors.New("action already undone")

// Sources returns the liked songs and the playlists the user may change.
func (s *Service) Sources(ctx context.Context, u *db.User) ([]PlaylistRef, error) {
	if err := checkScopes(u, ReadScopes...); err != nil {
		return nil, err
	}
	_, total, err := s.sp.SavedTracks(ctx, u.ID, 0, 1, "")
	if err != nil {
		return nil, err
	}
	out := []PlaylistRef{likedRef(total)}
	lists, err := s.sp.MyPlaylists(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	var own []PlaylistRef
	for i := range lists {
		if writable(u, &lists[i]) {
			own = append(own, refFromSpotify(&lists[i]))
		}
	}
	sort.SliceStable(own, func(i, j int) bool { return lowerLess(own[i].Name, own[j].Name) })
	return append(out, own...), nil
}

func lowerLess(a, b string) bool {
	la, lb := []rune(a), []rune(b)
	for i := 0; i < len(la) && i < len(lb); i++ {
		x, y := toLower(la[i]), toLower(lb[i])
		if x != y {
			return x < y
		}
	}
	return len(la) < len(lb)
}

func toLower(r rune) rune {
	if r >= 'A' && r <= 'Z' {
		return r + 32
	}
	return r
}

// CleanupTrack is a track of a source with its listening statistics.
type CleanupTrack struct {
	Position        int        `json:"position"`
	AddedAt         *time.Time `json:"addedAt"`
	Track           TrackRef   `json:"track"`
	Plays           int        `json:"plays"`
	PlaysSinceAdded int        `json:"playsSinceAdded"`
	LastPlayedAt    *time.Time `json:"lastPlayedAt"`
	Skips           int        `json:"skips"`
	SkipEvents      int        `json:"skipEvents"`
	ContextSkips    int        `json:"contextSkips"`
	ContextEvents   int        `json:"contextEvents"`
	DuplicateOf     *int       `json:"duplicateOf"`
	// Plays (>= 30 s) with known source: started from this source, and from
	// anywhere else (other playlists, albums, search, ...).
	SourcePlays int `json:"sourcePlays"`
	OtherPlays  int `json:"otherPlays"`
	// Skip tracker playbacks outside this source.
	OtherEvents int `json:"otherEvents"`
	OtherSkips  int `json:"otherSkips"`
	// Spotify data export (streaming_history): entries and skips
	// (skipped = true or ended with the next button).
	HistoryEvents int `json:"historyEvents"`
	HistorySkips  int `json:"historySkips"`
	// LikedElsewhere: skipped here (at least 2 times, half of the
	// playbacks) but listened to elsewhere at least 2 times: better move it
	// to another playlist than delete it.
	LikedElsewhere bool `json:"likedElsewhere"`
	// Playable false: Spotify says the song is not playable in the country
	// of the user's account, not even as another version.
	Playable bool `json:"playable"`
}

// CleanupList is the answer of GET /api/cleanup/{id}/tracks.
type CleanupList struct {
	Source           PlaylistRef    `json:"source"`
	Tracks           []CleanupTrack `json:"tracks"`
	SkipTrackerSince *time.Time     `json:"skipTrackerSince"`
	// ContextSince: first play with a stored source (playlist/album/...).
	ContextSince *time.Time `json:"contextSince"`
	// Country of the user's Spotify account (ISO 3166-1 alpha-2, nil when
	// unknown): availability ("playable") depends on it.
	Country *string `json:"country"`
}

// Tracks loads the source live (and backs it up), then adds plays and skips.
func (s *Service) Tracks(ctx context.Context, u *db.User, sourceID string) (*CleanupList, error) {
	if err := checkScopes(u, ReadScopes...); err != nil {
		return nil, err
	}
	l, err := s.fetchSource(ctx, u, sourceID)
	if err != nil {
		return nil, err
	}
	s.ResolveQuick(ctx, u) // liked songs may be played as a generated playlist
	srcURIs, err := s.sourceURIs(ctx, u, sourceID)
	if err != nil {
		return nil, err
	}
	if _, err := s.save(ctx, u, l); err != nil {
		return nil, err
	}
	// Track.ID of an entry is the playable id (Spotify relinks tracks that
	// are not available in the user's country); plays use that id.
	n := len(l.items)
	ids := make([]string, n)
	added := make([]*time.Time, n)
	for i, it := range l.items {
		ids[i], added[i] = it.playID(), it.AddedAt
	}
	list := &CleanupList{Source: l.ref, Tracks: make([]CleanupTrack, n)}
	list.Source.TrackCount = n
	firstPos := map[string]int{}
	for i, it := range l.items {
		t := l.tracks[it.ID]
		_, _, name, _, _, dur := trackRow(t)
		id := it.playID()
		uri := spotify.TrackURI(id)
		artists := make([]ArtistRef, 0, len(t.Artists))
		for _, a := range t.Artists {
			artists = append(artists, ArtistRef{ID: a.ID, Name: a.Name})
		}
		ct := CleanupTrack{Position: i, AddedAt: it.AddedAt, Track: TrackRef{ID: id, URI: uri, Name: name, Artists: artists,
			Album: AlbumRef{ID: t.Album.ID, Name: t.Album.Name, Image: biggestImage(t.Album.Images)}, DurationMs: dur},
			Playable: !it.unplayable}
		if p, ok := firstPos[it.ID]; ok {
			ct.DuplicateOf = &p
		} else {
			firstPos[it.ID] = i
		}
		list.Tracks[i] = ct
	}
	if me, err := s.sp.Me(ctx, u.ID); err == nil && me.Country != "" {
		list.Country = &me.Country
	}
	if n == 0 {
		return list, nil
	}

	// Pairs (playable id, counted id): the playable id itself and, for a
	// relinked track, the id stored in the list (older plays may use it).
	var vSrc, vID []string
	seenPair := map[[2]string]bool{}
	for _, it := range l.items {
		for _, id := range []string{it.playID(), it.ID} {
			k := [2]string{it.playID(), id}
			if !seenPair[k] {
				seenPair[k] = true
				vSrc, vID = append(vSrc, k[0]), append(vID, k[1])
			}
		}
	}

	// plays per entry (plays since added depends on the entry)
	rows, err := s.pool.Query(ctx, `SELECT x.ord - 1, count(p.id),
			count(p.id) FILTER (WHERE x.added_at IS NULL OR p.played_at >= x.added_at), max(p.played_at)
		FROM unnest($2::text[], $3::timestamptz[]) WITH ORDINALITY AS x(id, added_at, ord)
		JOIN unnest($4::text[], $5::text[]) AS v(src, id) ON v.src = x.id
		LEFT JOIN plays p ON p.user_id = $1 AND p.track_id = v.id
		GROUP BY x.ord`, u.ID, ids, added, vSrc, vID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var pos, plays, since int
		var last *time.Time
		if err := rows.Scan(&pos, &plays, &since, &last); err != nil {
			rows.Close()
			return nil, err
		}
		list.Tracks[pos].Plays, list.Tracks[pos].PlaysSinceAdded, list.Tracks[pos].LastPlayedAt = plays, since, last
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// measured skips per track
	type sk struct{ skips, events, cSkips, cEvents int }
	skips := map[string]sk{}
	rows, err = s.pool.Query(ctx, `SELECT v.src, count(*) FILTER (WHERE e.skipped), count(*),
			count(*) FILTER (WHERE e.skipped AND e.context_uri = ANY($4)), count(*) FILTER (WHERE e.context_uri = ANY($4))
		FROM unnest($2::text[], $3::text[]) AS v(src, id)
		JOIN playback_events e ON e.user_id = $1 AND e.track_id = v.id GROUP BY v.src`,
		u.ID, vSrc, vID, srcURIs)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id string
		var v sk
		if err := rows.Scan(&id, &v.skips, &v.events, &v.cSkips, &v.cEvents); err != nil {
			rows.Close()
			return nil, err
		}
		skips[id] = v
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := s.pool.QueryRow(ctx, `SELECT min(started_at) FROM playback_events WHERE user_id = $1`, u.ID).
		Scan(&list.SkipTrackerSince); err != nil {
		return nil, err
	}
	if err := s.pool.QueryRow(ctx, `SELECT min(played_at) FROM plays WHERE user_id = $1 AND context_type IS NOT NULL`, u.ID).
		Scan(&list.ContextSince); err != nil {
		return nil, err
	}

	// plays by source, history skips
	type src struct{ here, other, hist, histSkips int }
	bySrc := map[string]src{}
	rows, err = s.pool.Query(ctx, `WITH v AS (SELECT * FROM unnest($2::text[], $3::text[]) AS v(src, id)),
		p AS (SELECT v.src, count(*) FILTER (WHERE p.context_uri = ANY($4)) AS here,
				count(*) FILTER (WHERE p.context_uri IS NULL OR NOT p.context_uri = ANY($4)) AS other
			FROM v JOIN plays p ON p.user_id = $1 AND p.track_id = v.id AND p.context_type IS NOT NULL
			GROUP BY v.src),
		h AS (SELECT v.src, count(*) AS n, count(*) FILTER (WHERE h.skipped IS TRUE OR h.reason_end = 'fwdbtn') AS sk
			FROM v JOIN streaming_history h ON h.user_id = $1 AND h.track_id = v.id GROUP BY v.src)
		SELECT ids.src, coalesce(p.here, 0), coalesce(p.other, 0), coalesce(h.n, 0), coalesce(h.sk, 0)
		FROM (SELECT DISTINCT src FROM v) ids LEFT JOIN p ON p.src = ids.src LEFT JOIN h ON h.src = ids.src`,
		u.ID, vSrc, vID, srcURIs)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id string
		var v src
		if err := rows.Scan(&id, &v.here, &v.other, &v.hist, &v.histSkips); err != nil {
			rows.Close()
			return nil, err
		}
		bySrc[id] = v
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	for i := range list.Tracks {
		t := &list.Tracks[i]
		v := skips[t.Track.ID]
		t.Skips, t.SkipEvents = v.skips, v.events
		t.ContextSkips, t.ContextEvents = v.cSkips, v.cEvents
		t.OtherEvents, t.OtherSkips = v.events-v.cEvents, v.skips-v.cSkips
		p := bySrc[t.Track.ID]
		t.SourcePlays, t.OtherPlays, t.HistoryEvents, t.HistorySkips = p.here, p.other, p.hist, p.histSkips
		t.LikedElsewhere = likedElsewhere(*t)
	}
	return list, nil
}

// likedElsewhere: skipped in this source but listened to elsewhere.
func likedElsewhere(t CleanupTrack) bool {
	if t.ContextSkips < 2 || t.ContextSkips*2 < t.ContextEvents {
		return false
	}
	return max(t.OtherEvents-t.OtherSkips, t.OtherPlays) >= 2
}

// Archive selects the archive playlist of a cleanup.
type Archive struct {
	PlaylistID string `json:"playlistId,omitempty"`
	CreateName string `json:"createName,omitempty"`
}

// ApplyResult is the answer of POST /api/cleanup/{id}/apply.
type ApplyResult struct {
	ActionID int64        `json:"actionId"`
	Archived int          `json:"archived"`
	Removed  int          `json:"removed"`
	Archive  *PlaylistRef `json:"archive"`
}

// actionItem is an entry of cleanup_actions.items.
type actionItem struct {
	ID       string     `json:"id"`
	Position int        `json:"position"`
	AddedAt  *time.Time `json:"added_at,omitempty"`
	Archived bool       `json:"archived"` // added to the archive by this action
}

// Apply moves the tracks (all occurrences) from the source to the archive
// (archive nil: only remove). Tracks are added to the archive first, then
// removed from the source, so a failure never loses a track.
func (s *Service) Apply(ctx context.Context, u *db.User, sourceID string, trackIDs []string, archive *Archive) (*ApplyResult, error) {
	if len(trackIDs) == 0 {
		return nil, fmt.Errorf("%w: no tracks", errBadRequest)
	}
	if err := checkScopes(u, append(ReadScopes, WriteScopes...)...); err != nil {
		return nil, err
	}
	if archive != nil && archive.PlaylistID == sourceID {
		return nil, fmt.Errorf("%w: archive and source are the same playlist", errBadRequest)
	}
	src, err := s.fetchSource(ctx, u, sourceID)
	if err != nil {
		return nil, err
	}
	if _, err := s.save(ctx, u, src); err != nil { // backup before changing
		return nil, err
	}
	want := wantIDs(src, trackIDs)
	var items []actionItem
	var order []string // unique ids in source order
	seen := map[string]bool{}
	for i, it := range src.items {
		if !want[it.ID] {
			continue
		}
		items = append(items, actionItem{ID: it.ID, Position: i, AddedAt: it.AddedAt})
		if !seen[it.ID] {
			seen[it.ID] = true
			order = append(order, it.ID)
		}
	}
	if len(order) == 0 {
		return nil, fmt.Errorf("%w: none of the tracks is in the source", errBadRequest)
	}

	res := &ApplyResult{}
	archivedIDs := map[string]bool{}
	if archive != nil {
		var arch *spotify.SimplePlaylist
		if archive.CreateName != "" {
			arch, err = s.sp.CreatePlaylist(ctx, u.ID, archive.CreateName,
				"Ablage für aussortierte Songs aus „"+src.ref.Name+"“ (yourspotify)", false)
			if err != nil {
				return nil, err
			}
		} else {
			arch, err = s.sp.GetPlaylist(ctx, u.ID, archive.PlaylistID)
			if spotify.IsStatus(err, 404) {
				return nil, ErrNotWritable
			}
			if err != nil {
				return nil, err
			}
			if !writable(u, arch) {
				return nil, ErrNotWritable
			}
		}
		have := map[string]bool{}
		if archive.CreateName == "" {
			cur, err := s.fetchPlaylist(ctx, u, arch)
			if err != nil {
				return nil, err
			}
			for _, it := range cur.items {
				have[it.ID] = true
			}
		}
		var toAdd []string
		for _, id := range order {
			if !have[id] {
				toAdd = append(toAdd, id)
				archivedIDs[id] = true
			}
		}
		if len(toAdd) > 0 {
			if _, err := s.sp.AddToPlaylist(ctx, u.ID, arch.ID, src.uris(toAdd), -1); err != nil {
				return nil, err
			}
		}
		ref := refFromSpotify(arch)
		if ref.Owner.ID == "" {
			ref.Owner = &Owner{ID: u.SpotifyID, Name: u.Username}
		}
		ref.TrackCount += len(toAdd)
		res.Archive, res.Archived = &ref, len(order)
	}
	for i := range items {
		items[i].Archived = archivedIDs[items[i].ID]
	}

	if sourceID == LikedID {
		err = s.sp.RemoveFromLibrary(ctx, u.ID, src.uris(order))
	} else {
		_, err = s.sp.RemoveFromPlaylist(ctx, u.ID, sourceID, src.uris(order))
	}
	if err != nil {
		return nil, err
	}
	res.Removed = len(items)

	ij, _ := json.Marshal(items)
	var archID, archName *string
	if res.Archive != nil {
		archID, archName = &res.Archive.ID, &res.Archive.Name
	}
	if err := s.pool.QueryRow(ctx, `INSERT INTO cleanup_actions (user_id, source_id, source_name, archive_id, archive_name, items)
		VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`, u.ID, sourceID, src.ref.Name, archID, archName, ij).Scan(&res.ActionID); err != nil {
		return nil, err
	}
	s.refreshLater(u, &sourceID, archID)
	return res, nil
}

// refreshLater backs up the changed playlists in the background.
func (s *Service) refreshLater(u *db.User, ids ...*string) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		for _, id := range ids {
			if id != nil {
				s.backupOne(ctx, u, *id)
			}
		}
	}()
}

// wantIDs maps the requested ids (playable or stored ids, or URIs) to the
// ids stored in the source, which all writes must use.
func wantIDs(src *live, trackIDs []string) map[string]bool {
	req := map[string]bool{}
	for _, id := range trackIDs {
		req[spotify.IDFromURI(id)] = true
	}
	want := map[string]bool{}
	for _, it := range src.items {
		if req[it.ID] || req[it.playID()] {
			want[it.ID] = true
		}
	}
	return want
}

var errBadRequest = errors.New("bad request")

// IsBadRequest reports errors caused by invalid input.
func IsBadRequest(err error) bool { return errors.Is(err, errBadRequest) }

// Dedupe keeps each of the given tracks only once in a playlist, at the
// position of its first occurrence. Returns the number of fixed tracks.
func (s *Service) Dedupe(ctx context.Context, u *db.User, sourceID string, trackIDs []string) (int, error) {
	if sourceID == LikedID {
		return 0, fmt.Errorf("%w: liked songs have no duplicates", errBadRequest)
	}
	if err := checkScopes(u, append(ReadScopes, WriteScopes...)...); err != nil {
		return 0, err
	}
	src, err := s.fetchSource(ctx, u, sourceID)
	if err != nil {
		return 0, err
	}
	if _, err := s.save(ctx, u, src); err != nil {
		return 0, err
	}
	want := wantIDs(src, trackIDs)
	first, count := map[string]int{}, map[string]int{}
	for i, it := range src.items {
		if _, ok := first[it.ID]; !ok {
			first[it.ID] = i
		}
		count[it.ID]++
	}
	type dup struct {
		id  string
		pos int
	}
	var dups []dup
	for id := range want {
		if count[id] > 1 {
			dups = append(dups, dup{id, first[id]})
		}
	}
	// Descending first position: removing and re-inserting one track only
	// moves entries behind its first position, which are already done.
	sort.Slice(dups, func(i, j int) bool { return dups[i].pos > dups[j].pos })
	for _, d := range dups {
		uri := []string{spotify.TrackURI(d.id)}
		if _, err := s.sp.RemoveFromPlaylist(ctx, u.ID, sourceID, uri); err != nil {
			return 0, err
		}
		if _, err := s.sp.AddToPlaylist(ctx, u.ID, sourceID, uri, d.pos); err != nil {
			return 0, err
		}
	}
	if len(dups) > 0 {
		s.refreshLater(u, &sourceID)
	}
	return len(dups), nil
}

// Action is an entry of GET /api/cleanup/actions.
type Action struct {
	ID        int64        `json:"id"`
	CreatedAt time.Time    `json:"createdAt"`
	Source    PlaylistRef  `json:"source"`
	Archive   *PlaylistRef `json:"archive"`
	Tracks    []TrackRef   `json:"tracks"`
	UndoneAt  *time.Time   `json:"undoneAt"`
	items     []actionItem
}

func actionRef(id, name string) PlaylistRef {
	if id == LikedID {
		return likedRef(0)
	}
	return PlaylistRef{ID: id, Name: name, URL: playlistURL(id)}
}

func scanAction(row pgx.Row) (Action, error) {
	var a Action
	var srcID, srcName string
	var archID, archName *string
	var items []byte
	if err := row.Scan(&a.ID, &a.CreatedAt, &srcID, &srcName, &archID, &archName, &items, &a.UndoneAt); err != nil {
		return a, err
	}
	a.Source = actionRef(srcID, srcName)
	if archID != nil {
		r := actionRef(*archID, deref(archName))
		a.Archive = &r
	}
	return a, json.Unmarshal(items, &a.items)
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

const actionCols = `id, created_at, source_id, source_name, archive_id, archive_name, items, undone_at`

// Actions returns the last 50 cleanup actions of the user.
func (s *Service) Actions(ctx context.Context, u *db.User) ([]Action, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+actionCols+` FROM cleanup_actions WHERE user_id = $1
		ORDER BY created_at DESC, id DESC LIMIT 50`, u.ID)
	if err != nil {
		return nil, err
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Action, error) { return scanAction(r) })
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, a := range list {
		for _, it := range a.items {
			ids = append(ids, it.ID)
		}
	}
	refs, err := s.trackRefs(ctx, ids)
	if err != nil {
		return nil, err
	}
	for i := range list {
		seen := map[string]bool{}
		list[i].Tracks = []TrackRef{}
		for _, it := range list[i].items {
			if !seen[it.ID] {
				seen[it.ID] = true
				list[i].Tracks = append(list[i].Tracks, refOf(refs, it.ID))
			}
		}
	}
	if list == nil {
		list = []Action{}
	}
	return list, nil
}

// Undo puts the tracks of an action back at their old positions and
// removes the ones this action added from the archive.
func (s *Service) Undo(ctx context.Context, u *db.User, actionID int64) (int, error) {
	if err := checkScopes(u, append(ReadScopes, WriteScopes...)...); err != nil {
		return 0, err
	}
	a, err := scanAction(s.pool.QueryRow(ctx, `SELECT `+actionCols+` FROM cleanup_actions WHERE id = $1 AND user_id = $2`, actionID, u.ID))
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	if a.UndoneAt != nil {
		return 0, ErrAlreadyUndone
	}
	items := a.items
	sort.SliceStable(items, func(i, j int) bool { return items[i].Position < items[j].Position })

	if a.Source.ID == LikedID {
		var ids []string
		seen := map[string]bool{}
		// oldest first, so the newest liked song ends up on top again
		for i := len(items) - 1; i >= 0; i-- {
			if !seen[items[i].ID] {
				seen[items[i].ID] = true
				ids = append(ids, items[i].ID)
			}
		}
		if err := s.sp.SaveToLibrary(ctx, u.ID, (&live{}).uris(ids)); err != nil {
			return 0, err
		}
	} else {
		meta, err := s.sp.GetPlaylist(ctx, u.ID, a.Source.ID)
		if spotify.IsStatus(err, 404) {
			return 0, ErrNotWritable
		}
		if err != nil {
			return 0, err
		}
		if !writable(u, meta) {
			return 0, ErrNotWritable
		}
		length := meta.TotalItems()
		// ascending positions: each insert restores the old index
		for _, it := range items {
			pos := min(it.Position, length)
			if _, err := s.sp.AddToPlaylist(ctx, u.ID, a.Source.ID, []string{spotify.TrackURI(it.ID)}, pos); err != nil {
				return 0, err
			}
			length++
		}
	}
	if a.Archive != nil {
		var ids []string
		seen := map[string]bool{}
		for _, it := range items {
			if it.Archived && !seen[it.ID] {
				seen[it.ID] = true
				ids = append(ids, it.ID)
			}
		}
		if len(ids) > 0 {
			_, err := s.sp.RemoveFromPlaylist(ctx, u.ID, a.Archive.ID, (&live{}).uris(ids))
			if err != nil && !spotify.IsStatus(err, 404) && !spotify.IsStatus(err, 403) {
				return 0, err
			}
		}
	}
	if _, err := s.pool.Exec(ctx, `UPDATE cleanup_actions SET undone_at = now() WHERE id = $1`, a.ID); err != nil {
		return 0, err
	}
	var archID *string
	if a.Archive != nil {
		archID = &a.Archive.ID
	}
	s.refreshLater(u, &a.Source.ID, archID)
	return len(items), nil
}
