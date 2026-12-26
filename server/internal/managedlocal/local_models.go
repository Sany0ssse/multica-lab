// Modified by Multica community fork contributors.

package managedlocal

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/multica-ai/multica/server/internal/auth"
	"github.com/multica-ai/multica/server/internal/daemon"
	"github.com/multica-ai/multica/server/internal/localmodel"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
)

type localWorker struct {
	cancel context.CancelFunc
	done   chan struct{}
	err    string
}

func (s *LocalModels) ModelManager() *localmodel.Manager { return s.Manager }

type LocalModels struct {
	Manager                           *localmodel.Manager
	root, serverURL, cliPath, version string
	q                                 *db.Queries
	pool                              *pgxpool.Pool
	ctx                               context.Context
	cancel                            context.CancelFunc
	mu                                sync.Mutex
	workers                           map[string]*localWorker
}

func NewLocalModels(root, serverURL, cliPath, version string, pool *pgxpool.Pool) (*LocalModels, error) {
	if !filepath.IsAbs(root) {
		return nil, errors.New("MULTICA_LOCAL_MODELS_ROOT must be an absolute private directory")
	}
	m, err := localmodel.New(root)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &LocalModels{Manager: m, root: root, serverURL: serverURL, cliPath: cliPath, version: version, pool: pool, q: db.New(pool), ctx: ctx, cancel: cancel, workers: map[string]*localWorker{}}, nil
}

func localUUID(id string) (pgtype.UUID, error) {
	u, err := uuid.Parse(id)
	return pgtype.UUID{Bytes: u, Valid: err == nil}, err
}

func (s *LocalModels) Register(ctx context.Context, model localmodel.Model, status string) (localmodel.Model, error) {
	w, err := localUUID(model.WorkspaceID)
	if err != nil {
		return model, err
	}
	owner, err := localUUID(model.OwnerID)
	if err != nil {
		return model, err
	}
	// Import and resume recheck ownership in the database. Files alone cannot
	// resurrect access after workspace membership has been revoked.
	var allowed bool
	if err = s.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM member WHERE workspace_id=$1 AND user_id=$2)`, w, owner).Scan(&allowed); err != nil {
		return model, err
	}
	if !allowed {
		return model, errors.New("workspace membership is required")
	}
	metadata, _ := json.Marshal(map[string]any{"version": localmodel.EngineVersion, "cli_version": s.version, "capabilities": daemon.ManagedLocalCapabilities(), "local_model_id": model.ID, "model_sha256": model.SHA256, "managed_by": "multica"})
	row, err := s.q.UpsertAgentRuntime(ctx, db.UpsertAgentRuntimeParams{WorkspaceID: w, DaemonID: pgtype.Text{String: "local-model-" + model.ID, Valid: true}, Name: model.Name, RuntimeMode: "local", Provider: "local", Status: status, DeviceInfo: "Multica · llama.cpp", Metadata: metadata, OwnerID: owner, RequiredOwnerID: owner})
	if err != nil {
		return model, err
	}
	id := uuid.UUID(row.ID.Bytes).String()
	if model.RuntimeID != id {
		model, err = s.Manager.Configure(model.WorkspaceID, model.OwnerID, model.ID, model.Name, id, model.ContextSize, model.GPULayers)
	}
	return model, err
}

// Start is asynchronous: the page polls actual startup state and remains usable
// while large model weights load. It never holds a browser request open.
func (s *LocalModels) Start(workspace, owner, id string) error {
	model, err := s.Manager.Get(workspace, owner, id)
	if err != nil {
		return err
	}
	if info, e := os.Stat(s.cliPath); !filepath.IsAbs(s.cliPath) || e != nil || !info.Mode().IsRegular() {
		return errors.New("set MULTICA_LOCAL_CLI_PATH to the absolute path of this build's Multica CLI")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if worker := s.workers[id]; worker != nil {
		select {
		case <-worker.done:
		default:
			return nil
		}
	}
	ctx, cancel := context.WithCancel(s.ctx)
	worker := &localWorker{cancel: cancel, done: make(chan struct{})}
	s.workers[id] = worker
	go func() {
		defer close(worker.done)
		err := s.run(ctx, model)
		if err != nil && ctx.Err() == nil {
			s.mu.Lock()
			worker.err = err.Error()
			s.mu.Unlock()
			slog.Warn("local model worker stopped", "model_id", id, "error", err)
		}
	}()
	return nil
}

func (s *LocalModels) run(ctx context.Context, model localmodel.Model) error {
	ctx, cancelWorker := context.WithCancel(ctx)
	defer cancelWorker()
	model, err := s.Register(ctx, model, "offline")
	if err != nil {
		return err
	}
	if _, err = s.Manager.Start(ctx, model.WorkspaceID, model.OwnerID, model.ID); err != nil {
		return err
	}
	defer func() {
		stopCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_, _ = s.Manager.Suspend(stopCtx, model.WorkspaceID, model.OwnerID, model.ID)
	}()
	if _, err = s.Register(ctx, model, "online"); err != nil {
		return err
	}
	runtimeUUID, _ := localUUID(model.RuntimeID)
	defer func() {
		stopCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = s.q.SetAgentRuntimeOffline(stopCtx, runtimeUUID)
	}()
	ownerID, err := localUUID(model.OwnerID)
	if err != nil {
		return err
	}
	credential, err := auth.GenerateDaemonToken()
	if err != nil {
		return err
	}
	workspaceUUID, _ := localUUID(model.WorkspaceID)
	daemonID := "local-model-" + model.ID
	_, err = s.q.CreateDaemonToken(ctx, db.CreateDaemonTokenParams{OwnerID: ownerID, TokenHash: auth.HashToken(credential), WorkspaceID: workspaceUUID, DaemonID: daemonID, ExpiresAt: pgtype.Timestamptz{Time: time.Now().Add(30 * 24 * time.Hour), Valid: true}})
	if err != nil {
		return err
	}
	defer func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = s.pool.Exec(cleanupCtx, `DELETE FROM daemon_token WHERE token_hash=$1`, auth.HashToken(credential))
	}()
	binding := &localmodel.Binding{Manager: s.Manager, WorkspaceID: model.WorkspaceID, OwnerID: model.OwnerID, ModelID: model.ID}
	authorityErr := make(chan error, 1)
	go func() {
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				// Refresh only this still-valid credential. A revoked token or
				// membership is never recreated by a running worker.
				checkCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
				result, e := s.pool.Exec(checkCtx, `UPDATE daemon_token SET expires_at=now()+interval '30 days' WHERE token_hash=$1 AND workspace_id=$2 AND owner_id=$3 AND expires_at>now() AND EXISTS(SELECT 1 FROM member WHERE workspace_id=$2 AND user_id=$3)`, auth.HashToken(credential), model.WorkspaceID, model.OwnerID)
				cancel()
				if e != nil || result.RowsAffected() != 1 {
					if e == nil {
						e = errors.New("local runtime access was revoked")
					}
					authorityErr <- e
					cancelWorker()
					return
				}
			}
		}
	}()
	cfg := daemon.Config{ManagedLocal: binding, ManagedLocalCLI: s.cliPath, ServerBaseURL: s.serverURL, DaemonID: daemonID, DeviceName: "Multica local models", CLIVersion: s.version, WorkspacesRoot: filepath.Join(s.root, "workspaces", model.ID), MaxConcurrentTasks: 1, PollInterval: 2 * time.Second, WSClaimPollInterval: 3 * time.Minute, HeartbeatInterval: 10 * time.Second, AgentIdleWatchdog: 10 * time.Minute, AgentToolWatchdog: 3 * time.Minute, Agents: map[string]daemon.AgentEntry{"local": {Path: s.cliPath, Model: model.ModelID()}}}
	d := daemon.New(cfg, slog.Default())
	engineResult := make(chan error, 1)
	go func() {
		engineResult <- s.Manager.Wait(ctx, model.WorkspaceID, model.OwnerID, model.ID)
		cancelWorker()
	}()
	workerErr := d.RunManagedLocal(ctx, credential, daemon.Runtime{ID: model.RuntimeID, Name: model.Name, Provider: "local", Status: "online"}, model.WorkspaceID)
	cancelWorker()
	engineErr := <-engineResult
	select {
	case err := <-authorityErr:
		return err
	default:
	}
	if engineErr != nil && !errors.Is(engineErr, context.Canceled) {
		return engineErr
	}
	return workerErr
}

// Called only after the API listener is available. Each worker rechecks current
// workspace membership before starting inference or reclaiming its queue.
func (s *LocalModels) Restore() {
	for _, model := range s.Manager.EnabledModels() {
		if err := s.Start(model.WorkspaceID, model.OwnerID, model.ID); err != nil {
			slog.Warn("local model restore failed", "model_id", model.ID, "error", err)
		}
	}
}

func (s *LocalModels) Stop(ctx context.Context, workspace, owner, id string) (localmodel.Model, error) {
	if _, err := s.Manager.Get(workspace, owner, id); err != nil {
		return localmodel.Model{}, err
	}
	s.mu.Lock()
	worker := s.workers[id]
	if worker != nil {
		worker.cancel()
	}
	s.mu.Unlock()
	// Persist the explicit stop before waiting for task cleanup. A cancelled
	// HTTP request must not leave this model enabled for the next app restart.
	if _, err := s.Manager.Stop(ctx, workspace, owner, id); err != nil {
		return localmodel.Model{}, err
	}
	if worker != nil {
		select {
		case <-ctx.Done():
			return localmodel.Model{}, ctx.Err()
		case <-worker.done:
		}
		s.mu.Lock()
		worker.err = ""
		s.mu.Unlock()
	}
	return s.Manager.Get(workspace, owner, id)
}

func (s *LocalModels) WorkerError(id string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if w := s.workers[id]; w != nil {
		return w.err
	}
	return ""
}
func (s *LocalModels) Close() {
	s.cancel()
	s.mu.Lock()
	wait := []chan struct{}{}
	for _, w := range s.workers {
		wait = append(wait, w.done)
	}
	s.mu.Unlock()
	for _, done := range wait {
		<-done
	}
	s.Manager.Close()
}
