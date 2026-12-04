package db

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"
)

// Image is a Spotify image.
type Image struct {
	URL    string `json:"url"`
	Height *int   `json:"height"`
	Width  *int   `json:"width"`
}

// Artist row.
type Artist struct {
	ID           string
	Name         string
	Genres       []string
	Images       []Image
	Popularity   *int
	Followers    *int
	ExternalURLs map[string]string
	Href         string
	URI          string
}

// Album row.
type Album struct {
	ID                   string
	Name                 string
	AlbumType            string
	ArtistIDs            []string
	Images               []Image
	ReleaseDate          string
	ReleaseDatePrecision string
	Genres               []string
	Copyrights           json.RawMessage
	ExternalIDs          map[string]string
	ExternalURLs         map[string]string
	Label                *string
	Popularity           *int
	TotalTracks          *int
	Href                 string
	URI                  string
}

// Track row.
type Track struct {
	ID           string
	Name         string
	AlbumID      string
	ArtistIDs    []string
	DurationMs   int
	DiscNumber   int
	TrackNumber  int
	Explicit     bool
	Popularity   *int
	PreviewURL   *string
	IsLocal      bool
	ExternalIDs  map[string]string
	ExternalURLs map[string]string
	Href         string
	URI          string
}

func jsonOr(v any, def string) []byte {
	if v == nil {
		return []byte(def)
	}
	b, err := json.Marshal(v)
	if err != nil || string(b) == "null" {
		return []byte(def)
	}
	return b
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// UpsertArtists inserts or updates artists.
func UpsertArtists(ctx context.Context, q Querier, artists []Artist) error {
	if len(artists) == 0 {
		return nil
	}
	b := &pgx.Batch{}
	for _, a := range artists {
		b.Queue(`INSERT INTO artists (id, name, genres, images, popularity, followers, external_urls, href, uri)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
			ON CONFLICT (id) DO UPDATE SET name = EXCLUDED.name, genres = EXCLUDED.genres,
			images = EXCLUDED.images, popularity = EXCLUDED.popularity, followers = EXCLUDED.followers,
			external_urls = EXCLUDED.external_urls, href = EXCLUDED.href, uri = EXCLUDED.uri`,
			a.ID, a.Name, nonNil(a.Genres), jsonOr(a.Images, "[]"), a.Popularity, a.Followers,
			jsonOr(a.ExternalURLs, "{}"), a.Href, a.URI)
	}
	return sendBatch(ctx, q, b)
}

// UpsertAlbums inserts or updates albums.
func UpsertAlbums(ctx context.Context, q Querier, albums []Album) error {
	if len(albums) == 0 {
		return nil
	}
	b := &pgx.Batch{}
	for _, a := range albums {
		copyrights := []byte(a.Copyrights)
		if len(copyrights) == 0 || string(copyrights) == "null" {
			copyrights = []byte("[]")
		}
		b.Queue(`INSERT INTO albums (id, name, album_type, artist_ids, images, release_date,
			release_date_precision, genres, copyrights, external_ids, external_urls, label, popularity,
			total_tracks, href, uri)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)
			ON CONFLICT (id) DO UPDATE SET name = EXCLUDED.name, album_type = EXCLUDED.album_type,
			artist_ids = EXCLUDED.artist_ids, images = EXCLUDED.images, release_date = EXCLUDED.release_date,
			release_date_precision = EXCLUDED.release_date_precision, genres = EXCLUDED.genres,
			copyrights = EXCLUDED.copyrights, external_ids = EXCLUDED.external_ids,
			external_urls = EXCLUDED.external_urls, label = EXCLUDED.label, popularity = EXCLUDED.popularity,
			total_tracks = EXCLUDED.total_tracks, href = EXCLUDED.href, uri = EXCLUDED.uri`,
			a.ID, a.Name, a.AlbumType, nonNil(a.ArtistIDs), jsonOr(a.Images, "[]"), a.ReleaseDate,
			a.ReleaseDatePrecision, nonNil(a.Genres), copyrights, jsonOr(a.ExternalIDs, "{}"),
			jsonOr(a.ExternalURLs, "{}"), a.Label, a.Popularity, a.TotalTracks, a.Href, a.URI)
	}
	return sendBatch(ctx, q, b)
}

// UpsertTracks inserts or updates tracks.
func UpsertTracks(ctx context.Context, q Querier, tracks []Track) error {
	if len(tracks) == 0 {
		return nil
	}
	b := &pgx.Batch{}
	for _, t := range tracks {
		b.Queue(`INSERT INTO tracks (id, name, album_id, artist_ids, duration_ms, disc_number,
			track_number, explicit, popularity, preview_url, is_local, external_ids, external_urls, href, uri)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
			ON CONFLICT (id) DO UPDATE SET name = EXCLUDED.name, album_id = EXCLUDED.album_id,
			artist_ids = EXCLUDED.artist_ids, duration_ms = EXCLUDED.duration_ms,
			disc_number = EXCLUDED.disc_number, track_number = EXCLUDED.track_number,
			explicit = EXCLUDED.explicit, popularity = EXCLUDED.popularity,
			preview_url = EXCLUDED.preview_url, is_local = EXCLUDED.is_local,
			external_ids = EXCLUDED.external_ids, external_urls = EXCLUDED.external_urls,
			href = EXCLUDED.href, uri = EXCLUDED.uri`,
			t.ID, t.Name, t.AlbumID, nonNil(t.ArtistIDs), t.DurationMs, t.DiscNumber, t.TrackNumber,
			t.Explicit, t.Popularity, t.PreviewURL, t.IsLocal, jsonOr(t.ExternalIDs, "{}"),
			jsonOr(t.ExternalURLs, "{}"), t.Href, t.URI)
	}
	return sendBatch(ctx, q, b)
}

func sendBatch(ctx context.Context, q Querier, b *pgx.Batch) error {
	type batcher interface {
		SendBatch(ctx context.Context, b *pgx.Batch) pgx.BatchResults
	}
	bq, ok := q.(batcher)
	if !ok {
		for _, qq := range b.QueuedQueries {
			if _, err := q.Exec(ctx, qq.SQL, qq.Arguments...); err != nil {
				return err
			}
		}
		return nil
	}
	return bq.SendBatch(ctx, b).Close()
}

// MissingIDs returns the ids that do not exist in table (tracks, albums or artists).
func MissingIDs(ctx context.Context, q Querier, table string, ids []string) ([]string, error) {
	switch table {
	case "tracks", "albums", "artists":
	default:
		panic("MissingIDs: unknown table " + table)
	}
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := q.Query(ctx, `SELECT x FROM unnest($1::text[]) AS x
		WHERE NOT EXISTS (SELECT 1 FROM `+table+` WHERE id = x)`, ids)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// GetTracks returns the tracks with the given ids (unknown ids are skipped).
func GetTracks(ctx context.Context, q Querier, ids []string) (map[string]*Track, error) {
	rows, err := q.Query(ctx, `SELECT id, name, album_id, artist_ids, duration_ms, disc_number,
		track_number, explicit, popularity, preview_url, is_local, uri FROM tracks WHERE id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]*Track{}
	for rows.Next() {
		var t Track
		if err := rows.Scan(&t.ID, &t.Name, &t.AlbumID, &t.ArtistIDs, &t.DurationMs, &t.DiscNumber,
			&t.TrackNumber, &t.Explicit, &t.Popularity, &t.PreviewURL, &t.IsLocal, &t.URI); err != nil {
			return nil, err
		}
		out[t.ID] = &t
	}
	return out, rows.Err()
}

// Play is one listening event.
type Play struct {
	UserID          string
	TrackID         string
	AlbumID         string
	PrimaryArtistID string
	ArtistIDs       []string
	PlayedAt        time.Time
	DurationMs      int
	Blacklisted     bool
	Source          string // live, privacy, full-privacy, mongo
	MongoID         *string
	ContextType     *string // playlist, collection (liked songs), album, artist, ...; nil = unknown
	ContextURI      *string
}

// InsertPlays stores plays; plays that already exist (same user, track and
// time, or same mongo id) are skipped. Returns the number of new rows.
func InsertPlays(ctx context.Context, q Querier, plays []Play) (int, error) {
	if len(plays) == 0 {
		return 0, nil
	}
	n := 0
	for start := 0; start < len(plays); start += 1000 {
		chunk := plays[start:min(start+1000, len(plays))]
		var (
			users, tracks, albums, artists, sources []string
			mongoIDs, ctxTypes, ctxURIs             []*string
			artistIDs                               []string // JSON arrays
			playedAt                                []time.Time
			durations                               []int32
			blacklisted                             []bool
		)
		for _, p := range chunk {
			users = append(users, p.UserID)
			tracks = append(tracks, p.TrackID)
			albums = append(albums, p.AlbumID)
			artists = append(artists, p.PrimaryArtistID)
			a, _ := json.Marshal(nonNil(p.ArtistIDs))
			artistIDs = append(artistIDs, string(a))
			playedAt = append(playedAt, p.PlayedAt)
			durations = append(durations, int32(p.DurationMs))
			blacklisted = append(blacklisted, p.Blacklisted)
			sources = append(sources, p.Source)
			mongoIDs = append(mongoIDs, p.MongoID)
			ctxTypes = append(ctxTypes, p.ContextType)
			ctxURIs = append(ctxURIs, p.ContextURI)
		}
		tag, err := q.Exec(ctx, `INSERT INTO plays (user_id, track_id, album_id, primary_artist_id,
			artist_ids, played_at, duration_ms, blacklisted, source, mongo_id, context_type, context_uri)
			SELECT u, t, al, ar, ARRAY(SELECT jsonb_array_elements_text(ai::jsonb)), pa, d, b, s, m, ct, cu
			FROM unnest($1::text[], $2::text[], $3::text[], $4::text[], $5::text[], $6::timestamptz[],
				$7::int[], $8::bool[], $9::text[], $10::text[], $11::text[], $12::text[])
				AS x(u, t, al, ar, ai, pa, d, b, s, m, ct, cu)
			ON CONFLICT DO NOTHING`,
			users, tracks, albums, artists, artistIDs, playedAt, durations, blacklisted, sources, mongoIDs, ctxTypes, ctxURIs)
		if err != nil {
			return n, err
		}
		n += int(tag.RowsAffected())
	}
	return n, nil
}

// HasPlayNear reports whether the user has a play of the track within
// ±window around t (duplicate check of your_spotify).
func HasPlayNear(ctx context.Context, q Querier, userID, trackID string, t time.Time, window time.Duration) (bool, error) {
	var exists bool
	err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM plays WHERE user_id = $1 AND track_id = $2
		AND played_at BETWEEN $3 AND $4)`, userID, trackID, t.Add(-window), t.Add(window)).Scan(&exists)
	return exists, err
}
