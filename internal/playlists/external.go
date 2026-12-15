package playlists

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"yourspotify-extended/internal/db"
)

// Read access for other programs (API keys, /api/ext/v1): the newest backed
// up state of each playlist, without calling Spotify.

// ExtPlaylist is a playlist in GET /api/ext/v1/playlists.
type ExtPlaylist struct {
	Backup
	// LatestVersionID changes whenever the tracks, name or metadata changed
	// (null: no version stored, e.g. a followed playlist).
	LatestVersionID *int64 `json:"latestVersionId"`
}

// ExtPlaylists returns all backed up playlists of the user with the id of
// their newest version.
func (s *Service) ExtPlaylists(ctx context.Context, u *db.User) ([]ExtPlaylist, error) {
	o, err := s.List(ctx, u)
	if err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `SELECT DISTINCT ON (playlist_id) playlist_id, id FROM playlist_versions
		WHERE user_id = $1 ORDER BY playlist_id, taken_at DESC, id DESC`, u.ID)
	if err != nil {
		return nil, err
	}
	latest := map[string]int64{}
	for rows.Next() {
		var pid string
		var vid int64
		if err := rows.Scan(&pid, &vid); err != nil {
			return nil, err
		}
		latest[pid] = vid
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]ExtPlaylist, 0, len(o.Playlists))
	for _, b := range o.Playlists {
		p := ExtPlaylist{Backup: b}
		if v, ok := latest[b.ID]; ok {
			p.LatestVersionID = &v
		}
		out = append(out, p)
	}
	return out, nil
}

// ExtTrack is a track of the newest version of a playlist.
type ExtTrack struct {
	Position int        `json:"position"`
	AddedAt  *time.Time `json:"addedAt"`
	// PlayID: the version of the track playable in the user's country when
	// Spotify relinks it, else "".
	PlayID string `json:"playId,omitempty"`
	TrackRef
}

// ExtPlaylistDetail is the answer of GET /api/ext/v1/playlists/{id}.
type ExtPlaylistDetail struct {
	Playlist  ExtPlaylist `json:"playlist"`
	VersionID int64       `json:"versionId"`
	TakenAt   time.Time   `json:"takenAt"`
	Tracks    []ExtTrack  `json:"tracks"`
}

// ExtPlaylistTracks returns the tracks of the newest version of a playlist.
// ErrNotFound when the playlist has no stored version.
func (s *Service) ExtPlaylistTracks(ctx context.Context, u *db.User, playlistID string) (*ExtPlaylistDetail, error) {
	b, err := s.backup(ctx, u, playlistID)
	if err != nil {
		return nil, err
	}
	v, err := scanVersion(s.pool.QueryRow(ctx, `SELECT `+versionCols+` FROM playlist_versions
		WHERE user_id = $1 AND playlist_id = $2 ORDER BY taken_at DESC, id DESC LIMIT 1`, u.ID, playlistID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(v.items))
	for _, it := range v.items {
		ids = append(ids, it.ID)
	}
	refs, err := s.trackRefs(ctx, ids)
	if err != nil {
		return nil, err
	}
	vid := v.ID
	d := &ExtPlaylistDetail{Playlist: ExtPlaylist{Backup: *b, LatestVersionID: &vid}, VersionID: v.ID, TakenAt: v.TakenAt,
		Tracks: make([]ExtTrack, 0, len(v.items))}
	for i, it := range v.items {
		d.Tracks = append(d.Tracks, ExtTrack{Position: i, AddedAt: it.AddedAt, PlayID: it.PlayID, TrackRef: refOf(refs, it.ID)})
	}
	return d, nil
}
