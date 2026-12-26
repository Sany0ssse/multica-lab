package localmodel

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

// Small requests stay below reverse-proxy body buffers. No browser or server
// needs to hold multi-gigabyte weights in memory.
const UploadChunkBytes int64 = 4 << 20

type Upload struct {
	ID         string `json:"id"`
	Offset     int64  `json:"offset"`
	Bytes      int64  `json:"bytes"`
	ChunkBytes int64  `json:"chunk_bytes"`
}
type modelUpload struct {
	mu                           sync.Mutex
	state                        Upload
	workspace, owner, name, path string
	touched                      time.Time
	closed                       bool
}

func (m *Manager) BeginUpload(workspace, owner, name string, size int64) (Upload, error) {
	name = strings.TrimSpace(name)
	if workspace == "" || owner == "" || name == "" || len([]rune(name)) > 160 || size < 24 || size > MaxModelBytes {
		return Upload{}, errors.New("invalid model name or GGUF size (maximum 64 GiB)")
	}
	m.uploadMu.Lock()
	defer m.uploadMu.Unlock()
	if m.uploads == nil {
		m.uploads = map[string]*modelUpload{}
	}
	owned := 0
	for id, u := range m.uploads {
		u.mu.Lock()
		if time.Since(u.touched) > time.Hour {
			u.closed = true
			_ = os.Remove(u.path)
			delete(m.uploads, id)
		} else if u.workspace == workspace && u.owner == owner {
			owned++
		}
		u.mu.Unlock()
	}
	if owned >= 2 || len(m.uploads) >= 16 {
		return Upload{}, errors.New("finish or cancel an existing model upload first")
	}
	dir := filepath.Join(m.root, "uploads")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return Upload{}, err
	}
	f, err := os.CreateTemp(dir, "model-*.part")
	if err != nil {
		return Upload{}, err
	}
	_ = f.Close()
	u := &modelUpload{state: Upload{ID: uuid.NewString(), Bytes: size, ChunkBytes: UploadChunkBytes}, workspace: workspace, owner: owner, name: name, path: f.Name(), touched: time.Now()}
	m.uploads[u.state.ID] = u
	return u.state, nil
}

// Returns a locked, owner-bound upload. Removal follows the same lock order.
func (m *Manager) lockUpload(workspace, owner, id string) (*modelUpload, error) {
	m.uploadMu.Lock()
	defer m.uploadMu.Unlock()
	u := m.uploads[id]
	if u == nil || u.workspace != workspace || u.owner != owner {
		return nil, ErrNotFound
	}
	u.mu.Lock()
	if u.closed || time.Since(u.touched) > time.Hour {
		u.mu.Unlock()
		return nil, ErrNotFound
	}
	u.touched = time.Now()
	return u, nil
}
func (m *Manager) AppendUpload(workspace, owner, id string, offset int64, src io.Reader) (Upload, error) {
	u, err := m.lockUpload(workspace, owner, id)
	if err != nil {
		return Upload{}, err
	}
	defer u.mu.Unlock()
	if offset != u.state.Offset {
		return u.state, errors.New("model upload offset mismatch")
	}
	data, err := io.ReadAll(io.LimitReader(src, UploadChunkBytes+1))
	if err != nil {
		return u.state, err
	}
	if len(data) == 0 || int64(len(data)) > UploadChunkBytes || int64(len(data)) > u.state.Bytes-offset {
		return u.state, errors.New("invalid model upload chunk size")
	}
	f, err := os.OpenFile(u.path, os.O_WRONLY, 0600)
	if err != nil {
		return u.state, err
	}
	n, err := f.WriteAt(data, offset)
	closeErr := f.Close()
	if err != nil {
		return u.state, err
	}
	if closeErr != nil {
		return u.state, closeErr
	}
	u.state.Offset += int64(n)
	return u.state, nil
}
func (m *Manager) FinishUpload(ctx context.Context, workspace, owner, id string) (Model, error) {
	u, err := m.lockUpload(workspace, owner, id)
	if err != nil {
		return Model{}, err
	}
	if u.state.Offset != u.state.Bytes {
		u.mu.Unlock()
		return Model{}, errors.New("model upload is incomplete")
	}
	f, err := os.Open(u.path)
	if err != nil {
		u.mu.Unlock()
		return Model{}, err
	}
	model, err := m.Import(ctx, workspace, owner, u.name, f)
	_ = f.Close()
	u.closed = true
	_ = os.Remove(u.path)
	u.mu.Unlock()
	m.uploadMu.Lock()
	delete(m.uploads, id)
	m.uploadMu.Unlock()
	return model, err
}
func (m *Manager) CancelUpload(workspace, owner, id string) error {
	m.uploadMu.Lock()
	defer m.uploadMu.Unlock()
	u := m.uploads[id]
	if u == nil || u.workspace != workspace || u.owner != owner {
		return ErrNotFound
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	u.closed = true
	err := os.Remove(u.path)
	delete(m.uploads, id)
	return err
}
