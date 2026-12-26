package localmodel

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
)

func TestConversationExecutesToolAndPassesActualResultBack(t *testing.T) {
	called := false
	turn := 0
	complete := func(_ context.Context, req ChatRequest) (ChatMessage, Usage, error) {
		turn++
		if turn == 1 {
			return ChatMessage{Role: "assistant", ToolCalls: []ToolCall{{ID: "call-1", Type: "function", Function: FunctionCall{Name: "read_issue", Arguments: `{"id":"6"}`}}}}, Usage{InputTokens: 4}, nil
		}
		last := req.Messages[len(req.Messages)-1]
		if last.Role != "tool" || last.ToolCallID != "call-1" || last.Content != "issue six" {
			t.Fatalf("wrong evidence: %+v", last)
		}
		return ChatMessage{Role: "assistant", Content: "Done"}, Usage{OutputTokens: 2}, nil
	}
	out, err := RunConversation(context.Background(), complete, ChatRequest{Model: "local:test", Messages: []ChatMessage{{Role: "user", Content: "Read issue 6"}}}, []Tool{{Name: "read_issue", Schema: json.RawMessage(`{"type":"object","properties":{"id":{"type":"string"}}}`), Execute: func(_ context.Context, args json.RawMessage) (string, error) {
		called = true
		if string(args) != `{"id":"6"}` {
			t.Fatal(string(args))
		}
		return "issue six", nil
	}}}, 4, nil)
	if err != nil || !called || out.Text != "Done" || out.Usage.InputTokens != 4 || out.Usage.OutputTokens != 2 {
		t.Fatalf("result %+v %v", out, err)
	}
}

func TestUnknownToolCannotExecuteAndTurnLimitIsFailure(t *testing.T) {
	complete := func(context.Context, ChatRequest) (ChatMessage, Usage, error) {
		return ChatMessage{Role: "assistant", ToolCalls: []ToolCall{{ID: "x", Function: FunctionCall{Name: "ungranted", Arguments: `{}`}}}}, Usage{}, nil
	}
	out, err := RunConversation(context.Background(), complete, ChatRequest{}, nil, 2, nil)
	if err == nil || out.Text != "" {
		t.Fatalf("reported success: %+v %v", out, err)
	}
}

func TestCancellationDoesNotRunAnotherTool(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	called := false
	_, err := RunConversation(ctx, func(context.Context, ChatRequest) (ChatMessage, Usage, error) {
		called = true
		return ChatMessage{}, Usage{}, nil
	}, ChatRequest{}, nil, 2, nil)
	if called || !errors.Is(err, context.Canceled) {
		t.Fatalf("called=%v err=%v", called, err)
	}
}
