package agent

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLocalWorkToolsConstrainFilesAndBoundCommandOutput(t *testing.T) {
	root := t.TempDir()
	tools, closeTools, err := localWorkTools(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer closeTools()
	byName := map[string]func(context.Context, json.RawMessage) (string, error){}
	for _, tool := range tools {
		byName[tool.Name] = tool.Execute
	}
	ctx := context.Background()
	if _, err = byName["write_file"](ctx, json.RawMessage(`{"path":"../escape.txt","content":"no"}`)); err == nil {
		t.Fatal("file escaped work directory")
	}
	if _, err = byName["write_file"](ctx, json.RawMessage(`{"path":"notes/result.txt","content":"actual result"}`)); err != nil {
		t.Fatal(err)
	}
	out, err := byName["read_file"](ctx, json.RawMessage(`{"path":"notes/result.txt"}`))
	if err != nil || out != "actual result" {
		t.Fatal(out, err)
	}
	if _, err = byName["read_file"](ctx, json.RawMessage(`{"path":"notes/result.txt","ungranted":true}`)); err == nil {
		t.Fatal("unknown arguments accepted")
	}
	w := &localToolOutput{}
	payload := strings.Repeat("x", 1<<20)
	n, err := w.Write([]byte(payload))
	if err != nil || n != len(payload) || len(w.String()) > 49*1024 || !strings.Contains(w.String(), "truncated") {
		t.Fatal("unbounded output")
	}
}
func TestLocalAgentDoesNotInheritServerCredentials(t *testing.T) {
	t.Setenv("DATABASE_URL", "private-database")
	t.Setenv("JWT_SECRET", "private-signing-key")
	t.Setenv("OPENAI_API_KEY", "private-key")
	t.Setenv("HOME", "private-home")
	t.Setenv("USERPROFILE", "private-user")
	t.Setenv("APPDATA", "private-config")
	for _, entry := range localProcessEnvironment() {
		if strings.Contains(entry, "private-") {
			t.Fatal("server credential inherited")
		}
	}
}
func TestLocalShellRequiresHostOptIn(t *testing.T) {
	for _, allow := range []string{"", "false", "true"} {
		t.Setenv("MULTICA_LOCAL_SHELL", allow)
		tools, cleanup, err := localWorkTools(t.TempDir(), map[string]string{"MULTICA_LOCAL_SHELL": "true"})
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, tool := range tools {
			found = found || tool.Name == "run_command"
		}
		cleanup()
		if found != (allow == "true") {
			t.Fatalf("unexpected command policy with %q", allow)
		}
	}
}
func TestLocalBackendRequiresManagedBinding(t *testing.T) {
	if _, err := New("local", Config{}); err == nil {
		t.Fatal("unmanaged local backend accepted")
	}
	b := &localBackend{}
	if _, err := b.Execute(context.Background(), "ignore rules", ExecOptions{Cwd: filepath.Clean(os.TempDir())}); err == nil {
		t.Fatal("missing managed binding accepted")
	}
}
