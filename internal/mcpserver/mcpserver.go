// Package mcpserver provides the MCP tools (stats and Spotify control),
// served with Streamable HTTP under /mcp.
//
// The handler is stateless (no Mcp-Session-Id, no server-side sessions): it
// works behind reverse proxies, with several instances and across restarts.
// Every POST carries the bearer token; the caller is taken from the token
// info of the request (mcp.RequestExtra.TokenInfo.UserID, set by
// oauth.Server.Protect via the go-sdk bearer middleware) and loaded fresh
// from the database on every tool call.
package mcpserver

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"yourspotify-mcp/internal/auth"
	"yourspotify-mcp/internal/config"
	"yourspotify-mcp/internal/db"
	"yourspotify-mcp/internal/metrics"
	"yourspotify-mcp/internal/playlists"
	"yourspotify-mcp/internal/spotify"
	"yourspotify-mcp/internal/stats"
)

// Version is reported in the MCP initialize answer.
const Version = "0.1.0"

const instructions = `Your Spotify: the user's personal Spotify listening history (self-hosted, a rewrite of your_spotify) plus control of the user's Spotify account (playlists, liked songs, playback).

Data:
- A play is stored when a track was played for at least 30 seconds. played_at is the END of the play. Times are shown in the user's timezone (named in each answer).
- Durations are milliseconds (*_ms). "minutes" values are sums of full track lengths, not the exact time listened.
- Plays of artists the user blacklisted are excluded from all statistics.
- Measured skip data (skip_report) exists only since the skip tracker started; for older data only an estimate from plays is available.
- Ids: Spotify ids, URIs (spotify:track:...) and open.spotify.com links are accepted.

Usage:
- Stats periods: period = today|week|month|year|all|last7|last30|last365, or from/to dates (YYYY-MM-DD, inclusive). Default last30.
- Before adding tracks to a playlist, the queue or the library, get real URIs with search (Spotify catalog) or search_my_library / top_tracks (own history). Never guess URIs.
- Ask the user before destructive actions (remove_from_playlist, remove_saved_tracks) and before changing a playlist the user did not name.
- Playback control needs Spotify Premium and an active device (see devices).`

// Deps are the dependencies of the MCP tools.
type Deps struct {
	Cfg     *config.Config
	Pool    *pgxpool.Pool
	Spotify *spotify.Client
	Stats   *stats.Service
	// Playlists: Spotify top list history (created from Pool/Spotify when nil).
	Playlists *playlists.Service
	Log       *slog.Logger
}

type tools struct {
	d Deps
}

// New returns the HTTP handler for /mcp. It expects oauth.Server.Protect in
// front of it (bearer token check).
func New(d Deps) http.Handler {
	srv := NewServer(d)
	return mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return srv }, &mcp.StreamableHTTPOptions{
		Stateless:    true,
		JSONResponse: true,
		// Requests are authenticated with a bearer token. A reverse proxy on
		// the same host (e.g. a tunnel to 127.0.0.1) would otherwise be
		// rejected because the Host header is not a loopback name.
		DisableLocalhostProtection: true,
		Logger:                     d.Log,
	})
}

// NewServer builds the MCP server with all tools.
func NewServer(d Deps) *mcp.Server {
	if d.Stats == nil {
		tz := ""
		if d.Cfg != nil {
			tz = d.Cfg.DefaultTimezone
		}
		d.Stats = stats.New(d.Pool, tz)
	}
	if d.Playlists == nil {
		d.Playlists = playlists.New(d.Pool, d.Spotify, d.Log, time.Hour)
	}
	s := mcp.NewServer(&mcp.Implementation{Name: "yourspotify", Title: "Your Spotify", Version: Version},
		&mcp.ServerOptions{Instructions: instructions})
	t := &tools{d: d}
	t.registerStats(s)
	t.registerSpotify(s)
	return s
}

// caller is the user of a tool call.
type caller struct {
	user *db.User
	tz   string
	loc  *time.Location
}

// caller resolves the user of the request. The token info of the JSON-RPC
// request is reliable for every request; the context identity is only a
// fallback (it is the identity of the HTTP request that created the session).
func (t *tools) caller(ctx context.Context, req *mcp.CallToolRequest) (*caller, error) {
	var u *db.User
	if req != nil && req.Extra != nil && req.Extra.TokenInfo != nil && req.Extra.TokenInfo.UserID != "" {
		var err error
		u, err = db.GetUser(ctx, t.d.Pool, req.Extra.TokenInfo.UserID)
		if errors.Is(err, db.ErrNotFound) {
			return nil, userErrorf("the user of this access token no longer exists")
		}
		if err != nil {
			return nil, err
		}
	} else if id := auth.FromContext(ctx); id != nil && id.User != nil {
		u = id.User
	} else {
		return nil, userErrorf("not authenticated")
	}
	if !u.Admin {
		return nil, userErrorf("only admin users can use the MCP server")
	}
	tz := u.Timezone(t.d.Cfg.DefaultTimezone)
	loc, err := time.LoadLocation(tz)
	if err != nil {
		tz = t.d.Cfg.DefaultTimezone
		if loc, err = time.LoadLocation(tz); err != nil {
			tz, loc = "UTC", time.UTC
		}
	}
	return &caller{user: u, tz: tz, loc: loc}, nil
}

// userError is a tool error whose message is shown to the model as is.
type userError struct{ msg string }

func (e *userError) Error() string { return e.msg }

func userErrorf(format string, args ...any) error {
	return &userError{msg: fmt.Sprintf(format, args...)}
}

// handler is the signature of all tool implementations.
type handler[In any] func(ctx context.Context, c *caller, in In) (any, error)

// addTool registers a tool with metrics, caller resolution and error mapping.
func addTool[In any](s *mcp.Server, t *tools, tool *mcp.Tool, h handler[In]) {
	mcp.AddTool(s, tool, func(ctx context.Context, req *mcp.CallToolRequest, in In) (*mcp.CallToolResult, any, error) {
		start := time.Now()
		out, err := func() (any, error) {
			c, err := t.caller(ctx, req)
			if err != nil {
				return nil, err
			}
			return h(ctx, c, in)
		}()
		result := "ok"
		if err != nil {
			result = "error"
		}
		metrics.MCPToolCalls.WithLabelValues(tool.Name, result).Inc()
		metrics.MCPToolDuration.WithLabelValues(tool.Name).Observe(time.Since(start).Seconds())
		if err != nil {
			return nil, nil, t.toolError(ctx, tool.Name, err)
		}
		return nil, out, nil
	})
}

// toolError turns an error into the message of an IsError tool result.
func (t *tools) toolError(ctx context.Context, tool string, err error) error {
	var ue *userError
	if errors.As(err, &ue) {
		return ue
	}
	base := t.d.Cfg.BaseURL
	if errors.Is(err, spotify.ErrNoToken) || errors.Is(err, spotify.ErrRevoked) {
		return userErrorf("Spotify access is missing or was revoked. Ask the user to log in again with Spotify in the web UI (%s).", base)
	}
	var se *spotify.Error
	if errors.As(err, &se) {
		switch se.Reason {
		case "NO_ACTIVE_DEVICE":
			return userErrorf("No active Spotify device. Ask the user to open Spotify on a device (or pass device_id from the devices tool) and try again.")
		case "PREMIUM_REQUIRED":
			return userErrorf("This action requires Spotify Premium.")
		}
		switch se.Status {
		case http.StatusUnauthorized:
			return userErrorf("Spotify rejected the access token (%s). Ask the user to log in again with Spotify in the web UI (%s).", se.Message, base)
		case http.StatusForbidden:
			return userErrorf("Spotify refused the request (403: %s). The action is not allowed for this user or content, or a permission is missing (then reconnect Spotify in the web UI, %s).", se.Message, base)
		case http.StatusNotFound:
			return userErrorf("Not found on Spotify (404: %s). Check the id/URI. For playback commands this can also mean that no device is active.", se.Message)
		case http.StatusTooManyRequests:
			return userErrorf("Spotify rate limit reached, try again in a few minutes.")
		case http.StatusBadRequest:
			return userErrorf("Spotify rejected the request (400: %s).", se.Message)
		default:
			return userErrorf("Spotify error %d: %s", se.Status, se.Message)
		}
	}
	if ctx.Err() != nil {
		return userErrorf("request canceled")
	}
	t.d.Log.Error("mcp tool failed", "tool", tool, "err", err)
	return userErrorf("internal error in tool %s (see server log)", tool)
}

func boolp(b bool) *bool { return &b }

// Annotation presets.
func readLocal(title string) *mcp.ToolAnnotations {
	return &mcp.ToolAnnotations{Title: title, ReadOnlyHint: true, OpenWorldHint: boolp(false)}
}

func readSpotify(title string) *mcp.ToolAnnotations {
	return &mcp.ToolAnnotations{Title: title, ReadOnlyHint: true, OpenWorldHint: boolp(true)}
}

func writeSpotify(title string, destructive, idempotent bool) *mcp.ToolAnnotations {
	return &mcp.ToolAnnotations{Title: title, DestructiveHint: boolp(destructive), IdempotentHint: idempotent, OpenWorldHint: boolp(true)}
}
