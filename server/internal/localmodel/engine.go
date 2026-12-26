// Modified by Multica community fork contributors.

package localmodel

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// EngineVersion is pinned with the upstream release-asset SHA-256 values.
// Updating it requires updating the manifest, not trusting a latest download.
const EngineVersion = "b11063"

type engineAsset struct{ name, sha string }

var engineAssets = map[string]engineAsset{
	"windows/amd64": {"win-vulkan-x64.zip", "417bb70dc3deeaef42328e1b1f2ba7a30db95401d2223b4fb41150f0d92b246b"},
	"windows/arm64": {"win-cpu-arm64.zip", "629d1e49d5ce26f0c433968d596b5738e1ae673f429e3d3c61cc2650510d359c"},
	"linux/amd64":   {"ubuntu-x64.tar.gz", "39476232e3b79b31b7960beacaa3a17aa49c1694511da91c25aa125feaa1ad15"},
	"darwin/arm64":  {"macos-arm64.tar.gz", "82d8846dc0a51f4493ff914a0b53e612a3a7a4834f48986283a99af6d51dd793"},
}

type EngineStatus struct {
	Installed bool   `json:"installed"`
	Supported bool   `json:"supported"`
	Version   string `json:"version"`
	Platform  string `json:"platform"`
}

func (m *Manager) Engine() EngineStatus {
	platform := runtime.GOOS + "/" + runtime.GOARCH
	_, supported := engineAssets[platform]
	info, err := os.Lstat(m.enginePath())
	return EngineStatus{err == nil && info.Mode().IsRegular(), supported, EngineVersion, platform}
}

func (m *Manager) InstallEngine(ctx context.Context) (EngineStatus, error) {
	m.installMu.Lock()
	defer m.installMu.Unlock()
	status := m.Engine()
	if status.Installed {
		return status, nil
	}
	a, ok := engineAssets[status.Platform]
	if !ok {
		return status, errors.New("local inference is not available on this platform")
	}
	dir := filepath.Join(m.root, "engine")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return status, err
	}
	stage, err := os.MkdirTemp(dir, "install-")
	if err != nil {
		return status, err
	}
	defer os.RemoveAll(stage)
	archive := filepath.Join(stage, "download")
	url := "https://github.com/ggml-org/llama.cpp/releases/download/" + EngineVersion + "/llama-" + EngineVersion + "-bin-" + a.name
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return status, err
	}
	client := &http.Client{Timeout: 10 * time.Minute, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if req.URL.Scheme != "https" || len(via) > 5 {
			return errors.New("invalid engine download redirect")
		}
		return nil
	}}
	resp, err := client.Do(req)
	if err != nil {
		return status, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return status, fmt.Errorf("engine download returned %d", resp.StatusCode)
	}
	f, err := os.OpenFile(archive, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return status, err
	}
	h := sha256.New()
	n, copyErr := io.Copy(io.MultiWriter(f, h), io.LimitReader(resp.Body, 256<<20))
	closeErr := f.Close()
	if copyErr != nil {
		return status, copyErr
	}
	if closeErr != nil {
		return status, closeErr
	}
	if n >= 256<<20 || hex.EncodeToString(h.Sum(nil)) != a.sha {
		return status, errors.New("engine download checksum mismatch")
	}
	bin := filepath.Join(stage, "bin")
	if err = os.Mkdir(bin, 0700); err != nil {
		return status, err
	}
	if strings.HasSuffix(a.name, ".zip") {
		err = extractEngineZip(archive, bin)
	} else {
		err = extractEngineTar(archive, bin)
	}
	if err != nil {
		return status, err
	}
	if _, err = os.Stat(filepath.Join(bin, filepath.Base(m.enginePath()))); err != nil {
		return status, errors.New("inference executable missing from release")
	}
	if err = os.Rename(bin, filepath.Dir(m.enginePath())); err != nil {
		return status, err
	}
	return m.Engine(), nil
}

// Flatten only regular files from the verified archive into the private engine
// directory. No archive path can address anything outside the staging directory.
func engineFile(dir, name string, r io.Reader, size int64) error {
	base := filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	if base == "." || base == ".." || size < 0 || size > 256<<20 {
		return errors.New("invalid engine archive member")
	}
	f, err := os.OpenFile(filepath.Join(dir, base), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0700)
	if err != nil {
		return err
	}
	_, err = io.CopyN(f, r, size)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	return closeErr
}
func extractEngineZip(archive, dir string) error {
	r, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer r.Close()
	var total uint64
	for _, f := range r.File {
		if f.FileInfo().IsDir() {
			continue
		}
		if !f.Mode().IsRegular() {
			return errors.New("non-regular engine archive entry")
		}
		total += f.UncompressedSize64
		if total > 1<<30 {
			return errors.New("engine archive too large")
		}
		src, err := f.Open()
		if err != nil {
			return err
		}
		err = engineFile(dir, f.Name, src, int64(f.UncompressedSize64))
		_ = src.Close()
		if err != nil {
			return err
		}
	}
	return nil
}
func extractEngineTar(archive, dir string) error {
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close()
	r := tar.NewReader(gz)
	var total int64
	for {
		h, err := r.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if h.Typeflag == tar.TypeDir {
			continue
		}
		if h.Typeflag != tar.TypeReg {
			return errors.New("non-regular engine archive entry")
		}
		total += h.Size
		if total > 1<<30 {
			return errors.New("engine archive too large")
		}
		if err = engineFile(dir, h.Name, r, h.Size); err != nil {
			return err
		}
	}
}
