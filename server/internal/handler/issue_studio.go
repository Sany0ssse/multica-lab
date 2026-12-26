package handler

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/multica-ai/multica/server/internal/projectaccess"
	"github.com/multica-ai/multica/server/internal/studio"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
)

func (h *Handler) studioHumanIssue(w http.ResponseWriter, r *http.Request, _ bool) (*db.Issue, bool) {
	if isMachineCredentialActor(r) || r.Header.Get("X-Agent-ID") != "" || r.Header.Get("X-Task-ID") != "" {
		writeError(w, 403, "a human member is required")
		return nil, false
	}
	issue, ok := h.loadIssueForUser(w, r, chi.URLParam(r, "id"))
	if !ok {
		return nil, false
	}
	ws := uuidToString(issue.WorkspaceID)
	m, ok := h.requireWorkspaceMember(w, r, ws, "workspace not found")
	if !ok {
		return nil, false
	}
	actor, _ := h.resolveActor(r, requestUserID(r), ws)
	if actor != "member" || projectaccess.IsGuestRole(m.Role) {
		writeError(w, 403, "a human member is required")
		return nil, false
	}
	return &issue, true
}

// IssueStudio is operator-only. Task tokens may never approve their own work,
// change acceptance rules or promote their own output into project lessons.
func (h *Handler) IssueStudio(w http.ResponseWriter, r *http.Request) {
	issue, ok := h.studioHumanIssue(w, r, r.Method == http.MethodPost)
	if !ok {
		return
	}
	var command *studio.Command
	if r.Method == http.MethodPost {
		command = &studio.Command{}
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 96<<10))
		d.DisallowUnknownFields()
		if d.Decode(command) != nil || d.Decode(new(any)) != io.EOF {
			writeError(w, 400, "invalid studio command")
			return
		}
	}
	if command != nil {
		command.OperatorID = requestUserID(r)
		if command.Action == "interface_run" && !interfaceAvailable(issue.WorkspaceID, issue.ID) {
			writeError(w, 400, "no browser plan configured for this issue")
			return
		}
	}
	ctx := r.Context()
	tx, err := h.TxStarter.Begin(ctx)
	if err != nil {
		writeError(w, 500, "studio unavailable")
		return
	}
	defer tx.Rollback(ctx)
	var task db.AgentTaskQueue
	if command == nil {
		_, err = tx.Exec(ctx, "SET TRANSACTION ISOLATION LEVEL REPEATABLE READ, READ ONLY")
	} else {
		_, err = studio.Lock(ctx, tx, issue.WorkspaceID, issue.ID)
	}
	if err == nil {
		err = studyAccess(ctx, db.New(tx), issue.WorkspaceID, issue.ID, parseUUID(requestUserID(r)))
		if err == nil {
			current, e := db.New(tx).GetIssue(ctx, issue.ID)
			if e != nil {
				err = e
			} else if issue.ProjectID != current.ProjectID {
				err = studio.ErrConflict
			}
		}
	}
	var manage bool
	if err == nil && issue.ProjectID.Valid {
		q := db.New(tx)
		var member db.Member
		member, err = q.GetMemberByUserAndWorkspace(ctx, db.GetMemberByUserAndWorkspaceParams{WorkspaceID: issue.WorkspaceID, UserID: parseUUID(requestUserID(r))})
		if err == nil {
			manage = projectaccess.IsManagerRole(member.Role)
			if !manage {
				project, e := q.GetProjectInWorkspace(ctx, db.GetProjectInWorkspaceParams{ID: issue.ProjectID, WorkspaceID: issue.WorkspaceID})
				if e != nil {
					err = e
				} else if project.Visibility == projectaccess.VisibilityPrivate {
					manager, e := q.GetProjectAccessManager(ctx, db.GetProjectAccessManagerParams{ProjectID: project.ID, WorkspaceID: issue.WorkspaceID})
					if e != nil && !errors.Is(e, pgx.ErrNoRows) {
						err = e
					}
					manage = manager.Valid && manager == member.UserID
				}
			}
		}
	}
	if err == nil && command != nil && (command.Action == "approve" || command.Action == "forget") && !manage {
		writeError(w, 403, "project approval requires a manager")
		return
	}
	if err == nil && command != nil && strings.HasPrefix(command.Action, "pipeline_") {
		task, err = h.startDelivery(ctx, tx, *issue, command)
		command = nil
	}
	var view studio.View
	if err == nil {
		view, err = studio.Load(ctx, tx, issue.WorkspaceID, issue.ID, r.URL.Query().Get("lang"), command)
	}
	if err == nil {
		err = tx.Commit(ctx)
	}
	switch {
	case errors.Is(err, pgx.ErrNoRows), errors.Is(err, errStudyAccess):
		writeError(w, 404, "issue not found")
	case errors.Is(err, studio.ErrConflict):
		writeError(w, 409, err.Error())
	case errors.Is(err, studio.ErrInput):
		writeError(w, 400, err.Error())
	case err != nil:
		slog.Error("studio operation failed", "error", err)
		writeError(w, 500, "studio unavailable")
	default:
		if task.ID.Valid {
			h.TaskService.FinalizeStudioTask(ctx, task)
		}
		w.Header().Set("Cache-Control", "private, no-store")
		view.CanManageLessons = manage
		view.InterfaceAvailable = interfaceAvailable(issue.WorkspaceID, issue.ID)
		writeJSON(w, 200, view)
	}
}
