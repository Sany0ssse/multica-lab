// Modified by Multica community fork contributors.

//go:build agentintegration

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/multica-ai/multica/server/internal/analytics"
	"github.com/multica-ai/multica/server/internal/events"
	"github.com/multica-ai/multica/server/internal/localmodel"
	"github.com/multica-ai/multica/server/internal/managedlocal"
	"github.com/multica-ai/multica/server/internal/realtime"
)

// Full HTTP/queue/model/CLI acceptance, explicitly opt-in and isolated from the
// user's workspace. A fake inference server cannot satisfy this test.
func TestManagedLocalAgentRealBoard(t *testing.T) {
	if os.Getenv("MULTICA_RUN_REAL_AGENT_SMOKE") != "1" {
		t.Skip("explicit real-agent opt-in required")
	}
	file, cli := os.Getenv("MULTICA_LOCAL_TEST_GGUF"), os.Getenv("MULTICA_LOCAL_TEST_CLI")
	if file == "" || cli == "" {
		t.Skip("real local GGUF and platform CLI required")
	}
	dbURL, _ := url.Parse(os.Getenv("DATABASE_URL"))
	if dbURL == nil || (dbURL.Hostname() != "127.0.0.1" && dbURL.Hostname() != "localhost") || !strings.HasPrefix(dbURL.Path, "/multica_local_model_test_") {
		t.Fatal("isolated local test database required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Minute)
	defer cancel()
	root := t.TempDir()
	if cached := os.Getenv("MULTICA_LOCAL_TEST_ENGINE"); cached != "" {
		if err := os.CopyFS(filepath.Join(root, "engine"), os.DirFS(cached)); err != nil {
			t.Fatal(err)
		}
	}
	hub := realtime.NewHub()
	go hub.Run()
	bus := events.New()
	registerListeners(bus, hub)
	router, h := NewRouterWithOptions(testPool, hub, bus, analytics.NoopClient{}, nil, RouterOptions{})
	server := httptest.NewServer(router)
	defer server.Close()
	models, err := managedlocal.NewLocalModels(root, server.URL, cli, "dev", testPool)
	if err != nil {
		t.Fatal(err)
	}
	defer models.Close()
	h.LocalModels = models
	request := func(method, path string, body any) []byte {
		t.Helper()
		var reader io.Reader
		if body != nil {
			raw, _ := json.Marshal(body)
			reader = bytes.NewReader(raw)
		}
		req, _ := http.NewRequestWithContext(ctx, method, server.URL+path, reader)
		req.Header.Set("Authorization", "Bearer "+testToken)
		req.Header.Set("X-Workspace-ID", testWorkspaceID)
		req.Header.Set("Content-Type", "application/json")
		resp, e := http.DefaultClient.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		defer resp.Body.Close()
		data, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			t.Fatalf("%s %s: %d %.2000s", method, path, resp.StatusCode, data)
		}
		return data
	}
	if _, err = models.Manager.InstallEngine(ctx); err != nil {
		t.Fatal(err)
	}
	weights, err := os.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	model, err := models.Manager.Import(ctx, testWorkspaceID, testUserID, "Local acceptance model", weights)
	weights.Close()
	if err != nil {
		t.Fatal(err)
	}
	model, err = models.Manager.Configure(model.WorkspaceID, model.OwnerID, model.ID, model.Name, "", 16384, -1)
	if err != nil {
		t.Fatal(err)
	}
	model, err = models.Register(ctx, model, "offline")
	if err != nil {
		t.Fatal(err)
	}
	request("POST", "/api/local-models/"+model.ID+"/start", nil)
	deadline := time.Now().Add(5 * time.Minute)
	for {
		current, e := models.Manager.Get(model.WorkspaceID, model.OwnerID, model.ID)
		if e != nil {
			t.Fatal(e)
		}
		if current.State == "ready" {
			break
		}
		if msg := models.WorkerError(model.ID); msg != "" {
			t.Fatal(msg)
		}
		if time.Now().After(deadline) {
			t.Fatal("model did not become ready")
		}
		time.Sleep(100 * time.Millisecond)
	}
	// The runtime's native readiness, not only the inference health endpoint.
	deadline = time.Now().Add(30 * time.Second)
	for {
		var status string
		err = testPool.QueryRow(ctx, `SELECT status FROM agent_runtime WHERE id=$1`, model.RuntimeID).Scan(&status)
		if err == nil && status == "online" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("runtime never registered online", err)
		}
		time.Sleep(100 * time.Millisecond)
	}
	raw := request("POST", "/api/agents", map[string]any{"name": "Local acceptance writer", "runtime_id": model.RuntimeID, "model": model.ModelID(), "instructions": "Follow the assigned task. Use tools for actions. Never claim to have written a file without write_file succeeding. Keep your final response short.", "visibility": "workspace"})
	var actor struct {
		ID string `json:"id"`
	}
	if json.Unmarshal(raw, &actor) != nil || actor.ID == "" {
		t.Fatal("agent not created")
	}
	runIssue := func(assigneeType, assigneeID, label string) string {
		marker := "LOCAL_ACCEPTANCE_" + uuid.NewString()
		raw = request("POST", "/api/issues", map[string]any{"title": label, "description": "Use write_file to create verification.txt containing exactly " + marker + ". Then use read_file to confirm its content and report it. This task requires an actual file, not an explanation.", "status": "todo", "priority": "none", "assignee_type": assigneeType, "assignee_id": assigneeID})
		var issue struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(raw, &issue) != nil || issue.ID == "" {
			t.Fatal("issue not created")
		}
		deadline = time.Now().Add(4 * time.Minute)
		for {
			var taskID, status, work, detail string
			e := testPool.QueryRow(ctx, `SELECT id,status,COALESCE(work_dir,''),COALESCE(error,'') FROM agent_task_queue WHERE issue_id=$1 ORDER BY created_at DESC LIMIT 1`, issue.ID).Scan(&taskID, &status, &work, &detail)
			if e == nil && (status == "failed" || status == "cancelled") {
				t.Fatalf("%s: %s %.2000s", label, status, detail)
			}
			if e == nil && status == "completed" {
				events := request("GET", "/api/tasks/"+taskID+"/messages", nil)
				content, readErr := os.ReadFile(filepath.Join(work, "verification.txt"))
				if readErr != nil || !strings.Contains(string(content), marker) {
					t.Fatalf("%s did not produce actual file: %v %q; transcript: %.20000s", label, readErr, content, events)
				}
				if !bytes.Contains(events, []byte("write_file")) || !bytes.Contains(events, []byte(marker)) {
					t.Fatalf("missing real tool transcript: %.1000s", events)
				}
				t.Logf("%s completed with real file and monitored tool result; task=%s", label, taskID)
				return issue.ID
			}
			if time.Now().After(deadline) {
				t.Fatalf("%s did not complete, status=%s error=%s db=%v worker=%s", label, status, detail, e, models.WorkerError(model.ID))
			}
			time.Sleep(time.Second)
		}
	}
	runIssue("agent", actor.ID, "Standalone local agent acceptance")
	request("POST", "/api/local-models/"+model.ID+"/stop", nil)
	stopped, err := models.Manager.Get(model.WorkspaceID, model.OwnerID, model.ID)
	if err != nil || stopped.State != "stopped" || stopped.Enabled {
		t.Fatal("model did not stop", stopped, err)
	}
	t.Log(fmt.Sprintf("real local acceptance passed: sha256=%s", model.SHA256))
}
