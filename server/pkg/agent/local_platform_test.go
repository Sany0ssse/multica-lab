// Modified by Multica community fork contributors.

package agent

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestLocalPlatformToolsUseOnlyTaskAuthority(t *testing.T) {
	calls := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Header.Get("Authorization") != "Bearer task-scoped" || r.Header.Get("X-Workspace-ID") != "workspace" {
			t.Error("wrong authority")
		}
		if strings.HasSuffix(r.URL.Path, "/comments") {
			_, _ = w.Write([]byte(`[]`))
		} else {
			_, _ = w.Write([]byte(`{"title":"Read me","status":"todo"}`))
		}
	}))
	defer s.Close()
	tools := localPlatformTools(map[string]string{"MULTICA_TOKEN": "task-scoped", "MULTICA_SERVER_URL": s.URL, "MULTICA_WORKSPACE_ID": "workspace"})
	if len(tools) != 3 {
		t.Fatal("missing platform tools")
	}
	if _, err := tools[0].Execute(context.Background(), json.RawMessage(`{"issue_id":"../../config"}`)); err == nil || calls != 0 {
		t.Fatal("invalid issue route accepted")
	}
	out, err := tools[0].Execute(context.Background(), json.RawMessage(`{"issue_id":"11111111-1111-4111-8111-111111111111"}`))
	if err != nil || calls != 2 || !strings.Contains(out, "Read me") || !strings.Contains(out, `"comments":[]`) {
		t.Fatal(out, err, calls)
	}
	if len(localPlatformTools(nil)) != 0 {
		t.Fatal("unscoped API tools enabled")
	}
}

func TestLocalPlatformToolsUseTaskIdentity(t *testing.T) {
	const issue = "5e8ae999-1096-441a-a281-4b9e8bc9c46f"
	if got := localPlatformTools(map[string]string{"MULTICA_SERVER_URL": "http://127.0.0.1:1"}); len(got) > 0 {
		t.Fatal("tools advertised without a task identity")
	}
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.Header.Get("Authorization") != "Bearer synthetic" || r.Header.Get("X-Workspace-ID") != "workspace" {
			t.Error("missing task credential or workspace")
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /api/issues/" + issue:
		case "GET /api/issues/" + issue + "/comments":
			_, _ = w.Write([]byte("[]"))
			return
		case "POST /api/issues/" + issue + "/comments", "PUT /api/issues/" + issue:
			var data map[string]string
			if json.NewDecoder(r.Body).Decode(&data) != nil || len(data) != 1 ||
				(r.Method == "POST" && data["content"] != "result") ||
				(r.Method == "PUT" && data["status"] != "in_review") {
				t.Error("unexpected platform mutation")
			}
		default:
			t.Errorf("unexpected platform request %q %q", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte("{}"))
	}))
	defer server.Close()
	tools := localPlatformTools(map[string]string{
		"MULTICA_SERVER_URL": server.URL, "MULTICA_TOKEN": "synthetic", "MULTICA_WORKSPACE_ID": "workspace",
	})
	for _, tool := range tools {
		if _, err := tool.Execute(context.Background(), json.RawMessage(`{"issue_id":"../users"}`)); err == nil {
			t.Errorf("%s accepted a path in place of a UUID", tool.Name)
		}
		data := map[string]string{"issue_id": issue}
		if tool.Name == "comment_issue" {
			data["content"] = "result"
		} else if tool.Name == "update_issue_status" {
			data["status"] = "in_review"
		}
		raw, _ := json.Marshal(data)
		if _, err := tool.Execute(context.Background(), raw); err != nil {
			t.Fatal(err)
		}
	}
	if requests.Load() != 4 {
		t.Fatal("expected issue, comments, comment and status requests", requests.Load())
	}
}
