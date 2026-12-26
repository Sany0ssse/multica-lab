// Modified by Multica community fork contributors.
package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/multica-ai/multica/server/internal/localmodel"
	"github.com/multica-ai/multica/server/internal/managedlocal"
	"github.com/multica-ai/multica/server/internal/middleware"
	"github.com/multica-ai/multica/server/internal/util"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
)

// Use only the synthetic handler fixture. No engine, provider, or executable
// is required to exercise the actual model registry and native runtime row.
func TestManagedLocalOwnerAndRuntime(t *testing.T) {
	root := t.TempDir()
	models, err := managedlocal.NewLocalModels(root, "http://127.0.0.1:1", filepath.Join(root, "fixture-cli"), "dev", testPool)
	if err != nil {
		t.Fatal(err)
	}
	defer models.Close()
	saved := testHandler.LocalModels
	defer func() { testHandler.LocalModels = saved }()
	h := testHandler
	second := addSecondWorkspaceMember(t, "second-local-model@multica.test")
	request := func(user, source, method, path string, body []byte, id string, handler http.HandlerFunc, want int) *httptest.ResponseRecorder {
		t.Helper()
		member, e := h.Queries.GetMemberByUserAndWorkspace(context.Background(), db.GetMemberByUserAndWorkspaceParams{
			UserID: util.MustParseUUID(user), WorkspaceID: util.MustParseUUID(testWorkspaceID),
		})
		if e != nil {
			t.Fatal(e)
		}
		req := newRequest(method, "/api/local-models"+path, nil)
		req.Header.Set("X-User-ID", user)
		req.Header.Set("X-Actor-Source", source)
		req.Body = io.NopCloser(bytes.NewReader(body))
		req = req.WithContext(middleware.SetMemberContext(req.Context(), testWorkspaceID, member))
		if id != "" {
			req = withURLParam(req, "modelId", id)
		}
		rec := httptest.NewRecorder()
		RequireHumanActor(handler).ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("%s %s: %d want %d: %s", method, path, rec.Code, want, rec.Body)
		}
		return rec
	}
	h.LocalModels = nil
	request(testUserID, "", "POST", "/uploads", nil, "", h.BeginLocalModelUpload, 503)
	h.LocalModels = models
	for _, source := range []string{"task_token", "mcp"} {
		request(testUserID, source, "POST", "/engine", nil, "", h.InstallLocalEngine, 403)
		request(testUserID, source, "GET", "", nil, "", h.ListLocalModels, 403)
	}
	data := make([]byte, 24)
	copy(data, "GGUF")
	data[4] = 3
	rec := request(testUserID, "", "POST", "/import?name=Fixture", data, "", h.ImportLocalModel, 201)
	var m localmodel.Model
	if err = json.Unmarshal(rec.Body.Bytes(), &m); err != nil || m.RuntimeID == "" || m.OwnerID != testUserID || m.State != "stopped" || m.Enabled {
		t.Fatalf("bad local model: %s", rec.Body)
	}
	defer func() {
		if _, err := testPool.Exec(context.Background(), "DELETE FROM agent_runtime WHERE id=$1", m.RuntimeID); err != nil {
			t.Error(err)
		}
	}()
	var valid bool
	err = testPool.QueryRow(context.Background(), `SELECT workspace_id=$1 AND owner_id=$2 AND provider='local'
		AND runtime_mode='local' AND status='offline' AND metadata->>'model_sha256'=$3
		FROM agent_runtime WHERE id=$4`, testWorkspaceID, testUserID, m.SHA256, m.RuntimeID).Scan(&valid)
	if err != nil || !valid {
		t.Fatalf("unbound runtime %v, %v", valid, err)
	}
	other := request(second, "", "GET", "", nil, "", h.ListLocalModels, 200)
	if bytes.Contains(other.Body.Bytes(), []byte(m.ID)) {
		t.Fatal("private model visible to another member")
	}
	request(second, "", "POST", "/"+m.ID+"/stop", nil, m.ID, h.StopLocalModel, 404)
	request(second, "", "POST", "/"+m.ID+"/start", nil, m.ID, h.StartLocalModel, 404)
	request(second, "", "PUT", "/"+m.ID, []byte(`{"name":"Other","context_size":4096}`), m.ID, h.UpdateLocalModel, 404)
	request(testUserID, "", "PUT", "/"+m.ID, []byte(`{"name":"Edited","context_size":4096,"gpu_layers":0}`), m.ID, h.UpdateLocalModel, 200)
	got, err := models.Manager.Get(testWorkspaceID, testUserID, m.ID)
	if err != nil || got.Name != "Edited" || got.RuntimeID != m.RuntimeID || got.ContextSize != 4096 {
		t.Fatal(got, err)
	}
}
