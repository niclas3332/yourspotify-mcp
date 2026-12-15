package mcpserver

import (
	"context"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"yourspotify-extended/internal/spotify"
)

// Spotify scopes per feature.
var (
	scopePlaylistRead  = []string{"playlist-read-private", "playlist-read-collaborative"}
	scopePlaylistWrite = []string{"playlist-modify-public", "playlist-modify-private"}
	scopeLibraryRead   = []string{"user-library-read"}
	scopeLibraryWrite  = []string{"user-library-modify"}
	scopePlayerRead    = []string{"user-read-playback-state"}
	scopePlayerWrite   = []string{"user-modify-playback-state"}
)

func (t *tools) registerSpotify(s *mcp.Server) {
	addTool(s, t, &mcp.Tool{Name: "search", Annotations: readSpotify("Search Spotify"),
		Description: "Search the Spotify catalog. types: any of track, artist, album, playlist (default [track]). Spotify field filters work in query, e.g. 'track:Yesterday artist:Beatles'. limit 1-50 results per type (default 10; fetched in pages of 10), offset for paging. Returns name, artists, album, uri, duration (m:ss) for tracks; name, uri, genres for artists; name, artists, release_date, uri for albums; name, owner, uri, item count for playlists."},
		t.search)
	addTool(s, t, &mcp.Tool{Name: "list_playlists", Annotations: readSpotify("List playlists"),
		Description: "The user's playlists (own and followed): id, uri, name, owner, owned_by_me, public, collaborative, items (track count). owned_only=true lists only playlists the user owns (the ones that can be changed, plus collaborative ones). limit 1-200 (default 50), offset for paging."},
		t.listPlaylists)
	addTool(s, t, &mcp.Tool{Name: "get_playlist", Annotations: readSpotify("Get playlist"),
		Description: "Playlist metadata (name, description, owner, public, collaborative, total items, whether the user can edit it) and its items with 0-based position, track name, artists, album, uri, added_at, duration (m:ss). limit 1-100 items (default 50), offset for paging."},
		t.getPlaylist)
	addTool(s, t, &mcp.Tool{Name: "create_playlist", Annotations: writeSpotify("Create playlist", false, false),
		Description: "Create a new playlist for the user. public defaults to false (private). Optional uris adds tracks right away (track ids, URIs or URLs; get them from search, never guess). Returns id, uri and url."},
		t.createPlaylist)
	addTool(s, t, &mcp.Tool{Name: "update_playlist", Annotations: writeSpotify("Update playlist details", false, true),
		Description: "Change name, description and/or public flag of a playlist the user owns. Omitted fields stay unchanged."},
		t.updatePlaylist)
	addTool(s, t, &mcp.Tool{Name: "add_to_playlist", Annotations: writeSpotify("Add tracks to playlist", false, false),
		Description: "Add tracks to a playlist the user owns or that is collaborative. uris: track ids, URIs or URLs (max 500; get them from search or the stats tools, never guess). position: 0-based insert position, omit to append. Duplicates are added again."},
		t.addToPlaylist)
	addTool(s, t, &mcp.Tool{Name: "remove_from_playlist", Annotations: writeSpotify("Remove tracks from playlist", true, true),
		Description: "Remove tracks from a playlist the user owns or that is collaborative. All occurrences of each given track are removed. Destructive: confirm with the user first."},
		t.removeFromPlaylist)
	addTool(s, t, &mcp.Tool{Name: "reorder_playlist", Annotations: writeSpotify("Reorder playlist", false, false),
		Description: "Move range_length items (default 1) starting at 0-based position range_start so they are placed before the item at position insert_before (use the item count to move to the end). Positions as in get_playlist."},
		t.reorderPlaylist)
	addTool(s, t, &mcp.Tool{Name: "liked_songs", Annotations: readSpotify("Liked songs"),
		Description: "The user's Liked Songs, newest first: added_at, track name, artists, album, uri, duration (m:ss), and the total count. limit 1-50 (default 20), offset for paging."},
		t.likedSongs)
	addTool(s, t, &mcp.Tool{Name: "save_tracks", Annotations: writeSpotify("Save to Liked Songs", false, true),
		Description: "Add tracks to the user's Liked Songs. uris: track ids, URIs or URLs (max 200)."},
		t.saveTracks)
	addTool(s, t, &mcp.Tool{Name: "remove_saved_tracks", Annotations: writeSpotify("Remove from Liked Songs", true, true),
		Description: "Remove tracks from the user's Liked Songs. uris: track ids, URIs or URLs (max 200). Destructive: confirm with the user first."},
		t.removeSavedTracks)
	addTool(s, t, &mcp.Tool{Name: "now_playing", Annotations: readSpotify("Now playing"),
		Description: "Current playback: is_playing, track (name, artists, album, uri, duration), progress (m:ss and ms), device (name, type, volume %), shuffle, repeat, context (playlist/album/artist uri). playing=false when nothing is active."},
		t.nowPlaying)
	addTool(s, t, &mcp.Tool{Name: "devices", Annotations: readSpotify("Playback devices"),
		Description: "Available Spotify Connect devices: id (use as device_id), name, type, is_active, volume %."},
		t.devices)
	addTool(s, t, &mcp.Tool{Name: "play", Annotations: writeSpotify("Play", false, false),
		Description: "Start playback. uris: tracks to play (ids, URIs or URLs), or context_uri: an album, playlist or artist URI/URL (optional offset_position = 0-based track index in the context). Without uris and context_uri the paused playback resumes. device_id from devices, default the active device. Needs Spotify Premium."},
		t.play)
	addTool(s, t, &mcp.Tool{Name: "pause", Annotations: writeSpotify("Pause", false, true),
		Description: "Pause playback (optional device_id). Needs Spotify Premium."},
		t.pause)
	addTool(s, t, &mcp.Tool{Name: "next", Annotations: writeSpotify("Next track", false, false),
		Description: "Skip to the next track (optional device_id). Needs Spotify Premium."},
		t.next)
	addTool(s, t, &mcp.Tool{Name: "previous", Annotations: writeSpotify("Previous track", false, false),
		Description: "Go back to the previous track (optional device_id). Needs Spotify Premium."},
		t.previous)
	addTool(s, t, &mcp.Tool{Name: "queue_add", Annotations: writeSpotify("Add to queue", false, false),
		Description: "Add a track (id, URI or URL) to the end of the playback queue (optional device_id). Needs Spotify Premium and an active device."},
		t.queueAdd)
}

// needScopes returns a tool error when the user's Spotify token lacks scopes.
func (t *tools) needScopes(c *caller, scopes []string) error {
	var missing []string
	for _, s := range scopes {
		if !spotify.HasScopes(c.user.Scopes, s) {
			missing = append(missing, s)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	return userErrorf("The Spotify connection lacks the permission(s) %s. Ask the user to reconnect Spotify in the web UI (%s, settings: reconnect Spotify) to grant them.",
		strings.Join(missing, ", "), t.d.Cfg.BaseURL)
}

// ---------- output helpers ----------

type trackOut struct {
	Name     string `json:"name"`
	Artists  string `json:"artists"`
	Album    string `json:"album,omitempty"`
	URI      string `json:"uri"`
	Duration string `json:"duration"`
}

func artistsOf(list []spotify.SimpleArtist) string {
	names := make([]string, 0, len(list))
	for _, a := range list {
		names = append(names, a.Name)
	}
	return strings.Join(names, ", ")
}

func toTrack(tr *spotify.Track) trackOut {
	return trackOut{Name: tr.Name, Artists: artistsOf(tr.Artists), Album: tr.Album.Name, URI: tr.URI, Duration: duration(tr.DurationMs)}
}

type playlistOut struct {
	ID            string `json:"id"`
	URI           string `json:"uri"`
	Name          string `json:"name"`
	Owner         string `json:"owner"`
	OwnedByMe     bool   `json:"owned_by_me"`
	Public        *bool  `json:"public"`
	Collaborative bool   `json:"collaborative"`
	Items         int    `json:"items"`
}

func (c *caller) toPlaylist(p *spotify.SimplePlaylist) playlistOut {
	owner := p.Owner.DisplayName
	if owner == "" {
		owner = p.Owner.ID
	}
	return playlistOut{ID: p.ID, URI: p.URI, Name: p.Name, Owner: owner, OwnedByMe: p.Owner.ID == c.user.SpotifyID,
		Public: p.Public, Collaborative: p.Collaborative, Items: p.TotalItems()}
}

// trackURIs converts ids, URIs or URLs to track URIs (episodes allowed when episodes is true).
func trackURIs(in []string, max int, episodes bool) ([]string, error) {
	if len(in) == 0 {
		return nil, userErrorf("uris: at least one track is required")
	}
	if len(in) > max {
		return nil, userErrorf("uris: at most %d tracks per call", max)
	}
	out := make([]string, 0, len(in))
	for _, s := range in {
		u := spotify.TrackURI(strings.TrimSpace(s))
		parts := strings.Split(u, ":")
		ok := len(parts) == 3 && parts[0] == "spotify" && idRe.MatchString(parts[2]) &&
			(parts[1] == "track" || episodes && parts[1] == "episode")
		if !ok {
			return nil, userErrorf("%q is not a Spotify track id, URI (spotify:track:...) or URL", s)
		}
		out = append(out, u)
	}
	return out, nil
}

// playlistID parses a playlist id, URI or URL.
func playlistID(s string) (string, error) {
	id := spotify.IDFromURI(strings.TrimSpace(s))
	if !idRe.MatchString(id) {
		return "", userErrorf("playlist: Spotify playlist id, URI or URL expected, got %q", s)
	}
	return id, nil
}

// writablePlaylist loads the playlist and checks that the user may change it:
// owner, or (unless ownerOnly) a collaborative playlist.
func (t *tools) writablePlaylist(ctx context.Context, c *caller, id string, ownerOnly bool) (*spotify.SimplePlaylist, error) {
	p, err := t.d.Spotify.GetPlaylist(ctx, c.user.ID, id)
	if err != nil {
		return nil, err
	}
	if p.Owner.ID == c.user.SpotifyID || (!ownerOnly && p.Collaborative) {
		return p, nil
	}
	owner := p.Owner.DisplayName
	if owner == "" {
		owner = p.Owner.ID
	}
	if ownerOnly {
		return nil, userErrorf("Playlist %q is owned by %s. Only the owner can change its details.", p.Name, owner)
	}
	return nil, userErrorf("Playlist %q is owned by %s and is not collaborative. Only own or collaborative playlists can be changed; create a new playlist instead.", p.Name, owner)
}

// ---------- search ----------

type searchIn struct {
	Query  string   `json:"query" jsonschema:"Search text, Spotify field filters allowed (track:, artist:, album:, year:, genre:)"`
	Types  []string `json:"types,omitempty" jsonschema:"Any of track, artist, album, playlist. Default [track]"`
	Limit  int      `json:"limit,omitempty" jsonschema:"Results per type, 1-50, default 10"`
	Offset int      `json:"offset,omitempty" jsonschema:"Results to skip for paging, 0-990, default 0"`
}

func (t *tools) search(ctx context.Context, c *caller, in searchIn) (any, error) {
	q := strings.TrimSpace(in.Query)
	if q == "" {
		return nil, userErrorf("query is required")
	}
	types := in.Types
	if len(types) == 0 {
		types = []string{"track"}
	}
	for _, ty := range types {
		if ty != "track" && ty != "artist" && ty != "album" && ty != "playlist" {
			return nil, userErrorf("types: track, artist, album or playlist expected, got %q", ty)
		}
	}
	if in.Offset < 0 || in.Offset > 990 {
		return nil, userErrorf("offset must be between 0 and 990")
	}
	limit := clamp(in.Limit, 10, 50)
	type artistOut struct {
		Name   string   `json:"name"`
		URI    string   `json:"uri"`
		Genres []string `json:"genres,omitempty"`
	}
	type albumOut struct {
		Name        string `json:"name"`
		Artists     string `json:"artists"`
		ReleaseDate string `json:"release_date"`
		URI         string `json:"uri"`
	}
	type plOut struct {
		Name  string `json:"name"`
		Owner string `json:"owner"`
		URI   string `json:"uri"`
		Items int    `json:"items"`
	}
	tracks, artists, albums, playlists := []trackOut{}, []artistOut{}, []albumOut{}, []plOut{}
	pending := map[string]bool{}
	for _, ty := range types {
		pending[ty] = true
	}
	count := func(ty string) int {
		switch ty {
		case "track":
			return len(tracks)
		case "artist":
			return len(artists)
		case "album":
			return len(albums)
		}
		return len(playlists)
	}
	// done marks a type as finished when the page was not full or enough results exist.
	done := func(ty string, got int, next *string) {
		if got < 10 || next == nil || count(ty) >= limit {
			delete(pending, ty)
		}
	}
	for off := in.Offset; len(pending) > 0 && off < in.Offset+limit && off <= 990; off += 10 {
		var ts []string
		for _, ty := range types {
			if pending[ty] {
				ts = append(ts, ty)
			}
		}
		res, err := t.d.Spotify.Search(ctx, c.user.ID, q, ts, 10, off)
		if err != nil {
			return nil, err
		}
		if pending["track"] {
			var got int
			var next *string
			if res.Tracks != nil {
				got, next = len(res.Tracks.Items), res.Tracks.Next
				for i := range res.Tracks.Items {
					if len(tracks) < limit {
						tracks = append(tracks, toTrack(&res.Tracks.Items[i]))
					}
				}
			}
			done("track", got, next)
		}
		if pending["artist"] {
			var got int
			var next *string
			if res.Artists != nil {
				got, next = len(res.Artists.Items), res.Artists.Next
				for _, a := range res.Artists.Items {
					if len(artists) < limit {
						artists = append(artists, artistOut{Name: a.Name, URI: a.URI, Genres: a.Genres})
					}
				}
			}
			done("artist", got, next)
		}
		if pending["album"] {
			var got int
			var next *string
			if res.Albums != nil {
				got, next = len(res.Albums.Items), res.Albums.Next
				for _, a := range res.Albums.Items {
					if len(albums) < limit {
						albums = append(albums, albumOut{Name: a.Name, Artists: artistsOf(a.Artists), ReleaseDate: a.ReleaseDate, URI: a.URI})
					}
				}
			}
			done("album", got, next)
		}
		if pending["playlist"] {
			var got int
			var next *string
			if res.Playlists != nil {
				got, next = len(res.Playlists.Items), res.Playlists.Next
				for _, p := range res.Playlists.Items {
					if p != nil && len(playlists) < limit {
						owner := p.Owner.DisplayName
						if owner == "" {
							owner = p.Owner.ID
						}
						playlists = append(playlists, plOut{Name: p.Name, Owner: owner, URI: p.URI, Items: p.TotalItems()})
					}
				}
			}
			done("playlist", got, next)
		}
	}
	out := map[string]any{"query": q}
	for _, ty := range types {
		switch ty {
		case "track":
			out["tracks"] = tracks
		case "artist":
			out["artists"] = artists
		case "album":
			out["albums"] = albums
		case "playlist":
			out["playlists"] = playlists
		}
	}
	return out, nil
}

// ---------- playlists ----------

type listPlaylistsIn struct {
	OwnedOnly bool `json:"owned_only,omitempty" jsonschema:"Only playlists the user owns"`
	Limit     int  `json:"limit,omitempty" jsonschema:"Number of playlists, 1-200, default 50"`
	Offset    int  `json:"offset,omitempty" jsonschema:"Playlists to skip for paging, default 0"`
}

func (t *tools) listPlaylists(ctx context.Context, c *caller, in listPlaylistsIn) (any, error) {
	if err := t.needScopes(c, scopePlaylistRead); err != nil {
		return nil, err
	}
	all, err := t.d.Spotify.MyPlaylists(ctx, c.user.ID)
	if err != nil {
		return nil, err
	}
	list := []playlistOut{}
	for i := range all {
		p := c.toPlaylist(&all[i])
		if in.OwnedOnly && !p.OwnedByMe {
			continue
		}
		list = append(list, p)
	}
	total := len(list)
	offset := max(in.Offset, 0)
	limit := clamp(in.Limit, 50, 200)
	if offset > len(list) {
		offset = len(list)
	}
	list = list[offset:min(offset+limit, len(list))]
	return map[string]any{"total": total, "offset": offset, "playlists": list}, nil
}

type playlistRef struct {
	Playlist string `json:"playlist" jsonschema:"Playlist id, URI (spotify:playlist:...) or open.spotify.com URL"`
}

type getPlaylistIn struct {
	playlistRef
	Limit  int `json:"limit,omitempty" jsonschema:"Number of items, 1-100, default 50"`
	Offset int `json:"offset,omitempty" jsonschema:"Items to skip for paging, default 0"`
}

func (t *tools) getPlaylist(ctx context.Context, c *caller, in getPlaylistIn) (any, error) {
	id, err := playlistID(in.Playlist)
	if err != nil {
		return nil, err
	}
	p, err := t.d.Spotify.GetPlaylist(ctx, c.user.ID, id)
	if err != nil {
		return nil, err
	}
	offset := max(in.Offset, 0)
	items, total, err := t.d.Spotify.PlaylistItems(ctx, c.user.ID, id, offset, clamp(in.Limit, 50, 100), "")
	if err != nil {
		return nil, err
	}
	type itemOut struct {
		Position int `json:"position"`
		trackOut
		AddedAt string `json:"added_at,omitempty"`
	}
	out := make([]itemOut, 0, len(items))
	for i, it := range items {
		o := itemOut{Position: offset + i}
		if tr := it.Get(); tr != nil {
			o.trackOut = toTrack(tr)
		} else {
			o.Name = "(unavailable)"
		}
		if it.AddedAt != nil {
			o.AddedAt = c.ts(*it.AddedAt)
		}
		out = append(out, o)
	}
	meta := c.toPlaylist(p)
	if total == 0 {
		total = meta.Items
	}
	return map[string]any{
		"playlist":    meta,
		"description": p.Description,
		"can_edit":    meta.OwnedByMe || p.Collaborative,
		"total_items": total,
		"offset":      offset,
		"items":       out,
		"timezone":    c.tz,
	}, nil
}

type createPlaylistIn struct {
	Name        string   `json:"name" jsonschema:"Playlist name"`
	Description string   `json:"description,omitempty" jsonschema:"Playlist description"`
	Public      bool     `json:"public,omitempty" jsonschema:"Public playlist, default false (private)"`
	URIs        []string `json:"uris,omitempty" jsonschema:"Optional tracks to add (ids, URIs or URLs, max 500)"`
}

func (t *tools) createPlaylist(ctx context.Context, c *caller, in createPlaylistIn) (any, error) {
	if err := t.needScopes(c, scopePlaylistWrite); err != nil {
		return nil, err
	}
	name := strings.TrimSpace(in.Name)
	if name == "" || len(name) > 200 {
		return nil, userErrorf("name is required (max 200 characters)")
	}
	var uris []string
	if len(in.URIs) > 0 {
		var err error
		if uris, err = trackURIs(in.URIs, 500, true); err != nil {
			return nil, err
		}
	}
	p, err := t.d.Spotify.CreatePlaylist(ctx, c.user.ID, name, in.Description, in.Public)
	if err != nil {
		return nil, err
	}
	out := map[string]any{"id": p.ID, "uri": p.URI, "url": p.ExternalURLs["spotify"], "name": p.Name, "public": in.Public, "added": 0}
	if len(uris) > 0 {
		if _, err := t.d.Spotify.AddToPlaylist(ctx, c.user.ID, p.ID, uris, -1); err != nil {
			out["error"] = "playlist created, but adding tracks failed: " + t.toolError(ctx, "create_playlist", err).Error()
			return out, nil
		}
		out["added"] = len(uris)
	}
	return out, nil
}

type updatePlaylistIn struct {
	playlistRef
	Name        *string `json:"name,omitempty" jsonschema:"New name"`
	Description *string `json:"description,omitempty" jsonschema:"New description"`
	Public      *bool   `json:"public,omitempty" jsonschema:"New visibility"`
}

func (t *tools) updatePlaylist(ctx context.Context, c *caller, in updatePlaylistIn) (any, error) {
	if err := t.needScopes(c, scopePlaylistWrite); err != nil {
		return nil, err
	}
	id, err := playlistID(in.Playlist)
	if err != nil {
		return nil, err
	}
	if in.Name == nil && in.Description == nil && in.Public == nil {
		return nil, userErrorf("nothing to change: give name, description or public")
	}
	if in.Name != nil && strings.TrimSpace(*in.Name) == "" {
		return nil, userErrorf("name must not be empty")
	}
	p, err := t.writablePlaylist(ctx, c, id, true)
	if err != nil {
		return nil, err
	}
	if err := t.d.Spotify.UpdatePlaylist(ctx, c.user.ID, id, in.Name, in.Description, in.Public); err != nil {
		return nil, err
	}
	return map[string]any{"updated": true, "playlist": p.Name, "uri": p.URI}, nil
}

type addToPlaylistIn struct {
	playlistRef
	URIs     []string `json:"uris" jsonschema:"Tracks to add: ids, URIs or URLs (max 500)"`
	Position *int     `json:"position,omitempty" jsonschema:"0-based insert position, omit to append at the end"`
}

func (t *tools) addToPlaylist(ctx context.Context, c *caller, in addToPlaylistIn) (any, error) {
	if err := t.needScopes(c, scopePlaylistWrite); err != nil {
		return nil, err
	}
	id, err := playlistID(in.Playlist)
	if err != nil {
		return nil, err
	}
	uris, err := trackURIs(in.URIs, 500, true)
	if err != nil {
		return nil, err
	}
	pos := -1
	if in.Position != nil {
		if *in.Position < 0 {
			return nil, userErrorf("position must not be negative")
		}
		pos = *in.Position
	}
	p, err := t.writablePlaylist(ctx, c, id, false)
	if err != nil {
		return nil, err
	}
	snap, err := t.d.Spotify.AddToPlaylist(ctx, c.user.ID, id, uris, pos)
	if err != nil {
		return nil, err
	}
	return map[string]any{"added": len(uris), "playlist": p.Name, "uri": p.URI, "snapshot_id": snap}, nil
}

type removeFromPlaylistIn struct {
	playlistRef
	URIs []string `json:"uris" jsonschema:"Tracks to remove (all occurrences): ids, URIs or URLs (max 500)"`
}

func (t *tools) removeFromPlaylist(ctx context.Context, c *caller, in removeFromPlaylistIn) (any, error) {
	if err := t.needScopes(c, scopePlaylistWrite); err != nil {
		return nil, err
	}
	id, err := playlistID(in.Playlist)
	if err != nil {
		return nil, err
	}
	uris, err := trackURIs(in.URIs, 500, true)
	if err != nil {
		return nil, err
	}
	p, err := t.writablePlaylist(ctx, c, id, false)
	if err != nil {
		return nil, err
	}
	snap, err := t.d.Spotify.RemoveFromPlaylist(ctx, c.user.ID, id, uris)
	if err != nil {
		return nil, err
	}
	return map[string]any{"removed_tracks": len(uris), "playlist": p.Name, "uri": p.URI, "snapshot_id": snap}, nil
}

type reorderIn struct {
	playlistRef
	RangeStart   int `json:"range_start" jsonschema:"0-based position of the first item to move"`
	InsertBefore int `json:"insert_before" jsonschema:"0-based position before which the items are inserted"`
	RangeLength  int `json:"range_length,omitempty" jsonschema:"Number of consecutive items to move, default 1"`
}

func (t *tools) reorderPlaylist(ctx context.Context, c *caller, in reorderIn) (any, error) {
	if err := t.needScopes(c, scopePlaylistWrite); err != nil {
		return nil, err
	}
	id, err := playlistID(in.Playlist)
	if err != nil {
		return nil, err
	}
	if in.RangeStart < 0 || in.InsertBefore < 0 || in.RangeLength < 0 {
		return nil, userErrorf("positions must not be negative")
	}
	p, err := t.writablePlaylist(ctx, c, id, false)
	if err != nil {
		return nil, err
	}
	snap, err := t.d.Spotify.ReorderPlaylist(ctx, c.user.ID, id, in.RangeStart, in.InsertBefore, in.RangeLength)
	if err != nil {
		return nil, err
	}
	return map[string]any{"reordered": true, "playlist": p.Name, "snapshot_id": snap}, nil
}

// ---------- library ----------

type pageIn struct {
	Limit  int `json:"limit,omitempty" jsonschema:"Number of entries, 1-50, default 20"`
	Offset int `json:"offset,omitempty" jsonschema:"Entries to skip for paging, default 0"`
}

func (t *tools) likedSongs(ctx context.Context, c *caller, in pageIn) (any, error) {
	if err := t.needScopes(c, scopeLibraryRead); err != nil {
		return nil, err
	}
	offset := max(in.Offset, 0)
	items, total, err := t.d.Spotify.SavedTracks(ctx, c.user.ID, offset, clamp(in.Limit, 20, 50), "")
	if err != nil {
		return nil, err
	}
	type likedOut struct {
		AddedAt string `json:"added_at"`
		trackOut
	}
	out := make([]likedOut, 0, len(items))
	for i := range items {
		out = append(out, likedOut{AddedAt: c.ts(items[i].AddedAt), trackOut: toTrack(&items[i].Track)})
	}
	return map[string]any{"total": total, "offset": offset, "timezone": c.tz, "tracks": out}, nil
}

type urisIn struct {
	URIs []string `json:"uris" jsonschema:"Tracks: ids, URIs or URLs (max 200)"`
}

func (t *tools) saveTracks(ctx context.Context, c *caller, in urisIn) (any, error) {
	if err := t.needScopes(c, scopeLibraryWrite); err != nil {
		return nil, err
	}
	uris, err := trackURIs(in.URIs, 200, false)
	if err != nil {
		return nil, err
	}
	if err := t.d.Spotify.SaveToLibrary(ctx, c.user.ID, uris); err != nil {
		return nil, err
	}
	return map[string]any{"saved": len(uris)}, nil
}

func (t *tools) removeSavedTracks(ctx context.Context, c *caller, in urisIn) (any, error) {
	if err := t.needScopes(c, scopeLibraryWrite); err != nil {
		return nil, err
	}
	uris, err := trackURIs(in.URIs, 200, false)
	if err != nil {
		return nil, err
	}
	if err := t.d.Spotify.RemoveFromLibrary(ctx, c.user.ID, uris); err != nil {
		return nil, err
	}
	return map[string]any{"removed": len(uris)}, nil
}

// ---------- player ----------

type noIn struct{}

func (t *tools) nowPlaying(ctx context.Context, c *caller, _ noIn) (any, error) {
	if err := t.needScopes(c, scopePlayerRead); err != nil {
		return nil, err
	}
	st, err := t.d.Spotify.PlaybackState(ctx, c.user.ID)
	if err != nil {
		return nil, err
	}
	if st == nil {
		return map[string]any{"playing": false, "message": "nothing is playing and no device is active"}, nil
	}
	out := map[string]any{
		"playing":    st.IsPlaying,
		"is_playing": st.IsPlaying,
		"shuffle":    st.ShuffleState,
		"repeat":     st.RepeatState,
		"type":       st.CurrentlyPlayingType,
	}
	if st.Item != nil {
		out["track"] = toTrack(st.Item)
	}
	if st.ProgressMs != nil {
		out["progress_ms"] = *st.ProgressMs
		out["progress"] = duration(*st.ProgressMs)
	}
	if st.Device != nil {
		out["device"] = deviceOut(*st.Device)
	}
	if st.Context != nil {
		out["context"] = map[string]string{"type": st.Context.Type, "uri": st.Context.URI}
	}
	return out, nil
}

type devOut struct {
	ID       string `json:"id,omitempty"`
	Name     string `json:"name"`
	Type     string `json:"type"`
	IsActive bool   `json:"is_active"`
	Volume   *int   `json:"volume_percent,omitempty"`
}

func deviceOut(d spotify.Device) devOut {
	o := devOut{Name: d.Name, Type: d.Type, IsActive: d.IsActive, Volume: d.VolumePercent}
	if d.ID != nil {
		o.ID = *d.ID
	}
	return o
}

func (t *tools) devices(ctx context.Context, c *caller, _ noIn) (any, error) {
	if err := t.needScopes(c, scopePlayerRead); err != nil {
		return nil, err
	}
	list, err := t.d.Spotify.Devices(ctx, c.user.ID)
	if err != nil {
		return nil, err
	}
	out := make([]devOut, 0, len(list))
	for _, d := range list {
		out = append(out, deviceOut(d))
	}
	res := map[string]any{"devices": out}
	if len(out) == 0 {
		res["note"] = "no device available: the user has to open Spotify on a phone, computer or speaker first"
	}
	return res, nil
}

type deviceIn struct {
	DeviceID string `json:"device_id,omitempty" jsonschema:"Device id from devices, default the active device"`
}

type playIn struct {
	URIs           []string `json:"uris,omitempty" jsonschema:"Tracks to play: ids, URIs or URLs (max 100)"`
	ContextURI     string   `json:"context_uri,omitempty" jsonschema:"Album, playlist or artist URI (spotify:album:...) or open.spotify.com URL"`
	OffsetPosition *int     `json:"offset_position,omitempty" jsonschema:"0-based track index to start at within context_uri or uris"`
	deviceIn
}

func (t *tools) play(ctx context.Context, c *caller, in playIn) (any, error) {
	if err := t.needScopes(c, scopePlayerWrite); err != nil {
		return nil, err
	}
	if len(in.URIs) > 0 && in.ContextURI != "" {
		return nil, userErrorf("give either uris or context_uri, not both")
	}
	var opts spotify.PlayOptions
	if len(in.URIs) > 0 {
		uris, err := trackURIs(in.URIs, 100, true)
		if err != nil {
			return nil, err
		}
		opts.URIs = uris
	}
	if in.ContextURI != "" {
		s := strings.TrimSpace(in.ContextURI)
		if !strings.HasPrefix(s, "spotify:") && !strings.HasPrefix(s, "https://open.spotify.com/") {
			return nil, userErrorf("context_uri must be a spotify: URI or an open.spotify.com URL of an album, playlist or artist")
		}
		u := spotify.TrackURI(s)
		parts := strings.Split(u, ":")
		if len(parts) != 3 || (parts[1] != "album" && parts[1] != "playlist" && parts[1] != "artist" && parts[1] != "show") {
			return nil, userErrorf("context_uri must point to an album, playlist, artist or show, got %q", in.ContextURI)
		}
		opts.ContextURI = u
	}
	if in.OffsetPosition != nil {
		if *in.OffsetPosition < 0 {
			return nil, userErrorf("offset_position must not be negative")
		}
		if opts.ContextURI == "" && len(opts.URIs) == 0 {
			return nil, userErrorf("offset_position needs uris or context_uri")
		}
		pos := *in.OffsetPosition
		opts.Offset = &struct {
			Position *int   `json:"position,omitempty"`
			URI      string `json:"uri,omitempty"`
		}{Position: &pos}
	}
	if err := t.d.Spotify.Play(ctx, c.user.ID, in.DeviceID, opts); err != nil {
		return nil, err
	}
	what := "resumed playback"
	switch {
	case len(opts.URIs) > 0:
		what = "playing tracks"
	case opts.ContextURI != "":
		what = "playing " + opts.ContextURI
	}
	return map[string]any{"ok": true, "action": what}, nil
}

func (t *tools) pause(ctx context.Context, c *caller, in deviceIn) (any, error) {
	if err := t.needScopes(c, scopePlayerWrite); err != nil {
		return nil, err
	}
	if err := t.d.Spotify.Pause(ctx, c.user.ID, in.DeviceID); err != nil {
		return nil, err
	}
	return map[string]any{"ok": true, "action": "paused"}, nil
}

func (t *tools) next(ctx context.Context, c *caller, in deviceIn) (any, error) {
	if err := t.needScopes(c, scopePlayerWrite); err != nil {
		return nil, err
	}
	if err := t.d.Spotify.Next(ctx, c.user.ID, in.DeviceID); err != nil {
		return nil, err
	}
	return skipped("skipped to next track"), nil
}

func (t *tools) previous(ctx context.Context, c *caller, in deviceIn) (any, error) {
	if err := t.needScopes(c, scopePlayerWrite); err != nil {
		return nil, err
	}
	if err := t.d.Spotify.Previous(ctx, c.user.ID, in.DeviceID); err != nil {
		return nil, err
	}
	return skipped("went back to previous track"), nil
}

// skipped reports a skip; the new track is not read back because Spotify
// updates the playback state only after a short delay.
func skipped(action string) map[string]any {
	return map[string]any{"ok": true, "action": action, "hint": "call now_playing after a moment to see the new track"}
}

type queueIn struct {
	URI string `json:"uri" jsonschema:"Track id, URI or URL to add to the queue"`
	deviceIn
}

func (t *tools) queueAdd(ctx context.Context, c *caller, in queueIn) (any, error) {
	if err := t.needScopes(c, scopePlayerWrite); err != nil {
		return nil, err
	}
	uris, err := trackURIs([]string{in.URI}, 1, true)
	if err != nil {
		return nil, err
	}
	if err := t.d.Spotify.Queue(ctx, c.user.ID, uris[0], in.DeviceID); err != nil {
		return nil, err
	}
	return map[string]any{"ok": true, "queued": uris[0]}, nil
}
