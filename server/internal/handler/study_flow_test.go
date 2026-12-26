package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/multica-ai/multica/server/internal/auth"
	"github.com/multica-ai/multica/server/internal/studio"
	"github.com/multica-ai/multica/server/internal/testutil"
)

type fakeStudy struct {
	id, runtime, contributor, reviewer, operator string
}

func (f fakeStudy) call(t *testing.T, flow bool, data map[string]any, status int) studio.View {
	t.Helper()
	h := testHandler.IssueStudio
	path := "/api/issues/" + f.id + "/studio"
	method := http.MethodPost
	if data == nil {
		method = http.MethodGet
	}
	if flow {
		h = testHandler.StudyFlow
		path += "/research/flow"
	}
	w := httptest.NewRecorder()
	req := withURLParam(newRequest(method, path, data), "id", f.id)
	if f.operator != "" {
		req.Header.Set("X-User-ID", f.operator)
	}
	h(w, req)
	if w.Code != status {
		t.Fatalf("expected %d, got %d: %s", status, w.Code, w.Body.String())
	}
	var view studio.View
	if status == 200 {
		if err := json.Unmarshal(w.Body.Bytes(), &view); err != nil {
			t.Fatal(err)
		}
	}
	return view
}

func (f fakeStudy) action(v studio.View, name string) map[string]any {
	c := map[string]any{"action": name, "version": v.Version, "scope": v.Scope, "revision": v.Research.Revision}
	if name == "start" {
		c["contributor_ids"] = []string{f.contributor}
		c["reviewer_id"] = f.reviewer
		c["decision_agent_id"] = f.contributor
	}
	return c
}

func newFakeStudy(t *testing.T) (fakeStudy, studio.View) {
	t.Helper()
	f := fakeStudy{}
	f.runtime = dbfx.Runtime(t, "Study simulator")
	f.contributor = dbfx.Agent(t, "Test investigator", f.runtime, testutil.Cols{"instructions": "never expose custom instructions"})
	f.reviewer = dbfx.Agent(t, "Test verifier", f.runtime)
	f.id = dbfx.Issue(t, "Synthetic comparison")
	v := f.call(t, false, nil, 200)
	v = f.call(t, false, map[string]any{"action": "start", "mode": "quick", "brief": "Check the indexing options", "version": v.Version, "scope": v.Scope}, 200)
	return f, v
}

func (f fakeStudy) tick(t *testing.T) studio.View {
	t.Helper()
	ctx := context.Background()
	if err := testHandler.updateStudy(ctx, parseUUID(testWorkspaceID), parseUUID(f.id), "", "", nil); err != nil {
		t.Fatal(err)
	}
	return f.call(t, false, nil, 200)
}

func (f fakeStudy) claim(t *testing.T) *AgentTaskResponse {
	t.Helper()
	w := httptest.NewRecorder()
	req := withURLParam(newOwnerDaemonRequest("POST", "/api/daemon/runtimes/"+f.runtime+"/claim", nil), "runtimeId", f.runtime)
	testHandler.ClaimTaskByRuntime(w, req)
	if w.Code != 200 {
		t.Fatalf("fake claim returned %d", w.Code)
	}
	var resp struct {
		Task *AgentTaskResponse `json:"task"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	return resp.Task
}

func TestStudyFlowSimulatedTurns(t *testing.T) {
	ctx := context.Background()
	f, v := newFakeStudy(t)
	start := f.action(v, "start")
	v = f.call(t, true, start, 200)
	f.call(t, true, start, 409)
	page, err := testHandler.studyPage(ctx, pgtype.UUID{})
	if err != nil || len(page) == 0 {
		t.Fatal("worker cannot recover persisted study", err)
	}
	sessions := map[string]bool{}
	for i, output := range []string{
		`{"text":"private initial observation","evidence":"fixture A"}`,
		`{"text":"first mechanism","evidence":"source A"}`,
		`{"text":"independent second observation","evidence":"fixture B"}`,
		`{"text":"second mechanism","evidence":"+A reproduced test"}`,
		`{"text":"proposed design","evidence":"private comparison","choice":"A"}`,
		`{"text":"verified","evidence":"test case","verdict":"accept"}`,
		`{"text":"audited","evidence":"compared with B","verdict":"accept"}`,
	} {
		id := v.Research.Flow.TaskID
		if id == "" || v.Research.Flow.Steps != i+1 {
			t.Fatalf("expected turn %d, got %+v", i, v.Research.Flow)
		}
		if same := f.tick(t); same.Version != v.Version || same.Research.Flow.TaskID != id {
			t.Fatal("poll duplicated a pending task")
		}
		task := f.claim(t)
		if task == nil || !task.StudyTurn || task.ID != id || task.ChatSessionID == "" || sessions[task.ChatSessionID] || task.MaxAttempts != 1 {
			t.Fatal("not a unique, single-attempt chat")
		}
		sessions[task.ChatSessionID] = true
		if task.Agent == nil || task.Agent.Instructions != "" || len(task.Agent.Skills) > 0 || len(task.Agent.CustomEnv) > 0 || task.PriorSessionID != "" ||
			len(task.Repos) > 0 || task.WorkspaceContext != "" || task.RequestingUserName != "" || task.RequestingUserProfileDescription != "" || task.AuthToken == "" {
			t.Fatal("unrelated context or missing credential boundary")
		}
		if _, err := testHandler.Queries.GetTaskTokenByHash(ctx, auth.HashToken(task.AuthToken)); !errors.Is(err, pgx.ErrNoRows) {
			t.Fatal("study token was usable", err)
		}
		if i == 2 && (strings.Contains(task.ChatMessage, "private initial") || strings.Contains(task.ChatMessage, "first mechanism")) {
			t.Fatal("collection leaked earlier work")
		}
		if i == 5 && (task.AgentID != f.reviewer || strings.Contains(task.ChatMessage, "private comparison") || !strings.Contains(task.ChatMessage, "proposed design")) {
			t.Fatal("incorrect first verification")
		}
		if i == 6 && (task.AgentID != f.reviewer || !strings.Contains(task.ChatMessage, "private comparison")) {
			t.Fatal("audit missed comparison")
		}
		markTaskRunning(t, ctx, id)
		if i == 0 {
			v = f.call(t, true, f.action(v, "pause"), 200)
		}
		if _, err = testHandler.TaskService.CompleteTask(ctx, parseUUID(id), completeResult(t, output), "", "", "", false, "", ""); err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			if p := f.tick(t); p.Research.Revision != 0 || p.Research.Flow.Status != "paused" {
				t.Fatal("completed task advanced while paused")
			}
			v = f.call(t, true, f.action(v, "resume"), 200)
		} else {
			v = f.tick(t)
		}
		if v.Research.Revision != i+1 {
			t.Fatalf("turn %d result lost: %+v", i, v.Research.Flow)
		}
		v = f.tick(t)
	}
	if v.Research.Status != "approved" || v.Research.Flow.Status != "completed" || v.Research.Flow.TaskID != "" {
		t.Fatal("study did not finish")
	}
}

func fullStudyFixture(t *testing.T) (fakeStudy, studio.View, []string, string, string) {
	t.Helper()
	f, v := newFakeStudy(t)
	v = f.call(t, false, map[string]any{"action": "reset", "version": v.Version, "scope": v.Scope}, 200)
	v = f.call(t, false, map[string]any{"action": "start", "mode": "full", "brief": "Verify a synthetic data model", "version": v.Version, "scope": v.Scope}, 200)
	ids := []string{f.contributor}
	for i := 2; i <= 18; i++ {
		ids = append(ids, dbfx.Agent(t, fmt.Sprintf("Investigator %d", i), f.runtime))
	}
	lead := dbfx.Agent(t, "Synthesis", f.runtime)
	decider := dbfx.Agent(t, "Decision", f.runtime)
	cmd := f.action(v, "start")
	cmd["contributor_ids"] = ids
	cmd["synthesis_agent_id"] = ids[12]
	cmd["decision_agent_id"] = decider
	f.call(t, true, cmd, 400)
	cmd["synthesis_agent_id"] = lead
	dbfx.Exec(t, `UPDATE agent SET archived_at=now() WHERE id=$1`, ids[17])
	f.call(t, true, cmd, 400)
	dbfx.Exec(t, `UPDATE agent SET archived_at=NULL WHERE id=$1`, ids[17])
	return f, f.call(t, true, cmd, 200), ids, lead, decider
}

func TestStudyFlowFullRoster(t *testing.T) {
	ctx := context.Background()
	f, v, ids, lead, decider := fullStudyFixture(t)
	sessions := map[string]bool{}
	investigators := 0
	for step := 0; step < 27; step++ {
		s := v.Research
		task := f.claim(t)
		if task == nil || !task.StudyTurn || task.ChatSessionID == "" || sessions[task.ChatSessionID] || task.PriorSessionID != "" || task.ID != s.Flow.TaskID {
			t.Fatalf("invalid session or turn at step %d", step)
		}
		sessions[task.ChatSessionID] = true
		expected := f.reviewer
		result := map[string]string{"text": fmt.Sprintf("sample-output-%d", step), "evidence": "synthetic-observation"}
		switch s.Status {
		case "collect":
			expected = ids[investigators]
			investigators++
			if strings.Contains(task.ChatMessage, "sample-output-") || strings.Contains(task.ChatMessage, "synthetic-observation") {
				t.Fatal("prior evidence in isolated turn")
			}
		case "synthesize":
			expected = lead
			if s.Round != "A" {
				result["evidence"] = "+A synthetic-observation"
			}
		case "decide":
			expected = decider
			result["choice"] = "S"
		case "verify", "audit":
			result["verdict"] = "accept"
		default:
			t.Fatal("unexpected step")
		}
		if task.AgentID != expected {
			t.Fatalf("wrong role at step %d", step)
		}
		out, err := json.Marshal(result)
		if err != nil {
			t.Fatal(err)
		}
		markTaskRunning(t, ctx, task.ID)
		if _, err = testHandler.TaskService.CompleteTask(ctx, parseUUID(task.ID), completeResult(t, string(out)), "", "", "", false, "", ""); err != nil {
			t.Fatal(err)
		}
		v = f.tick(t)
		if v.Research.Revision != step+1 {
			t.Fatalf("step %d failed: %s", step, v.Research.Flow.Error)
		}
		if step < 26 {
			v = f.tick(t)
		}
	}
	if investigators != 18 || v.Research.Status != "approved" || v.Research.Flow.Status != "completed" {
		t.Fatal("full study did not finish")
	}
}

func TestStudyFlowOldPlanNeverDispatched(t *testing.T) {
	f, _, ids, _, _ := fullStudyFixture(t)
	dbfx.Exec(t, `UPDATE issue_studio SET data=jsonb_set(data #- '{research,flow,synthesis_agent_id}',
		'{research,flow,contributor_ids}',to_jsonb($2::text[])) WHERE issue_id=$1`, f.id, ids[:3])
	if f.claim(t) != nil {
		t.Fatal("legacy task reached a runtime")
	}
	v := f.tick(t)
	if v.Research.Flow.Status != "failed" || v.Research.Flow.CanRetry || v.Research.Flow.Steps != 1 || v.Prompt != "" {
		t.Fatal("legacy plan not stopped")
	}
	f.call(t, true, f.action(v, "retry"), 400)
	v = f.call(t, true, f.action(v, "cancel"), 200)
	if f.tick(t).Version != v.Version {
		t.Fatal("cancelled study requeued")
	}
}

func TestStudyFlowOptInAndStaleResults(t *testing.T) {
	f, v := newFakeStudy(t)
	if v.Research.Flow != nil || f.tick(t).Version != v.Version {
		t.Fatal("implicit start")
	}
	bad := f.action(v, "start")
	bad["reviewer_id"] = f.contributor
	f.call(t, true, bad, 400)
	req := withURLParam(newRequest("POST", "/api/issues/"+f.id+"/studio/research/flow", f.action(v, "start")), "id", f.id)
	req.Header.Set("X-Actor-Source", "task_token")
	w := httptest.NewRecorder()
	testHandler.StudyFlow(w, req)
	if w.Code != 403 {
		t.Fatalf("task token returned %d", w.Code)
	}
	dbfx.Exec(t, `UPDATE agent SET permission_mode='public_to' WHERE id=$1`, f.reviewer)
	f.call(t, true, f.action(v, "start"), 400)
	dbfx.Exec(t, `UPDATE agent SET permission_mode='private' WHERE id=$1`, f.reviewer)
	v = f.call(t, true, f.action(v, "start"), 200)
	f.call(t, false, map[string]any{"action": "reset", "version": v.Version, "scope": v.Scope}, 400)
	dbfx.Exec(t, `UPDATE issue SET title='Edited after enqueue' WHERE id=$1`, f.id)
	if task := f.claim(t); task != nil {
		t.Fatal("stale prompt reached a runtime")
	}
	v = f.tick(t)
	if v.Research.Flow.Status != "failed" || v.Research.Flow.CanRetry || v.Research.Revision != 0 {
		t.Fatal("scope change did not stop automation")
	}
	v = f.call(t, true, f.action(v, "cancel"), 200)
	v = f.call(t, false, map[string]any{"action": "submit", "version": v.Version, "scope": v.Scope, "entry": map[string]string{
		"kind": "collect", "round": "A", "author": "Operator", "text": "restored manual work", "evidence": "example"}}, 200)
	if v.Research.Revision != 1 || f.tick(t).Version != v.Version {
		t.Fatal("manual recovery failed")
	}
}

func TestStudyFlowManagerMayOnlyCancelAfterLossOfAccess(t *testing.T) {
	f, v := newFakeStudy(t)
	member := f
	member.operator = dbfx.User(t, "Operator", "simulated-operator@example.invalid")
	dbfx.Member(t, testWorkspaceID, member.operator, "member")
	dbfx.Exec(t, `UPDATE agent_runtime SET owner_id=$1 WHERE id=$2`, member.operator, f.runtime)
	dbfx.Exec(t, `UPDATE agent SET owner_id=$1 WHERE runtime_id=$2`, member.operator, f.runtime)
	v = member.call(t, true, member.action(v, "start"), 200)
	f.call(t, true, f.action(v, "cancel"), 403)
	dbfx.Exec(t, `UPDATE member SET role='guest' WHERE workspace_id=$1 AND user_id=$2`, testWorkspaceID, member.operator)
	f.call(t, true, f.action(v, "pause"), 403)
	f.call(t, true, f.action(v, "advance"), 403)
	f.call(t, true, f.action(v, "cancel"), 200)
	if f.tick(t).Research.Flow.Status != "cancelled" {
		t.Fatal("orphaned study not released")
	}
}

func TestStudyFlowProjectBoundary(t *testing.T) {
	f, v := newFakeStudy(t)
	v = f.call(t, true, f.action(v, "start"), 200)
	project := dbfx.Project(t, "New project")
	dbfx.Exec(t, `UPDATE issue SET project_id=$2 WHERE id=$1`, f.id, project)
	after := f.tick(t)
	if after.Research != nil || after.Prompt != "" || after.Scope == v.Scope {
		t.Fatal("previous project research crossed a project boundary")
	}
	if task := f.claim(t); task != nil {
		t.Fatal("stale research reached a runtime after project change")
	}
}

func TestStudyFlowRejectsSteeringAndSerializesWorkers(t *testing.T) {
	ctx := context.Background()
	f, v := newFakeStudy(t)
	v = f.call(t, true, f.action(v, "start"), 200)
	task := f.claim(t)
	if task == nil {
		t.Fatal("missing initial task")
	}
	markTaskRunning(t, ctx, task.ID)
	dbfx.Exec(t, `UPDATE chat_message SET content='edited after claim' WHERE task_id=$1 AND role='user'`, task.ID)
	finish := func(id string) {
		t.Helper()
		if _, err := testHandler.TaskService.CompleteTask(ctx, parseUUID(id), completeResult(t, `{"text":"contribution","evidence":"sample"}`), "", "", "", false, "", ""); err != nil {
			t.Fatal(err)
		}
	}
	finish(task.ID)
	v = f.tick(t)
	if !v.Research.Flow.CanRetry || v.Research.Revision != 0 || v.Research.Flow.Status != "failed" {
		t.Fatal("accepted altered input")
	}
	v = f.call(t, true, f.action(v, "retry"), 200)
	task = f.claim(t)
	if task == nil || v.Research.Flow.Retries != 1 {
		t.Fatal("manual retry missing")
	}
	markTaskRunning(t, ctx, task.ID)
	finish(task.ID)
	v = f.tick(t)
	if v.Research.Revision != 1 || v.Research.Flow.TaskID != "" {
		t.Fatal("cursor did not advance once")
	}
	// Both instances see the same empty slot. The loser must observe the
	// winner's task, without another enqueue or another version bump.
	results := make(chan error, 2)
	for range 2 {
		go func() {
			results <- testHandler.updateStudy(ctx, parseUUID(testWorkspaceID), parseUUID(f.id), "", "", nil)
		}()
	}
	for range 2 {
		if err := <-results; err != nil {
			t.Error(err)
		}
	}
	after := f.call(t, false, nil, 200)
	var pending int
	dbfx.QueryRow(t, `SELECT count(*) FROM agent_task_queue WHERE agent_id=$1 AND status='queued'`, f.contributor).Scan(&pending)
	if pending != 1 || after.Version != v.Version+1 || after.Research.Flow.Steps != 3 {
		t.Fatal("duplicate dispatch")
	}
}
