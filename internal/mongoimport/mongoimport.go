// Package mongoimport copies the data of a your_spotify MongoDB into
// PostgreSQL. It only reads from Mongo and can run several times: existing
// users, plays and import states are kept, metadata is updated.
package mongoimport

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"

	"yourspotify-extended/internal/db"
)

// OriginalScopes are the Spotify scopes your_spotify requested; migrated
// tokens have exactly these.
const OriginalScopes = "user-read-private user-read-email user-read-recently-played user-modify-playback-state playlist-modify-private playlist-modify-public"

// Result counts what was imported.
type Result struct {
	Artists, Albums, Tracks int
	UsersNew, UsersKept     int
	PlaysRead, PlaysNew     int
	ImportStates            int
}

type image struct {
	URL    string `bson:"url" json:"url"`
	Height *int   `bson:"height" json:"height"`
	Width  *int   `bson:"width" json:"width"`
}

func toImages(in []image) []db.Image {
	out := make([]db.Image, 0, len(in))
	for _, i := range in {
		out = append(out, db.Image{URL: i.URL, Height: i.Height, Width: i.Width})
	}
	return out
}

type mArtist struct {
	ID         string   `bson:"id"`
	Name       string   `bson:"name"`
	Genres     []string `bson:"genres"`
	Images     []image  `bson:"images"`
	Popularity *int     `bson:"popularity"`
	Followers  *struct {
		Total *int `bson:"total"`
	} `bson:"followers"`
	ExternalURLs map[string]string `bson:"external_urls"`
	Href         string            `bson:"href"`
	URI          string            `bson:"uri"`
}

type mAlbum struct {
	ID                   string            `bson:"id"`
	Name                 string            `bson:"name"`
	AlbumType            string            `bson:"album_type"`
	Artists              []string          `bson:"artists"`
	Images               []image           `bson:"images"`
	ReleaseDate          string            `bson:"release_date"`
	ReleaseDatePrecision string            `bson:"release_date_precision"`
	Genres               []string          `bson:"genres"`
	Copyrights           []bson.M          `bson:"copyrights"`
	ExternalIDs          map[string]string `bson:"external_ids"`
	ExternalURLs         map[string]string `bson:"external_urls"`
	Label                *string           `bson:"label"`
	Popularity           *int              `bson:"popularity"`
	TotalTracks          *int              `bson:"total_tracks"`
	Href                 string            `bson:"href"`
	URI                  string            `bson:"uri"`
}

type mTrack struct {
	ID           string            `bson:"id"`
	Name         string            `bson:"name"`
	Album        string            `bson:"album"`
	Artists      []string          `bson:"artists"`
	DurationMs   int               `bson:"duration_ms"`
	DiscNumber   int               `bson:"disc_number"`
	TrackNumber  int               `bson:"track_number"`
	Explicit     bool              `bson:"explicit"`
	Popularity   *int              `bson:"popularity"`
	PreviewURL   *string           `bson:"preview_url"`
	IsLocal      bool              `bson:"is_local"`
	ExternalIDs  map[string]string `bson:"external_ids"`
	ExternalURLs map[string]string `bson:"external_urls"`
	Href         string            `bson:"href"`
	URI          string            `bson:"uri"`
}

type mSettings struct {
	HistoryLine          *bool    `bson:"historyLine"`
	PreferredStatsPeriod string   `bson:"preferredStatsPeriod"`
	NbElements           int      `bson:"nbElements"`
	MetricUsed           string   `bson:"metricUsed"`
	DarkMode             string   `bson:"darkMode"`
	BlacklistedArtists   []string `bson:"blacklistedArtists"`
	Timezone             *string  `bson:"timezone"`
	DateFormat           string   `bson:"dateFormat"`
}

type mUser struct {
	ID              bson.ObjectID `bson:"_id"`
	Username        string        `bson:"username"`
	Admin           bool          `bson:"admin"`
	SpotifyID       string        `bson:"spotifyId"`
	ExpiresIn       *float64      `bson:"expiresIn"`
	AccessToken     *string       `bson:"accessToken"`
	RefreshToken    *string       `bson:"refreshToken"`
	LastTimestamp   *float64      `bson:"lastTimestamp"`
	Settings        mSettings     `bson:"settings"`
	PublicToken     *string       `bson:"publicToken"`
	FirstListenedAt *time.Time    `bson:"firstListenedAt"`
}

type mInfo struct {
	ID              bson.ObjectID `bson:"_id"`
	Owner           bson.ObjectID `bson:"owner"`
	TrackID         string        `bson:"id"`
	AlbumID         string        `bson:"albumId"`
	PrimaryArtistID string        `bson:"primaryArtistId"`
	ArtistIDs       []string      `bson:"artistIds"`
	DurationMs      int           `bson:"durationMs"`
	PlayedAt        time.Time     `bson:"played_at"`
	BlacklistedBy   []string      `bson:"blacklistedBy"`
}

type mImportState struct {
	ID        bson.ObjectID `bson:"_id"`
	Type      string        `bson:"type"`
	Total     int           `bson:"total"`
	Current   int           `bson:"current"`
	User      bson.ObjectID `bson:"user"`
	Status    string        `bson:"status"`
	CreatedAt time.Time     `bson:"createdAt"`
	UpdatedAt time.Time     `bson:"updatedAt"`
}

// Run copies everything from the Mongo database in mongoURI into pool.
func Run(ctx context.Context, mongoURI string, pool *pgxpool.Pool, log *slog.Logger) (*Result, error) {
	dbName := "your_spotify"
	if u, err := url.Parse(mongoURI); err == nil && strings.Trim(u.Path, "/") != "" {
		dbName = strings.Trim(u.Path, "/")
	}
	client, err := mongo.Connect(options.Client().ApplyURI(mongoURI).SetReadPreference(readpref.SecondaryPreferred()))
	if err != nil {
		return nil, fmt.Errorf("connect mongo: %w", err)
	}
	defer client.Disconnect(context.Background()) //nolint:errcheck
	if err := client.Ping(ctx, nil); err != nil {
		return nil, fmt.Errorf("ping mongo: %w", err)
	}
	mdb := client.Database(dbName)
	res := &Result{}

	if res.Artists, err = importArtists(ctx, mdb, pool); err != nil {
		return res, fmt.Errorf("artists: %w", err)
	}
	log.Info("artists imported", "count", res.Artists)
	if res.Albums, err = importAlbums(ctx, mdb, pool); err != nil {
		return res, fmt.Errorf("albums: %w", err)
	}
	log.Info("albums imported", "count", res.Albums)
	if res.Tracks, err = importTracks(ctx, mdb, pool); err != nil {
		return res, fmt.Errorf("tracks: %w", err)
	}
	log.Info("tracks imported", "count", res.Tracks)
	if err := importUsers(ctx, mdb, pool, res); err != nil {
		return res, fmt.Errorf("users: %w", err)
	}
	log.Info("users imported", "new", res.UsersNew, "kept", res.UsersKept)
	if err := importPreferences(ctx, mdb, pool, res.UsersKept == 0); err != nil {
		return res, fmt.Errorf("global preferences: %w", err)
	}
	if err := importPlays(ctx, mdb, pool, res, log); err != nil {
		return res, fmt.Errorf("plays: %w", err)
	}
	log.Info("plays imported", "read", res.PlaysRead, "new", res.PlaysNew)
	if res.ImportStates, err = importStates(ctx, mdb, pool); err != nil {
		return res, fmt.Errorf("import states: %w", err)
	}
	// first_listened_at = earliest play (also covers plays added by the tracker).
	if _, err := pool.Exec(ctx, `UPDATE users u SET first_listened_at = p.first
		FROM (SELECT user_id, min(played_at) AS first FROM plays GROUP BY user_id) p
		WHERE p.user_id = u.id AND (u.first_listened_at IS NULL OR u.first_listened_at > p.first)`); err != nil {
		return res, err
	}
	return res, nil
}

const chunk = 1000

func importArtists(ctx context.Context, mdb *mongo.Database, pool *pgxpool.Pool) (int, error) {
	cur, err := mdb.Collection("artists").Find(ctx, bson.D{})
	if err != nil {
		return 0, err
	}
	defer cur.Close(ctx)
	n := 0
	var buf []db.Artist
	flush := func() error {
		err := db.UpsertArtists(ctx, pool, buf)
		n += len(buf)
		buf = buf[:0]
		return err
	}
	for cur.Next(ctx) {
		var a mArtist
		if err := cur.Decode(&a); err != nil {
			return n, err
		}
		if a.ID == "" {
			continue
		}
		var followers *int
		if a.Followers != nil {
			followers = a.Followers.Total
		}
		buf = append(buf, db.Artist{ID: a.ID, Name: a.Name, Genres: a.Genres, Images: toImages(a.Images),
			Popularity: a.Popularity, Followers: followers, ExternalURLs: a.ExternalURLs, Href: a.Href, URI: a.URI})
		if len(buf) == chunk {
			if err := flush(); err != nil {
				return n, err
			}
		}
	}
	if err := cur.Err(); err != nil {
		return n, err
	}
	return n, flush()
}

func importAlbums(ctx context.Context, mdb *mongo.Database, pool *pgxpool.Pool) (int, error) {
	cur, err := mdb.Collection("albums").Find(ctx, bson.D{})
	if err != nil {
		return 0, err
	}
	defer cur.Close(ctx)
	n := 0
	var buf []db.Album
	flush := func() error {
		err := db.UpsertAlbums(ctx, pool, buf)
		n += len(buf)
		buf = buf[:0]
		return err
	}
	for cur.Next(ctx) {
		var a mAlbum
		if err := cur.Decode(&a); err != nil {
			return n, err
		}
		if a.ID == "" {
			continue
		}
		copyrights := make([]map[string]any, 0, len(a.Copyrights))
		for _, c := range a.Copyrights {
			m := map[string]any{}
			for k, v := range c {
				if k != "_id" {
					m[k] = v
				}
			}
			copyrights = append(copyrights, m)
		}
		cj, _ := json.Marshal(copyrights)
		buf = append(buf, db.Album{ID: a.ID, Name: a.Name, AlbumType: a.AlbumType, ArtistIDs: a.Artists,
			Images: toImages(a.Images), ReleaseDate: a.ReleaseDate, ReleaseDatePrecision: a.ReleaseDatePrecision,
			Genres: a.Genres, Copyrights: cj, ExternalIDs: a.ExternalIDs, ExternalURLs: a.ExternalURLs,
			Label: a.Label, Popularity: a.Popularity, TotalTracks: a.TotalTracks, Href: a.Href, URI: a.URI})
		if len(buf) == chunk {
			if err := flush(); err != nil {
				return n, err
			}
		}
	}
	if err := cur.Err(); err != nil {
		return n, err
	}
	return n, flush()
}

func importTracks(ctx context.Context, mdb *mongo.Database, pool *pgxpool.Pool) (int, error) {
	cur, err := mdb.Collection("tracks").Find(ctx, bson.D{})
	if err != nil {
		return 0, err
	}
	defer cur.Close(ctx)
	n := 0
	var buf []db.Track
	flush := func() error {
		err := db.UpsertTracks(ctx, pool, buf)
		n += len(buf)
		buf = buf[:0]
		return err
	}
	for cur.Next(ctx) {
		var t mTrack
		if err := cur.Decode(&t); err != nil {
			return n, err
		}
		if t.ID == "" {
			continue
		}
		buf = append(buf, db.Track{ID: t.ID, Name: t.Name, AlbumID: t.Album, ArtistIDs: t.Artists,
			DurationMs: t.DurationMs, DiscNumber: t.DiscNumber, TrackNumber: t.TrackNumber, Explicit: t.Explicit,
			Popularity: t.Popularity, PreviewURL: t.PreviewURL, IsLocal: t.IsLocal, ExternalIDs: t.ExternalIDs,
			ExternalURLs: t.ExternalURLs, Href: t.Href, URI: t.URI})
		if len(buf) == chunk {
			if err := flush(); err != nil {
				return n, err
			}
		}
	}
	if err := cur.Err(); err != nil {
		return n, err
	}
	return n, flush()
}

func msTime(v *float64) *time.Time {
	if v == nil || *v <= 0 {
		return nil
	}
	t := time.UnixMilli(int64(*v))
	return &t
}

func str(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// importUsers inserts users that do not exist yet. Existing users keep their
// data (tokens, settings) – they may have logged in to the new app already.
func importUsers(ctx context.Context, mdb *mongo.Database, pool *pgxpool.Pool, res *Result) error {
	cur, err := mdb.Collection("users").Find(ctx, bson.D{}, options.Find().SetSort(bson.D{{Key: "_id", Value: 1}}))
	if err != nil {
		return err
	}
	defer cur.Close(ctx)
	for cur.Next(ctx) {
		var m mUser
		if err := cur.Decode(&m); err != nil {
			return err
		}
		id := m.ID.Hex()
		if _, err := db.GetUser(ctx, pool, id); err == nil {
			res.UsersKept++
			continue
		}
		s := db.DefaultSettings()
		if m.Settings.HistoryLine != nil {
			s.HistoryLine = *m.Settings.HistoryLine
		}
		if m.Settings.PreferredStatsPeriod != "" {
			s.PreferredStatsPeriod = m.Settings.PreferredStatsPeriod
		}
		if m.Settings.NbElements > 0 {
			s.NbElements = m.Settings.NbElements
		}
		if m.Settings.MetricUsed != "" {
			s.MetricUsed = m.Settings.MetricUsed
		}
		if m.Settings.DarkMode != "" {
			s.DarkMode = m.Settings.DarkMode
		}
		if m.Settings.BlacklistedArtists != nil {
			s.BlacklistedArtists = m.Settings.BlacklistedArtists
		}
		if m.Settings.Timezone != nil && *m.Settings.Timezone != "" {
			s.Timezone = m.Settings.Timezone
		}
		if m.Settings.DateFormat != "" {
			s.DateFormat = m.Settings.DateFormat
		}
		u := &db.User{
			ID: id, SpotifyID: m.SpotifyID, Username: m.Username, Admin: m.Admin, Settings: s,
			AccessToken: str(m.AccessToken), RefreshToken: str(m.RefreshToken), TokenExpiresAt: msTime(m.ExpiresIn),
			LastTimestamp: msTime(m.LastTimestamp), FirstListenedAt: m.FirstListenedAt, PublicToken: m.PublicToken,
		}
		if u.RefreshToken != "" {
			u.Scopes = OriginalScopes
		}
		if u.PublicToken != nil && *u.PublicToken == "" {
			u.PublicToken = nil
		}
		if err := db.InsertUser(ctx, pool, u); err != nil {
			return fmt.Errorf("user %s: %w", m.Username, err)
		}
		res.UsersNew++
	}
	return cur.Err()
}

// importPreferences copies allowRegistrations/allowAffinity on the first import.
func importPreferences(ctx context.Context, mdb *mongo.Database, pool *pgxpool.Pool, first bool) error {
	if !first {
		return nil
	}
	var p struct {
		AllowRegistrations *bool `bson:"allowRegistrations"`
		AllowAffinity      *bool `bson:"allowAffinity"`
	}
	err := mdb.Collection("globalpreferences").FindOne(ctx, bson.D{}).Decode(&p)
	if err == mongo.ErrNoDocuments {
		return nil
	}
	if err != nil {
		return err
	}
	cur, err := db.GetGlobalPreferences(ctx, pool)
	if err != nil {
		return err
	}
	if p.AllowRegistrations != nil {
		cur.AllowRegistrations = *p.AllowRegistrations
	}
	if p.AllowAffinity != nil {
		cur.AllowAffinity = *p.AllowAffinity
	}
	return db.SaveGlobalPreferences(ctx, pool, cur)
}

func importPlays(ctx context.Context, mdb *mongo.Database, pool *pgxpool.Pool, res *Result, log *slog.Logger) error {
	users, err := db.ListUsers(ctx, pool)
	if err != nil {
		return err
	}
	known := map[string]bool{}
	for _, u := range users {
		known[u.ID] = true
	}
	cur, err := mdb.Collection("infos").Find(ctx, bson.D{}, options.Find().SetBatchSize(5000))
	if err != nil {
		return err
	}
	defer cur.Close(ctx)
	var buf []db.Play
	flush := func() error {
		n, err := db.InsertPlays(ctx, pool, buf)
		res.PlaysNew += n
		buf = buf[:0]
		return err
	}
	for cur.Next(ctx) {
		var m mInfo
		if err := cur.Decode(&m); err != nil {
			return err
		}
		res.PlaysRead++
		owner := m.Owner.Hex()
		if !known[owner] || m.TrackID == "" {
			continue
		}
		mid := m.ID.Hex()
		buf = append(buf, db.Play{
			UserID: owner, TrackID: m.TrackID, AlbumID: m.AlbumID, PrimaryArtistID: m.PrimaryArtistID,
			ArtistIDs: m.ArtistIDs, PlayedAt: m.PlayedAt, DurationMs: m.DurationMs,
			Blacklisted: len(m.BlacklistedBy) > 0, Source: "mongo", MongoID: &mid,
		})
		if len(buf) == 5000 {
			if err := flush(); err != nil {
				return err
			}
			log.Info("plays progress", "read", res.PlaysRead, "new", res.PlaysNew)
		}
	}
	if err := cur.Err(); err != nil {
		return err
	}
	return flush()
}

func importStates(ctx context.Context, mdb *mongo.Database, pool *pgxpool.Pool) (int, error) {
	cur, err := mdb.Collection("importerstates").Find(ctx, bson.D{})
	if err != nil {
		return 0, err
	}
	defer cur.Close(ctx)
	n := 0
	for cur.Next(ctx) {
		var m mImportState
		if err := cur.Decode(&m); err != nil {
			return n, err
		}
		status := m.Status
		if status == "progress" {
			status = "failure"
		}
		tag, err := pool.Exec(ctx, `INSERT INTO import_states (id, user_id, type, status, total, current, created_at, updated_at)
			SELECT $1, $2, $3, $4, $5, $6, $7, $8 WHERE EXISTS (SELECT 1 FROM users WHERE id = $2)
			ON CONFLICT (id) DO NOTHING`,
			m.ID.Hex(), m.User.Hex(), m.Type, status, m.Total, m.Current, m.CreatedAt, m.UpdatedAt)
		if err != nil {
			return n, err
		}
		n += int(tag.RowsAffected())
	}
	return n, cur.Err()
}
