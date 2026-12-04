package mcpserver

import (
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"
)

// periodIn is the common time range input of the stats tools.
type periodIn struct {
	Period string `json:"period,omitempty" jsonschema:"Time range preset: today, week (since Monday 00:00), month (since the 1st), year (since January 1st), all, last7, last30, last365 (rolling days until now). Ignored when from or to is set."`
	From   string `json:"from,omitempty" jsonschema:"Start date YYYY-MM-DD, inclusive, in the user's timezone. Overrides period."`
	To     string `json:"to,omitempty" jsonschema:"End date YYYY-MM-DD, inclusive, in the user's timezone. Overrides period. Default: now."`
}

// period is a resolved time range [Start, End).
type period struct {
	Label string
	Start time.Time
	End   time.Time
	All   bool
}

// periodOut describes the period in answers.
type periodOut struct {
	Label    string `json:"label"`
	From     string `json:"from"`
	To       string `json:"to"`
	Timezone string `json:"timezone"`
}

func (c *caller) out(p period) periodOut {
	o := periodOut{Label: p.Label, To: c.ts(p.End), Timezone: c.tz}
	if p.All {
		o.From = "beginning"
	} else {
		o.From = c.ts(p.Start)
	}
	return o
}

// ts formats a time in the user's timezone.
func (c *caller) ts(t time.Time) string { return t.In(c.loc).Format("2006-01-02 15:04") }

// period resolves the input; def is the preset used when nothing is given.
func (c *caller) period(in periodIn, def string) (period, error) {
	now := time.Now().In(c.loc)
	if in.From != "" || in.To != "" {
		p := period{Label: "custom", Start: time.Unix(0, 0), End: now}
		if in.From != "" {
			d, err := time.ParseInLocation("2006-01-02", in.From, c.loc)
			if err != nil {
				return p, userErrorf("from: date YYYY-MM-DD expected, got %q", in.From)
			}
			p.Start = d
		} else {
			p.All = true
		}
		if in.To != "" {
			d, err := time.ParseInLocation("2006-01-02", in.To, c.loc)
			if err != nil {
				return p, userErrorf("to: date YYYY-MM-DD expected, got %q", in.To)
			}
			p.End = d.AddDate(0, 0, 1)
		}
		if !p.End.After(p.Start) {
			return p, userErrorf("to must not be before from")
		}
		return p, nil
	}
	name := strings.ToLower(strings.TrimSpace(in.Period))
	if name == "" {
		name = def
	}
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, c.loc)
	p := period{Label: name, End: now}
	switch name {
	case "today":
		p.Start = day
	case "week":
		wd := (int(now.Weekday()) + 6) % 7 // Monday = 0
		p.Start = day.AddDate(0, 0, -wd)
	case "month":
		p.Start = time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, c.loc)
	case "year":
		p.Start = time.Date(now.Year(), 1, 1, 0, 0, 0, 0, c.loc)
	case "all":
		p.Start, p.All = time.Unix(0, 0), true
	case "last7":
		p.Start = now.AddDate(0, 0, -7)
	case "last30":
		p.Start = now.AddDate(0, 0, -30)
	case "last365":
		p.Start = now.AddDate(0, 0, -365)
	default:
		return p, userErrorf("period: one of today, week, month, year, all, last7, last30, last365 expected, got %q", in.Period)
	}
	return p, nil
}

// previous returns the period of equal length right before p.
func (p period) previous() period {
	d := p.End.Sub(p.Start)
	return period{Label: "previous", Start: p.Start.Add(-d), End: p.Start}
}

// minutes converts milliseconds to minutes with one decimal.
func minutes(ms int64) float64 { return math.Round(float64(ms)/6000) / 10 }

// pct returns part/total in percent with one decimal (0 when total is 0).
func pct(part, total float64) float64 {
	if total == 0 {
		return 0
	}
	return math.Round(part/total*1000) / 10
}

// change returns the change from prev to cur in percent (nil when prev is 0).
func change(cur, prev float64) *float64 {
	if prev == 0 {
		return nil
	}
	v := math.Round((cur-prev)/prev*1000) / 10
	return &v
}

// clamp returns def for v <= 0 and at most max.
func clamp(v, def, max int) int {
	if v <= 0 {
		return def
	}
	if v > max {
		return max
	}
	return v
}

// duration formats milliseconds as m:ss.
func duration(ms int) string {
	s := ms / 1000
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

var idRe = regexp.MustCompile(`^[A-Za-z0-9]{1,64}$`)

// escapeLike escapes %, _ and \ for LIKE/ILIKE patterns.
func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}
