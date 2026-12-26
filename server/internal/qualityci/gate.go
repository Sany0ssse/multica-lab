package qualityci

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

const (
	Continue    = "continue"
	Wait        = "wait"
	HumanReview = "human_review"
	WaitTimeout = 30 * time.Minute
)

type Decision struct {
	Report   Report
	Action   string
	Deadline time.Time
}

// Evaluate is called only for a workflow that opted into CI, in the same
// transaction as the proposed completion. The caller owns the workflow and
// persists the first wait's start time across retries, including head changes.
// Pass a zero time until the first Wait.
func Evaluate(ctx context.Context, tx pgx.Tx, workspaceID, issueID pgtype.UUID, startedAt time.Time) (Decision, error) {
	report, err := ReadForReview(ctx, tx, workspaceID, issueID)
	if err != nil {
		return Decision{}, err
	}
	return decide(report, startedAt, time.Now().UTC()), nil
}

func decide(report Report, startedAt, now time.Time) Decision {
	d := Decision{Report: report, Action: HumanReview}
	if !startedAt.IsZero() {
		d.Deadline = startedAt.Add(WaitTimeout)
		if startedAt.After(now) || !now.Before(d.Deadline) {
			return d
		}
	}
	switch report.Status {
	case Unlinked:
		// Once waiting on a PR, losing the link is not evidence of success.
		if startedAt.IsZero() {
			d.Action = Continue
		}
	case Passed:
		d.Action = Continue
	case Stale, Pending:
		d.Action = Wait
		if startedAt.IsZero() {
			d.Deadline = now.Add(WaitTimeout)
		}
	}
	return d
}
