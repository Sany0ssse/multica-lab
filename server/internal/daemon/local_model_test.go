// Modified by Multica community fork contributors.
package daemon

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/multica-ai/multica/server/internal/localmodel"
)

func TestManagedLocalWorkerClaimsOnlyAssignedRuntime(t *testing.T) {
	root := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	claimed := make(chan struct{}, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer synthetic" ||
			!strings.Contains(r.Header.Get("X-Client-Capabilities"), "managed-local-v1") {
			t.Error("missing managed worker identity")
		}
		if r.URL.Path == "/api/daemon/tasks/claim" {
			body, _ := io.ReadAll(r.Body)
			if !strings.Contains(string(body), `"runtime_ids":["bound-runtime"]`) {
				t.Errorf("unexpected claim %s", body)
			}
			select {
			case claimed <- struct{}{}:
			default:
			}
			cancel()
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"tasks":[]}`))
	}))
	defer server.Close()
	d := New(Config{
		ManagedLocal:    &localmodel.Binding{WorkspaceID: "workspace", OwnerID: "owner"},
		ManagedLocalCLI: filepath.Join(root, "multica"), WorkspacesRoot: root,
		ServerBaseURL: server.URL, DaemonID: "managed", MaxConcurrentTasks: 1,
		PollInterval: time.Second, HeartbeatInterval: time.Minute,
	}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	rt := Runtime{ID: "bound-runtime", Provider: "local"}
	health := d.managedLocalHealthHandler()
	for _, path := range []string{"/shutdown", "/apps/cli/activate", "/repo/git-credential", "/environments/start"} {
		rec := httptest.NewRecorder()
		health.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, nil))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("standalone daemon endpoint exposed at %s", path)
		}
	}
	if err := d.RunManagedLocal(ctx, "synthetic", rt, "other"); err == nil {
		t.Fatal("wrong workspace allowed")
	}
	if err := d.RunManagedLocal(ctx, "synthetic", rt, "workspace"); !errors.Is(err, context.Canceled) || len(claimed) != 1 {
		t.Fatal("expected a single synthetic queue claim", err)
	}
	env := map[string]string{"MULTICA_TASK_CONFIG_ROOT": root, "MULTICA_CLI_PATH": "untrusted"}
	d.configureLocalCLI(env)
	if env["MULTICA_CLI_PATH"] != d.cfg.ManagedLocalCLI || env["HOME"] != root || env["USERPROFILE"] != root ||
		env["APPDATA"] != root || env["LOCALAPPDATA"] != root || env["XDG_CONFIG_HOME"] != root {
		t.Fatal("worker retained a personal CLI or home")
	}
	if managedLocalDirectoryPolicy(Task{ProjectResources: []ProjectResourceData{{ResourceType: "local_directory"}}}) == nil {
		t.Fatal("managed local runtime accepted a user working directory")
	}
}
