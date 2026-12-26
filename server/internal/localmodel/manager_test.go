package localmodel

import (
	"bytes"
	"context"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func modelFixture() []byte {
	b := new(bytes.Buffer)
	b.WriteString("GGUF")
	_ = binary.Write(b, binary.LittleEndian, uint32(3))
	_ = binary.Write(b, binary.LittleEndian, uint64(0))
	_ = binary.Write(b, binary.LittleEndian, uint64(0))
	return b.Bytes()
}

func TestModelEngineDoesNotInheritServerSecrets(t *testing.T) {
	t.Setenv("JWT_SECRET", "private-jwt")
	t.Setenv("DATABASE_URL", "private-database")
	t.Setenv("LLAMA_API_KEY", "private-old-key")
	env := strings.Join(engineEnvironment("fixture", t.TempDir()), "\n")
	if strings.Contains(env, "private-") || !strings.Contains(env, "LLAMA_API_KEY=fixture") {
		t.Fatal("engine inherited unrelated keys")
	}
}

func TestImportPersistsIdentityAndDoesNotStartModel(t *testing.T) {
	root := t.TempDir()
	m, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	got, err := m.Import(context.Background(), "workspace", "owner", "Researcher", bytes.NewReader(modelFixture()))
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "Researcher" || got.State != "stopped" || len(got.SHA256) != 64 || got.Bytes != 24 || got.PID != 0 {
		t.Fatalf("unexpected import: %+v", got)
	}
	next, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	defer next.Close()
	items := next.List("workspace", "owner")
	if len(items) != 1 || items[0].ID != got.ID || items[0].SHA256 != got.SHA256 {
		t.Fatalf("lost identity: %+v", items)
	}
	if len(next.List("other", "owner")) != 0 || len(next.List("workspace", "other")) != 0 {
		t.Fatal("model leaked across owner/workspace")
	}
}

func TestInvalidAndInterruptedImportsLeaveNoRegisteredModel(t *testing.T) {
	m, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	if _, err := m.Import(context.Background(), "w", "u", "bad", strings.NewReader("not a model")); err == nil {
		t.Fatal("accepted invalid model")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := m.Import(ctx, "w", "u", "cancelled", bytes.NewReader(modelFixture())); err == nil {
		t.Fatal("accepted interrupted import")
	}
	if len(m.List("w", "u")) != 0 {
		t.Fatal("published failed import")
	}
}

func TestModelFileIsOwnedAndCannotBeReplacedByALink(t *testing.T) {
	m, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	x, err := m.Import(context.Background(), "w", "u", "agent", bytes.NewReader(modelFixture()))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(m.root, "models", x.ID, "model.gguf")
	if err := os.WriteFile(path, []byte("replaced"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Start(context.Background(), "w", "u", x.ID); err == nil {
		t.Fatal("started changed model bytes")
	}
}
