package stats

import (
	"context"
	"encoding/json"
	"time"

	"yourspotify-extended/internal/db"
)

// Rediscover returns tracks with at least minPlays plays but none since
// notSince, sorted by plays. Items have the shape of top/songs (Best) plus
// firstPlayedAt and lastPlayedAt.
func (s *Service) Rediscover(ctx context.Context, u *db.User, notSince time.Time, minPlays, nb, offset int) (json.RawMessage, error) {
	return s.jsonRows(ctx, `WITH g AS (
			SELECT track_id, count(*) AS cnt, sum(duration_ms) AS dur, min(played_at) AS first, max(played_at) AS last,
				(array_agg(album_id ORDER BY played_at DESC, id DESC))[1] AS album_id,
				(array_agg(primary_artist_id ORDER BY played_at DESC, id DESC))[1] AS primary_artist_id
			FROM plays WHERE user_id = $1 AND NOT blacklisted
			GROUP BY track_id HAVING count(*) >= $2::int AND max(played_at) < $3::timestamptz
			ORDER BY cnt DESC, last DESC, track_id COLLATE "C" OFFSET $4::int LIMIT $5::int)
		SELECT jsonb_build_object('_id', g.track_id, 'count', g.cnt, 'duration_ms', g.dur,
			'trackId', g.track_id, 'albumId', g.album_id, 'primaryArtistId', g.primary_artist_id,
			'trackIds', jsonb_build_array(g.track_id), 'differents', 1,
			'total_count', g.cnt, 'total_duration_ms', g.dur,
			'firstPlayedAt', `+isoTime("g.first")+`, 'lastPlayedAt', `+isoTime("g.last")+`,
			'track', ys_light_track_json(t), 'album', ys_light_album_json(al), 'artist', ys_light_artist_json(ar))
		FROM g JOIN tracks t ON t.id = g.track_id
		JOIN albums al ON al.id = g.album_id
		JOIN artists ar ON ar.id = g.primary_artist_id
		ORDER BY g.cnt DESC, g.last DESC, g.track_id COLLATE "C"`,
		u.ID, minPlays, notSince, offset, nb)
}

// CalendarDay is a day with plays (date in the user's timezone).
type CalendarDay struct {
	Date       string `json:"date"`
	Count      int    `json:"count"`
	DurationMs int64  `json:"durationMs"`
}

// Streak is a run of consecutive days with plays.
type Streak struct {
	Start string `json:"start"`
	End   string `json:"end"`
	Days  int    `json:"days"`
}

// Calendar is the answer of GET /api/calendar.
type Calendar struct {
	Year     int           `json:"year"`
	Timezone string        `json:"timezone"`
	Years    []int         `json:"years"`
	Days     []CalendarDay `json:"days"`
	Totals   struct {
		Count      int   `json:"count"`
		DurationMs int64 `json:"durationMs"`
		ActiveDays int   `json:"activeDays"`
	} `json:"totals"`
	TopDay            *CalendarDay `json:"topDay"`
	LongestStreak     *Streak      `json:"longestStreak"`
	LongestStreakEver *Streak      `json:"longestStreakEver"`
	CurrentStreak     *Streak      `json:"currentStreak"`
}

const dayLayout = "2006-01-02"

// Calendar returns the plays per day of a year (year 0 = current year) and
// streaks. Blacklisted plays do not count.
func (s *Service) Calendar(ctx context.Context, u *db.User, year int, now time.Time) (*Calendar, error) {
	tz := s.tz(u)
	loc, err := time.LoadLocation(tz)
	if err != nil {
		loc = time.UTC
	}
	today := now.In(loc)
	if year == 0 {
		year = today.Year()
	}
	rows, err := s.Pool.Query(ctx, `SELECT to_char(played_at AT TIME ZONE $2, 'YYYY-MM-DD') AS d, count(*), sum(duration_ms)
		FROM plays WHERE user_id = $1 AND NOT blacklisted GROUP BY d ORDER BY d`, u.ID, tz)
	if err != nil {
		return nil, err
	}
	var all []CalendarDay
	for rows.Next() {
		var d CalendarDay
		if err := rows.Scan(&d.Date, &d.Count, &d.DurationMs); err != nil {
			rows.Close()
			return nil, err
		}
		all = append(all, d)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return buildCalendar(all, year, tz, today), nil
}

// buildCalendar computes the answer from all days with plays (ascending).
func buildCalendar(all []CalendarDay, year int, tz string, today time.Time) *Calendar {
	c := &Calendar{Year: year, Timezone: tz, Years: []int{}, Days: []CalendarDay{}}
	var cur, best, bestYear *Streak
	var prev time.Time
	for i := range all {
		d := all[i]
		t, err := time.Parse(dayLayout, d.Date)
		if err != nil {
			continue
		}
		if len(c.Years) == 0 || c.Years[len(c.Years)-1] != t.Year() {
			c.Years = append(c.Years, t.Year())
		}
		if t.Year() == year {
			c.Days = append(c.Days, d)
			c.Totals.Count += d.Count
			c.Totals.DurationMs += d.DurationMs
			c.Totals.ActiveDays++
			if c.TopDay == nil || d.Count > c.TopDay.Count {
				top := d
				c.TopDay = &top
			}
		}
		if cur != nil && t.Equal(prev.AddDate(0, 0, 1)) {
			cur.End, cur.Days = d.Date, cur.Days+1
		} else {
			cur = &Streak{Start: d.Date, End: d.Date, Days: 1}
		}
		prev = t
		if best == nil || cur.Days > best.Days {
			s := *cur
			best = &s
		}
		// streak inside the year (cut at the year start)
		if t.Year() == year {
			start := cur.Start
			days := cur.Days
			if s, _ := time.Parse(dayLayout, start); s.Year() != year {
				start = time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC).Format(dayLayout)
				days = t.YearDay()
			}
			if bestYear == nil || days > bestYear.Days {
				bestYear = &Streak{Start: start, End: d.Date, Days: days}
			}
		}
	}
	c.LongestStreak, c.LongestStreakEver = bestYear, best
	if cur != nil {
		todayDay, _ := time.Parse(dayLayout, today.Format(dayLayout))
		if prev.Equal(todayDay) || prev.Equal(todayDay.AddDate(0, 0, -1)) {
			s := *cur
			c.CurrentStreak = &s
		}
	}
	return c
}
