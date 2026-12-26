package handler

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/multica-ai/multica/server/internal/teaminsights"
)

// GetTeamInsights serves human workspace members only. Empty and restricted
// projects cannot be distinguished by probing the filter.
func (h *Handler) GetTeamInsights(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	workspaceID := h.resolveWorkspaceID(r)
	m, ok := h.workspaceMember(w, r, workspaceID)
	if !ok {
		return
	}
	actor, id := h.resolveActor(r, requestUserID(r), workspaceID)
	if actor != "member" || id != uuidToString(m.UserID) || workspaceID != uuidToString(m.WorkspaceID) || !roleAllowed(m.Role, "owner", "admin", "member") {
		writeError(w, http.StatusForbidden, "workspace member required")
		return
	}
	project, ok := parseProjectIDParam(w, r)
	if !ok {
		return
	}
	params := r.URL.Query()
	limit := 0
	if days := h.dashboardHistoryLimitForClient(r.Context(), workspaceID); days != nil {
		limit = *days
		w.Header().Set(HeaderDashboardHistoryLimit, strconv.Itoa(limit))
	}
	loc := loadViewingLocation(h.resolveViewingTZ(r))
	window, err := teaminsights.Period(dayWindowNow(), loc, params.Get("from"), params.Get("to"), limit)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	hidden, ok := h.requestHiddenProjects(w, r, workspaceID)
	if !ok {
		return
	}
	restricted, ok := h.dashboardRestrictedAgents(w, r, workspaceID, m.Role)
	if !ok {
		return
	}
	scope := teaminsights.Scope{Workspace: m.WorkspaceID, Viewer: m.UserID, Project: project, Hidden: hidden.Param()}
	for id := range restricted {
		scope.Restricted = append(scope.Restricted, id)
	}
	data, err := teaminsights.Read(r.Context(), h.DB, scope, window)
	if err != nil {
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			writeError(w, http.StatusNotFound, "project or workspace not found")
		case errors.Is(err, teaminsights.ErrSize):
			writeError(w, http.StatusUnprocessableEntity, err.Error())
		default:
			if !writeQueryCancellation(w, r, err) {
				writeError(w, http.StatusInternalServerError, "could not load team insights")
			}
		}
		return
	}
	writeJSON(w, http.StatusOK, data)
}
