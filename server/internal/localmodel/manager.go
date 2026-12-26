// Modified by Multica community fork contributors.

// Package localmodel owns imported GGUF files and their inference processes.
// Models are never addressed by a caller-supplied URL or shell command.
package localmodel

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/multica-ai/multica/server/internal/daemon/processtree"
)

const MaxModelBytes int64 = 64 << 30

var ErrNotFound = errors.New("local model not found")
var ErrStopped = errors.New("local model is stopped")

type Model struct {
	ID             string     `json:"id"`
	WorkspaceID    string     `json:"workspace_id"`
	OwnerID        string     `json:"owner_id"`
	Name           string     `json:"name"`
	SHA256         string     `json:"sha256"`
	Bytes          int64      `json:"bytes"`
	CreatedAt      time.Time  `json:"created_at"`
	Enabled        bool       `json:"enabled"`
	ContextSize    int        `json:"context_size"`
	GPULayers      int        `json:"gpu_layers"`
	RuntimeID      string     `json:"runtime_id,omitempty"`
	State          string     `json:"state"`
	Error          string     `json:"error,omitempty"`
	PID            int        `json:"pid,omitempty"`
	ActiveRequests int        `json:"active_requests"`
	ToolCheck      *ToolCheck `json:"tool_check,omitempty"`
}

func (m Model) ModelID() string { return "local:" + m.SHA256 }

type entry struct {
	model    Model
	url, key string
	cancel   context.CancelFunc
	done     chan struct{}
	ready    chan struct{}
}

type Manager struct {
	root      string
	mu        sync.Mutex
	models    map[string]*entry
	closed    bool
	installMu sync.Mutex
	uploadMu  sync.Mutex
	uploads   map[string]*modelUpload
	client    *http.Client
}

func New(root string) (*Manager, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	if err = os.MkdirAll(filepath.Join(root, "models"), 0700); err != nil {
		return nil, err
	}
	m := &Manager{root: root, models: map[string]*entry{}, client: &http.Client{Timeout: 3 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	dirs, err := os.ReadDir(filepath.Join(root, "models"))
	if err != nil {
		return nil, err
	}
	for _, dir := range dirs {
		if !dir.IsDir() || !validID(dir.Name()) {
			continue
		}
		data, err := os.ReadFile(filepath.Join(root, "models", dir.Name(), "model.json"))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		var model Model
		if json.Unmarshal(data, &model) != nil || model.ID != dir.Name() || len(model.SHA256) != 64 || model.WorkspaceID == "" || model.OwnerID == "" {
			return nil, errors.New("invalid local model registry")
		}
		model.State, model.PID, model.ActiveRequests, model.Error = "stopped", 0, 0, ""
		m.models[model.ID] = &entry{model: model}
	}
	return m, nil
}

func validID(id string) bool { u, err := uuid.Parse(id); return err == nil && u.String() == id }

func (m *Manager) List(workspace, owner string) []Model {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []Model{}
	for _, e := range m.models {
		if e.model.WorkspaceID == workspace && e.model.OwnerID == owner {
			out = append(out, e.model)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out
}

// EnabledModels is a host-only restart inventory, never an API response.
func (m *Manager) EnabledModels() []Model {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []Model{}
	for _, e := range m.models {
		if e.model.Enabled {
			out = append(out, e.model)
		}
	}
	return out
}

func (m *Manager) Wait(ctx context.Context, workspace, owner, id string) error {
	m.mu.Lock()
	e, err := m.lookup(workspace, owner, id)
	if err != nil {
		m.mu.Unlock()
		return err
	}
	done := e.done
	m.mu.Unlock()
	if done == nil {
		return ErrStopped
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-done:
	}
	model, err := m.Get(workspace, owner, id)
	if err != nil {
		return err
	}
	if model.Error != "" {
		return errors.New(model.Error)
	}
	return ErrStopped
}

func (m *Manager) lookup(workspace, owner, id string) (*entry, error) {
	e := m.models[id]
	if m.closed || e == nil || e.model.WorkspaceID != workspace || e.model.OwnerID != owner {
		return nil, ErrNotFound
	}
	return e, nil
}

func (m *Manager) Get(workspace, owner, id string) (Model, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, err := m.lookup(workspace, owner, id)
	if err != nil {
		return Model{}, err
	}
	return e.model, nil
}

func (m *Manager) persist(model Model) error {
	data, err := json.MarshalIndent(model, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(m.root, "models", model.ID, "model.json")
	if err = os.WriteFile(path+".tmp", data, 0600); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}

type contextReader struct {
	ctx context.Context
	r   io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.r.Read(p)
}

func (m *Manager) Import(ctx context.Context, workspace, owner, name string, src io.Reader) (Model, error) {
	name = strings.TrimSpace(name)
	if workspace == "" || owner == "" || name == "" || len([]rune(name)) > 160 {
		return Model{}, errors.New("a model name is required (up to 160 characters)")
	}
	id := uuid.NewString()
	dir := filepath.Join(m.root, "models", id)
	if err := os.Mkdir(dir, 0700); err != nil {
		return Model{}, err
	}
	committed := false
	defer func() {
		if !committed {
			_ = os.RemoveAll(dir)
		}
	}()
	f, err := os.OpenFile(filepath.Join(dir, "model.gguf.part"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return Model{}, err
	}
	h := sha256.New()
	r := contextReader{ctx, src}
	header := make([]byte, 24)
	_, err = io.ReadFull(r, header)
	if err != nil || string(header[:4]) != "GGUF" || binary.LittleEndian.Uint32(header[4:8]) < 2 || binary.LittleEndian.Uint32(header[4:8]) > 3 {
		_ = f.Close()
		return Model{}, errors.New("select a GGUF v2 or v3 model file")
	}
	w := io.MultiWriter(f, h)
	_, err = w.Write(header)
	var n int64
	if err == nil {
		n, err = io.Copy(w, io.LimitReader(r, MaxModelBytes-23))
	}
	if err == nil && n+24 > MaxModelBytes {
		err = errors.New("model exceeds the 64 GiB limit")
	}
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		return Model{}, err
	}
	if err = os.Rename(filepath.Join(dir, "model.gguf.part"), filepath.Join(dir, "model.gguf")); err != nil {
		return Model{}, err
	}
	model := Model{ID: id, WorkspaceID: workspace, OwnerID: owner, Name: name, SHA256: hex.EncodeToString(h.Sum(nil)), Bytes: n + 24, CreatedAt: time.Now().UTC(), State: "stopped", ContextSize: 8192, GPULayers: 0}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return Model{}, errors.New("local model manager is closed")
	}
	if err = m.persist(model); err != nil {
		return Model{}, err
	}
	m.models[id] = &entry{model: model}
	committed = true
	return model, nil
}

func (m *Manager) Configure(workspace, owner, id, name, runtimeID string, contextSize, gpuLayers int) (Model, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, err := m.lookup(workspace, owner, id)
	if err != nil {
		return Model{}, err
	}
	if e.cancel != nil {
		return Model{}, errors.New("stop the model before changing its configuration")
	}
	if strings.TrimSpace(name) == "" || len([]rune(name)) > 160 || contextSize < 1024 || contextSize > 131072 || gpuLayers < -1 || gpuLayers > 1000 {
		return Model{}, errors.New("invalid local model configuration")
	}
	next := e.model
	if next.ContextSize != contextSize || next.GPULayers != gpuLayers {
		next.ToolCheck = nil
	}
	next.Name = strings.TrimSpace(name)
	next.RuntimeID = runtimeID
	next.ContextSize = contextSize
	next.GPULayers = gpuLayers
	if err = m.persist(next); err != nil {
		return Model{}, err
	}
	e.model = next
	return next, nil
}

func (m *Manager) enginePath() string {
	name := "llama-server"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return filepath.Join(m.root, "engine", EngineVersion, name)
}

func (m *Manager) verifyFile(ctx context.Context, e *entry) (string, error) {
	path := filepath.Join(m.root, "models", e.model.ID, "model.gguf")
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() != e.model.Bytes {
		return "", errors.New("model file is missing or changed; import it again")
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err = io.Copy(h, contextReader{ctx, f}); err != nil {
		return "", err
	}
	if hex.EncodeToString(h.Sum(nil)) != e.model.SHA256 {
		return "", errors.New("model checksum changed; import it again")
	}
	return path, nil
}

func (m *Manager) Start(ctx context.Context, workspace, owner, id string) (Model, error) {
	m.mu.Lock()
	e, err := m.lookup(workspace, owner, id)
	if err != nil {
		m.mu.Unlock()
		return Model{}, err
	}
	if e.cancel != nil {
		ready := e.ready
		m.mu.Unlock()
		select {
		case <-ctx.Done():
			return Model{}, ctx.Err()
		case <-ready:
			model, err := m.Get(workspace, owner, id)
			if err == nil && model.State != "ready" {
				err = fmt.Errorf("local model is %s: %s", model.State, model.Error)
			}
			return model, err
		}
	}
	snapshot := &entry{model: e.model}
	m.mu.Unlock()
	path, err := m.verifyFile(ctx, snapshot)
	m.mu.Lock()
	e, lookupErr := m.lookup(workspace, owner, id)
	if lookupErr != nil {
		m.mu.Unlock()
		return Model{}, lookupErr
	}
	if ctx.Err() != nil {
		m.mu.Unlock()
		return Model{}, ctx.Err()
	}
	if e.cancel != nil {
		m.mu.Unlock()
		return m.Start(ctx, workspace, owner, id)
	}
	if err == nil && !m.Engine().Installed {
		err = errors.New("install the local inference engine first")
	}
	if err != nil {
		e.model.State = "error"
		e.model.Error = err.Error()
		m.mu.Unlock()
		return Model{}, err
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		m.mu.Unlock()
		return Model{}, err
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	keyBytes := make([]byte, 32)
	if _, err = rand.Read(keyBytes); err != nil {
		m.mu.Unlock()
		return Model{}, err
	}
	e.key = hex.EncodeToString(keyBytes)
	e.url = fmt.Sprintf("http://127.0.0.1:%d", port)
	processCtx, cancel := context.WithCancel(context.Background())
	e.cancel = cancel
	e.done = make(chan struct{})
	e.ready = make(chan struct{})
	e.model.State = "starting"
	e.model.Error = ""
	e.model.Enabled = true
	if err = m.persist(e.model); err != nil {
		cancel()
		e.cancel = nil
		m.mu.Unlock()
		return Model{}, err
	}
	// Keep interactive desktop headroom; GPU use remains an explicit setting.
	threads := max(1, min(4, runtime.NumCPU()/2))
	cmd := exec.Command(m.enginePath(), "--model", path, "--host", "127.0.0.1", "--port", fmt.Sprint(port), "--alias", e.model.ModelID(), "--ctx-size", fmt.Sprint(e.model.ContextSize), "--n-gpu-layers", fmt.Sprint(e.model.GPULayers), "--parallel", "1", "--threads", fmt.Sprint(threads), "--threads-batch", fmt.Sprint(threads), "--batch-size", "256", "--ubatch-size", "64", "--no-warmup", "--jinja", "--no-webui")
	// Avoid exposing the private endpoint key in the process command line.
	cmd.Env = engineEnvironment(e.key, filepath.Dir(m.enginePath()))
	log := &tailWriter{limit: 16 * 1024}
	cmd.Stdout = log
	cmd.Stderr = log
	done, ready := e.done, e.ready
	go func() {
		runErr := processtree.Run(processCtx, cmd, 3*time.Second)
		m.mu.Lock()
		e.model.PID = 0
		e.model.State = "stopped"
		e.cancel = nil
		if processCtx.Err() == nil {
			e.model.State = "error"
			e.model.Error = "inference process exited"
			if runErr != nil {
				e.model.Error = runErr.Error()
			}
			e.model.Error += "\n" + log.String()
		}
		close(done)
		m.mu.Unlock()
	}()
	base, key := e.url, e.key
	m.mu.Unlock()
	startupCtx, stopStartup := context.WithTimeout(ctx, 4*time.Minute)
	defer stopStartup()
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	defer close(ready)
	for {
		select {
		case <-startupCtx.Done():
			cancel()
			<-done
			return Model{}, fmt.Errorf("model startup: %w\n%s", startupCtx.Err(), log.String())
		case <-done:
			got, _ := m.Get(workspace, owner, id)
			return got, fmt.Errorf("local model failed to start: %s", got.Error)
		case <-ticker.C:
			req, _ := http.NewRequestWithContext(startupCtx, http.MethodGet, base+"/health", nil)
			req.Header.Set("Authorization", "Bearer "+key)
			resp, healthErr := m.client.Do(req)
			if healthErr != nil {
				continue
			}
			_ = resp.Body.Close()
			if resp.StatusCode != 200 {
				continue
			}
			m.mu.Lock()
			if e.cancel != nil {
				e.model.State = "ready"
			}
			got := e.model
			m.mu.Unlock()
			return got, nil
		}
	}
}

func engineEnvironment(key, dir string) []string {
	env := []string{"LLAMA_API_KEY=" + key}
	for _, k := range []string{"SystemRoot", "WINDIR", "TEMP", "TMP", "TMPDIR", "LANG", "LC_ALL", "CUDA_VISIBLE_DEVICES", "ROCR_VISIBLE_DEVICES"} {
		if v, ok := os.LookupEnv(k); ok {
			env = append(env, k+"="+v)
		}
	}
	if runtime.GOOS == "linux" {
		env = append(env, "LD_LIBRARY_PATH="+dir)
	}
	return env
}

func (m *Manager) Stop(ctx context.Context, workspace, owner, id string) (Model, error) {
	return m.stop(ctx, workspace, owner, id, true)
}

// Suspend releases owned resources at application shutdown while preserving the
// user's enabled setting for the next Multica startup.
func (m *Manager) Suspend(ctx context.Context, workspace, owner, id string) (Model, error) {
	return m.stop(ctx, workspace, owner, id, false)
}

func (m *Manager) stop(ctx context.Context, workspace, owner, id string, disable bool) (Model, error) {
	m.mu.Lock()
	e, err := m.lookup(workspace, owner, id)
	if err != nil {
		m.mu.Unlock()
		return Model{}, err
	}
	if disable {
		e.model.Enabled = false
	}
	if err = m.persist(e.model); err != nil {
		m.mu.Unlock()
		return Model{}, err
	}
	cancel, done := e.cancel, e.done
	if cancel != nil {
		e.model.State = "stopping"
		cancel()
	}
	m.mu.Unlock()
	if cancel != nil {
		select {
		case <-ctx.Done():
			return Model{}, ctx.Err()
		case <-done:
		}
	}
	return m.Get(workspace, owner, id)
}

func (m *Manager) Close() {
	m.mu.Lock()
	m.closed = true
	wait := []chan struct{}{}
	for _, e := range m.models {
		if e.cancel != nil {
			e.cancel()
			wait = append(wait, e.done)
		}
	}
	m.mu.Unlock()
	for _, done := range wait {
		<-done
	}
	m.uploadMu.Lock()
	for id, u := range m.uploads {
		u.mu.Lock()
		u.closed = true
		_ = os.Remove(u.path)
		u.mu.Unlock()
		delete(m.uploads, id)
	}
	m.uploadMu.Unlock()
}

type tailWriter struct {
	mu    sync.Mutex
	data  []byte
	limit int
}

func (w *tailWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	n := len(p)
	w.data = append(w.data, p...)
	if len(w.data) > w.limit {
		w.data = append([]byte(nil), w.data[len(w.data)-w.limit:]...)
	}
	return n, nil
}
func (w *tailWriter) String() string { w.mu.Lock(); defer w.mu.Unlock(); return string(w.data) }
