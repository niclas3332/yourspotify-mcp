package stats

import (
	"context"
	"encoding/json"
	"sort"
	"time"
)

// Collaborative modes (your_spotify CollaborativeMode).
const (
	ModeAverage = "average"
	ModeMinima  = "minima"
)

// Collaborative is /spotify/collaborative/top/songs|albums|artists (affinity).
// For every item: <uid> = plays of the user, total_<uid> = all plays of the
// user in the range, percent_<uid> = <uid> / total_<uid>, average_percents
// and minima over the users; sorted by the mode desc (ties by id), first
// limit items. Always counts plays. Albums and artists come from the track
// document (album, first artist) like the original.
//
// Deliberate fix: a user without plays in the range gets percent 0 (the
// original divided by zero and failed).
func (s *Service) Collaborative(ctx context.Context, kind ItemKind, userIDs []string, start, end time.Time, mode string, limit int) (json.RawMessage, error) {
	users := uniqueNonEmpty(userIDs)
	if len(users) == 0 || limit <= 0 {
		return json.RawMessage("[]"), nil
	}
	totals := map[string]int64{}
	rows, err := s.Pool.Query(ctx, `SELECT user_id, count(*) FROM plays
		WHERE user_id = ANY($1) AND NOT blacklisted AND played_at > $2 AND played_at < $3 GROUP BY user_id`,
		users, start, end)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var uid string
		var n int64
		if err := rows.Scan(&uid, &n); err != nil {
			rows.Close()
			return nil, err
		}
		totals[uid] = n
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	itemExpr := "pl.track_id"
	switch kind {
	case KindAlbum:
		itemExpr = "t.album_id"
	case KindArtist:
		itemExpr = "t.artist_ids[1]"
	}
	// Mongo groups after an inner $lookup of the track; a null first artist
	// becomes a null group, which never matches an artist later.
	rows, err = s.Pool.Query(ctx, `SELECT `+itemExpr+`, pl.user_id, count(*) FROM plays pl
		JOIN tracks t ON t.id = pl.track_id
		WHERE pl.user_id = ANY($1) AND NOT pl.blacklisted AND pl.played_at > $2 AND pl.played_at < $3
			AND `+itemExpr+` IS NOT NULL
		GROUP BY 1, 2`, users, start, end)
	if err != nil {
		return nil, err
	}
	type item struct {
		id      string
		counts  map[string]int64
		average float64
		minima  float64
	}
	items := map[string]*item{}
	for rows.Next() {
		var id, uid string
		var n int64
		if err := rows.Scan(&id, &uid, &n); err != nil {
			rows.Close()
			return nil, err
		}
		it := items[id]
		if it == nil {
			it = &item{id: id, counts: map[string]int64{}}
			items[id] = it
		}
		it.counts[uid] = n
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	list := make([]*item, 0, len(items))
	for _, it := range items {
		sum := 0.0
		for i, uid := range users {
			p := percent(it.counts[uid], totals[uid])
			sum += p
			if i == 0 || p < it.minima {
				it.minima = p
			}
		}
		it.average = sum / float64(len(users))
		list = append(list, it)
	}
	sort.Slice(list, func(i, j int) bool {
		a, b := list[i], list[j]
		ka, kb := a.minima, b.minima
		if mode == ModeAverage {
			ka, kb = a.average, b.average
		}
		if ka != kb {
			return ka > kb
		}
		return a.id < b.id
	})
	if len(list) > limit {
		list = list[:limit]
	}
	ids := make([]string, len(list))
	for i, it := range list {
		ids[i] = it.id
	}
	docs, err := s.collaborativeDocs(ctx, kind, ids)
	if err != nil {
		return nil, err
	}

	out := make([]map[string]any, 0, len(list))
	for _, it := range list {
		d, ok := docs[it.id]
		if !ok {
			continue // $unwind drops items without documents
		}
		m := map[string]any{"_id": it.id, "average_percents": it.average, "minima": it.minima}
		for _, uid := range users {
			m[uid] = it.counts[uid]
			m["total_"+uid] = totals[uid]
			m["percent_"+uid] = percent(it.counts[uid], totals[uid])
		}
		for k, v := range d {
			m[k] = v
		}
		out = append(out, m)
	}
	return json.Marshal(out)
}

func percent(n, total int64) float64 {
	if total == 0 {
		return 0
	}
	return float64(n) / float64(total)
}

// collaborativeDocs returns the light documents per item id: songs get
// track, album, artist; albums album + first album artist; artists artist.
func (s *Service) collaborativeDocs(ctx context.Context, kind ItemKind, ids []string) (map[string]map[string]json.RawMessage, error) {
	var sql string
	var keys []string
	switch kind {
	case KindTrack:
		sql = `SELECT t.id, ys_light_track_json(t), ys_light_album_json(al), ys_light_artist_json(ar)
			FROM tracks t JOIN albums al ON al.id = t.album_id JOIN artists ar ON ar.id = t.artist_ids[1]
			WHERE t.id = ANY($1)`
		keys = []string{"track", "album", "artist"}
	case KindAlbum:
		sql = `SELECT al.id, ys_light_album_json(al), ys_light_artist_json(ar)
			FROM albums al JOIN artists ar ON ar.id = al.artist_ids[1] WHERE al.id = ANY($1)`
		keys = []string{"album", "artist"}
	default:
		sql = `SELECT ar.id, ys_light_artist_json(ar) FROM artists ar WHERE ar.id = ANY($1)`
		keys = []string{"artist"}
	}
	rows, err := s.Pool.Query(ctx, sql, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]map[string]json.RawMessage{}
	for rows.Next() {
		var id string
		vals := make([]json.RawMessage, len(keys))
		dest := []any{&id}
		for i := range vals {
			dest = append(dest, &vals[i])
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		m := map[string]json.RawMessage{}
		for i, k := range keys {
			m[k] = vals[i]
		}
		out[id] = m
	}
	return out, rows.Err()
}

func uniqueNonEmpty(ids []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, id := range ids {
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}
