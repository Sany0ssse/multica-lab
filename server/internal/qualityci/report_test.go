package qualityci

import (
	"testing"
	"time"

	"github.com/multica-ai/multica/server/internal/integrations/ghsnapshot"
)

func TestHeadEvidence(t *testing.T) {
	now := time.Now()
	for _, tt := range []struct {
		name string
		s    snapshot
		want bool
	}{
		{"fresh", snapshot{head: "a", connected: true, fetched: now}, true},
		{"last valid instant", snapshot{head: "a", connected: true, fetched: now.Add(-ghsnapshot.StaleThreshold)}, true},
		{"too old", snapshot{head: "a", connected: true, fetched: now.Add(-ghsnapshot.StaleThreshold - time.Second)}, false},
		{"previous commit", snapshot{head: "b", connected: true, fetched: now}, false},
		{"future snapshot", snapshot{head: "a", connected: true, fetched: now.Add(time.Second)}, false},
		{"missing snapshot", snapshot{head: "a", connected: true}, false},
		{"disconnected", snapshot{head: "a", fetched: now}, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.s.current("a", now); got != tt.want {
				t.Fatalf("current = %t, want %t", got, tt.want)
			}
		})
	}
}

func TestCheckVerdict(t *testing.T) {
	for _, tt := range []struct {
		name, rollup, want string
		checks             []Check
	}{
		{"no jobs", "SUCCESS", Stale, nil},
		{"no rollup", "", Stale, []Check{{"test", Passed}}},
		{"ambiguous context", "SUCCESS", Stale, []Check{{"test", Passed}, {"lint", Stale}}},
		{"no effective success", "SUCCESS", Stale, []Check{{"test", "skipped"}, {"lint", "neutral"}}},
		{"conditional job", "SUCCESS", Passed, []Check{{"test", "skipped"}, {"lint", Passed}}},
		{"queued", "SUCCESS", Pending, []Check{{"test", Pending}, {"lint", Passed}}},
		{"waiting rollup", "EXPECTED", Pending, nil},
		{"failed rollup", "ERROR", Failed, []Check{{"test", Passed}}},
		{"failed context", "PENDING", Failed, []Check{{"test", Pending}, {"test", Failed}}},
		{"missing name", "SUCCESS", Stale, []Check{{" ", Passed}}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := verdict(tt.rollup, tt.checks); got != tt.want {
				t.Fatalf("verdict = %q, want %q", got, tt.want)
			}
		})
	}
	for _, conclusion := range []string{"failure", "cancelled", "timed_out", "action_required", "startup_failure", "stale", "error"} {
		if got := checkStatus("completed", conclusion); got != Failed {
			t.Errorf("%s = %s, want failed", conclusion, got)
		}
	}
	for _, invalid := range []string{"", "unknown"} {
		if checkStatus("completed", invalid) != Stale || checkStatus(invalid, "success") != Stale {
			t.Errorf("unrecognized check %q should be stale", invalid)
		}
	}
}

func TestBoundedWait(t *testing.T) {
	now := time.Now()
	start := now.Add(-time.Minute)
	for _, tt := range []struct {
		status, action string
		start          time.Time
	}{
		{Unlinked, Continue, time.Time{}},
		{Passed, Continue, start},
		{Failed, HumanReview, start},
		{Pending, Wait, start},
		{Stale, Wait, start},
		{Unlinked, HumanReview, start},
		{Pending, HumanReview, now.Add(-WaitTimeout)},
		{Passed, HumanReview, now.Add(-WaitTimeout - time.Second)},
		{Stale, HumanReview, now.Add(time.Minute)},
		{"unknown", HumanReview, start},
	} {
		if got := decide(Report{Status: tt.status}, tt.start, now); got.Action != tt.action {
			t.Errorf("%s since %s: got %s, want %s", tt.status, tt.start, got.Action, tt.action)
		}
	}
	first := decide(Report{Status: Pending}, time.Time{}, start)
	retry := decide(Report{Status: Stale}, start, now)
	if !first.Deadline.Equal(start.Add(30*time.Minute)) || !retry.Deadline.Equal(first.Deadline) {
		t.Fatalf("wait was extended: %v then %v", first, retry)
	}
}
