package db

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Superlike is a track with its number of local superlikes (or, from
// TracksByContext, count 0 and the time it was added to the context).
type Superlike struct {
	TrackID     string    `json:"track_id"`
	Count       int       `json:"count"`
	LastLikedAt time.Time `json:"last_liked_at"`
	Name        string    `json:"name"`
	URI         string    `json:"uri"`
	// Sources: superlikes per source in the period (ranking only).
	Sources []SuperlikeSource `json:"sources,omitempty"`
}

// SuperlikeSource is the number of superlikes from one source ("Web-UI",
// MCP client name, "" = unknown).
type SuperlikeSource struct {
	Source string `json:"source"`
	Count  int    `json:"count"`
}

// TrackContext is a local context (mood, situation). Count is the number of
// assigned songs (0 when listed for one song).
type TrackContext struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// AddSuperlike stores one superlike; source is "Web-UI" or the MCP client name.
func AddSuperlike(ctx context.Context, q Querier, userID, trackID, source string) error {
	_, err := q.Exec(ctx, `INSERT INTO superlikes (user_id, track_id, source) VALUES ($1,$2,$3)`, userID, trackID, source)
	return err
}

func RemoveSuperlike(ctx context.Context, q Querier, userID, trackID string) (bool, error) {
	tag, err := q.Exec(ctx, `DELETE FROM superlikes WHERE ctid=(SELECT ctid FROM superlikes WHERE user_id=$1 AND track_id=$2 ORDER BY created_at DESC LIMIT 1)`, userID, trackID)
	return tag.RowsAffected() > 0, err
}

// CountSuperlikes returns the number of superlikes of one track.
func CountSuperlikes(ctx context.Context, q Querier, userID, trackID string) (int, error) {
	var n int
	err := q.QueryRow(ctx, `SELECT count(*)::int FROM superlikes WHERE user_id=$1 AND track_id=$2`, userID, trackID).Scan(&n)
	return n, err
}

func ListSuperlikes(ctx context.Context, q Querier, userID string, start, end time.Time, limit int) ([]Superlike, error) {
	rows, err := q.Query(ctx, `SELECT s.track_id, count(*)::int, max(s.created_at), coalesce(t.name,''), coalesce(nullif(t.uri,''),'spotify:track:'||s.track_id),
		(SELECT json_agg(json_build_object('source', x.source, 'count', x.n) ORDER BY x.n DESC, x.source)
			FROM (SELECT s2.source, count(*)::int AS n FROM superlikes s2
				WHERE s2.user_id=$1 AND s2.track_id=s.track_id AND s2.created_at >= $2 AND s2.created_at < $3 GROUP BY s2.source) x)
		FROM superlikes s LEFT JOIN tracks t ON t.id=s.track_id WHERE s.user_id=$1 AND s.created_at >= $2 AND s.created_at < $3
		GROUP BY s.track_id,t.name,t.uri ORDER BY count(*) DESC, max(s.created_at) DESC LIMIT $4`, userID, start, end, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Superlike, error) {
		var s Superlike
		err := row.Scan(&s.TrackID, &s.Count, &s.LastLikedAt, &s.Name, &s.URI, &s.Sources)
		return s, err
	})
}

// AddTrackContext assigns a track to a context and creates the context when
// it does not exist yet (names compare without case and outer spaces).
func AddTrackContext(ctx context.Context, q Querier, userID, trackID, name string) (TrackContext, error) {
	name = strings.TrimSpace(name)
	var c TrackContext
	var id int64
	err := q.QueryRow(ctx, `INSERT INTO contexts(user_id,name) VALUES($1,$2) ON CONFLICT(user_id, lower(trim(name))) DO UPDATE SET name=contexts.name RETURNING id,name`, userID, name).Scan(&id, &c.Name)
	if err != nil {
		return c, err
	}
	c.ID = strconv.FormatInt(id, 10)
	_, err = q.Exec(ctx, `INSERT INTO track_contexts(user_id,track_id,context_id) VALUES($1,$2,$3) ON CONFLICT DO NOTHING`, userID, trackID, id)
	return c, err
}

func RemoveTrackContext(ctx context.Context, q Querier, userID, trackID, name string) (bool, error) {
	tag, err := q.Exec(ctx, `DELETE FROM track_contexts tc USING contexts c WHERE tc.context_id=c.id AND tc.user_id=$1 AND tc.track_id=$2 AND lower(trim(c.name))=lower(trim($3))`, userID, trackID, name)
	return tag.RowsAffected() > 0, err
}

func ListTrackContexts(ctx context.Context, q Querier, userID, trackID string) ([]TrackContext, error) {
	rows, err := q.Query(ctx, `SELECT c.id::text,c.name,0 FROM track_contexts tc JOIN contexts c ON c.id=tc.context_id WHERE tc.user_id=$1 AND tc.track_id=$2 ORDER BY c.name`, userID, trackID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (TrackContext, error) {
		var c TrackContext
		err := row.Scan(&c.ID, &c.Name, &c.Count)
		return c, err
	})
}

func ListContexts(ctx context.Context, q Querier, userID string) ([]TrackContext, error) {
	rows, err := q.Query(ctx, `SELECT c.id::text,c.name,count(tc.track_id)::int FROM contexts c LEFT JOIN track_contexts tc ON tc.context_id=c.id AND tc.user_id=$1 WHERE c.user_id=$1 GROUP BY c.id,c.name ORDER BY c.name`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (TrackContext, error) {
		var c TrackContext
		err := row.Scan(&c.ID, &c.Name, &c.Count)
		return c, err
	})
}

func TracksByContext(ctx context.Context, q Querier, userID, name string, limit int) ([]Superlike, error) {
	rows, err := q.Query(ctx, `SELECT tc.track_id,0,max(tc.created_at),coalesce(t.name,''),coalesce(nullif(t.uri,''),'spotify:track:'||tc.track_id) FROM track_contexts tc JOIN contexts c ON c.id=tc.context_id LEFT JOIN tracks t ON t.id=tc.track_id WHERE tc.user_id=$1 AND lower(trim(c.name))=lower(trim($2)) GROUP BY tc.track_id,t.name,t.uri ORDER BY max(tc.created_at) DESC LIMIT $3`, userID, name, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Superlike, error) {
		var s Superlike
		err := row.Scan(&s.TrackID, &s.Count, &s.LastLikedAt, &s.Name, &s.URI)
		return s, err
	})
}
