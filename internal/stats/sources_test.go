package stats_test

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"yourspotify-extended/internal/db"
)

func ctxPlay(t *testing.T, pool *pgxpool.Pool, u *db.User, track string, at time.Time, typ, uri string) {
	t.Helper()
	play(t, pool, u, track, at)
	if typ == "" {
		return
	}
	if _, err := pool.Exec(ctx, `UPDATE plays SET context_type = $3, context_uri = $4 WHERE user_id = $1 AND played_at = $2`,
		u.ID, at, typ, uri); err != nil {
		t.Fatal(err)
	}
}

func ctxEvent(t *testing.T, pool *pgxpool.Pool, u *db.User, track string, at time.Time, uri string, skipped bool) {
	t.Helper()
	if _, err := pool.Exec(ctx, `INSERT INTO playback_events (user_id, track_id, started_at, ended_at, progress_ms, duration_ms,
		skipped, end_reason, context_uri, context_type) VALUES ($1, $2, $3, $3, 1000, 200000, $4, 'track_change', $5, split_part($5, ':', 2))`,
		u.ID, track, at, skipped, uri); err != nil {
		t.Fatal(err)
	}
}

func TestSources(t *testing.T) {
	s, pool, u := setup(t)
	liked := "spotify:user:" + u.SpotifyID + ":collection"
	since := utc("2026-06-01T00:00:00Z")
	if _, err := pool.Exec(ctx, `INSERT INTO recent_plays_raw (user_id, played_at, track_id, item) VALUES ($1, $2, 't1', '{}')`, u.ID, since); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO playlist_backups (user_id, playlist_id, name, image) VALUES ($1, 'mood', 'Mood', 'https://img/mood')`, u.ID); err != nil {
		t.Fatal(err)
	}
	play(t, pool, u, "t1", utc("2026-05-01T10:00:00Z"))                         // before tracking: unknown
	ctxPlay(t, pool, u, "t1", utc("2026-06-02T10:00:00Z"), "collection", liked) // liked
	ctxPlay(t, pool, u, "t2", utc("2026-06-02T10:05:00Z"), "collection", liked) // liked
	ctxPlay(t, pool, u, "t1", utc("2026-07-02T10:00:00Z"), "playlist", "spotify:playlist:mood")
	ctxPlay(t, pool, u, "t3", utc("2026-07-02T11:00:00Z"), "album", "spotify:album:al2")
	play(t, pool, u, "t4", utc("2026-07-03T11:00:00Z")) // player had no context: none
	if _, err := pool.Exec(ctx, `UPDATE plays SET context_type = 'none' WHERE track_id = 't4'`); err != nil {
		t.Fatal(err)
	}

	r, err := s.Sources(ctx, u, time.Unix(0, 0), utc("2027-01-01T00:00:00Z"), "month", 10)
	if err != nil {
		t.Fatal(err)
	}
	if r.Totals.Plays != 6 || r.Totals.Known != 5 || r.Totals.Unknown != 1 {
		t.Fatalf("totals %+v", r.Totals)
	}
	if len(r.ByType) != 4 || r.ByType[0].Type != "collection" || r.ByType[0].Count != 2 {
		t.Fatalf("by type %+v", r.ByType)
	}
	names := map[string]string{}
	for _, x := range r.Sources {
		if x.Name != nil {
			names[x.URI] = *x.Name
		}
	}
	if names["collection"] != "Lieblingssongs" || names["spotify:playlist:mood"] != "Mood" || names["spotify:album:al2"] == "" {
		t.Fatalf("names %v", names)
	}
	if len(r.Timeline) != 2 || r.Timeline[0].Date != "2026-06-01" || r.Timeline[0].Counts["collection"] != 2 || r.Timeline[1].Counts["none"] != 1 {
		t.Fatalf("timeline %+v", r.Timeline)
	}

	// t1: skipped twice in liked songs, completed in the mood playlist
	ctxEvent(t, pool, u, "t1", utc("2026-08-01T10:00:00Z"), liked, true)
	ctxEvent(t, pool, u, "t1", utc("2026-08-02T10:00:00Z"), liked, true)
	ctxEvent(t, pool, u, "t1", utc("2026-08-03T10:00:00Z"), "spotify:playlist:mood", false)
	ts, err := s.TrackSources(ctx, u, "t1")
	if err != nil {
		t.Fatal(err)
	}
	if ts.UnknownPlays != 1 || len(ts.Sources) != 2 {
		t.Fatalf("track sources %+v", ts)
	}
	for _, x := range ts.Sources {
		switch x.URI {
		case "collection": // all liked songs contexts are one source
			if x.Plays != 1 || x.Events != 2 || x.Skips != 2 {
				t.Fatalf("liked %+v", x)
			}
		case "spotify:playlist:mood":
			if x.Plays != 1 || x.Events != 1 || x.Skips != 0 || *x.Name != "Mood" {
				t.Fatalf("mood %+v", x)
			}
		default:
			t.Fatalf("unexpected %+v", x)
		}
	}

	// export: t2 skipped when running in the background, chosen once
	_, err = pool.Exec(ctx, `INSERT INTO streaming_history (user_id, format, ts, ms_played, item_type, track_id, track_name,
			artist_name, reason_start, reason_end, skipped, raw) VALUES
		($1, 'full-privacy', '2024-01-01T10:00:00Z', 5000, 'track', 't2', 'Song Two', 'Alpha', 'trackdone', 'fwdbtn', NULL, '{}'),
		($1, 'full-privacy', '2024-01-02T10:00:00Z', 6000, 'track', 't2', 'Song Two', 'Alpha', 'fwdbtn', 'fwdbtn', true, '{}'),
		($1, 'full-privacy', '2024-01-03T10:00:00Z', 200000, 'track', 't2', 'Song Two', 'Alpha', 'clickrow', 'trackdone', false, '{}'),
		($1, 'full-privacy', '2024-01-04T10:00:00Z', 3000, 'track', 'gone', 'Lost Song', 'Nobody', 'trackdone', 'fwdbtn', true, '{}'),
		($1, 'full-privacy', '2024-01-05T10:00:00Z', 900000, 'episode', NULL, NULL, NULL, 'clickrow', 'endplay', false, '{}')`, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	rep, err := s.SkipReport(ctx, u, time.Unix(0, 0), utc("2027-01-01T00:00:00Z"), 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if rep.HistoryRange == nil || rep.HistoryTotals.Entries != 4 || rep.HistoryTotals.Skips != 3 || len(rep.History) != 2 {
		t.Fatalf("history %+v %+v", rep.HistoryTotals, rep.History)
	}
	h := rep.History[0]
	if h.TrackID != "t2" || h.Skips != 2 || h.PassiveSkips != 2 || h.Chosen != 1 || h.ChosenSkips != 0 || h.Track == nil {
		t.Fatalf("t2 history %+v", h)
	}
	if lost := rep.History[1]; lost.TrackName != "Lost Song" || lost.ArtistName != "Nobody" || string(lost.Track) != "null" && lost.Track != nil {
		t.Fatalf("lost %+v %s", lost, lost.Track)
	}
	if len(rep.Songs) != 1 || len(rep.Songs[0].Sources) != 2 {
		t.Fatalf("skip song sources %+v", rep.Songs)
	}
}

func TestSourcesLikedAliasIsOneSource(t *testing.T) {
	s, pool, u := setup(t)
	ctxPlay(t, pool, u, "t1", utc("2026-06-02T10:00:00Z"), "collection", "spotify:user:"+u.SpotifyID+":collection")
	ctxPlay(t, pool, u, "t2", utc("2026-06-02T11:00:00Z"), "collection", "spotify:playlist:37i9dQZF1Fliked")
	ctxPlay(t, pool, u, "t3", utc("2026-06-02T12:00:00Z"), "playlist", "spotify:playlist:mood")
	r, err := s.Sources(ctx, u, time.Unix(0, 0), utc("2027-01-01T00:00:00Z"), "month", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Sources) != 2 || r.Sources[0].URI != "collection" || r.Sources[0].Count != 2 || *r.Sources[0].Name != "Lieblingssongs" {
		t.Fatalf("sources %+v", r.Sources)
	}
}

func TestSourceDetail(t *testing.T) {
	s, pool, u := setup(t)
	mood := "spotify:playlist:mood"
	if _, err := pool.Exec(ctx, `INSERT INTO playlist_backups (user_id, playlist_id, name, image) VALUES ($1, 'mood', 'Mood', 'https://img/mood')`, u.ID); err != nil {
		t.Fatal(err)
	}
	ctxPlay(t, pool, u, "t1", utc("2026-06-02T10:00:00Z"), "playlist", mood)
	ctxPlay(t, pool, u, "t1", utc("2026-07-02T10:00:00Z"), "playlist", mood)
	ctxPlay(t, pool, u, "t2", utc("2026-07-02T11:00:00Z"), "playlist", mood)
	ctxPlay(t, pool, u, "t3", utc("2026-07-02T12:00:00Z"), "collection", "spotify:user:"+u.SpotifyID+":collection") // other source
	ctxEvent(t, pool, u, "t2", utc("2026-07-03T10:00:00Z"), mood, true)
	ctxEvent(t, pool, u, "t2", utc("2026-07-03T11:00:00Z"), mood, true)
	ctxEvent(t, pool, u, "t3", utc("2026-07-03T12:00:00Z"), mood, false) // only in the skip tracker from here

	d, err := s.SourceDetail(ctx, u, mood, time.Unix(0, 0), utc("2027-01-01T00:00:00Z"), "month", 10)
	if err != nil {
		t.Fatal(err)
	}
	x := d.Source
	if x.Type != "playlist" || x.Name == nil || *x.Name != "Mood" || x.Count != 3 || x.Events != 3 || x.Skips != 2 || x.Share != 0.75 {
		t.Fatalf("source %+v", x)
	}
	if d.Tracks != 2 || len(d.Timeline) != 2 || d.Timeline[1].Count != 2 || len(d.Hours) != 24 {
		t.Fatalf("detail %+v", d)
	}
	if len(d.Songs) != 3 || d.Songs[0].TrackID != "t1" || d.Songs[0].Plays != 2 || d.Songs[2].TrackID != "t3" || d.Songs[2].Plays != 0 {
		t.Fatalf("songs %+v", d.Songs)
	}
	if len(d.MostSkipped) != 1 || d.MostSkipped[0].TrackID != "t2" || d.MostSkipped[0].Skips != 2 {
		t.Fatalf("most skipped %+v", d.MostSkipped)
	}
	if len(d.Artists) == 0 {
		t.Fatal("artists missing")
	}
	liked, err := s.SourceDetail(ctx, u, "collection", time.Unix(0, 0), utc("2027-01-01T00:00:00Z"), "month", 10)
	if err != nil || liked.Source.Count != 1 || *liked.Source.Name != "Lieblingssongs" {
		t.Fatalf("liked %+v %v", liked, err)
	}
}
