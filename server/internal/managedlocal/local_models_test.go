// Modified by Multica community fork contributors.

package managedlocal

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/multica-ai/multica/server/internal/localmodel"
	"github.com/google/uuid"
)

func TestStopDisablesRestoreEvenWhenWorkerCleanupTimesOut(t *testing.T) {
	root := t.TempDir()
	model := localmodel.Model{ID: uuid.NewString(), WorkspaceID: "workspace", OwnerID: "owner", Name: "Researcher", SHA256: strings.Repeat("a", 64), Enabled: true}
	dir := filepath.Join(root, "models", model.ID)
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(model)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "model.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	manager, err := localmodel.New(root)
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()
	cancelled := false
	service := &LocalModels{Manager: manager, workers: map[string]*localWorker{model.ID: {cancel: func() { cancelled = true }, done: make(chan struct{})}}}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err = service.Stop(ctx, model.WorkspaceID, model.OwnerID, model.ID); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected interrupted cleanup, got %v", err)
	}
	if !cancelled {
		t.Fatal("worker was not cancelled")
	}
	restarted, err := localmodel.New(root)
	if err != nil {
		t.Fatal(err)
	}
	defer restarted.Close()
	if len(restarted.EnabledModels()) != 0 {
		t.Fatal("explicitly stopped model would restart with the application")
	}
}
