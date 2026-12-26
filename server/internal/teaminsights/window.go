// Package teaminsights reads issue evidence for the team tab of the dashboard.
package teaminsights

import (
	"errors"
	"time"
)

var ErrRange = errors.New("select 1 to 366 calendar days ending no later than today")
var ErrHistory = errors.New("the period exceeds the workspace dashboard history limit")
var ErrSize = errors.New("too many issues or events, select one project or a shorter period")

type Window struct {
	From     string `json:"from"`
	To       string `json:"to"`
	Today    string `json:"today"`
	Previous string `json:"previous"` // empty if a complete comparison is unavailable
	Timezone string `json:"timezone"`
}

// Periods use inclusive dates in the viewer's time zone. Count ISO date labels
// rather than elapsed hours: both daylight-saving boundaries are full days.
func Period(now time.Time, loc *time.Location, from, to string, limit int) (Window, error) {
	today := now.In(loc).Format(time.DateOnly)
	first, e := time.Parse(time.DateOnly, from)
	last, f := time.Parse(time.DateOnly, to)
	if e != nil || f != nil || first.Year() < 2 || last.Before(first) || to > today || first.AddDate(0, 0, 365).Before(last) {
		return Window{}, ErrRange
	}
	days := int(last.Sub(first)/(24*time.Hour)) + 1
	prev := first.AddDate(0, 0, -days).Format(time.DateOnly)
	if limit > 0 {
		floor := now.In(loc).AddDate(0, 0, 1-limit).Format(time.DateOnly)
		if from < floor {
			return Window{}, ErrHistory
		}
		if prev < floor {
			prev = ""
		}
	}
	return Window{From: from, To: to, Today: today, Previous: prev, Timezone: loc.String()}, nil
}
