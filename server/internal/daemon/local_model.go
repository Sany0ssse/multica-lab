// Modified by Multica community fork contributors.

package daemon

import (
	"context"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/multica-ai/multica/server/internal/daemon/execenv"
	"github.com/multica-ai/multica/server/pkg/agent"
	"github.com/multica-ai/multica/server/pkg/protocol"
)

func managedLocalDirectoryPolicy(task Task) error {
	for _, resource := range task.ProjectResources {
		if strings.EqualFold(strings.TrimSpace(resource.ResourceType), "local_directory") {
			return errors.New("managed local agents require a private task directory")
		}
	}
	return nil
}

// RunManagedLocal connects one application-owned model to the ordinary queue.
// It never discovers user CLIs, reads an owner PAT or updates itself. The server
// supplies an ephemeral workspace/daemon credential and the already-owned row.
func (d *Daemon) RunManagedLocal(parent context.Context, token string, rt Runtime, workspace string) error {
	if d.cfg.ManagedLocal == nil || token == "" || rt.Provider != "local" || workspace != d.cfg.ManagedLocal.WorkspaceID {
		return errors.New("invalid managed local worker")
	}
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	d.cancelFunc = cancel
	d.rootCtx = ctx
	d.setLifecycleCtx(ctx)
	d.client.SetToken(token)
	if !filepath.IsAbs(d.cfg.ManagedLocalCLI) {
		return errors.New("managed local runtime requires an absolute Multica CLI path")
	}
	// This daemon is embedded in the API process. Preparation must run the
	// bundled CLI helper, never re-execute the API (or a test executable).
	d.executionEnvironmentCommand = func() ([]string, error) {
		return []string{d.cfg.ManagedLocalCLI, execenv.PreparationHelperArg}, nil
	}
	d.workspaces[workspace] = newWorkspaceState(workspace, []string{rt.ID}, "", nil, nil)
	d.runtimeIndex[rt.ID] = rt
	ln, err := d.listenHealth()
	if err != nil {
		return err
	}
	d.cfg.HealthPort = ln.Addr().(*net.TCPAddr).Port
	defer d.deregisterRuntimes()
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); d.serveManagedLocalHealth(ctx, ln) }()
	go func() { defer wg.Done(); d.heartbeatLoop(ctx) }()
	d.ready.Store(true)
	err = d.pollLoop(ctx, nil)
	cancel()
	wg.Wait()
	return err
}

// Embedded workers have no desktop controller. Do not mount the standalone
// daemon's CLI activation, checkout, credential, storage or shutdown routes.
func (d *Daemon) managedLocalHealthHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if d.ready.Load() {
			_, _ = w.Write([]byte(`{"status":"running"}`))
		} else {
			_, _ = w.Write([]byte(`{"status":"starting"}`))
		}
	})
	return mux
}

func (d *Daemon) serveManagedLocalHealth(ctx context.Context, ln net.Listener) {
	srv := &http.Server{Handler: d.managedLocalHealthHandler(), ReadHeaderTimeout: 5 * time.Second}
	stop := context.AfterFunc(ctx, func() { _ = srv.Close() })
	defer stop()
	if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		d.logger.Warn("local worker health endpoint closed", "error", err)
	}
}

// ManagedLocalCapabilities does not advertise a subscription-only runtime.
func ManagedLocalCapabilities() []string {
	caps := []string{}
	for _, cap := range daemonCommonCapabilities() {
		if cap != protocol.DaemonCapabilityLarkCLIAutoInstallV1 && cap != protocol.DaemonCapabilityGithubStarV1 {
			caps = append(caps, cap)
		}
	}
	return append(caps, "managed-local-v1")
}

func (d *Daemon) localModelCatalog(ctx context.Context, rt Runtime, requestID string) bool {
	if rt.Provider != "local" || d.cfg.ManagedLocal == nil {
		return false
	}
	b := d.cfg.ManagedLocal
	model, err := b.Manager.Get(b.WorkspaceID, b.OwnerID, b.ModelID)
	if err != nil {
		d.reportModelListResult(ctx, rt, requestID, map[string]any{"status": "failed", "error": err.Error()})
		return true
	}
	d.reportModelListResult(ctx, rt, requestID, map[string]any{"status": "completed", "models": []agent.Model{{ID: model.ModelID(), Label: model.Name, Default: true}}})
	return true
}

func (d *Daemon) configureLocalCLI(env map[string]string) {
	if d.cfg.ManagedLocal == nil || d.cfg.ManagedLocalCLI == "" {
		return
	}
	// The managed launcher, not the model, selects the platform CLI directory.
	env["MULTICA_CLI_PATH"] = d.cfg.ManagedLocalCLI
	env["PATH"] = filepath.Dir(d.cfg.ManagedLocalCLI) + string(filepath.ListSeparator) + os.Getenv("PATH")
	// Do not let shell tools discover a personal CLI profile in the server's home.
	if root := env["MULTICA_TASK_CONFIG_ROOT"]; filepath.IsAbs(root) {
		env["HOME"], env["USERPROFILE"] = root, root
		env["APPDATA"], env["LOCALAPPDATA"] = root, root
		env["XDG_CONFIG_HOME"], env["XDG_DATA_HOME"] = root, root
	}
}
