package service

import (
	"context"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/multica-ai/multica/server/internal/attribution"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
	"github.com/multica-ai/multica/server/pkg/dbid"
	"github.com/multica-ai/multica/server/pkg/protocol"
)

// EnqueueStudioTask binds a human-initiated phase and its cursor in one
// transaction. The issue's actual assignee, status and workflow are retained.
func (s *TaskService) EnqueueStudioTask(ctx context.Context, tx pgx.Tx, i db.Issue, a db.Agent, user pgtype.UUID, note, sha string) (db.AgentTaskQueue, error) {
	q := db.New(tx)
	attr := attribution.ClassifyDirect(attribution.DirectFacts{IssueID: i.ID, ActorUserID: user})
	if err := guardRunProjectsAccess(ctx, q, i.WorkspaceID, a, attr.UserID, attr.AccountableUserID, i.ProjectID); err != nil {
		return db.AgentTaskQueue{}, err
	}
	source, delegated, kind, ref := attributionCreateParams(attr)
	return q.CreateAgentTask(ctx, db.CreateAgentTaskParams{
		ID: dbid.NewV7(), AgentID: a.ID, RuntimeID: a.RuntimeID, IssueID: i.ID, Priority: priorityToInt(i.Priority),
		ForceFreshSession: pgtype.Bool{Bool: true, Valid: true}, HandoffNote: pgtype.Text{String: note, Valid: true},
		OriginatorUserID: attr.UserID, AccountableUserID: attr.AccountableUserID, RuleVersionID: attr.RuleVersionID,
		OriginatorSource: source, DelegatedFromTaskID: delegated, TriggerEvidenceKind: kind, TriggerEvidenceRefID: ref,
		HeadSha: pgtype.Text{String: sha, Valid: sha != ""},
	})
}

func (s *TaskService) FinalizeStudioTask(ctx context.Context, task db.AgentTaskQueue) {
	s.broadcastTaskEvent(ctx, protocol.EventTaskQueued, task)
	s.NotifyTaskEnqueued(ctx, task)
}
