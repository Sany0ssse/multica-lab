package handler

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/multica-ai/multica/server/internal/projectaccess"
	"github.com/multica-ai/multica/server/internal/researchbrief"
	"github.com/multica-ai/multica/server/internal/service"
	"github.com/multica-ai/multica/server/internal/studyflow"
	"github.com/multica-ai/multica/server/internal/util"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
	"github.com/multica-ai/multica/server/pkg/dbid"
	"github.com/multica-ai/multica/server/pkg/protocol"
)

const studyKind = "study_flow"

var errStudyAgent = errors.New("select an active private agent on your own runtime in this workspace")
var errStudyAccess = errors.New("study access denied")

type studyContext struct {
	IssueID  string `json:"study_issue_id"`
	Revision int    `json:"study_revision"`
}

func isStudyTask(t *db.AgentTaskQueue) bool {
	return t.TriggerEvidenceKind.String == studyKind
}

func studyAccess(ctx context.Context, q *db.Queries, ws, issueID, userID pgtype.UUID) error {
	issue, err := q.GetIssue(ctx, issueID)
	if err != nil {
		return err
	}
	if issue.WorkspaceID != ws {
		return errStudyAccess
	}
	m, err := q.GetMemberByUserAndWorkspace(ctx, db.GetMemberByUserAndWorkspaceParams{WorkspaceID: ws, UserID: userID})
	if err != nil {
		return err
	}
	if projectaccess.IsGuestRole(m.Role) {
		return errStudyAccess
	}
	hidden, err := projectaccess.ForMember(ctx, q, m)
	if err != nil {
		return err
	}
	if !hidden.CanSeeProject(issue.ProjectID) {
		return errStudyAccess
	}
	return nil
}

func ownsStudyAgent(agent db.Agent, rt db.AgentRuntime, ws, owner pgtype.UUID) bool {
	return owner.Valid && ws.Valid && agent.ID.Valid && agent.OwnerID == owner && agent.WorkspaceID == ws &&
		!agent.ArchivedAt.Valid && agent.PermissionMode == "private" && agent.RuntimeID.Valid &&
		agent.RuntimeID == rt.ID && rt.WorkspaceID == ws && rt.OwnerID == owner
}

func studyAgent(ctx context.Context, q *db.Queries, ws, owner pgtype.UUID, id string, lock bool) (db.Agent, error) {
	agentID, err := util.ParseUUID(id)
	if err != nil {
		return db.Agent{}, errStudyAgent
	}
	agent, err := q.GetAgent(ctx, agentID)
	if err != nil {
		return db.Agent{}, err
	}
	if agent.WorkspaceID != ws || agent.OwnerID != owner || !agent.RuntimeID.Valid {
		return db.Agent{}, errStudyAgent
	}
	var rt db.AgentRuntime
	if lock {
		rt, err = q.LockAgentRuntimeForClaimDelivery(ctx, agent.RuntimeID)
		if err == nil {
			agent, err = q.GetAgentForClaimUpdate(ctx, agentID)
		}
	} else {
		rt, err = q.GetAgentRuntime(ctx, agent.RuntimeID)
	}
	if err != nil {
		return db.Agent{}, err
	}
	if !ownsStudyAgent(agent, rt, ws, owner) {
		return db.Agent{}, errStudyAgent
	}
	return agent, nil
}

// Each turn is a single direct-chat input in a new private session. No issue
// comment, public session, shared project history or app overlay is created.
// The caller commits the task, user message and Studio cursor atomically.
func queueStudy(ctx context.Context, tx pgx.Tx, ws, id, owner pgtype.UUID, s *researchbrief.State, t studyflow.Turn) (db.AgentTaskQueue, error) {
	q := db.New(tx)
	var task db.AgentTaskQueue
	if _, err := q.LockWorkspaceForChatSessionCreate(ctx, ws); err != nil {
		return task, err
	}
	agent, err := studyAgent(ctx, q, ws, owner, t.AgentID, true)
	if errors.Is(err, pgx.ErrNoRows) {
		return task, errStudyAgent
	}
	if err != nil {
		return task, err
	}
	title := "Research · " + s.Status
	if s.Round != "" {
		title += " " + s.Round
	}
	session, err := q.CreateChatSession(ctx, db.CreateChatSessionParams{
		ID: dbid.NewV7(), WorkspaceID: ws, AgentID: agent.ID, CreatorID: owner, Title: title,
	})
	if err != nil {
		return task, err
	}
	marker, err := json.Marshal(studyContext{IssueID: uuidToString(id), Revision: s.Revision})
	if err != nil {
		return task, err
	}
	task, err = q.CreateChatTask(ctx, db.CreateChatTaskParams{
		ID: dbid.NewV7(), AgentID: agent.ID, RuntimeID: agent.RuntimeID, Priority: 2, ChatSessionID: session.ID,
		InitiatorUserID: owner, OriginatorUserID: owner, AccountableUserID: owner,
		ForceFreshSession: pgtype.Bool{Valid: true, Bool: true}, Context: marker,
		OriginatorSource:    pgtype.Text{Valid: true, String: studyKind},
		TriggerEvidenceKind: pgtype.Text{Valid: true, String: studyKind}, TriggerEvidenceRefID: session.ID,
	})
	if err != nil {
		return task, err
	}
	// Native retries would mint a new queue ID outside the study's retry budget.
	if _, err = tx.Exec(ctx, `UPDATE agent_task_queue SET max_attempts=1, quick_actions_disabled=true WHERE id=$1`, task.ID); err != nil {
		return task, err
	}
	task, err = q.SetChatTaskInputOwnerSelf(ctx, task.ID)
	if err != nil {
		return task, err
	}
	_, err = q.CreateChatMessage(ctx, db.CreateChatMessageParams{
		ID: dbid.NewV7(), ChatSessionID: session.ID, Role: "user", TaskID: task.ID, Content: t.Prompt,
		MessageKind: pgtype.Text{Valid: true, String: protocol.ChatMessageKindMessage},
	})
	if err != nil {
		return task, err
	}
	return task, studyflow.Bind(s, uuidToString(task.ID))
}

func studyTaskMatches(task *db.AgentTaskQueue, s *researchbrief.State, id, owner pgtype.UUID, t studyflow.Turn) bool {
	var marker studyContext
	return isStudyTask(task) && json.Unmarshal(task.Context, &marker) == nil && marker.IssueID == uuidToString(id) &&
		marker.Revision == s.Revision && s.Flow.TaskRevision == s.Revision && s.Flow.TaskID == uuidToString(task.ID) &&
		uuidToString(task.AgentID) == t.AgentID && task.InitiatorUserID == owner && task.OriginatorUserID == owner &&
		task.AccountableUserID == owner && uuidToString(owner) == s.Flow.OperatorID &&
		task.ForceFreshSession && task.ChatSessionID.Valid && task.TriggerEvidenceRefID == task.ChatSessionID &&
		task.ChatInputTaskID == task.ID && !task.IssueID.Valid && !task.AutopilotRunID.Valid
}

func studyInputMatches(ctx context.Context, q *db.Queries, task *db.AgentTaskQueue, t studyflow.Turn) (bool, error) {
	messages, err := q.ListChatInputMessages(ctx, task.ID)
	if err != nil {
		return false, err
	}
	return len(messages) == 1 && messages[0].ChatSessionID == task.ChatSessionID &&
		messages[0].Role == "user" && messages[0].Content == t.Prompt, nil
}

// buildStudyClaim runs for both claim APIs, before any agent secrets, custom
// instructions, workspace context, chat history or integration tools are read.
// Re-derive the exact expected prompt to reject steered or edited chat input.
func (h *Handler) buildStudyClaim(ctx context.Context, task *db.AgentTaskQueue, rt db.AgentRuntime, workspace string, resp *AgentTaskResponse) *claimBuildFailure {
	denied := func() *claimBuildFailure {
		return h.cancelClaimedTaskBeforeLaunch(ctx, task, "", "study_unavailable", "study turn unavailable")
	}
	var marker studyContext
	if json.Unmarshal(task.Context, &marker) != nil || uuidToString(rt.WorkspaceID) != workspace || rt.ID != task.RuntimeID {
		return denied()
	}
	id, err := util.ParseUUID(marker.IssueID)
	if err != nil {
		return denied()
	}
	var s researchbrief.State
	var scope string
	err = h.DB.QueryRow(ctx, `SELECT data->'research',studio_scope(i)
 FROM issue_studio st JOIN issue i ON i.id=st.issue_id AND i.workspace_id=st.workspace_id
 WHERE st.issue_id=$1 AND st.workspace_id=$2`, id, rt.WorkspaceID).Scan(&s, &scope)
	if errors.Is(err, pgx.ErrNoRows) {
		return denied()
	}
	if err != nil {
		return h.rejectClaimSourceLoad(ctx, task, err, "study", marker.IssueID)
	}
	if s.Flow == nil || s.Flow.Scope != scope {
		return denied()
	}
	// Pause stops subsequent turns, not the one already committed to the queue.
	if s.Flow.Status == "paused" {
		s.Flow.Status = "running"
	}
	t, err := studyflow.Next(&s)
	if err != nil || !studyTaskMatches(task, &s, id, rt.OwnerID, t) {
		return denied()
	}
	cs, err := h.Queries.GetChatSession(ctx, task.ChatSessionID)
	if err != nil {
		return h.rejectClaimSourceLoad(ctx, task, err, "study chat", uuidToString(task.ChatSessionID))
	}
	if cs.WorkspaceID != rt.WorkspaceID || cs.AgentID != task.AgentID || cs.CreatorID != rt.OwnerID || cs.ProjectID.Valid || cs.IsProjectChannel || cs.IsProjectMain {
		return denied()
	}
	intact, err := studyInputMatches(ctx, h.Queries, task, t)
	if err != nil {
		return h.rejectClaimSourceLoad(ctx, task, err, "study input", uuidToString(task.ID))
	}
	if !intact {
		return denied()
	}
	resp.WorkspaceID = workspace
	resp.StudyTurn = true
	resp.ChatSessionID = uuidToString(cs.ID)
	resp.ChatMessage = t.Prompt
	resp.Agent = &TaskAgentData{ID: t.AgentID, Name: t.Author}
	resp.ThreadName = "Research"
	return nil
}

func authorizeStudyDelivery(ctx context.Context, q *db.Queries, task *db.AgentTaskQueue, agent db.Agent, rt db.AgentRuntime, resp *AgentTaskResponse) error {
	denied := &service.ClaimDeliveryAuthzError{Reason: "error_project_access_revoked", Detail: "research access changed before delivery"}
	var marker studyContext
	if resp == nil || resp.Agent == nil || !ownsStudyAgent(agent, rt, rt.WorkspaceID, task.InitiatorUserID) ||
		json.Unmarshal(task.Context, &marker) != nil {
		return denied
	}
	id, err := util.ParseUUID(marker.IssueID)
	if err != nil {
		return denied
	}
	if err = studyAccess(ctx, q, rt.WorkspaceID, id, rt.OwnerID); err != nil {
		if errors.Is(err, errStudyAccess) || errors.Is(err, pgx.ErrNoRows) {
			return denied
		}
		return err
	}
	resp.RequestingUserName, resp.RequestingUserProfileDescription = "", ""
	resp.Agent.Model = agent.Model.String
	resp.Agent.ThinkingLevel = agent.ThinkingLevel.String
	resp.Agent.ServiceTier = agent.ServiceTier.String
	return nil
}
