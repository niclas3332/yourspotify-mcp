package stats_test

import (
	"math"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"yourspotify-extended/internal/db"
)

func event(t *testing.T, pool *pgxpool.Pool, u *db.User, track string, start time.Time, progress, duration int, skipped bool) {
	t.Helper()
	_, err := pool.Exec(ctx, `INSERT INTO playback_events (user_id, track_id, started_at, ended_at, progress_ms,
		duration_ms, skipped, end_reason) VALUES ($1, $2, $3, $4, $5, $6, $7, 'test')`,
		u.ID, track, start, start.Add(time.Duration(progress)*time.Millisecond), progress, duration, skipped)
	if err != nil {
		t.Fatal(err)
	}
}

func TestSkipReportMeasured(t *testing.T) {
	s, pool, u := setup(t)
	at := utc("2026-08-01T10:00:00Z")
	rep, err := s.SkipReport(ctx, u, time.Unix(0, 0), at.Add(time.Hour), 50, 0)
	if err != nil || rep.TrackedSince != nil || len(rep.Songs) != 0 || rep.Totals.Events != 0 {
		t.Fatalf("empty report: %+v %v", rep, err)
	}

	event(t, pool, u, "t1", at, 50000, 200000, true)
	event(t, pool, u, "t1", at.Add(5*time.Minute), 200000, 200000, false)
	event(t, pool, u, "t1", at.Add(10*time.Minute), 30000, 200000, true)
	event(t, pool, u, "t2", at.Add(15*time.Minute), 10000, 100000, true)
	event(t, pool, u, "t3", at.Add(20*time.Minute), 300000, 300000, false)
	event(t, pool, u, "tX", at.Add(25*time.Minute), 1000, 100000, true) // unknown track metadata

	rep, err = s.SkipReport(ctx, u, at.Add(-time.Hour), at.Add(time.Hour), 50, 0)
	if err != nil {
		t.Fatal(err)
	}
	if rep.TrackedSince == nil || !rep.TrackedSince.Equal(at) || rep.Totals.Events != 6 || rep.Totals.Skips != 4 {
		t.Fatalf("totals: %+v since %v", rep.Totals, rep.TrackedSince)
	}
	if len(rep.Songs) != 3 { // t3 has no skip
		t.Fatalf("songs: %+v", rep.Songs)
	}
	t1 := rep.Songs[0]
	if t1.TrackID != "t1" || t1.Plays != 3 || t1.Skips != 2 || t1.SkipRate != 2.0/3 || t1.AvgListenedMs != 280000.0/3 ||
		math.Abs(t1.AvgListenedRatio-(0.25+1+0.15)/3) > 1e-12 || t1.LastSkippedAt == nil || !t1.LastSkippedAt.Equal(at.Add(10*time.Minute+30*time.Second)) ||
		t1.TrackName != "Song One" || t1.ArtistName != "Alpha 100%" || t1.Album == nil {
		t.Fatalf("t1: %+v", t1)
	}
	// t2 and tX: 1 skip each, rate 1; ties by track id.
	if rep.Songs[1].TrackID != "t2" || rep.Songs[2].TrackID != "tX" || rep.Songs[2].Track != nil {
		t.Fatalf("order: %+v", rep.Songs)
	}
	rep, err = s.SkipReport(ctx, u, at.Add(-time.Hour), at.Add(time.Hour), 1, 1)
	if err != nil || len(rep.Songs) != 1 || rep.Songs[0].TrackID != "t2" {
		t.Fatalf("paging: %+v %v", rep, err)
	}
	rep, err = s.SkipReport(ctx, u, at.Add(time.Minute), at.Add(time.Hour), 50, 0)
	if err != nil || rep.Totals.Events != 5 || !rep.TrackedSince.Equal(at) {
		t.Fatalf("range: %+v %v", rep, err)
	}
}

func TestSkipReportEstimated(t *testing.T) {
	s, pool, u := setup(t)
	at := utc("2026-08-01T10:00:00Z")
	// t1 lasts 200 s. played_at is the end of a play.
	play(t, pool, u, "t3", at)                       // first play: no predecessor
	play(t, pool, u, "t1", at.Add(200*time.Second))  // full play
	play(t, pool, u, "t1", at.Add(290*time.Second))  // gap 90 s < 160 s and < 180 s: early end
	play(t, pool, u, "t1", at.Add(460*time.Second))  // gap 170 s: not < 160 s
	play(t, pool, u, "t2", at.Add(530*time.Second))  // t2 lasts 100 s, gap 70 s: < 80 s and < 80 s: early
	play(t, pool, u, "t2", at.Add(1000*time.Second)) // gap 470 s
	play(t, pool, u, "t4", at.Add(1040*time.Second)) // single play, never listed

	rep, err := s.SkipReport(ctx, u, at.Add(-time.Hour), at.Add(time.Hour), 50, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Estimated) != 2 {
		t.Fatalf("estimated: %+v", rep.Estimated)
	}
	e := rep.Estimated[0]
	if e.TrackID != "t2" || e.Plays != 2 || e.EarlyEnds != 1 || e.Rate != 0.5 {
		t.Fatalf("first: %+v", e)
	}
	e = rep.Estimated[1]
	if e.TrackID != "t1" || e.Plays != 3 || e.EarlyEnds != 1 || e.Rate != 1.0/3 || e.ArtistName != "Alpha 100%" {
		t.Fatalf("second: %+v", e)
	}
	// The range starts after the first t1 play; the early end of the second t1
	// play is still found because its predecessor outside the range is used.
	rep, err = s.SkipReport(ctx, u, at.Add(250*time.Second), at.Add(time.Hour), 50, 0)
	if err != nil || len(rep.Estimated) != 2 || rep.Estimated[0].TrackID != "t1" || rep.Estimated[0].Plays != 2 ||
		rep.Estimated[0].EarlyEnds != 1 {
		t.Fatalf("range: %+v %v", rep.Estimated, err)
	}
}
