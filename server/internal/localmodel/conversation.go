package localmodel

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type FunctionCall struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}
type ToolCall struct {
	ID       string       `json:"id"`
	Type     string       `json:"type"`
	Function FunctionCall `json:"function"`
}
type ChatMessage struct {
	Role       string     `json:"role"`
	Content    string     `json:"content"`
	ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
}
type FunctionDefinition struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Parameters  json.RawMessage `json:"parameters"`
}
type ToolDefinition struct {
	Type     string             `json:"type"`
	Function FunctionDefinition `json:"function"`
}
type ChatRequest struct {
	Model       string           `json:"model"`
	Messages    []ChatMessage    `json:"messages"`
	Tools       []ToolDefinition `json:"tools,omitempty"`
	ToolChoice  string           `json:"tool_choice,omitempty"`
	MaxTokens   int              `json:"max_tokens,omitempty"`
	Temperature float64          `json:"temperature"`
	Template    map[string]any   `json:"chat_template_kwargs,omitempty"`
}
type Usage struct {
	InputTokens  int64 `json:"prompt_tokens"`
	OutputTokens int64 `json:"completion_tokens"`
}
type Tool struct {
	Name, Description string
	Schema            json.RawMessage
	Execute           func(context.Context, json.RawMessage) (string, error)
}
type Event struct {
	Type, Text, Tool, CallID string
	Input                    json.RawMessage
}
type ConversationResult struct {
	Text     string
	Messages []ChatMessage
	Usage    Usage
}
type CompleteFunc func(context.Context, ChatRequest) (ChatMessage, Usage, error)

// RunConversation keeps tool execution in the host. Unknown tools and malformed
// arguments never reach a runner, and exhausting the turn budget is a failure.
func RunConversation(ctx context.Context, complete CompleteFunc, req ChatRequest, tools []Tool, maxTurns int, emit func(Event)) (out ConversationResult, err error) {
	if maxTurns < 1 || maxTurns > 256 {
		return out, errors.New("invalid local agent turn limit")
	}
	if emit == nil {
		emit = func(Event) {}
	}
	known := map[string]Tool{}
	for _, tool := range tools {
		if tool.Name == "" || tool.Execute == nil || !json.Valid(tool.Schema) {
			return out, errors.New("invalid host tool")
		}
		if _, exists := known[tool.Name]; exists {
			return out, errors.New("duplicate host tool")
		}
		known[tool.Name] = tool
		req.Tools = append(req.Tools, ToolDefinition{"function", FunctionDefinition{tool.Name, tool.Description, tool.Schema}})
	}
	defer func() { out.Messages = req.Messages }()
	for turn := 0; turn < maxTurns; turn++ {
		if err = ctx.Err(); err != nil {
			return out, err
		}
		emit(Event{Type: "status", Text: "generating"})
		msg, usage, callErr := complete(ctx, req)
		out.Usage.InputTokens += usage.InputTokens
		out.Usage.OutputTokens += usage.OutputTokens
		if callErr != nil {
			return out, callErr
		}
		if msg.Role != "assistant" {
			return out, errors.New("invalid model response role")
		}
		if len(msg.ToolCalls) > 16 {
			return out, errors.New("model requested too many tools in one turn")
		}
		req.Messages = append(req.Messages, msg)
		if msg.Content != "" {
			emit(Event{Type: "text", Text: msg.Content})
		}
		if len(msg.ToolCalls) == 0 {
			if strings.TrimSpace(msg.Content) == "" {
				return out, errors.New("model returned an empty response")
			}
			out.Text = msg.Content
			return out, nil
		}
		seen := map[string]bool{}
		for _, call := range msg.ToolCalls {
			if err = ctx.Err(); err != nil {
				return out, err
			}
			tool, ok := known[call.Function.Name]
			if !ok || call.ID == "" || seen[call.ID] || len(call.Function.Arguments) > 256*1024 || !json.Valid([]byte(call.Function.Arguments)) {
				return out, errors.New("model requested an unknown tool or invalid arguments")
			}
			seen[call.ID] = true
			raw := json.RawMessage(call.Function.Arguments)
			emit(Event{Type: "tool-use", Tool: tool.Name, CallID: call.ID, Input: raw})
			result, toolErr := tool.Execute(ctx, raw)
			if err = ctx.Err(); err != nil {
				return out, err
			}
			if toolErr != nil {
				result = "Tool failed: " + toolErr.Error()
			}
			if len(result) > 48*1024 {
				result = result[:48*1024] + "\n[Output truncated; request a smaller portion.]"
			}
			emit(Event{Type: "tool-result", Tool: tool.Name, CallID: call.ID, Text: result})
			req.Messages = append(req.Messages, ChatMessage{Role: "tool", Content: result, ToolCallID: call.ID})
		}
	}
	return out, errors.New("local agent reached its turn limit before finishing")
}

// Binding is host-authored execution authority. It is never decoded from a
// model response. Each binding names one owned model in one workspace.
type Binding struct {
	Manager                       *Manager
	WorkspaceID, OwnerID, ModelID string
}

func (b *Binding) Complete(ctx context.Context, req ChatRequest) (ChatMessage, Usage, error) {
	var msg ChatMessage
	var usage Usage
	if b == nil || b.Manager == nil {
		return msg, usage, ErrNotFound
	}
	m := b.Manager
	m.mu.Lock()
	e, err := m.lookup(b.WorkspaceID, b.OwnerID, b.ModelID)
	if err != nil {
		m.mu.Unlock()
		return msg, usage, err
	}
	if !e.model.Enabled || e.model.State != "ready" {
		m.mu.Unlock()
		return msg, usage, ErrStopped
	}
	if req.Model != e.model.ModelID() {
		m.mu.Unlock()
		return msg, usage, errors.New("local model identity does not match the assigned runtime")
	}
	e.model.ActiveRequests++
	endpoint, key, done := e.url, e.key, e.done
	m.mu.Unlock()
	defer func() { m.mu.Lock(); e.model.ActiveRequests--; m.mu.Unlock() }()
	requestCtx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	go func() {
		select {
		case <-done:
			cancel()
		case <-requestCtx.Done():
		}
	}()
	data, err := json.Marshal(req)
	if err != nil {
		return msg, usage, err
	}
	request, err := http.NewRequestWithContext(requestCtx, http.MethodPost, endpoint+"/v1/chat/completions", bytes.NewReader(data))
	if err != nil {
		return msg, usage, err
	}
	request.Header.Set("Authorization", "Bearer "+key)
	request.Header.Set("Content-Type", "application/json")
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(request)
	if err != nil {
		return msg, usage, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return msg, usage, err
	}
	if resp.StatusCode != http.StatusOK {
		var detail struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		_ = json.Unmarshal(body, &detail)
		return msg, usage, fmt.Errorf("local inference returned %d: %.500s", resp.StatusCode, detail.Error.Message)
	}
	var result struct {
		Choices []struct {
			Message ChatMessage `json:"message"`
			Finish  string      `json:"finish_reason"`
		} `json:"choices"`
		Usage Usage `json:"usage"`
	}
	if err = json.Unmarshal(body, &result); err != nil || len(result.Choices) != 1 {
		return msg, usage, errors.New("invalid local inference response")
	}
	usage = result.Usage
	choice := result.Choices[0]
	if choice.Finish != "stop" && choice.Finish != "tool_calls" {
		return msg, usage, fmt.Errorf("local model did not finish: %s", choice.Finish)
	}
	return choice.Message, usage, nil
}
