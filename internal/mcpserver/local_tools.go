package mcpserver

import (
	"context"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"yourspotify-extended/internal/db"
	"yourspotify-extended/internal/spotify"
	"yourspotify-extended/internal/tracker"
)

type localTrackIn struct {
	Track string `json:"track,omitempty" jsonschema:"Spotify track id, URI or open.spotify.com link; omit for the currently playing track"`
}
type contextIn struct {
	Context string `json:"context" jsonschema:"Context name"`
	Track   string `json:"track,omitempty"`
}
type superlikesIn struct {
	periodIn
	Limit int `json:"limit,omitempty" jsonschema:"Maximum results, 1-100 (default 20)"`
}

func (t *tools) registerLocal(s *mcp.Server) {
	addTool(s, t, &mcp.Tool{Name: "superlike_track", Annotations: writeSpotify("Superlike track", false, false), Description: "Add one local superlike. It does not change Spotify. Omit track to use the currently playing song."}, t.superlike)
	addTool(s, t, &mcp.Tool{Name: "remove_superlike", Annotations: writeSpotify("Remove latest superlike", true, false), Description: "Remove the newest local superlike for a track. Omit track to use the currently playing song."}, t.removeSuperlike)
	addTool(s, t, &mcp.Tool{Name: "get_superlikes", Annotations: readLocal("Get superlikes"), Description: "Rank tracks by local superlike count and latest like time. Supports the usual period and limit 1-100, default last30."}, t.getSuperlikes)
	addTool(s, t, &mcp.Tool{Name: "add_track_context", Annotations: writeSpotify("Add track context", false, true), Description: "Assign a track to a local context, creating the context if needed. Omit track to use the currently playing song."}, t.addContext)
	addTool(s, t, &mcp.Tool{Name: "remove_track_context", Annotations: writeSpotify("Remove track context", true, true), Description: "Remove a track from a local context. Omit track to use the currently playing song."}, t.removeContext)
	addTool(s, t, &mcp.Tool{Name: "get_track_contexts", Annotations: readLocal("Get track contexts"), Description: "With track, list its contexts. Without track, list all user contexts with the number of assigned songs."}, t.getContexts)
	addTool(s, t, &mcp.Tool{Name: "get_tracks_by_context", Annotations: readLocal("Get tracks by context"), Description: "List tracks assigned to a context with Spotify URIs. limit 1-100, default 20."}, t.tracksByContext)
}

func (t *tools) resolveLocalTrack(ctx context.Context, c *caller, raw string) (string, error) {
	if strings.TrimSpace(raw) == "" {
		st, err := t.d.Spotify.PlaybackState(ctx, c.user.ID)
		if err != nil {
			return "", err
		}
		if st == nil || st.Item == nil || st.Item.ID == "" {
			return "", userErrorf("nothing is currently playing")
		}
		if st.Item.Type == "episode" || st.CurrentlyPlayingType == "episode" {
			return "", userErrorf("the current item is a podcast episode, not a track")
		}
		// The song may not be in the catalog yet (catalog holds heard songs only).
		_ = tracker.EnsureCatalog(ctx, t.d.Pool, t.d.Spotify, c.user.ID, []spotify.Track{*st.Item})
		return st.Item.ID, nil
	}
	id := spotify.IDFromURI(strings.TrimSpace(raw))
	if !idRe.MatchString(id) {
		return "", userErrorf("track: Spotify track id, URI or URL expected")
	}
	if t.d.Spotify != nil {
		tr, err := t.d.Spotify.GetTrack(ctx, c.user.ID, id)
		if err == nil && tr.ID != "" {
			_ = tracker.EnsureCatalog(ctx, t.d.Pool, t.d.Spotify, c.user.ID, []spotify.Track{*tr})
			return tr.ID, nil
		}
	}
	return id, nil
}
func (t *tools) superlike(ctx context.Context, c *caller, in localTrackIn) (any, error) {
	id, err := t.resolveLocalTrack(ctx, c, in.Track)
	if err != nil {
		return nil, err
	}
	// source: name of the OAuth client (e.g. "Claude", "ChatGPT"), like Wrapped's createdBy
	source := ""
	if t.d.Wrapped != nil {
		source = t.d.Wrapped.ClientName(ctx, c.grantID)
	}
	if source == "" {
		source = "MCP"
	}
	if err = db.AddSuperlike(ctx, t.d.Pool, c.user.ID, id, source); err != nil {
		return nil, err
	}
	return map[string]any{"track_id": id, "ok": true}, nil
}
func (t *tools) removeSuperlike(ctx context.Context, c *caller, in localTrackIn) (any, error) {
	id, err := t.resolveLocalTrack(ctx, c, in.Track)
	if err != nil {
		return nil, err
	}
	ok, err := db.RemoveSuperlike(ctx, t.d.Pool, c.user.ID, id)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, userErrorf("no superlike exists for this track")
	}
	return map[string]any{"track_id": id, "removed": true}, nil
}
func (t *tools) getSuperlikes(ctx context.Context, c *caller, in superlikesIn) (any, error) {
	p, err := c.period(in.periodIn, "last30")
	if err != nil {
		return nil, err
	}
	lim := in.Limit
	if lim == 0 {
		lim = 20
	}
	if lim < 1 || lim > 100 {
		return nil, userErrorf("limit must be between 1 and 100")
	}
	rows, err := db.ListSuperlikes(ctx, t.d.Pool, c.user.ID, p.Start, p.End, lim)
	if err != nil {
		return nil, err
	}
	return map[string]any{"period": c.out(p), "superlikes": rows}, nil
}
func (t *tools) addContext(ctx context.Context, c *caller, in contextIn) (any, error) {
	if strings.TrimSpace(in.Context) == "" {
		return nil, userErrorf("context is required")
	}
	id, err := t.resolveLocalTrack(ctx, c, in.Track)
	if err != nil {
		return nil, err
	}
	cc, err := db.AddTrackContext(ctx, t.d.Pool, c.user.ID, id, in.Context)
	if err != nil {
		return nil, err
	}
	return map[string]any{"track_id": id, "context": cc.Name}, nil
}
func (t *tools) removeContext(ctx context.Context, c *caller, in contextIn) (any, error) {
	if strings.TrimSpace(in.Context) == "" {
		return nil, userErrorf("context is required")
	}
	id, err := t.resolveLocalTrack(ctx, c, in.Track)
	if err != nil {
		return nil, err
	}
	ok, err := db.RemoveTrackContext(ctx, t.d.Pool, c.user.ID, id, in.Context)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, userErrorf("track is not assigned to this context")
	}
	return map[string]any{"track_id": id, "removed": true}, nil
}
func (t *tools) getContexts(ctx context.Context, c *caller, in localTrackIn) (any, error) {
	if strings.TrimSpace(in.Track) != "" {
		id, err := t.resolveLocalTrack(ctx, c, in.Track)
		if err != nil {
			return nil, err
		}
		v, err := db.ListTrackContexts(ctx, t.d.Pool, c.user.ID, id)
		return map[string]any{"track_id": id, "contexts": v}, err
	}
	v, err := db.ListContexts(ctx, t.d.Pool, c.user.ID)
	return map[string]any{"contexts": v}, err
}
func (t *tools) tracksByContext(ctx context.Context, c *caller, in struct {
	Context string `json:"context"`
	Limit   int    `json:"limit,omitempty"`
}) (any, error) {
	lim := in.Limit
	if lim == 0 {
		lim = 20
	}
	if lim < 1 || lim > 100 {
		return nil, userErrorf("limit must be between 1 and 100")
	}
	v, err := db.TracksByContext(ctx, t.d.Pool, c.user.ID, in.Context, lim)
	return map[string]any{"context": in.Context, "tracks": v}, err
}
