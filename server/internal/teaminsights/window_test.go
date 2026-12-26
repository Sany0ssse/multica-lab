package teaminsights

import (
	"testing"
	"time"
	_ "time/tzdata"
)

func TestPeriod(t *testing.T) {
	loc, err := time.LoadLocation("Europe/Kyiv")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 3, 31, 22, 10, 0, 0, time.UTC)
	for _, tc := range []struct {
		from, to string
		limit    int
		prev     string
		want     error
	}{
		{"2026-03-28", "2026-04-01", 0, "2026-03-23", nil},
		{"2026-03-28", "2026-04-01", 5, "", nil},
		{"2026-03-28", "2026-04-01", 10, "2026-03-23", nil},
		{"2026-03-27", "2026-04-01", 5, "", ErrHistory},
		{"2026-04-01", "2026-04-01", 0, "2026-03-31", nil},
		{"2024-02-29", "2024-02-29", 0, "2024-02-28", nil},
		{"2026-02-29", "2026-03-01", 0, "", ErrRange},
		{"2026-03-14", "2026-03-13", 0, "", ErrRange},
		{"2026-03-14", "2026-04-02", 0, "", ErrRange},
		{"2025-03-31", "2026-04-01", 0, "", ErrRange},
		{"2025-04-01", "2026-04-01", 0, "2024-03-31", nil},
	} {
		got, err := Period(now, loc, tc.from, tc.to, tc.limit)
		if err != tc.want || (err == nil && (got.Today != "2026-04-01" || got.Previous != tc.prev)) {
			t.Errorf("%+v => %+v %v", tc, got, err)
		}
	}
}
