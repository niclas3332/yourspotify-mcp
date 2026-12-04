package spotify

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Image is a Spotify image.
type Image struct {
	URL    string `json:"url"`
	Height *int   `json:"height"`
	Width  *int   `json:"width"`
}

// SimpleArtist is the artist object inside tracks and albums.
type SimpleArtist struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	URI  string `json:"uri"`
}

// Artist is a full artist object.
type Artist struct {
	ID           string               `json:"id"`
	Name         string               `json:"name"`
	Genres       []string             `json:"genres"`
	Images       []Image              `json:"images"`
	Popularity   *int                 `json:"popularity,omitempty"`
	Followers    *struct{ Total int } `json:"followers,omitempty"`
	ExternalURLs map[string]string    `json:"external_urls"`
	Href         string               `json:"href"`
	URI          string               `json:"uri"`
}

// SimpleAlbum is the album object inside a track.
type SimpleAlbum struct {
	ID                   string         `json:"id"`
	Name                 string         `json:"name"`
	AlbumType            string         `json:"album_type"`
	Artists              []SimpleArtist `json:"artists"`
	Images               []Image        `json:"images"`
	ReleaseDate          string         `json:"release_date"`
	ReleaseDatePrecision string         `json:"release_date_precision"`
	URI                  string         `json:"uri"`
}

// Album is a full album object.
type Album struct {
	SimpleAlbum
	Genres       []string          `json:"genres"`
	Copyrights   json.RawMessage   `json:"copyrights"`
	ExternalIDs  map[string]string `json:"external_ids"`
	ExternalURLs map[string]string `json:"external_urls"`
	Label        *string           `json:"label,omitempty"`
	Popularity   *int              `json:"popularity,omitempty"`
	TotalTracks  *int              `json:"total_tracks,omitempty"`
	Href         string            `json:"href"`
}

// Track is a full track object.
type Track struct {
	ID           string            `json:"id"`
	Name         string            `json:"name"`
	Album        SimpleAlbum       `json:"album"`
	Artists      []SimpleArtist    `json:"artists"`
	DurationMs   int               `json:"duration_ms"`
	DiscNumber   int               `json:"disc_number"`
	TrackNumber  int               `json:"track_number"`
	Explicit     bool              `json:"explicit"`
	Popularity   *int              `json:"popularity,omitempty"`
	PreviewURL   *string           `json:"preview_url"`
	IsLocal      bool              `json:"is_local"`
	ExternalIDs  map[string]string `json:"external_ids"`
	ExternalURLs map[string]string `json:"external_urls"`
	Href         string            `json:"href"`
	URI          string            `json:"uri"`
	Type         string            `json:"type"`
	// Track relinking (only with a market): the track returned is the one
	// playable in that market; LinkedFrom is the track that was requested
	// (the one stored in the playlist or library).
	LinkedFrom *LinkedTrack `json:"linked_from,omitempty"`
	IsPlayable *bool        `json:"is_playable,omitempty"`
}

// LinkedTrack is the originally requested track of a relinked track.
type LinkedTrack struct {
	ID  string `json:"id"`
	URI string `json:"uri"`
}

// MarketFromToken asks Spotify to relink tracks to the versions playable in
// the user's country (see Track.LinkedFrom).
const MarketFromToken = "from_token"

// Me is the current user (GET /me). email/product are no longer returned
// for Development Mode apps.
type Me struct {
	ID          string  `json:"id"`
	AccountID   string  `json:"account_id,omitempty"`
	DisplayName string  `json:"display_name"`
	Email       string  `json:"email,omitempty"`
	Product     string  `json:"product,omitempty"`
	Country     string  `json:"country,omitempty"`
	Images      []Image `json:"images"`
	URI         string  `json:"uri"`
}

// Me returns the current user.
func (c *Client) Me(ctx context.Context, userID string) (*Me, error) {
	var m Me
	return &m, c.Do(ctx, userID, http.MethodGet, "/me", nil, nil, &m)
}

// MeWithToken calls /me with a fresh access token (during login, before the user exists).
func (c *Client) MeWithToken(ctx context.Context, accessToken string) (*Me, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.apiBase+"/me", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	start := time.Now()
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	c.observe("GET /me", resp.StatusCode, time.Since(start))
	if resp.StatusCode != http.StatusOK {
		var raw json.RawMessage
		_ = json.NewDecoder(resp.Body).Decode(&raw)
		return nil, parseError(resp.StatusCode, raw)
	}
	var m Me
	return &m, json.NewDecoder(resp.Body).Decode(&m)
}

// PlayHistory is one item of recently-played.
type PlayHistory struct {
	Track    Track     `json:"track"`
	PlayedAt time.Time `json:"played_at"`
	Context  *Context  `json:"context"`
	// Raw is the item exactly as Spotify sent it (stored, nothing is dropped).
	Raw json.RawMessage `json:"-"`
}

// Context is the playback context (playlist, album, ...).
type Context struct {
	Type string `json:"type"`
	URI  string `json:"uri"`
}

// RecentlyPlayed returns all plays after the given time (follows "next").
func (c *Client) RecentlyPlayed(ctx context.Context, userID string, after time.Time) ([]PlayHistory, error) {
	var all []PlayHistory
	q := url.Values{"limit": {"50"}, "after": {strconv.FormatInt(after.UnixMilli(), 10)}}
	for page := 0; page < 20; page++ {
		var res struct {
			Items   []json.RawMessage `json:"items"`
			Next    *string           `json:"next"`
			Cursors *struct {
				After string `json:"after"`
			} `json:"cursors"`
		}
		if err := c.Do(ctx, userID, http.MethodGet, "/me/player/recently-played", q, nil, &res); err != nil {
			return nil, err
		}
		for _, raw := range res.Items {
			var it PlayHistory
			if err := json.Unmarshal(raw, &it); err != nil {
				return nil, fmt.Errorf("recently-played item: %w", err)
			}
			it.Raw = raw
			all = append(all, it)
		}
		if res.Next == nil || *res.Next == "" || len(res.Items) == 0 || res.Cursors == nil || res.Cursors.After == "" {
			break
		}
		q = url.Values{"limit": {"50"}, "after": {res.Cursors.After}}
	}
	return all, nil
}

// TopItems returns the user's top tracks or artists (kind) for a time range
// (short_term, medium_term, long_term) as Spotify sent them, in rank order.
func (c *Client) TopItems(ctx context.Context, userID, kind, timeRange string) ([]json.RawMessage, error) {
	var all []json.RawMessage
	for offset := 0; offset < 200; offset += 50 {
		var res struct {
			Items []json.RawMessage `json:"items"`
			Next  *string           `json:"next"`
		}
		q := url.Values{"time_range": {timeRange}, "limit": {"50"}, "offset": {strconv.Itoa(offset)}}
		if err := c.Do(ctx, userID, http.MethodGet, "/me/top/"+kind, q, nil, &res); err != nil {
			return nil, err
		}
		all = append(all, res.Items...)
		if res.Next == nil || *res.Next == "" || len(res.Items) < 50 {
			break
		}
	}
	return all, nil
}

// GetTrack returns one track (batch fetch was removed).
func (c *Client) GetTrack(ctx context.Context, userID, id string) (*Track, error) {
	var t Track
	return &t, c.Do(ctx, userID, http.MethodGet, "/tracks/"+url.PathEscape(id), nil, nil, &t)
}

// PlayableTrack returns the version of a track that is playable in the
// user's country (market=from_token): a relinked track has another id and
// LinkedFrom set; IsPlayable false = not available at all.
func (c *Client) PlayableTrack(ctx context.Context, userID, id string) (*Track, error) {
	var t Track
	q := url.Values{"market": {MarketFromToken}}
	return &t, c.Do(ctx, userID, http.MethodGet, "/tracks/"+url.PathEscape(id), q, nil, &t)
}

// GetAlbum returns one album.
func (c *Client) GetAlbum(ctx context.Context, userID, id string) (*Album, error) {
	var a Album
	return &a, c.Do(ctx, userID, http.MethodGet, "/albums/"+url.PathEscape(id), nil, nil, &a)
}

// GetArtist returns one artist.
func (c *Client) GetArtist(ctx context.Context, userID, id string) (*Artist, error) {
	var a Artist
	return &a, c.Do(ctx, userID, http.MethodGet, "/artists/"+url.PathEscape(id), nil, nil, &a)
}

// Device is a playback device.
type Device struct {
	ID            *string `json:"id"`
	IsActive      bool    `json:"is_active"`
	IsRestricted  bool    `json:"is_restricted"`
	IsPrivate     bool    `json:"is_private_session"`
	Name          string  `json:"name"`
	Type          string  `json:"type"`
	VolumePercent *int    `json:"volume_percent"`
}

// PlaybackState is GET /me/player.
type PlaybackState struct {
	Device               *Device  `json:"device"`
	ShuffleState         bool     `json:"shuffle_state"`
	RepeatState          string   `json:"repeat_state"`
	Timestamp            int64    `json:"timestamp"`
	Context              *Context `json:"context"`
	ProgressMs           *int     `json:"progress_ms"`
	IsPlaying            bool     `json:"is_playing"`
	CurrentlyPlayingType string   `json:"currently_playing_type"`
	// Item is a track or (with additional_types=episode) an episode; the
	// common fields id, name, duration_ms, uri, type are filled for both.
	Item *Track `json:"item"`
	// Raw is the whole answer as Spotify sent it.
	Raw json.RawMessage `json:"-"`
}

// PlaybackState returns the player state; nil when nothing is playing (204).
// Episodes are requested too, so podcasts are not invisible.
func (c *Client) PlaybackState(ctx context.Context, userID string) (*PlaybackState, error) {
	var raw json.RawMessage
	q := url.Values{"additional_types": {"track,episode"}}
	if err := c.Do(ctx, userID, http.MethodGet, "/me/player", q, nil, &raw); err != nil {
		return nil, err
	}
	if len(raw) == 0 {
		return nil, nil
	}
	var s PlaybackState
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, fmt.Errorf("player state: %w", err)
	}
	if s.Item == nil && s.Device == nil {
		return nil, nil
	}
	s.Raw = raw
	return &s, nil
}

// Devices returns the available devices.
func (c *Client) Devices(ctx context.Context, userID string) ([]Device, error) {
	var res struct {
		Devices []Device `json:"devices"`
	}
	return res.Devices, c.Do(ctx, userID, http.MethodGet, "/me/player/devices", nil, nil, &res)
}

func deviceQuery(deviceID string) url.Values {
	if deviceID == "" {
		return nil
	}
	return url.Values{"device_id": {deviceID}}
}

// PlayOptions for Play. Empty = resume.
type PlayOptions struct {
	URIs       []string `json:"uris,omitempty"`        // tracks
	ContextURI string   `json:"context_uri,omitempty"` // album, playlist, artist
	Offset     *struct {
		Position *int   `json:"position,omitempty"`
		URI      string `json:"uri,omitempty"`
	} `json:"offset,omitempty"`
	PositionMs int `json:"position_ms,omitempty"`
}

// Play starts or resumes playback.
func (c *Client) Play(ctx context.Context, userID, deviceID string, opts PlayOptions) error {
	var body any
	if len(opts.URIs) > 0 || opts.ContextURI != "" || opts.Offset != nil || opts.PositionMs > 0 {
		body = opts
	}
	return c.Do(ctx, userID, http.MethodPut, "/me/player/play", deviceQuery(deviceID), body, nil)
}

// Pause pauses playback.
func (c *Client) Pause(ctx context.Context, userID, deviceID string) error {
	return c.Do(ctx, userID, http.MethodPut, "/me/player/pause", deviceQuery(deviceID), nil, nil)
}

// Next skips to the next track.
func (c *Client) Next(ctx context.Context, userID, deviceID string) error {
	return c.Do(ctx, userID, http.MethodPost, "/me/player/next", deviceQuery(deviceID), nil, nil)
}

// Previous goes to the previous track.
func (c *Client) Previous(ctx context.Context, userID, deviceID string) error {
	return c.Do(ctx, userID, http.MethodPost, "/me/player/previous", deviceQuery(deviceID), nil, nil)
}

// Queue adds a track or episode URI to the queue.
func (c *Client) Queue(ctx context.Context, userID, uri, deviceID string) error {
	q := url.Values{"uri": {uri}}
	if deviceID != "" {
		q.Set("device_id", deviceID)
	}
	return c.Do(ctx, userID, http.MethodPost, "/me/player/queue", q, nil, nil)
}

// SearchResult of GET /search.
type SearchResult struct {
	Tracks    *Paging[Track]           `json:"tracks,omitempty"`
	Artists   *Paging[Artist]          `json:"artists,omitempty"`
	Albums    *Paging[SimpleAlbum]     `json:"albums,omitempty"`
	Playlists *Paging[*SimplePlaylist] `json:"playlists,omitempty"`
}

// Paging is a Spotify paging object.
type Paging[T any] struct {
	Items  []T     `json:"items"`
	Total  int     `json:"total"`
	Limit  int     `json:"limit"`
	Offset int     `json:"offset"`
	Next   *string `json:"next"`
}

// Search searches the catalog. types: track, artist, album, playlist.
// limit is capped at 10 by Spotify; offset up to 1000.
func (c *Client) Search(ctx context.Context, userID, query string, types []string, limit, offset int) (*SearchResult, error) {
	if limit <= 0 || limit > 10 {
		limit = 10
	}
	q := url.Values{"q": {query}, "type": {strings.Join(types, ",")}, "limit": {strconv.Itoa(limit)}, "offset": {strconv.Itoa(offset)}}
	var res SearchResult
	return &res, c.Do(ctx, userID, http.MethodGet, "/search", q, nil, &res)
}

// SimplePlaylist is an entry of GET /me/playlists.
type SimplePlaylist struct {
	ID            string  `json:"id"`
	Name          string  `json:"name"`
	Description   string  `json:"description"`
	Public        *bool   `json:"public"`
	Collaborative bool    `json:"collaborative"`
	SnapshotID    string  `json:"snapshot_id"`
	Images        []Image `json:"images"`
	URI           string  `json:"uri"`
	Owner         struct {
		ID          string `json:"id"`
		DisplayName string `json:"display_name"`
	} `json:"owner"`
	// "tracks" was renamed to "items" (only total/href here).
	Items *struct {
		Total int `json:"total"`
	} `json:"items,omitempty"`
	Tracks *struct {
		Total int `json:"total"`
	} `json:"tracks,omitempty"`
	ExternalURLs map[string]string `json:"external_urls"`
}

// TotalItems returns the number of items (new and old field name).
func (p *SimplePlaylist) TotalItems() int {
	if p.Items != nil {
		return p.Items.Total
	}
	if p.Tracks != nil {
		return p.Tracks.Total
	}
	return 0
}

// MyPlaylists returns all playlists of the user (owned and followed).
func (c *Client) MyPlaylists(ctx context.Context, userID string) ([]SimplePlaylist, error) {
	var all []SimplePlaylist
	for offset := 0; offset < 5000; offset += 50 {
		var page Paging[*SimplePlaylist]
		q := url.Values{"limit": {"50"}, "offset": {strconv.Itoa(offset)}}
		if err := c.Do(ctx, userID, http.MethodGet, "/me/playlists", q, nil, &page); err != nil {
			return nil, err
		}
		for _, p := range page.Items {
			if p != nil { // Spotify returns null entries for unavailable playlists
				all = append(all, *p)
			}
		}
		if page.Next == nil || len(page.Items) == 0 {
			break
		}
	}
	return all, nil
}

// GetPlaylist returns playlist metadata (without items).
func (c *Client) GetPlaylist(ctx context.Context, userID, playlistID string) (*SimplePlaylist, error) {
	var p SimplePlaylist
	q := url.Values{"fields": {"id,name,description,public,collaborative,snapshot_id,images,uri,owner(id,display_name),external_urls,items(total),tracks(total)"}}
	return &p, c.Do(ctx, userID, http.MethodGet, "/playlists/"+url.PathEscape(playlistID), q, nil, &p)
}

// PlaylistItem is one entry of a playlist.
type PlaylistItem struct {
	AddedAt *time.Time `json:"added_at"`
	AddedBy *struct {
		ID string `json:"id"`
	} `json:"added_by"`
	IsLocal bool `json:"is_local"`
	// "track" was renamed to "item"; both are read.
	Item  *Track `json:"item"`
	Track *Track `json:"track"`
}

// Get returns the track of the entry (nil for removed tracks or episodes).
func (i PlaylistItem) Get() *Track {
	if i.Item != nil {
		return i.Item
	}
	return i.Track
}

// PlaylistItems returns up to max items starting at offset (max <= 0: all).
// market "" returns the tracks as stored (no relinking).
func (c *Client) PlaylistItems(ctx context.Context, userID, playlistID string, offset, max int, market string) ([]PlaylistItem, int, error) {
	var all []PlaylistItem
	total := 0
	for {
		limit := 50
		if max > 0 && max-len(all) < limit {
			limit = max - len(all)
		}
		if limit <= 0 {
			break
		}
		var page Paging[PlaylistItem]
		q := url.Values{"limit": {strconv.Itoa(limit)}, "offset": {strconv.Itoa(offset)}}
		if market != "" {
			q.Set("market", market)
		}
		if err := c.Do(ctx, userID, http.MethodGet, "/playlists/"+url.PathEscape(playlistID)+"/items", q, nil, &page); err != nil {
			return nil, 0, err
		}
		total = page.Total
		all = append(all, page.Items...)
		offset += len(page.Items)
		if page.Next == nil || len(page.Items) == 0 {
			break
		}
	}
	return all, total, nil
}

// CreatePlaylist creates a playlist for the current user.
func (c *Client) CreatePlaylist(ctx context.Context, userID, name, description string, public bool) (*SimplePlaylist, error) {
	body := map[string]any{"name": name, "public": public}
	if description != "" {
		body["description"] = description
	}
	var p SimplePlaylist
	return &p, c.Do(ctx, userID, http.MethodPost, "/me/playlists", nil, body, &p)
}

// UpdatePlaylist changes name, description or visibility (nil = unchanged).
func (c *Client) UpdatePlaylist(ctx context.Context, userID, playlistID string, name, description *string, public *bool) error {
	body := map[string]any{}
	if name != nil {
		body["name"] = *name
	}
	if description != nil {
		body["description"] = *description
	}
	if public != nil {
		body["public"] = *public
	}
	if len(body) == 0 {
		return nil
	}
	return c.Do(ctx, userID, http.MethodPut, "/playlists/"+url.PathEscape(playlistID), nil, body, nil)
}

type snapshot struct {
	SnapshotID string `json:"snapshot_id"`
}

// AddToPlaylist adds track URIs (chunks of 100). position < 0 = append.
func (c *Client) AddToPlaylist(ctx context.Context, userID, playlistID string, uris []string, position int) (string, error) {
	snap := ""
	for start := 0; start < len(uris); start += 100 {
		chunk := uris[start:min(start+100, len(uris))]
		body := map[string]any{"uris": chunk}
		if position >= 0 {
			body["position"] = position + start
		}
		var s snapshot
		if err := c.Do(ctx, userID, http.MethodPost, "/playlists/"+url.PathEscape(playlistID)+"/items", nil, body, &s); err != nil {
			return snap, err
		}
		snap = s.SnapshotID
	}
	return snap, nil
}

// RemoveFromPlaylist removes all occurrences of the URIs (chunks of 100).
func (c *Client) RemoveFromPlaylist(ctx context.Context, userID, playlistID string, uris []string) (string, error) {
	snap := ""
	for start := 0; start < len(uris); start += 100 {
		chunk := uris[start:min(start+100, len(uris))]
		items := make([]map[string]string, len(chunk))
		for i, u := range chunk {
			items[i] = map[string]string{"uri": u}
		}
		var s snapshot
		if err := c.Do(ctx, userID, http.MethodDelete, "/playlists/"+url.PathEscape(playlistID)+"/items", nil, map[string]any{"items": items}, &s); err != nil {
			return snap, err
		}
		snap = s.SnapshotID
	}
	return snap, nil
}

// ReorderPlaylist moves rangeLength items starting at rangeStart before insertBefore.
func (c *Client) ReorderPlaylist(ctx context.Context, userID, playlistID string, rangeStart, insertBefore, rangeLength int) (string, error) {
	if rangeLength <= 0 {
		rangeLength = 1
	}
	var s snapshot
	err := c.Do(ctx, userID, http.MethodPut, "/playlists/"+url.PathEscape(playlistID)+"/items", nil,
		map[string]any{"range_start": rangeStart, "insert_before": insertBefore, "range_length": rangeLength}, &s)
	return s.SnapshotID, err
}

// SavedTrack is an entry of the "Liked Songs" library.
type SavedTrack struct {
	AddedAt time.Time `json:"added_at"`
	Track   Track     `json:"track"`
}

// SavedTracks returns liked songs, newest first. market "" returns the
// tracks as stored (no relinking).
func (c *Client) SavedTracks(ctx context.Context, userID string, offset, limit int, market string) ([]SavedTrack, int, error) {
	if limit <= 0 || limit > 50 {
		limit = 50
	}
	var page Paging[SavedTrack]
	q := url.Values{"limit": {strconv.Itoa(limit)}, "offset": {strconv.Itoa(offset)}}
	if market != "" {
		q.Set("market", market)
	}
	return page.Items, page.Total, c.Do(ctx, userID, http.MethodGet, "/me/tracks", q, nil, &page)
}

// SaveToLibrary saves URIs (tracks, albums, playlists) to the library (chunks of 40).
func (c *Client) SaveToLibrary(ctx context.Context, userID string, uris []string) error {
	return c.libraryWrite(ctx, userID, http.MethodPut, uris)
}

// RemoveFromLibrary removes URIs from the library (chunks of 40).
func (c *Client) RemoveFromLibrary(ctx context.Context, userID string, uris []string) error {
	return c.libraryWrite(ctx, userID, http.MethodDelete, uris)
}

func (c *Client) libraryWrite(ctx context.Context, userID, method string, uris []string) error {
	for start := 0; start < len(uris); start += 40 {
		chunk := uris[start:min(start+40, len(uris))]
		if err := c.Do(ctx, userID, method, "/me/library", url.Values{"uris": {strings.Join(chunk, ",")}}, nil, nil); err != nil {
			return err
		}
	}
	return nil
}

// LibraryContains reports for each URI whether it is in the library.
func (c *Client) LibraryContains(ctx context.Context, userID string, uris []string) ([]bool, error) {
	var out []bool
	for start := 0; start < len(uris); start += 40 {
		chunk := uris[start:min(start+40, len(uris))]
		var res []bool
		if err := c.Do(ctx, userID, http.MethodGet, "/me/library/contains", url.Values{"uris": {strings.Join(chunk, ",")}}, nil, &res); err != nil {
			return nil, err
		}
		out = append(out, res...)
	}
	return out, nil
}

// TrackURI returns "spotify:track:<id>" for an id or keeps a URI.
func TrackURI(idOrURI string) string {
	if strings.HasPrefix(idOrURI, "spotify:") {
		return idOrURI
	}
	if strings.HasPrefix(idOrURI, "https://open.spotify.com/") {
		if u, err := url.Parse(idOrURI); err == nil {
			parts := strings.Split(strings.Trim(u.Path, "/"), "/")
			if len(parts) >= 2 {
				return fmt.Sprintf("spotify:%s:%s", parts[len(parts)-2], parts[len(parts)-1])
			}
		}
	}
	return "spotify:track:" + idOrURI
}

// IDFromURI returns the id of a Spotify URI, URL or id.
func IDFromURI(s string) string {
	if strings.HasPrefix(s, "spotify:") {
		parts := strings.Split(s, ":")
		return parts[len(parts)-1]
	}
	if strings.HasPrefix(s, "https://open.spotify.com/") {
		if u, err := url.Parse(s); err == nil {
			parts := strings.Split(strings.Trim(u.Path, "/"), "/")
			return parts[len(parts)-1]
		}
	}
	return s
}
