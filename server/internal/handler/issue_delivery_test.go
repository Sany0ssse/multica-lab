package handler

import (
	"context"
	"github.com/multica-ai/multica/server/internal/studio"
	"github.com/multica-ai/multica/server/internal/testutil"
	"net/http/httptest"
	"strings"
	"testing"
)

func deliveryCommand(v studio.View, action string) map[string]any {
	return map[string]any{"action": action, "version": v.Version, "scope": v.Scope}
}

func TestIssueStudioBoundaries(t *testing.T) {
	ctx := context.Background()
	f := fakeStudy{id: dbfx.Issue(t, "No project")}
	v := f.call(t, false, nil, 200)
	propose := func(v studio.View) map[string]any {
		c := deliveryCommand(v, "propose")
		c["text"] = "Example rule"
		c["evidence"] = "Fixture"
		return c
	}
	f.call(t, false, propose(v), 400)
	p := dbfx.Project(t, "Source")
	a := fakeStudy{id: dbfx.Issue(t, "Example", testutil.Cols{"project_id": p})}
	b := fakeStudy{id: dbfx.Issue(t, "Target", testutil.Cols{"project_id": p})}
	v = a.call(t, false, nil, 200)
	v = a.call(t, false, propose(v), 200)
	if len(b.call(t, false, nil, 200).Library) != 0 {
		t.Fatal("draft became visible")
	}
	duplicate := propose(v)
	duplicate["text"] = "EXAMPLE   RULE"
	a.call(t, false, duplicate, 400)
	approve := deliveryCommand(v, "approve")
	approve["id"] = v.Lessons[0].ID
	ordinary := dbfx.User(t, "Regular", "member-"+a.id+"@example.invalid")
	dbfx.Member(t, testWorkspaceID, ordinary, "member")
	memberReq := withURLParam(newRequest("POST", "/api/issues/"+a.id+"/studio", approve), "id", a.id)
	memberReq.Header.Set("X-User-ID", ordinary)
	denied := httptest.NewRecorder()
	testHandler.IssueStudio(denied, memberReq)
	if denied.Code != 403 {
		t.Fatalf("unprivileged approval returned %d", denied.Code)
	}
	v = a.call(t, false, approve, 200)
	if len(b.call(t, false, nil, 200).Library) != 1 || len(f.call(t, false, nil, 200).Library) != 0 {
		t.Fatal("project boundary")
	}
	a.call(t, false, approve, 409)
	req := withURLParam(newRequest("POST", "/api/issues/"+a.id+"/studio", deliveryCommand(v, "forget")), "id", a.id)
	req.Header.Set("X-Actor-Source", "task_token")
	w := httptest.NewRecorder()
	testHandler.IssueStudio(w, req)
	if w.Code != 403 {
		t.Fatalf("agent status %d", w.Code)
	}
	add := deliveryCommand(v, "add")
	add["text"] = "Verify fixture"
	v = a.call(t, false, add, 200)
	blocked := func() {
		t.Helper()
		if _, err := testPool.Exec(ctx, "UPDATE issue SET status='done' WHERE id=$1", a.id); err == nil || !strings.Contains(err.Error(), "studio acceptance required") {
			t.Fatalf("wanted acceptance guard, got %v", err)
		}
	}
	blocked()
	pass := deliveryCommand(v, "evaluate")
	pass["id"] = v.Criteria[0].ID
	pass["result"] = "pass"
	pass["evidence"] = "Verified"
	v = a.call(t, false, pass, 200)
	if !v.Ready {
		t.Fatal("accepted criteria not ready")
	}
	if _, err := testPool.Exec(ctx, "UPDATE issue SET title='Changed' WHERE id=$1", a.id); err != nil {
		t.Fatal(err)
	}
	blocked()
	a.call(t, false, deliveryCommand(v, "reset"), 409)
	if _, err := testPool.Exec(ctx, "UPDATE issue SET project_id=NULL WHERE id=$1", a.id); err != nil {
		t.Fatal(err)
	}
	if len(b.call(t, false, nil, 200).Library) != 0 || len(a.call(t, false, nil, 200).Lessons) != 0 {
		t.Fatal("moved rule leaked")
	}
}

func TestIssueDeliverySimulated(t *testing.T) {
	ctx := context.Background()
	for _, mode := range []string{"success", "changed", "unlinked", "repair", "cancel", "pending", "browser"} {
		t.Run(mode, func(t *testing.T) {
			rt := dbfx.Runtime(t, "Delivery fixture")
			f := fakeStudy{id: dbfx.Issue(t, "Sample delivery", testutil.Cols{"status": "todo"}), runtime: rt}
			exec := func(sql string, args ...any) {
				t.Helper()
				if _, err := testPool.Exec(ctx, sql, args...); err != nil {
					t.Fatal(err)
				}
			}
			tick := func() studio.View {
				t.Helper()
				if err := testHandler.advanceDelivery(ctx, parseUUID(testWorkspaceID), parseUUID(f.id)); err != nil {
					t.Fatal(err)
				}
				return f.call(t, false, nil, 200)
			}
			v := f.call(t, false, nil, 200)
			key := studyKey{}
			if mode == "browser" {
				key = browserFixture(t, f.id)
				v = f.call(t, false, deliveryCommand(v, "interface_run"), 200)
				v = f.call(t, false, deliveryCommand(v, "interface_cancel"), 200)
			}
			start := deliveryCommand(v, "pipeline_start")
			start["executor_id"] = dbfx.Agent(t, "Builder", rt)
			start["reviewer_id"] = start["executor_id"]
			start["fixer_id"] = dbfx.Agent(t, "Fixer", rt)
			f.call(t, false, start, 400)
			start["reviewer_id"] = dbfx.Agent(t, "Reviewer", rt)
			v = f.call(t, false, start, 200)
			f.call(t, false, start, 409)
			if tick().Version != v.Version || v.Pipeline.Stage != "execute" {
				t.Fatal("duplicate or missing execution")
			}
			if _, err := testPool.Exec(ctx, "UPDATE issue SET status='done' WHERE id=$1", f.id); err == nil {
				t.Fatal("premature completion")
			}
			finish := func(output string) {
				t.Helper()
				id := v.Pipeline.TaskID
				task := f.claim(t)
				if task == nil || task.ID != id || task.HandoffNote == "" {
					t.Fatal("missing delivery instructions")
				}
				markTaskRunning(t, ctx, id)
				if _, err := testHandler.TaskService.CompleteTask(ctx, parseUUID(id), completeResult(t, output), "", "", "", false, "", ""); err != nil {
					t.Fatal(err)
				}
			}
			if mode == "cancel" {
				v = f.call(t, false, deliveryCommand(v, "pipeline_cancel"), 200)
				if tick().Pipeline.Stage != "cancelled" {
					t.Fatal("cancel lost")
				}
				return
			}
			finish("Synthetic implementation")
			if mode == "unlinked" {
				if tick().Pipeline.Stage != "needs_human" {
					t.Fatal("unlinked passed")
				}
				return
			}
			var pr string
			if err := testPool.QueryRow(ctx, `INSERT INTO github_pull_request(workspace_id,installation_id,repo_owner,repo_name,pr_number,title,state,html_url,
    pr_created_at,pr_updated_at,head_sha,snapshot_head_sha,snapshot_fetched_at,checks_rollup_state)
    VALUES($1,0,'fixture',$2,1,'Sample','open','https://example.invalid',now(),now(),'head1','head1',now(),'SUCCESS') RETURNING id::text`, testWorkspaceID, f.id).Scan(&pr); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				testPool.Exec(ctx, "DELETE FROM github_pull_request_check_run WHERE pr_id=$1", pr)
				testPool.Exec(ctx, "DELETE FROM issue_pull_request WHERE pull_request_id=$1", pr)
				testPool.Exec(ctx, "DELETE FROM github_pull_request WHERE id=$1", pr)
			})
			exec("INSERT INTO issue_pull_request(issue_id,pull_request_id,linked_by_type,linked_by_id) VALUES($1,$2,'member',gen_random_uuid())", f.id, pr)
			if mode != "pending" {
				exec("INSERT INTO github_pull_request_check_run(pr_id,head_sha,ordinal,name,status,conclusion) VALUES($1,'head1',1,'fixture','completed','success')", pr)
			}
			v = tick()
			if v.Pipeline.Stage != "review" {
				t.Fatalf("review missing %+v", v.Pipeline)
			}
			if mode == "repair" {
				finish(`{"verdict":"fail","head":"head1","evidence":"missing case"}`)
				v = tick()
				if v.Pipeline.Stage != "rework" || v.Pipeline.Attempt != 1 {
					t.Fatalf("repair missing %+v", v.Pipeline)
				}
				finish("Same head")
				if tick().Pipeline.Stage != "needs_human" {
					t.Fatal("no new commit")
				}
				return
			}
			finish(`{"verdict":"pass","head":"head1","evidence":"all fixtures passed"}`)
			if mode == "changed" {
				exec("UPDATE github_pull_request SET head_sha='head2' WHERE id=$1", pr)
			}
			v = tick()
			if mode == "changed" {
				if v.Pipeline.Stage != "needs_human" {
					t.Fatal("stale approval")
				}
				return
			}
			if mode == "pending" {
				if v.Pipeline.Stage != "ci" || v.Pipeline.WaitSince == nil || tick().Version != v.Version {
					t.Fatal("CI wait did not persist")
				}
				exec("INSERT INTO github_pull_request_check_run(pr_id,head_sha,ordinal,name,status,conclusion) VALUES($1,'head1',1,'fixture','completed','success')", pr)
				v = tick()
			}
			if mode == "browser" {
				if v.Pipeline.Stage != "ci" || v.Interface.Status != "queued" || v.Version != tick().Version {
					t.Fatal("browser check omitted or issued twice")
				}
				c, err := testHandler.browserTransition(ctx, key, nil)
				if err != nil || c == nil || c.Head != "head1" {
					t.Fatal("wrong preview revision")
				}
				c.Probes = browserMeasurements(t)
				c.Status, c.Reason = browserVerdict(c.Probes)
				if _, err = testHandler.browserTransition(ctx, key, c); err != nil {
					t.Fatal(err)
				}
				v = tick()
			}
			i, err := testHandler.Queries.GetIssue(ctx, parseUUID(f.id))
			if err != nil || i.Status != "done" || v.Pipeline.Stage != "done" {
				t.Fatalf("completion %v %v %+v", i.Status, err, v.Pipeline)
			}
		})
	}
}
