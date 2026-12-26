package qualityci

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

// ReadForReview pins the issue, links, mirrored heads and installations until
// the caller finishes the status write. Native link inserts take KEY SHARE
// on the issue. Both native snapshot writers lock the PR before replacing
// checks. A separate read after locking sees the complete committed batch.
func ReadForReview(ctx context.Context, tx pgx.Tx, workspaceID, issueID pgtype.UUID) (Report, error) {
	// A local sync can hold the PR and then try to link the issue. Avoid
	// waiting in the opposite order. The savepoint lets the outer transaction
	// record a bounded wait even if the snapshot is being rewritten.
	err := pgx.BeginFunc(ctx, tx, func(pin pgx.Tx) error {
		var id pgtype.UUID
		if err := pin.QueryRow(ctx, `
			SELECT id FROM issue WHERE workspace_id=$1 AND id=$2 FOR UPDATE NOWAIT`,
			workspaceID, issueID).Scan(&id); err != nil {
			return err
		}
		_, err := pin.Exec(ctx, `
			SELECT p.id, EXISTS (
				SELECT 1 FROM github_installation g
				WHERE g.workspace_id=p.workspace_id AND g.installation_id=p.installation_id
				FOR SHARE NOWAIT
			)
			FROM issue_pull_request l
			JOIN github_pull_request p ON p.id=l.pull_request_id
			WHERE p.workspace_id=$1 AND l.issue_id=$2
			ORDER BY p.id FOR SHARE OF l,p NOWAIT`, workspaceID, issueID)
		return err
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "55P03" {
			return Report{Status: Stale, Pulls: []Pull{}}, nil
		}
		return Report{}, err
	}
	return Read(ctx, tx, workspaceID, issueID)
}

// Read uses a single statement so read-only callers see a consistent snapshot.
// The native mirror includes both GitHub App installations and owner-scoped
// local syncs (installation_id=0). Removed links and abandoned PRs are excluded.
func Read(ctx context.Context, tx pgx.Tx, workspaceID, issueID pgtype.UUID) (Report, error) {
	rows, err := tx.Query(ctx, `
		SELECT l.pull_request_id, p.id, COALESCE(p.state,''),
		       COALESCE(p.repo_owner || '/' || p.repo_name,''), COALESCE(p.pr_number,0),
		       COALESCE(p.head_sha,''), COALESCE(p.snapshot_head_sha,''), p.snapshot_fetched_at,
		       COALESCE(p.checks_rollup_state,''),
		       CASE WHEN p.installation_id=0 THEN l.linked_by_id IS NOT NULL
		            ELSE g.id IS NOT NULL END,
		       r.name, COALESCE(r.status,''), COALESCE(r.conclusion,'')
		FROM issue i
		LEFT JOIN issue_pull_request l ON l.issue_id=i.id AND NOT EXISTS (
			SELECT 1 FROM issue_pull_request_exclusion x
			WHERE x.issue_id=i.id AND x.workspace_id=i.workspace_id AND x.pull_request_id=l.pull_request_id
		)
		LEFT JOIN github_pull_request p ON p.id=l.pull_request_id AND p.workspace_id=i.workspace_id
		LEFT JOIN github_installation g ON g.workspace_id=p.workspace_id AND g.installation_id=p.installation_id
		LEFT JOIN github_pull_request_check_run r ON r.pr_id=p.id AND r.head_sha=p.head_sha
		        AND p.head_sha=p.snapshot_head_sha AND p.state <> 'closed'
		WHERE i.workspace_id=$1 AND i.id=$2
		ORDER BY p.repo_owner, p.repo_name, p.pr_number, p.id, r.ordinal`, workspaceID, issueID)
	if err != nil {
		return Report{}, err
	}
	defer rows.Close()
	report := Report{Status: Unlinked, Pulls: []Pull{}}
	var current pgtype.UUID
	var pull Pull
	var snap snapshot
	finish := func() {
		if !current.Valid {
			return
		}
		if !snap.current(pull.Head, time.Now()) {
			pull.Status, pull.Checks = Stale, []Check{}
		} else {
			pull.Status = verdict(snap.rollup, pull.Checks)
		}
		report.Pulls = append(report.Pulls, pull)
		report.include(pull.Status)
	}
	found := false
	for rows.Next() {
		var link, id pgtype.UUID
		var state, status, conclusion string
		var p Pull
		var s snapshot
		var fetched pgtype.Timestamptz
		var name pgtype.Text
		if err := rows.Scan(&link, &id, &state, &p.Repo, &p.Number, &p.Head, &s.head,
			&fetched, &s.rollup, &s.connected, &name, &status, &conclusion); err != nil {
			return Report{}, err
		}
		found = true
		if !link.Valid || state == "closed" {
			continue
		}
		if !id.Valid {
			// A dangling or foreign link cannot establish a passing check.
			// Expose no names, numbers or SHAs outside the issue's workspace.
			report.include(Stale)
			continue
		}
		if id != current {
			finish()
			current, pull, snap = id, p, s
			snap.fetched = fetched.Time
			pull.Checks = []Check{}
		}
		if name.Valid {
			pull.Checks = append(pull.Checks, Check{Name: name.String, Status: checkStatus(status, conclusion)})
		}
	}
	if err := rows.Err(); err != nil {
		return Report{}, err
	}
	if !found {
		return Report{}, pgx.ErrNoRows
	}
	finish()
	return report, nil
}
