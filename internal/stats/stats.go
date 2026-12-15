// Package stats holds all listening statistics queries (SQL on plays),
// shared by the REST API and the MCP tools.
//
// The answers keep the JSON shape of your_spotify (Mongo aggregation
// results, see docs/your_spotify-inventar.md), so most methods return
// json.RawMessage built in SQL with the ys_*_json helper functions.
package stats

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"yourspotify-extended/internal/db"
)

// Service runs the statistics queries.
type Service struct {
	Pool      *pgxpool.Pool
	DefaultTZ string // timezone when the user has none (your_spotify: TIMEZONE env)
}

// New creates the stats service.
func New(pool *pgxpool.Pool, defaultTZ string) *Service {
	return &Service{Pool: pool, DefaultTZ: defaultTZ}
}

// TimeSplit is the bucket size of time series (your_spotify Timesplit).
type TimeSplit string

const (
	SplitAll   TimeSplit = "all"
	SplitHour  TimeSplit = "hour"
	SplitDay   TimeSplit = "day"
	SplitWeek  TimeSplit = "week"
	SplitMonth TimeSplit = "month"
	SplitYear  TimeSplit = "year"
)

// TimeSplits lists the valid values (for validation).
var TimeSplits = []string{"all", "hour", "day", "week", "month", "year"}

// ItemKind selects tracks, albums or artists.
type ItemKind int

const (
	KindTrack ItemKind = iota
	KindAlbum
	KindArtist
)

// playColumn is the plays column of the item (your_spotify ItemType.field).
func (k ItemKind) playColumn() string {
	switch k {
	case KindAlbum:
		return "album_id"
	case KindArtist:
		return "primary_artist_id"
	}
	return "track_id"
}

// table and full JSON function of the item (your_spotify ItemType.collection).
func (k ItemKind) table() (table, fullJSON, lightJSON string) {
	switch k {
	case KindAlbum:
		return "albums", "ys_album_json", "ys_light_album_json"
	case KindArtist:
		return "artists", "ys_artist_json", "ys_light_artist_json"
	}
	return "tracks", "ys_track_json", "ys_light_track_json"
}

func (s *Service) tz(u *db.User) string { return u.Timezone(s.DefaultTZ) }

// sumExpr is getTrackSumType: "duration" sums duration_ms, everything else counts.
func sumExpr(u *db.User) string {
	if u.Settings.MetricUsed == "duration" {
		return "duration_ms"
	}
	return "1"
}

// sortByCount is getTrackSortType: "number" sorts by count, everything else
// (including unknown values) by duration.
func sortByCount(u *db.User) bool { return u.Settings.MetricUsed == "number" }

// playsCTE selects the plays of a user in a range (basicMatch: not
// blacklisted, both bounds exclusive) plus the date parts in the user's
// timezone (getGroupByDateProjection). Parameters: $1 user id, $2 start,
// $3 end, $4 timezone.
const playsCTE = `p AS (
	SELECT pl.*, extract(year FROM l.t)::int AS year, extract(month FROM l.t)::int AS month,
		extract(day FROM l.t)::int AS day, extract(hour FROM l.t)::int AS hour, ys_week(l.t) AS week
	FROM plays pl CROSS JOIN LATERAL (SELECT pl.played_at AT TIME ZONE $4::text AS t) l
	WHERE pl.user_id = $1 AND NOT pl.blacklisted AND pl.played_at > $2 AND pl.played_at < $3)`

// splitCols returns the date columns of a bucket (getGroupingByTimeSplit).
func splitCols(ts TimeSplit) []string {
	switch ts {
	case SplitAll:
		return nil
	case SplitYear:
		return []string{"year"}
	case SplitWeek:
		return []string{"year", "week"}
	case SplitMonth:
		return []string{"year", "month"}
	case SplitHour:
		return []string{"year", "month", "day", "hour"}
	}
	return []string{"year", "month", "day"}
}

// bucket holds the SQL pieces of a time split.
type bucket struct {
	cols []string
}

func newBucket(ts TimeSplit) bucket { return bucket{cols: splitCols(ts)} }

// id is the bucket _id: null for "all", else {year, ...} (prefix = table alias).
func (b bucket) id(prefix string) string {
	if len(b.cols) == 0 {
		return "'null'::jsonb"
	}
	parts := make([]string, len(b.cols))
	for i, c := range b.cols {
		parts[i] = fmt.Sprintf("'%s', %s%s", c, prefix, c)
	}
	return "jsonb_build_object(" + strings.Join(parts, ", ") + ")"
}

// list returns "c1, c2" with prefix, plus a trailing ", " when trailing is set
// and the list is not empty.
func (b bucket) list(prefix string, trailing bool) string {
	if len(b.cols) == 0 {
		return ""
	}
	parts := make([]string, len(b.cols))
	for i, c := range b.cols {
		parts[i] = prefix + c
	}
	out := strings.Join(parts, ", ")
	if trailing {
		out += ", "
	}
	return out
}

func (b bucket) groupBy(prefix string) string {
	if len(b.cols) == 0 {
		return ""
	}
	return "GROUP BY " + b.list(prefix, false)
}

func (b bucket) orderBy(prefix string) string {
	if len(b.cols) == 0 {
		return ""
	}
	return "ORDER BY " + b.list(prefix, false)
}

func (b bucket) partitionBy(prefix string) string {
	if len(b.cols) == 0 {
		return ""
	}
	return "PARTITION BY " + b.list(prefix, false)
}

// isoTime formats a timestamptz like JavaScript's Date.toJSON().
func isoTime(expr string) string {
	return fmt.Sprintf(`to_char(%s AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.MS"Z"')`, expr)
}

// infoJSON builds a your_spotify "infos" document from a plays row (alias a).
// _id is the Mongo id for migrated plays, else the play id.
func infoJSON(a string) string {
	return fmt.Sprintf(`(jsonb_build_object('_id', coalesce(%[1]s.mongo_id, %[1]s.id::text), 'owner', %[1]s.user_id,
		'id', %[1]s.track_id, 'albumId', %[1]s.album_id, 'primaryArtistId', %[1]s.primary_artist_id,
		'artistIds', to_jsonb(%[1]s.artist_ids), 'durationMs', %[1]s.duration_ms, 'played_at', %[2]s)
		|| CASE WHEN %[1]s.blacklisted THEN '{"blacklistedBy": ["artist"]}'::jsonb ELSE '{}'::jsonb END)`,
		a, isoTime(a+".played_at"))
}

// jsonRows runs a query that returns one jsonb column and joins the rows
// into a JSON array (in query order).
func (s *Service) jsonRows(ctx context.Context, sql string, args ...any) (json.RawMessage, error) {
	rows, err := s.Pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	buf := []byte{'['}
	first := true
	for rows.Next() {
		var row json.RawMessage
		if err := rows.Scan(&row); err != nil {
			return nil, err
		}
		if !first {
			buf = append(buf, ',')
		}
		first = false
		buf = append(buf, row...)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return append(buf, ']'), nil
}

// jsonValue runs a query that returns one jsonb value (nil when no row or NULL).
func (s *Service) jsonValue(ctx context.Context, sql string, args ...any) (json.RawMessage, error) {
	var out json.RawMessage
	rows, err := s.Pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	if rows.Next() {
		if err := rows.Scan(&out); err != nil {
			return nil, err
		}
	}
	return out, rows.Err()
}

// rangeArgs are the parameters of playsCTE.
func (s *Service) rangeArgs(u *db.User, start, end time.Time) []any {
	return []any{u.ID, start, end, s.tz(u)}
}
