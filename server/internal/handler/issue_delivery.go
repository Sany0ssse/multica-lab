package handler

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/multica-ai/multica/server/internal/agentinvoke"
	"github.com/multica-ai/multica/server/internal/issuestatus"
	"github.com/multica-ai/multica/server/internal/issueworkflow"
	"github.com/multica-ai/multica/server/internal/qualityci"
	"github.com/multica-ai/multica/server/internal/service"
	"github.com/multica-ai/multica/server/internal/studio"
	"github.com/multica-ai/multica/server/internal/util"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
	"github.com/multica-ai/multica/server/pkg/protocol"
)

var errDeliveryAgent = fmt.Errorf("%w: choose three distinct, available agents with project access", studio.ErrInput)

func deliveryContent(i db.Issue) string {
	b, _ := json.Marshal([]any{i.WorkspaceID, i.ProjectID, i.ID, i.Title, i.Description, i.AcceptanceCriteria})
	return fmt.Sprintf("%x", sha256.Sum256(b))
}

func deliveryAgent(ctx context.Context, q *db.Queries, i db.Issue, operator, id string) (db.Agent, error) {
	agentID, err := util.ParseUUID(id)
	if err != nil || agentID.String() != id {
		return db.Agent{}, errDeliveryAgent
	}
	a, err := q.GetAgent(ctx, agentID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return a, err
	}
	if err != nil || a.WorkspaceID != i.WorkspaceID || a.ArchivedAt.Valid || !a.RuntimeID.Valid ||
		!agentinvoke.Allowed(ctx, q, a, "member", operator, operator, i.WorkspaceID.String()) {
		return a, errDeliveryAgent
	}
	if err = studyAccess(ctx, q, i.WorkspaceID, i.ID, a.OwnerID); err != nil {
		return a, errDeliveryAgent
	}
	return a, nil
}

func (h *Handler) startDelivery(ctx context.Context, tx pgx.Tx, issue db.Issue, c *studio.Command) (db.AgentTaskQueue, error) {
	var empty db.AgentTaskQueue
	ws, id := issue.WorkspaceID, issue.ID
	v, err := studio.Lock(ctx, tx, ws, id)
	if err != nil {
		return empty, err
	}
	if v.Scope != c.Scope || v.Version != c.Version {
		return empty, studio.ErrConflict
	}
	q := db.New(tx)
	i, err := q.GetIssue(ctx, id)
	if err != nil {
		return empty, err
	}
	d := v.Pipeline
	switch c.Action {
	case "pipeline_cancel":
		if !d.Active() && (d == nil || d.Stage != "needs_human") {
			return empty, studio.ErrConflict
		}
		if v.Interface != nil && (v.Interface.Status == "queued" || v.Interface.Status == "running") {
			v.Interface.Status = "cancelled"
		}
		d.Stage = "cancelled"
		d.Reason = "Further stages cancelled. An issued task may still finish."
		return empty, studio.Save(ctx, tx, ws, id, &v)
	case "pipeline_retry":
		if d == nil || d.Stage != "needs_human" || d.OperatorID != c.OperatorID {
			return empty, studio.ErrConflict
		}
		c.ExecutorID, c.ReviewerID, c.FixerID = d.ExecutorID, d.ReviewerID, d.FixerID
	case "pipeline_start":
		if d.Active() || d != nil && d.Stage == "needs_human" {
			return empty, studio.ErrConflict
		}
	default:
		return empty, studio.ErrInput
	}
	category, err := issuestatus.CategoryWithError(ctx, q, ws, i.Status)
	if err != nil {
		return empty, err
	}
	if category == issuestatus.CategoryDone || category == issuestatus.CategoryClosed {
		return empty, fmt.Errorf("%w: open the issue first", studio.ErrInput)
	}
	if c.ExecutorID == c.ReviewerID || c.ExecutorID == c.FixerID || c.FixerID == c.ReviewerID {
		return empty, errDeliveryAgent
	}
	for _, agent := range []string{c.ExecutorID, c.ReviewerID, c.FixerID} {
		if _, err = deliveryAgent(ctx, q, i, c.OperatorID, agent); err != nil {
			return empty, err
		}
	}
	if v.Interface != nil && (v.Interface.Status == "running" || v.Interface.Status == "queued") {
		return empty, fmt.Errorf("%w: finish browser checks first", studio.ErrInput)
	}
	v.Pipeline = &studio.Delivery{OperatorID: c.OperatorID, ExecutorID: c.ExecutorID, ReviewerID: c.ReviewerID, FixerID: c.FixerID,
		Stage: "execute", IssueStatus: i.Status, Scope: v.Scope, Content: deliveryContent(i), StartedAt: time.Now().UTC()}
	v.Recheck()
	task, err := h.enqueueDelivery(ctx, tx, i, v.Pipeline, "")
	if err != nil {
		return empty, err
	}
	return task, studio.Save(ctx, tx, ws, id, &v)
}

func (h *Handler) enqueueDelivery(ctx context.Context, tx pgx.Tx, i db.Issue, d *studio.Delivery, head string) (db.AgentTaskQueue, error) {
	var empty db.AgentTaskQueue
	a, err := deliveryAgent(ctx, db.New(tx), i, d.OperatorID, d.Agent())
	if err != nil {
		return empty, err
	}
	var busy bool
	err = tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM agent_task_queue WHERE issue_id=$1 AND status IN ('queued','dispatched','running','preparing'))`, i.ID).Scan(&busy)
	if err != nil {
		return empty, err
	}
	if busy {
		return empty, fmt.Errorf("%w: another task is running on this issue", studio.ErrInput)
	}
	task, err := h.TaskService.EnqueueStudioTask(ctx, tx, i, a, parseUUID(d.OperatorID), d.Note(head), head)
	if errors.Is(err, service.ErrProjectAccessDenied) {
		return empty, errDeliveryAgent
	}
	if err != nil {
		return empty, err
	}
	d.TaskID = task.ID.String()
	return task, nil
}

// RunIssueDelivery polls only explicit, unfinished requests. Each transaction
// rechecks the cursor so another server can take over after a restart.
func (h *Handler) RunIssueDelivery(ctx context.Context) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	var after pgtype.UUID
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		rows, err := h.DB.Query(ctx, `SELECT workspace_id,issue_id FROM issue_studio
    WHERE data->'pipeline'->>'stage' IN ('execute','review','rework','ci')
    AND ($1::uuid IS NULL OR issue_id>$1) ORDER BY issue_id LIMIT 64`, after)
		if err != nil {
			if ctx.Err() == nil {
				slog.Warn("delivery scan unavailable", "error", err)
			}
			continue
		}
		items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (studyKey, error) {
			var k studyKey
			err := row.Scan(&k.ws, &k.id)
			return k, err
		})
		if err != nil {
			continue
		}
		for _, k := range items {
			if ctx.Err() != nil {
				return
			}
			step, cancel := context.WithTimeout(ctx, 10*time.Second)
			err = h.advanceDelivery(step, k.ws, k.id)
			cancel()
			if err != nil && !errors.Is(err, pgx.ErrNoRows) && ctx.Err() == nil {
				slog.Warn("delivery step unavailable", "error", err)
			}
			after = k.id
		}
		if len(items) < 64 {
			after = pgtype.UUID{}
		}
	}
}

func (h *Handler) advanceDelivery(ctx context.Context, ws, id pgtype.UUID) error {
	tx, err := h.TxStarter.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	v, err := studio.Lock(ctx, tx, ws, id)
	if err != nil || !v.Pipeline.Active() {
		return err
	}
	q, d := db.New(tx), v.Pipeline
	i, err := q.GetIssue(ctx, id)
	if err != nil {
		return err
	}
	owner, err := util.ParseUUID(d.OperatorID)
	if err != nil {
		return err
	}
	var task db.AgentTaskQueue
	if err = studyAccess(ctx, q, ws, id, owner); errors.Is(err, errStudyAccess) || errors.Is(err, pgx.ErrNoRows) {
		d.Handoff("The operator no longer has issue access.")
	} else if err != nil {
		return err
	} else if i.Status != d.IssueStatus || d.Content != deliveryContent(i) {
		d.Handoff("The issue changed. Review it before starting again.")
	} else if time.Since(d.StartedAt) > 24*time.Hour {
		d.Handoff("The delivery window expired.")
	} else {
		var changed bool
		task, changed, err = h.nextDelivery(ctx, tx, i, &v)
		if err != nil || !changed {
			return err
		}
	}
	if err = studio.Save(ctx, tx, ws, id, &v); err != nil {
		return err
	}
	var cancelled []db.AgentTaskQueue
	if d.Stage == "done" {
		i, cancelled, err = updateIssueStoppingWakeups(ctx, q, db.UpdateIssueParams{
			ID: i.ID, Status: strToText("done"), AssigneeID: i.AssigneeID, AssigneeType: i.AssigneeType,
			ParentIssueID: i.ParentIssueID, ProjectID: i.ProjectID, Stage: i.Stage, StartDate: i.StartDate, DueDate: i.DueDate,
			DuplicateOfIssueID: i.DuplicateOfIssueID, ExpectedRevision: pgtype.Int8{Valid: true, Int64: i.Revision},
		})
		if err != nil {
			return err
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	if task.ID.Valid {
		h.TaskService.FinalizeStudioTask(ctx, task)
	}
	if d.Stage == "done" {
		h.broadcastCancelledWakeups(ctx, ws, cancelled)
		h.publishIssueSnapshots(ctx, []db.Issue{i}, "member", d.OperatorID)
	}
	return nil
}

func (h *Handler) nextDelivery(ctx context.Context, tx pgx.Tx, i db.Issue, v *studio.View) (db.AgentTaskQueue, bool, error) {
	var empty db.AgentTaskQueue
	d, q := v.Pipeline, db.New(tx)
	stop := func(reason string) (db.AgentTaskQueue, bool, error) { d.Handoff(reason); return empty, true, nil }
	var payload protocol.TaskCompletedPayload
	if d.Stage != "ci" {
		tid, err := util.ParseUUID(d.TaskID)
		if err != nil {
			return stop("No matching task.")
		}
		t, err := q.GetAgentTask(ctx, tid)
		if errors.Is(err, pgx.ErrNoRows) {
			return stop("Task unavailable.")
		}
		if err != nil {
			return empty, false, err
		}
		if t.AgentID.String() != d.Agent() || t.IssueID != i.ID || t.OriginatorUserID.String() != d.OperatorID || !t.ForceFreshSession {
			return stop("Task assignment changed.")
		}
		switch t.Status {
		case "completed":
			if json.Unmarshal(t.Result, &payload) != nil || payload.TaskID != "" && payload.TaskID != d.TaskID {
				return stop("Task result unavailable.")
			}
		case "cancelled", "failed":
			return stop("An agent task did not finish.")
		default:
			return empty, false, nil
		}
	}
	var since time.Time
	if d.WaitSince != nil {
		since = *d.WaitSince
	}
	decision, err := qualityci.Evaluate(ctx, tx, i.WorkspaceID, i.ID, since)
	if err != nil {
		return empty, false, err
	}
	head := studio.SingleHead(decision.Report)
	if head == "" {
		return stop("One linked pull request with a known commit is required.")
	}
	var scope string
	if err = tx.QueryRow(ctx, "SELECT studio_scope(i) FROM issue i WHERE i.id=$1", i.ID).Scan(&scope); err != nil {
		return empty, false, err
	}
	if d.Stage == "execute" || d.Stage == "rework" {
		if d.Stage == "rework" && scope == d.Scope {
			return stop("Repair did not produce a new commit.")
		}
		d.Stage = "review"
		d.Scope = scope
	} else {
		if d.Scope != scope {
			return stop("The pull request changed during review.")
		}
		if d.Stage == "review" {
			d.Review(payload.Output, head)
		}
		if d.Stage == "ci" {
			switch {
			case decision.Action == qualityci.Wait:
				if d.WaitSince != nil {
					return empty, false, nil
				}
				now := time.Now().UTC()
				d.WaitSince = &now
				return empty, true, nil
			case decision.Action == qualityci.Continue && decision.Report.Status == qualityci.Passed:
				if v.Interface != nil {
					v.Scope = scope
					if wait, changed := v.BrowserStep(head, interfaceAvailable(i.WorkspaceID, i.ID)); wait {
						return empty, changed, nil
					}
				}
				ready, err := studio.Ready(ctx, tx, i.ID)
				if err != nil {
					return empty, false, err
				}
				if !ready {
					return stop("Check the outstanding human acceptance criteria.")
				}
				def, _, err := issueworkflow.ForProject(ctx, q, i.WorkspaceID, i.ProjectID)
				if !i.ProjectID.Valid {
					def, err = issueworkflow.OutsideProject(ctx, q, i.WorkspaceID)
				}
				if err != nil {
					return empty, false, err
				}
				if issueworkflow.CheckStatus(def, "done") != nil || def != nil && def.HandsOffAnywhere() {
					return stop("Finish the configured workflow manually.")
				}
				d.Stage = "done"
				return empty, true, nil
			case decision.Report.Status == qualityci.Failed && (decision.Deadline.IsZero() || time.Now().Before(decision.Deadline)):
				d.Fix("Check failures for commit " + head)
			default:
				return stop("CI could not confirm this commit in time.")
			}
		}
	}
	if !d.Active() {
		return empty, true, nil
	}
	if d.Stage == "rework" {
		v.Recheck()
	}
	task, err := h.enqueueDelivery(ctx, tx, i, d, head)
	if errors.Is(err, studio.ErrInput) {
		return stop("Check agent availability, permissions and competing tasks.")
	}
	return task, true, err
}
