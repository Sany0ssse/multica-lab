package localmodel

import (
	"bytes"
	"context"
	"encoding/binary"
	"testing"
)

func TestChunkedModelUpload(t *testing.T) {
	m, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	data := make([]byte, 30)
	copy(data, "GGUF")
	binary.LittleEndian.PutUint32(data[4:], 3)
	u, err := m.BeginUpload("w", "owner", "My model", int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = m.AppendUpload("w", "other", u.ID, 0, bytes.NewReader(data)); err == nil {
		t.Fatal("cross-owner upload")
	}
	if _, err = m.AppendUpload("w", "owner", u.ID, 1, bytes.NewReader(data)); err == nil {
		t.Fatal("wrong offset accepted")
	}
	if _, err = m.AppendUpload("w", "owner", u.ID, 0, bytes.NewReader(data[:10])); err != nil {
		t.Fatal(err)
	}
	if _, err = m.FinishUpload(context.Background(), "w", "owner", u.ID); err == nil {
		t.Fatal("incomplete upload accepted")
	}
	u, err = m.AppendUpload("w", "owner", u.ID, 10, bytes.NewReader(data[10:]))
	if err != nil || u.Offset != 30 {
		t.Fatal(u, err)
	}
	model, err := m.FinishUpload(context.Background(), "w", "owner", u.ID)
	if err != nil || model.Name != "My model" || model.Bytes != 30 {
		t.Fatal(model, err)
	}
	if _, err = m.AppendUpload("w", "owner", u.ID, 30, bytes.NewReader(nil)); err == nil {
		t.Fatal("finished upload still writable")
	}
}

func TestChunkedUploadRejectsOverflowAndCancels(t *testing.T) {
	m, _ := New(t.TempDir())
	defer m.Close()
	if _, err := m.BeginUpload("w", "o", "x", MaxModelBytes+1); err == nil {
		t.Fatal("oversized model")
	}
	u, _ := m.BeginUpload("w", "o", "x", 24)
	if _, err := m.AppendUpload("w", "o", u.ID, 0, bytes.NewReader(make([]byte, 25))); err == nil {
		t.Fatal("overflow accepted")
	}
	if err := m.CancelUpload("w", "o", u.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := m.FinishUpload(context.Background(), "w", "o", u.ID); err == nil {
		t.Fatal("cancelled upload imported")
	}
}
