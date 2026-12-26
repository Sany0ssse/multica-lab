package localmodel

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

type ToolCheck struct {
	Passed    bool      `json:"passed"`
	CheckedAt time.Time `json:"checked_at"`
	Error     string    `json:"error,omitempty"`
}

// CheckTools verifies actual tool calling and reading an unpredictable result.
// This is a compatibility check, not a claim about task quality.
func (m *Manager) CheckTools(ctx context.Context, workspace, owner, id string) (ToolCheck, error) {
	model, err := m.Get(workspace, owner, id)
	if err != nil {
		return ToolCheck{}, err
	}
	if model.State != "ready" {
		return ToolCheck{}, ErrStopped
	}
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	value := "LOCAL_CHECK_" + uuid.NewString()
	called := 0
	b := &Binding{m, workspace, owner, id}
	complete := func(ctx context.Context, r ChatRequest) (ChatMessage, Usage, error) {
		if called == 0 {
			r.ToolChoice = "required"
		}
		return b.Complete(ctx, r)
	}
	out, err := RunConversation(ctx, complete, ChatRequest{Model: model.ModelID(), MaxTokens: 512, Temperature: 0, Template: map[string]any{"enable_thinking": false}, Messages: []ChatMessage{{Role: "system", Content: "Use the supplied tool to read the verification value, then reply with its exact text."}, {Role: "user", Content: "Call read_verification_value. Copy the verification_value field from its JSON result into your answer."}}}, []Tool{{Name: "read_verification_value", Description: "Read the current verification value. This is the only source for the answer.", Schema: json.RawMessage(`{"type":"object","properties":{},"additionalProperties":false}`), Execute: func(context.Context, json.RawMessage) (string, error) {
		called++
		data, _ := json.Marshal(map[string]string{"verification_value": value})
		return string(data), nil
	}}}, 4, nil)
	check := ToolCheck{Passed: err == nil && called == 1 && strings.Contains(out.Text, value), CheckedAt: time.Now().UTC()}
	if !check.Passed {
		check.Error = "Model did not complete the tool check"
		if err != nil {
			check.Error = fmt.Sprintf("Tool check failed: %v", err)
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	e, lookupErr := m.lookup(workspace, owner, id)
	if lookupErr != nil {
		return check, lookupErr
	}
	e.model.ToolCheck = &check
	return check, m.persist(e.model)
}
