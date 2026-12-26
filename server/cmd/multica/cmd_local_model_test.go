package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLocalModelCommandsImportAndPreserveSettings(t *testing.T) {
	t.Setenv("MULTICA_TOKEN", "local-cli-test")
	id := "11111111-1111-4111-8111-111111111111"
	var imported, configured bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Workspace-ID") != "workspace" || r.Header.Get("Authorization") != "Bearer local-cli-test" {
			t.Error("missing scoped authentication")
		}
		switch {
		case r.Method == "POST" && r.URL.Path == "/api/local-models/import":
			data, _ := io.ReadAll(r.Body)
			if string(data) != strings.Repeat("x", 24) || r.URL.Query().Get("name") != "My research model" || r.Header.Get("Content-Type") != "application/octet-stream" {
				t.Error("wrong import")
			}
			imported = true
			_ = json.NewEncoder(w).Encode(map[string]any{"id": id, "state": "stopped"})
		case r.Method == "GET" && r.URL.Path == "/api/local-models":
			_ = json.NewEncoder(w).Encode(map[string]any{"models": []map[string]any{{"id": id, "name": "Old name", "context_size": 4096, "gpu_layers": 8}}})
		case r.Method == "PUT" && r.URL.Path == "/api/local-models/"+id:
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["name"] != "New name" || body["context_size"] != float64(4096) || body["gpu_layers"] != float64(8) {
				t.Errorf("settings lost: %v", body)
			}
			configured = true
			_ = json.NewEncoder(w).Encode(body)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(400)
		}
	}))
	defer server.Close()
	file := filepath.Join(t.TempDir(), "local.gguf")
	if err := os.WriteFile(file, []byte(strings.Repeat("x", 24)), 0600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"import", file, "--name", "My research model"}, {"configure", id, "--name", "New name"}} {
		cmd := newLocalModelCmd()
		cmd.PersistentFlags().String("server-url", server.URL, "")
		cmd.PersistentFlags().String("workspace-id", "workspace", "")
		cmd.PersistentFlags().String("profile", "", "")
		cmd.SetArgs(append(args, "--server-url", server.URL, "--workspace-id", "workspace"))
		cmd.SetOut(&bytes.Buffer{})
		if err := cmd.Execute(); err != nil {
			t.Fatal(err)
		}
	}
	if !imported || !configured {
		t.Fatal("commands did not reach the API")
	}
}
