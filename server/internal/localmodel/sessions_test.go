package localmodel

import (
	"strings"
	"testing"
)

func TestConversationResumeIsBoundToOwnerModelAndAgent(t *testing.T) {
	m, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	b := &Binding{m, "workspace", "owner", "model-id"}
	id, err := b.SaveSession("agent-a", "", "local:"+strings.Repeat("a", 64), []ChatMessage{{Role: "system", Content: "role"}, {Role: "assistant", Content: "private"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = b.LoadSession("agent-a", id, "local:"+strings.Repeat("a", 64)); err != nil {
		t.Fatal(err)
	}
	if _, err = b.LoadSession("agent-b", id, "local:"+strings.Repeat("a", 64)); err == nil {
		t.Fatal("agent session leaked")
	}
	other := *b
	other.OwnerID = "other"
	if _, err = other.LoadSession("agent-a", id, "local:"+strings.Repeat("a", 64)); err == nil {
		t.Fatal("owner session leaked")
	}
	if _, err = b.LoadSession("agent-a", id, "local:"+strings.Repeat("b", 64)); err == nil {
		t.Fatal("model identity changed silently")
	}
}
