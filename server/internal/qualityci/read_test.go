package qualityci

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// Use the migrated schema and roll back every fixture, including on failure.
func TestNativeIssueSnapshots(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL is required for the native snapshot test")
	}
	ctx := t.Context()
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(context.Background())
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(context.Background())
	insert := func(query string, args ...any) pgtype.UUID {
		t.Helper()
		var id pgtype.UUID
		if err := tx.QueryRow(ctx, query, args...).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	workspace := func() pgtype.UUID {
		return insert(`INSERT INTO workspace (name,slug,description,issue_prefix)
			VALUES ('CI fixture','ci-'||gen_random_uuid(),'synthetic','CIT') RETURNING id`)
	}
	ws, other := workspace(), workspace()
	issue := insert(`INSERT INTO issue (workspace_id,title,creator_type,creator_id,number)
		VALUES ($1,'Verify checks','member',gen_random_uuid(),1) RETURNING id`, ws)
	if _, err := Read(ctx, tx, other, issue); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("wrong workspace: %v", err)
	}
	read := func(want string, count int) Report {
		t.Helper()
		r, err := Read(ctx, tx, ws, issue)
		if err != nil || r.Status != want || len(r.Pulls) != count || r.Pulls == nil {
			t.Fatalf("want %s with %d pulls, got %+v, %v", want, count, r, err)
		}
		for _, p := range r.Pulls {
			if p.Checks == nil {
				t.Fatal("checks must be an array")
			}
		}
		return r
	}
	evaluate := func(want string, start time.Time) {
		t.Helper()
		d, err := Evaluate(ctx, tx, ws, issue, start)
		if err != nil || d.Action != want {
			t.Fatalf("want %s, got %+v, %v", want, d, err)
		}
	}
	read(Unlinked, 0)
	evaluate(Continue, time.Time{})
	pr := func(w pgtype.UUID, number, installation int) pgtype.UUID {
		p := insert(`INSERT INTO github_pull_request
			(workspace_id,installation_id,repo_owner,repo_name,pr_number,title,state,html_url,
			 pr_created_at,pr_updated_at,head_sha,snapshot_head_sha,snapshot_fetched_at,checks_rollup_state)
			VALUES ($1,$2,'test','repo',$3,'Checks','open','https://example.invalid',
			 now(),now(),'head1','head1',now(),'SUCCESS') RETURNING id`, w, installation, number)
		exec(`INSERT INTO issue_pull_request (issue_id,pull_request_id,linked_by_type,linked_by_id)
			VALUES ($1,$2,'member',gen_random_uuid())`, issue, p)
		return p
	}
	run := func(p pgtype.UUID, head string, ordinal int, status, conclusion string) {
		exec(`INSERT INTO github_pull_request_check_run
			(pr_id,head_sha,ordinal,name,status,conclusion)
			VALUES ($1,$2,$3,'test',$4,NULLIF($5,''))`, p, head, ordinal, status, conclusion)
	}
	exec(`INSERT INTO github_installation (workspace_id,installation_id,account_login)
		VALUES ($1,41,'fixture')`, ws)
	p := pr(ws, 1, 41)
	read(Stale, 1)
	run(p, "head1", 1, "completed", "skipped")
	read(Stale, 1)
	run(p, "head1", 2, "completed", "success")
	read(Passed, 1)
	evaluate(Continue, time.Time{})
	exec(`UPDATE github_pull_request SET head_sha='head2' WHERE id=$1`, p)
	if got := read(Stale, 1).Pulls[0]; got.Head != "head2" || len(got.Checks) != 0 {
		t.Fatalf("prior check evidence leaked to new head: %+v", got)
	}
	evaluate(Wait, time.Time{})
	exec(`UPDATE github_pull_request SET snapshot_head_sha=head_sha WHERE id=$1`, p)
	read(Stale, 1) // the rollup alone cannot clear the new head
	run(p, "head2", 3, "in_progress", "")
	read(Pending, 1)
	evaluate(HumanReview, time.Now().Add(-WaitTimeout))
	exec(`UPDATE github_pull_request_check_run SET status='completed',conclusion='success'
		WHERE pr_id=$1 AND ordinal=3`, p)
	if got := read(Passed, 1).Pulls[0]; len(got.Checks) != 1 || got.Checks[0].Status != Passed {
		t.Fatalf("expected only successful head2 evidence, got %+v", got)
	}
	evaluate(Continue, time.Now().Add(-time.Minute))
	exec(`UPDATE github_pull_request SET snapshot_fetched_at=now()-interval '31 minutes' WHERE id=$1`, p)
	read(Stale, 1)
	exec(`UPDATE github_pull_request SET snapshot_fetched_at=now(), installation_id=42 WHERE id=$1`, p)
	read(Stale, 1) // disconnected
	local := pr(ws, 2, 0)
	run(local, "head1", 0, "completed", "failure")
	read(Failed, 2)
	evaluate(HumanReview, time.Time{})
	exec(`UPDATE github_pull_request SET state='closed' WHERE id=$1`, p)
	read(Failed, 1)
	exec(`INSERT INTO issue_pull_request_exclusion (issue_id,pull_request_id,workspace_id)
		VALUES ($1,$2,$3)`, issue, local, ws)
	read(Unlinked, 0)
	evaluate(HumanReview, time.Now().Add(-time.Minute))
	foreign := pr(other, 3, 0)
	run(foreign, "head1", 0, "completed", "success")
	read(Stale, 0)
}
