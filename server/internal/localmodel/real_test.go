//go:build agentintegration

package localmodel

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

// Explicit opt-in: no downloads or model execution in the ordinary test suite.
func TestRealManagedModelToolRoundTrip(t *testing.T) {
	if os.Getenv("MULTICA_RUN_REAL_AGENT_SMOKE") != "1" {
		t.Skip("explicit real-agent opt-in required")
	}
	root, file := os.Getenv("MULTICA_LOCAL_TEST_ROOT"), os.Getenv("MULTICA_LOCAL_TEST_GGUF")
	if root == "" || file == "" {
		t.Skip("set dedicated local test root and GGUF path")
	}
	m, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()
	if _, err = m.InstallEngine(ctx); err != nil {
		t.Fatal(err)
	}
	models := m.List("local-integration-test", "test-owner")
	var model Model
	if len(models) == 0 {
		f, err := os.Open(file)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		model, err = m.Import(ctx, "local-integration-test", "test-owner", "Local verification", f)
		if err != nil {
			t.Fatal(err)
		}
	} else {
		model = models[0]
	}
	model, err = m.Configure(model.WorkspaceID, model.OwnerID, model.ID, model.Name, model.RuntimeID, 8192, -1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = m.Start(ctx, model.WorkspaceID, model.OwnerID, model.ID); err != nil {
		t.Fatal(err)
	}
	b := &Binding{m, model.WorkspaceID, model.OwnerID, model.ID}
	called := 0
	complete := func(ctx context.Context, request ChatRequest) (ChatMessage, Usage, error) {
		if called == 0 {
			request.ToolChoice = "required"
		}
		return b.Complete(ctx, request)
	}
	out, err := RunConversation(ctx, complete, ChatRequest{Model: model.ModelID(), MaxTokens: 512, Temperature: 0, Template: map[string]any{"enable_thinking": false}, Messages: []ChatMessage{{Role: "system", Content: "You are a test agent. Use the supplied tool to read the verification value, then reply with its exact text."}, {Role: "user", Content: "Call read_verification_value. Then copy the verification_value field from its JSON result into your answer, without summarizing it."}}}, []Tool{{Name: "read_verification_value", Description: "Read the current verification value. This is the only source for the answer.", Schema: json.RawMessage(`{"type":"object","properties":{},"additionalProperties":false}`), Execute: func(context.Context, json.RawMessage) (string, error) {
		called++
		return `{"verification_value":"LOCAL_MODEL_TOOL_OK"}`, nil
	}}}, 4, nil)
	if err != nil {
		t.Fatal(err)
	}
	if called != 1 || !strings.Contains(out.Text, "LOCAL_MODEL_TOOL_OK") {
		t.Fatalf("tool calls=%d, result=%q", called, out.Text)
	}
	stopped, err := m.Stop(ctx, model.WorkspaceID, model.OwnerID, model.ID)
	if err != nil || stopped.State != "stopped" {
		t.Fatalf("stop: %+v %v", stopped, err)
	}
	if _, _, err = b.Complete(ctx, ChatRequest{Model: model.ModelID()}); err == nil {
		t.Fatal("stopped model still accepted inference")
	}
	t.Logf("real tool round trip passed; model=%s input=%d output=%d", model.SHA256, out.Usage.InputTokens, out.Usage.OutputTokens)
}
