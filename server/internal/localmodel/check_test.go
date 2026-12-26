// Modified by Multica community fork contributors.

package localmodel

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestManagedLocalToolCheckUsesAuthenticatedLoopback(t *testing.T) {
	m, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	model, err := m.Import(context.Background(), "workspace", "owner", "Fixture", bytes.NewReader(modelFixture()))
	if err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	engine := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req ChatRequest
		if r.Method != http.MethodPost || r.URL.Path != "/v1/chat/completions" ||
			r.Header.Get("Authorization") != "Bearer fixture" ||
			json.NewDecoder(r.Body).Decode(&req) != nil || req.Model != model.ModelID() ||
			len(req.Tools) != 1 || req.Tools[0].Function.Name != "read_verification_value" {
			t.Error("unexpected request to local inference")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		switch calls.Add(1) {
		case 1:
			if req.ToolChoice != "required" {
				t.Error("first request must require a tool call")
			}
			_, _ = w.Write([]byte(`{"choices":[{"finish_reason":"tool_calls","message":{"role":"assistant","tool_calls":[{"id":"call","type":"function","function":{"name":"read_verification_value","arguments":"{}"}}]}}]}`))
		case 2:
			last := req.Messages[len(req.Messages)-1]
			if last.Role != "tool" || last.ToolCallID != "call" || !strings.Contains(last.Content, "LOCAL_CHECK_") {
				t.Error("missing live tool response")
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"finish_reason": "stop", "message": ChatMessage{Role: "assistant", Content: last.Content}}}})
		default:
			t.Error("unexpected additional turn")
		}
	}))
	defer engine.Close()
	e := m.models[model.ID]
	e.model.Enabled, e.model.State = true, "ready"
	e.url, e.key, e.done = engine.URL, "fixture", make(chan struct{})
	if _, err := m.CheckTools(context.Background(), "workspace", "other", model.ID); err != ErrNotFound {
		t.Fatal("foreign owner reached model", err)
	}
	check, err := m.CheckTools(context.Background(), "workspace", "owner", model.ID)
	if err != nil || !check.Passed || calls.Load() != 2 || e.model.ActiveRequests != 0 || e.model.ToolCheck == nil || !e.model.ToolCheck.Passed {
		t.Fatalf("check=%+v calls=%d err=%v", check, calls.Load(), err)
	}
}
