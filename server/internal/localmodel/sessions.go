package localmodel

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/google/uuid"
)

type transcript struct {
	Model    string        `json:"model"`
	Messages []ChatMessage `json:"messages"`
}

func (b *Binding) sessionDir(scope string) (string, error) {
	if b == nil || b.Manager == nil || scope == "" {
		return "", errors.New("local conversation has no agent scope")
	}
	sum := sha256.Sum256([]byte(b.WorkspaceID + "\x00" + b.OwnerID + "\x00" + b.ModelID + "\x00" + scope))
	return filepath.Join(b.Manager.root, "sessions", hex.EncodeToString(sum[:])), nil
}

func (b *Binding) LoadSession(scope, id, model string) ([]ChatMessage, error) {
	if !validID(id) {
		return nil, errors.New("invalid local conversation ID")
	}
	dir, err := b.sessionDir(scope)
	if err != nil {
		return nil, err
	}
	info, err := os.Lstat(filepath.Join(dir, id+".json"))
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > 4<<20 {
		return nil, errors.New("invalid local conversation file")
	}
	data, err := os.ReadFile(filepath.Join(dir, id+".json"))
	if err != nil {
		return nil, err
	}
	var stored transcript
	if json.Unmarshal(data, &stored) != nil || stored.Model != model {
		return nil, errors.New("local conversation model changed")
	}
	return stored.Messages, nil
}

func (b *Binding) SaveSession(scope, id, model string, messages []ChatMessage) (string, error) {
	if id == "" {
		id = uuid.NewString()
	}
	if !validID(id) {
		return "", errors.New("invalid local conversation ID")
	}
	dir, err := b.sessionDir(scope)
	if err != nil {
		return "", err
	}
	if err = os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	data, err := json.Marshal(transcript{model, messages})
	if err != nil {
		return "", err
	}
	if len(data) > 4<<20 {
		return "", errors.New("local conversation is too large")
	}
	path := filepath.Join(dir, id+".json")
	if err = os.WriteFile(path+".tmp", data, 0600); err != nil {
		return "", err
	}
	if err = os.Rename(path+".tmp", path); err != nil {
		return "", err
	}
	return id, nil
}
