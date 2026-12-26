package daemon

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestStudyTurnIsolatedClaim(t *testing.T) {
	var task Task
	if err := json.Unmarshal([]byte(`{
   "study_turn":true, "id":"task","workspace_id":"workspace","runtime_id":"runtime",
   "chat_session_id":"turn", "chat_message":"only this question","agent_id":"investigator",
   "agent":{"id":"investigator","name":"private-profile","model":"test-model","instructions":"private-instructions",
       "skills":[{"id":"private-skill"}],"custom_env":{"EXAMPLE":"private-env"},"custom_args":["private-argument"],
       "mcp_config":{"mcpServers":{"private-server":{}}}},
   "prior_session_id":"private-session","prior_work_dir":"private-root","project_description":"private-project",
   "workspace_context":"private-workspace","chat_resume_message":"private-history","chat_skill_message":"private-hint",
   "requesting_user_name":"private-name","remote_mcp_daemon_token":"private-placeholder"
 }`), &task); err != nil {
		t.Fatal(err)
	}
	if !task.StudyTurn {
		t.Fatal("unrecognized study marker")
	}
	clean, err := isolateStudyTurn(task)
	if err != nil || clean.Agent.Model != "test-model" || clean.ChatSessionID != "turn" || clean.ChatMessage != "only this question" || !clean.StudyTurn {
		t.Fatal("missing assignment or model", err)
	}
	b, err := json.Marshal(clean)
	if err != nil || strings.Contains(string(b), "private-") {
		t.Fatal("unexpected context in study turn", err)
	}
	task.IssueID = "issue"
	if _, err = isolateStudyTurn(task); err == nil {
		t.Fatal("mixed task accepted")
	}
	task.IssueID = ""
	task.AgentID = "other"
	if _, err = isolateStudyTurn(task); err == nil {
		t.Fatal("mismatched participant accepted")
	}
}
