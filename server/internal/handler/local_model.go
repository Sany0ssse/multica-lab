// Modified by Multica community fork contributors.

package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/multica-ai/multica/server/internal/localmodel"
)

type LocalModelService interface {
	ModelManager() *localmodel.Manager
	Register(context.Context, localmodel.Model, string) (localmodel.Model, error)
	Start(string, string, string) error
	Stop(context.Context, string, string, string) (localmodel.Model, error)
	WorkerError(string) string
	Restore()
	Close()
}

func (h *Handler) localModelOwner(w http.ResponseWriter, r *http.Request) (string, string, bool) {
	if isMachineCredentialActor(r) {
		writeError(w, http.StatusForbidden, humanActorOnlyMessage)
		return "", "", false
	}
	if h.LocalModels == nil {
		writeError(w, http.StatusServiceUnavailable, "local models are not enabled on this Multica installation")
		return "", "", false
	}
	workspace := ctxWorkspaceID(r.Context())
	member, ok := h.requireWorkspaceMember(w, r, workspace, "workspace not found")
	if !ok {
		return "", "", false
	}
	return workspace, uuidToString(member.UserID), true
}

func localModelError(w http.ResponseWriter, err error) {
	status := http.StatusBadRequest
	if errors.Is(err, localmodel.ErrNotFound) {
		status = http.StatusNotFound
	}
	writeError(w, status, err.Error())
}

func (h *Handler) ListLocalModels(w http.ResponseWriter, r *http.Request) {
	if h.LocalModels == nil {
		writeJSON(w, http.StatusOK, map[string]any{"enabled": false, "models": []localmodel.Model{}})
		return
	}
	workspace, owner, ok := h.localModelOwner(w, r)
	if !ok {
		return
	}
	models := h.LocalModels.ModelManager().List(workspace, owner)
	for i := range models {
		if err := h.LocalModels.WorkerError(models[i].ID); err != "" {
			models[i].Error = err
			models[i].State = "error"
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"enabled": true, "engine": h.LocalModels.ModelManager().Engine(), "models": models})
}

func (h *Handler) InstallLocalEngine(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := h.localModelOwner(w, r); !ok {
		return
	}
	engine, err := h.LocalModels.ModelManager().InstallEngine(r.Context())
	if err != nil {
		localModelError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, engine)
}

func (h *Handler) ImportLocalModel(w http.ResponseWriter, r *http.Request) {
	workspace, owner, ok := h.localModelOwner(w, r)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, localmodel.MaxModelBytes)
	model, err := h.LocalModels.ModelManager().Import(r.Context(), workspace, owner, r.URL.Query().Get("name"), r.Body)
	if err != nil {
		localModelError(w, err)
		return
	}
	model, err = h.LocalModels.Register(r.Context(), model, "offline")
	if err != nil {
		localModelError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, model)
}

func (h *Handler) BeginLocalModelUpload(w http.ResponseWriter, r *http.Request) {
	workspace, owner, ok := h.localModelOwner(w, r)
	if !ok {
		return
	}
	var in struct {
		Name  string `json:"name"`
		Bytes int64  `json:"bytes"`
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	d.DisallowUnknownFields()
	if d.Decode(&in) != nil {
		writeError(w, 400, "invalid model upload")
		return
	}
	u, err := h.LocalModels.ModelManager().BeginUpload(workspace, owner, in.Name, in.Bytes)
	if err != nil {
		localModelError(w, err)
		return
	}
	writeJSON(w, 201, u)
}

func (h *Handler) AppendLocalModelUpload(w http.ResponseWriter, r *http.Request) {
	workspace, owner, ok := h.localModelOwner(w, r)
	if !ok {
		return
	}
	offset, err := strconv.ParseInt(r.URL.Query().Get("offset"), 10, 64)
	if err != nil || offset < 0 {
		writeError(w, 400, "invalid upload offset")
		return
	}
	u, err := h.LocalModels.ModelManager().AppendUpload(workspace, owner, chi.URLParam(r, "uploadId"), offset, http.MaxBytesReader(w, r.Body, localmodel.UploadChunkBytes))
	if err != nil {
		localModelError(w, err)
		return
	}
	writeJSON(w, 200, u)
}

func (h *Handler) FinishLocalModelUpload(w http.ResponseWriter, r *http.Request) {
	workspace, owner, ok := h.localModelOwner(w, r)
	if !ok {
		return
	}
	model, err := h.LocalModels.ModelManager().FinishUpload(r.Context(), workspace, owner, chi.URLParam(r, "uploadId"))
	if err != nil {
		localModelError(w, err)
		return
	}
	model, err = h.LocalModels.Register(r.Context(), model, "offline")
	if err != nil {
		localModelError(w, err)
		return
	}
	writeJSON(w, 201, model)
}

func (h *Handler) CancelLocalModelUpload(w http.ResponseWriter, r *http.Request) {
	workspace, owner, ok := h.localModelOwner(w, r)
	if !ok {
		return
	}
	err := h.LocalModels.ModelManager().CancelUpload(workspace, owner, chi.URLParam(r, "uploadId"))
	if err != nil && !errors.Is(err, localmodel.ErrNotFound) {
		localModelError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) StartLocalModel(w http.ResponseWriter, r *http.Request) {
	workspace, owner, ok := h.localModelOwner(w, r)
	if !ok {
		return
	}
	if err := h.LocalModels.Start(workspace, owner, chi.URLParam(r, "modelId")); err != nil {
		localModelError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]bool{"accepted": true})
}

func (h *Handler) CheckLocalModelTools(w http.ResponseWriter, r *http.Request) {
	workspace, owner, ok := h.localModelOwner(w, r)
	if !ok {
		return
	}
	check, err := h.LocalModels.ModelManager().CheckTools(r.Context(), workspace, owner, chi.URLParam(r, "modelId"))
	if err != nil {
		localModelError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, check)
}

func (h *Handler) StopLocalModel(w http.ResponseWriter, r *http.Request) {
	workspace, owner, ok := h.localModelOwner(w, r)
	if !ok {
		return
	}
	model, err := h.LocalModels.Stop(r.Context(), workspace, owner, chi.URLParam(r, "modelId"))
	if err != nil {
		localModelError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, model)
}

func (h *Handler) UpdateLocalModel(w http.ResponseWriter, r *http.Request) {
	workspace, owner, ok := h.localModelOwner(w, r)
	if !ok {
		return
	}
	var in struct {
		Name        string `json:"name"`
		ContextSize int    `json:"context_size"`
		GPULayers   int    `json:"gpu_layers"`
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	d.DisallowUnknownFields()
	if d.Decode(&in) != nil {
		writeError(w, http.StatusBadRequest, "invalid local model settings")
		return
	}
	id := chi.URLParam(r, "modelId")
	model, err := h.LocalModels.ModelManager().Get(workspace, owner, id)
	if err != nil {
		localModelError(w, err)
		return
	}
	model, err = h.LocalModels.ModelManager().Configure(workspace, owner, id, in.Name, model.RuntimeID, in.ContextSize, in.GPULayers)
	if err != nil {
		localModelError(w, err)
		return
	}
	model, err = h.LocalModels.Register(r.Context(), model, "offline")
	if err != nil {
		localModelError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, model)
}
