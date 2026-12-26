// Package qualityci evaluates the server's GitHub snapshots for opt-in
// issue completion checks. It never schedules work or contacts GitHub.
package qualityci

import (
	"strings"
	"time"

	"github.com/multica-ai/multica/server/internal/integrations/ghsnapshot"
)

const (
	Unlinked = "unlinked"
	Pending  = "pending"
	Passed   = "passed"
	Failed   = "failed"
	Stale    = "stale"
)

type Report struct {
	Status string `json:"status"`
	Pulls  []Pull `json:"pulls"`
}

type Pull struct {
	Number int32   `json:"number"`
	Repo   string  `json:"repo"`
	Head   string  `json:"head"`
	Status string  `json:"status"`
	Checks []Check `json:"checks"`
}

type Check struct {
	Name   string `json:"name"`
	Status string `json:"status"`
}

type snapshot struct {
	head, rollup string
	fetched      time.Time
	connected    bool
}

func (s snapshot) current(head string, now time.Time) bool {
	return s.connected && strings.TrimSpace(head) != "" && head == s.head &&
		!s.fetched.IsZero() && !s.fetched.After(now) &&
		now.Sub(s.fetched) <= ghsnapshot.StaleThreshold
}

// CheckRun and StatusContext records have the same normalized lifecycle.
func checkStatus(status, conclusion string) string {
	switch status {
	case "queued", "in_progress":
		return Pending
	case "completed":
		switch conclusion {
		case "success":
			return Passed
		case "skipped", "neutral":
			return conclusion
		case "failure", "cancelled", "timed_out", "action_required", "startup_failure", "stale", "error":
			return Failed
		}
	}
	return Stale
}

// A rollup can be green when every job was skipped. Require at least one
// actual success and no unfinished, failed or unrecognized context.
func verdict(rollup string, checks []Check) string {
	if rollup == "FAILURE" || rollup == "ERROR" {
		return Failed
	}
	waiting := rollup == "PENDING" || rollup == "EXPECTED"
	incomplete := !waiting && rollup != "SUCCESS"
	succeeded := false
	for _, check := range checks {
		if strings.TrimSpace(check.Name) == "" {
			incomplete = true
		}
		switch check.Status {
		case Failed:
			return Failed
		case Passed:
			succeeded = true
		case Pending:
			waiting = true
		case "skipped", "neutral":
		default:
			incomplete = true
		}
	}
	switch {
	case incomplete:
		return Stale
	case waiting:
		return Pending
	case succeeded:
		return Passed
	default:
		return Stale
	}
}

// A failing pull always requires attention, even if a sibling is pending.
func (r *Report) include(status string) {
	switch {
	case r.Status == Failed || status == Failed:
		r.Status = Failed
	case r.Status == Stale || status == Stale:
		r.Status = Stale
	case r.Status == Pending || status == Pending:
		r.Status = Pending
	default:
		r.Status = Passed
	}
}
