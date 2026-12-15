package db_test

import (
	"context"
	"testing"
	"time"

	"yourspotify-extended/internal/db"
	"yourspotify-extended/internal/db/dbtest"
)

func TestInsertPlaysDedup(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	u := &db.User{ID: db.NewID(), SpotifyID: "s1", Username: "a", Settings: db.DefaultSettings()}
	if err := db.InsertUser(ctx, pool, u); err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	p := db.Play{UserID: u.ID, TrackID: "t1", AlbumID: "a1", PrimaryArtistID: "ar1", ArtistIDs: []string{"ar1", "ar2"}, PlayedAt: at, DurationMs: 1000, Source: "live"}
	n, err := db.InsertPlays(ctx, pool, []db.Play{p, p})
	if err != nil || n != 1 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	var ids []string
	if err := pool.QueryRow(ctx, `SELECT artist_ids FROM plays`).Scan(&ids); err != nil || len(ids) != 2 || ids[1] != "ar2" {
		t.Fatalf("artist_ids=%v err=%v", ids, err)
	}
	near, err := db.HasPlayNear(ctx, pool, u.ID, "t1", at.Add(20*time.Second), 30*time.Second)
	if err != nil || !near {
		t.Fatalf("near=%v err=%v", near, err)
	}
	var week int
	if err := pool.QueryRow(ctx, `SELECT ys_week('2026-01-04 10:00'::timestamp)`).Scan(&week); err != nil || week != 1 {
		t.Fatalf("week=%d err=%v (2026-01-04 is the first Sunday)", week, err)
	}
}
