package stats_test

import (
	"testing"
	"time"
)

func TestRediscover(t *testing.T) {
	s, pool, u := setup(t)
	now := time.Now().UTC()
	old := now.AddDate(0, 0, -200)
	for i := 0; i < 6; i++ {
		play(t, pool, u, "t1", old.Add(time.Duration(i)*time.Hour)) // 6 old plays
	}
	for i := 0; i < 3; i++ {
		play(t, pool, u, "t3", old.Add(time.Duration(10+i)*time.Hour)) // 3 old plays
	}
	for i := 0; i < 8; i++ {
		play(t, pool, u, "t2", old.Add(time.Duration(20+i)*time.Hour))
	}
	play(t, pool, u, "t2", now.AddDate(0, 0, -5)) // t2 played recently → not forgotten

	got := decode(t)(s.Rediscover(ctx, u, now.AddDate(0, 0, -90), 3, 10, 0)).([]any)
	if len(got) != 2 {
		t.Fatalf("want t1, t3; got %v", got)
	}
	first := got[0].(map[string]any)
	if first["_id"] != "t1" || first["count"].(float64) != 6 || first["track"].(map[string]any)["name"] != "Song One" {
		t.Fatalf("first %v", first)
	}
	if first["firstPlayedAt"] == nil || first["lastPlayedAt"] == nil || first["album"] == nil || first["artist"] == nil {
		t.Fatalf("missing fields %v", first)
	}
	if got := decode(t)(s.Rediscover(ctx, u, now.AddDate(0, 0, -90), 5, 10, 0)).([]any); len(got) != 1 {
		t.Fatalf("minPlays 5: %v", got)
	}
	if got := decode(t)(s.Rediscover(ctx, u, now.AddDate(0, 0, -90), 3, 10, 1)).([]any); len(got) != 1 || got[0].(map[string]any)["_id"] != "t3" {
		t.Fatalf("offset: %v", got)
	}
}

func TestCalendar(t *testing.T) {
	s, pool, u := setup(t) // user timezone: default Europe/Paris
	// 2025-12-31 23:30 UTC = 2026-01-01 00:30 Paris
	play(t, pool, u, "t1", utc("2025-12-30T10:00:00Z"))
	play(t, pool, u, "t1", utc("2025-12-31T10:00:00Z"))
	play(t, pool, u, "t2", utc("2025-12-31T23:30:00Z"))
	play(t, pool, u, "t3", utc("2026-01-02T10:00:00Z"))
	play(t, pool, u, "t3", utc("2026-01-02T11:00:00Z"))
	play(t, pool, u, "t4", utc("2026-01-05T10:00:00Z"))
	play(t, pool, u, "t4", utc("2026-01-06T10:00:00Z"))

	c, err := s.Calendar(ctx, u, 2026, utc("2026-01-07T09:00:00Z"))
	if err != nil {
		t.Fatal(err)
	}
	if c.Timezone != "Europe/Paris" || len(c.Years) != 2 || c.Years[0] != 2025 || c.Years[1] != 2026 {
		t.Fatalf("years %v tz %s", c.Years, c.Timezone)
	}
	if len(c.Days) != 4 || c.Days[0].Date != "2026-01-01" || c.Totals.Count != 5 || c.Totals.ActiveDays != 4 {
		t.Fatalf("days %+v totals %+v", c.Days, c.Totals)
	}
	if c.TopDay == nil || c.TopDay.Date != "2026-01-02" || c.TopDay.Count != 2 {
		t.Fatalf("top day %+v", c.TopDay)
	}
	// 2025-12-30 … 2026-01-02 = 4 days in a row (cut to 2 days inside 2026)
	if c.LongestStreakEver == nil || c.LongestStreakEver.Days != 4 || c.LongestStreakEver.Start != "2025-12-30" {
		t.Fatalf("ever %+v", c.LongestStreakEver)
	}
	if c.LongestStreak == nil || c.LongestStreak.Days != 2 || c.LongestStreak.Start != "2026-01-01" {
		t.Fatalf("year %+v", c.LongestStreak)
	}
	// last play yesterday (06.01.) → current streak 05.–06.01.
	if c.CurrentStreak == nil || c.CurrentStreak.Days != 2 || c.CurrentStreak.End != "2026-01-06" {
		t.Fatalf("current %+v", c.CurrentStreak)
	}
	c, _ = s.Calendar(ctx, u, 2026, utc("2026-01-09T09:00:00Z"))
	if c.CurrentStreak != nil {
		t.Fatalf("streak must be broken: %+v", c.CurrentStreak)
	}
	c, _ = s.Calendar(ctx, u, 2024, utc("2026-01-09T09:00:00Z"))
	if len(c.Days) != 0 || c.TopDay != nil || c.LongestStreak != nil {
		t.Fatalf("empty year %+v", c)
	}
}
