package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/multica-ai/multica/server/internal/projectaccess"
	"github.com/multica-ai/multica/server/internal/researchbrief"
	"github.com/multica-ai/multica/server/internal/studio"
	"github.com/multica-ai/multica/server/internal/studyflow"
	"github.com/multica-ai/multica/server/internal/util"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
	"github.com/multica-ai/multica/server/pkg/protocol"
)

type studyCommand struct {
	studyflow.Plan
	Action   string `json:"action"`
	Version  int64  `json:"version"`
	Scope    string `json:"scope"`
	Revision *int   `json:"revision"`
}

// StudyFlow accepts only explicit human commands with both the issue snapshot
// and append-only research revision that the operator actually reviewed.
func (h *Handler) StudyFlow(w http.ResponseWriter, r *http.Request) {
	issue, ok := h.studioHumanIssue(w, r, true)
	if !ok {
		return
	}
	var cmd studyCommand
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
	d.DisallowUnknownFields()
	if d.Decode(&cmd) != nil || d.Decode(new(any)) != io.EOF || cmd.Revision == nil || cmd.Scope == "" || cmd.Version <= 0 {
		writeError(w, 400, "invalid study command")
		return
	}
	ctx, ws, id, locale := r.Context(), issue.WorkspaceID, issue.ID, r.URL.Query().Get("lang")
	err := h.updateStudy(ctx, ws, id, requestUserID(r), locale, &cmd)
	if err == nil {
		// Recheck access in the read-only snapshot that builds the full view.
		read := r.Clone(ctx)
		read.Method, read.Body = http.MethodGet, http.NoBody
		h.IssueStudio(w, read)
		return
	}
	switch {
	case errors.Is(err, studio.ErrConflict):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, errStudyAccess):
		writeError(w, http.StatusForbidden, "only the operator who started this study may control it")
	case errors.Is(err, pgx.ErrNoRows):
		writeError(w, 404, "issue not found")
	case errors.Is(err, studio.ErrInput), errors.Is(err, errStudyAgent):
		writeError(w, 400, err.Error())
	default:
		slog.Error("research command unavailable", "error", err)
		writeError(w, 500, "research unavailable")
	}
}

func applyStudyCommand(ctx context.Context, q *db.Queries, ws, id pgtype.UUID, v *studio.View, userID, locale string, c *studyCommand) error {
	s := v.Research
	if s == nil || c.Version != v.Version || c.Scope != v.Scope || c.Revision == nil || *c.Revision != s.Revision {
		return studio.ErrConflict
	}
	if c.Action == "start" {
		if err := studyflow.Start(s, c.Plan, userID, locale, v.Scope); err != nil {
			return fmt.Errorf("%w: %s", studio.ErrInput, err)
		}
		ids, _ := c.Participants(s.Mode) // already validated by Start
		for _, id := range ids {
			if _, err := studyAgent(ctx, q, ws, parseUUID(userID), id, false); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return errStudyAgent
				}
				return err
			}
		}
		return nil
	}
	if s.Flow == nil {
		return errStudyAccess
	}
	if userID != s.Flow.OperatorID {
		// Only release an orphaned cursor. Even a manager cannot start an
		// additional turn, edit the plan, or take over another user's chats.
		if c.Action != "cancel" {
			return errStudyAccess
		}
		m, err := q.GetMemberByUserAndWorkspace(ctx, db.GetMemberByUserAndWorkspaceParams{
			UserID: parseUUID(userID), WorkspaceID: ws,
		})
		if err != nil || !projectaccess.IsManagerRole(m.Role) {
			return errStudyAccess
		}
		operator, err := util.ParseUUID(s.Flow.OperatorID)
		if err != nil {
			return errStudyAccess
		}
		err = studyAccess(ctx, q, ws, id, operator)
		if !errors.Is(err, errStudyAccess) && !errors.Is(err, pgx.ErrNoRows) {
			return errStudyAccess
		}
	}
	if len(c.ContributorIDs) > 0 || c.SynthesisAgentID != "" || c.ReviewerID != "" || c.FallbackReviewerID != "" || c.DecisionAgentID != "" {
		return fmt.Errorf("%w: agent selection is fixed after start", studio.ErrInput)
	}
	if err := studyflow.Control(s, c.Action); err != nil {
		return fmt.Errorf("%w: %s", studio.ErrInput, err)
	}
	return nil
}

// updateStudy serializes worker and UI transitions on the same lock as
// manual submissions. No network calls or daemon notifications occur in tx.
func (h *Handler) updateStudy(ctx context.Context, ws, id pgtype.UUID, userID, locale string, c *studyCommand) error {
	tx, err := h.TxStarter.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	v, err := studio.Lock(ctx, tx, ws, id)
	if err != nil {
		return err
	}
	s := v.Research
	if c == nil && !studyflow.Active(s) {
		return nil
	}
	q := db.New(tx)
	var previous string
	if s != nil && s.Flow != nil {
		previous = s.Flow.TaskID
	}
	changed := c != nil && c.Action != "advance"
	if c != nil {
		if err = applyStudyCommand(ctx, q, ws, id, &v, userID, locale, c); err != nil {
			return err
		}
	}
	f := s.Flow
	owner, err := util.ParseUUID(f.OperatorID)
	if err != nil {
		return errStudyAccess
	}
	principal := owner
	if c != nil && c.Action == "cancel" {
		principal = parseUUID(userID)
	}
	err = studyAccess(ctx, q, ws, id, principal)
	var task db.AgentTaskQueue
	switch {
	case errors.Is(err, pgx.ErrNoRows) || errors.Is(err, errStudyAccess):
		if c != nil {
			return errStudyAccess
		}
		studyflow.Fail(s, "The operator no longer has access to this issue.", false)
		changed = true
	case err != nil:
		return err
	case f.Status == "cancelled":
	case f.Scope != v.Scope:
		studyflow.Fail(s, "The issue changed. Review it before continuing manually.", false)
		changed = true
	case studyflow.Active(s):
		var progressed bool
		task, progressed, err = advanceStudy(ctx, tx, ws, id, owner, s)
		if err != nil {
			return err
		}
		changed = changed || progressed
	}
	if !changed {
		return nil
	}
	if err = studio.Save(ctx, tx, ws, id, &v); err != nil {
		return err
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	// A late completion cannot enter a failed or cancelled study, even if
	// cancellation races delivery, or the process exits before this effect.
	if previous != "" && (f.Status == "cancelled" || (f.Status == "failed" && !f.CanRetry)) {
		if old, parseErr := util.ParseUUID(previous); parseErr == nil {
			if _, cancelErr := h.TaskService.CancelTask(ctx, old); cancelErr != nil {
				slog.Debug("study turn could not be cancelled", "error", cancelErr)
			}
		}
	}
	if task.ID.Valid {
		h.TaskService.FinalizeChatTaskEnqueue(ctx, task)
	}
	return nil
}

func advanceStudy(ctx context.Context, tx pgx.Tx, ws, id, owner pgtype.UUID, s *researchbrief.State) (db.AgentTaskQueue, bool, error) {
	var empty db.AgentTaskQueue
	studyflow.Settle(s)
	if !studyflow.Active(s) {
		return empty, true, nil
	}
	t, err := studyflow.Next(s)
	if err != nil {
		studyflow.Fail(s, err.Error(), false)
		return empty, true, nil
	}
	if s.Flow.TaskID == "" {
		task, err := queueStudy(ctx, tx, ws, id, owner, s, t)
		if errors.Is(err, errStudyAgent) {
			studyflow.Fail(s, errStudyAgent.Error(), true)
			return empty, true, nil
		}
		return task, true, err
	}
	taskID, err := util.ParseUUID(s.Flow.TaskID)
	if err != nil {
		return empty, false, err
	}
	task, err := db.New(tx).GetAgentTask(ctx, taskID)
	if errors.Is(err, pgx.ErrNoRows) {
		studyflow.Fail(s, "The research task is no longer available.", true)
		return empty, true, nil
	}
	if err != nil {
		return empty, false, err
	}
	if !studyTaskMatches(&task, s, id, owner, t) {
		studyflow.Fail(s, "The task no longer matches this study.", false)
		return empty, true, nil
	}
	switch task.Status {
	case "failed", "cancelled":
		studyflow.Fail(s, "The agent task did not finish. Check the private chat before retrying.", true)
	case "completed":
		// A private chat may have been steered after delivery. Never accept
		// a response influenced by a second input as an independent turn.
		intact, err := studyInputMatches(ctx, db.New(tx), &task, t)
		if err != nil {
			return empty, false, err
		}
		if !intact {
			studyflow.Fail(s, "The original chat input changed during this step.", true)
			return empty, true, nil
		}
		var payload protocol.TaskCompletedPayload
		if json.Unmarshal(task.Result, &payload) != nil || (payload.TaskID != "" && payload.TaskID != s.Flow.TaskID) {
			studyflow.Fail(s, "The agent did not return a valid result.", true)
		} else if err = studyflow.Complete(s, s.Flow.TaskID, t.AgentID, payload.Output); err != nil {
			studyflow.Fail(s, "The result does not match the current step.", false)
		}
	default:
		return empty, false, nil
	}
	return empty, true, nil
}

// RunStudyFlows resumes persisted opt-in work after a restart. Multiple
// instances are safe: every update re-reads the cursor under Studio's lock.
// Release each page of IDs before acquiring a transaction from the pool.
func (h *Handler) RunStudyFlows(ctx context.Context) {
	ticker := time.NewTicker(4 * time.Second)
	defer ticker.Stop()
	var after pgtype.UUID
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			batch, err := h.studyPage(ctx, after)
			if err != nil {
				if ctx.Err() == nil {
					slog.Warn("research scan failed", "error", err)
				}
				continue
			}
			for _, item := range batch {
				if ctx.Err() != nil {
					return
				}
				turnCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
				err = h.updateStudy(turnCtx, item.ws, item.id, "", "", nil)
				cancel()
				if err != nil && !errors.Is(err, pgx.ErrNoRows) && ctx.Err() == nil {
					slog.Warn("research step failed", "error", err)
				}
				after = item.id
			}
			if len(batch) < studyPageSize {
				after = pgtype.UUID{}
			}
		}
	}
}

const studyPageSize = 64

type studyKey struct{ ws, id pgtype.UUID }

func (h *Handler) studyPage(ctx context.Context, after pgtype.UUID) ([]studyKey, error) {
	rows, err := h.DB.Query(ctx, `SELECT workspace_id,issue_id FROM issue_studio
 WHERE (data #>> '{research,flow,status}' = 'running'
    OR (data #>> '{research,flow,status}' = 'waiting_decision' AND data #>> '{research,status}' = 'verify'))
   AND ($1::uuid IS NULL OR issue_id>$1)
 ORDER BY issue_id LIMIT $2`, after, studyPageSize)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []studyKey
	for rows.Next() {
		var item studyKey
		if err = rows.Scan(&item.ws, &item.id); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}
