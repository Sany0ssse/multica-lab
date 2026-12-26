package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image/jpeg"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/multica-ai/multica/server/internal/qualityci"
	"github.com/multica-ai/multica/server/internal/studio"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
)

func interfaceDir(ws, id pgtype.UUID) string {
	return filepath.Join(os.Getenv("MULTICA_BROWSER_PLANS"), ws.String(), id.String())
}

func interfaceAvailable(ws, id pgtype.UUID) bool {
	if !filepath.IsAbs(os.Getenv("MULTICA_BROWSER_PLANS")) {
		return false
	}
	for _, path := range []string{os.Getenv("MULTICA_BROWSER_RUNNER"), filepath.Join(interfaceDir(ws, id), "plan.json")} {
		if !filepath.IsAbs(path) {
			return false
		}
		info, err := os.Stat(path)
		if err != nil || !info.Mode().IsRegular() {
			return false
		}
	}
	return true
}

// A fail-closed verdict is derived from measurements, never a runner's boolean.
func browserVerdict(probes []studio.BrowserProbe) (string, string) {
	invalid := "incomplete"
	if len(probes) != 2 {
		return "failed", invalid
	}
	failed := false
	for i, p := range probes {
		if p.Width != []int{1366, 390}[i] || p.Height != []int{820, 844}[i] || p.Actions < 0 || p.Assertions < 1 || p.Errors < 0 || p.Overflow < 0 || p.Violations < 0 ||
			p.Tolerance < 0 || p.Tolerance > 0.1 || p.Difference != nil && (*p.Difference < 0 || *p.Difference > 1) {
			return "failed", invalid
		}
		images := 1
		if p.Motion != "off" {
			images = 3
			if p.Motion != "passed" || p.Frames < 4 || p.Changes < 2 || p.Frames <= p.Changes || p.Duration < 1 || (p.Reduced != "passed" && p.Reduced != "off") {
				failed = true
			}
		} else if p.Reduced != "off" {
			return "failed", invalid
		}
		if len(p.Images) != images {
			return "failed", invalid
		}
		for _, b := range p.Images {
			cfg, err := jpeg.DecodeConfig(bytes.NewReader(b))
			if err != nil || cfg.Width < 1 || cfg.Width > 640 || cfg.Height < 1 || cfg.Height > 760 || len(b) > 100<<10 {
				return "failed", invalid
			}
			if _, err = jpeg.Decode(bytes.NewReader(b)); err != nil {
				return "failed", invalid
			}
		}
		if p.Errors+p.Overflow+p.Violations > 0 || p.Difference != nil && *p.Difference > p.Tolerance {
			failed = true
		}
	}
	if (probes[0].Motion == "off") != (probes[1].Motion == "off") {
		return "failed", invalid
	}
	if failed {
		return "failed", "checks"
	}
	return "passed", ""
}

type browserOutput struct{ data bytes.Buffer }

func (w *browserOutput) Write(p []byte) (int, error) {
	if w.data.Len()+len(p) > 850<<10 {
		return 0, errors.New("browser report too large")
	}
	return w.data.Write(p)
}

func executeBrowser(ctx context.Context, key studyKey, c *studio.InterfaceCheck) {
	c.Status, c.Reason = "failed", "runner"
	if !interfaceAvailable(key.ws, key.id) {
		c.Reason = "plan"
		return
	}
	cmd := exec.CommandContext(ctx, "node", os.Getenv("MULTICA_BROWSER_RUNNER"), interfaceDir(key.ws, key.id), c.Head)
	cmd.WaitDelay = 2 * time.Second
	cmd.Dir = filepath.Dir(os.Getenv("MULTICA_BROWSER_RUNNER"))
	// Do not hand server credentials, NODE_OPTIONS or proxy settings to the child.
	cmd.Env = []string{"CI=1"}
	for _, name := range []string{"PATH", "SystemRoot", "HOME", "USERPROFILE", "LOCALAPPDATA", "TEMP", "TMP", "TMPDIR", "PLAYWRIGHT_BROWSERS_PATH", "PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH"} {
		if v, ok := os.LookupEnv(name); ok {
			cmd.Env = append(cmd.Env, name+"="+v)
		}
	}
	var buf browserOutput
	cmd.Stdout = &buf
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			c.Reason = "timeout"
		}
		return
	}
	var out struct {
		Head   string                `json:"head"`
		Error  string                `json:"error"`
		Probes []studio.BrowserProbe `json:"probes"`
	}
	if json.Unmarshal(buf.data.Bytes(), &out) != nil {
		return
	}
	if out.Error == "head" || out.Head != c.Head {
		c.Reason = "head"
		return
	}
	if out.Error == "plan" || out.Error == "baseline" || out.Error == "runner" {
		c.Reason = out.Error
		return
	}
	c.Status, c.Reason = browserVerdict(out.Probes)
	if c.Reason != "incomplete" {
		c.Probes = out.Probes
	}
}

// Claim under the issue lock, release it during Chromium execution, then
// conditionally publish. A cancellation or a newer run wins over late output.
func (h *Handler) browserTransition(ctx context.Context, k studyKey, result *studio.InterfaceCheck) (*studio.InterfaceCheck, error) {
	tx, err := h.TxStarter.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	v, err := studio.Lock(ctx, tx, k.ws, k.id)
	if err != nil {
		return nil, err
	}
	c := v.Interface
	if c == nil {
		return nil, nil
	}
	if result == nil {
		if c.Status == "running" && time.Since(c.Updated) > 2*time.Minute {
			c.Status, c.Reason = "failed", "timeout"
		} else if c.Status != "queued" {
			return nil, nil
		}
	} else if c.Status != "running" || result.RunID != c.RunID {
		return nil, nil
	}
	access := studyAccess(ctx, db.New(tx), k.ws, k.id, parseUUID(c.OperatorID))
	switch {
	case errors.Is(access, pgx.ErrNoRows) || errors.Is(access, errStudyAccess):
		c.Status, c.Reason = "failed", "access"
	case access != nil:
		return nil, access
	case c.Scope != v.Scope:
		c.Status, c.Reason = "failed", "stale"
	case result != nil:
		*c = *result
	case c.Status == "queued":
		ci, err := qualityci.Read(ctx, tx, k.ws, k.id)
		if err != nil {
			return nil, err
		}
		c.Head = studio.SingleHead(ci)
		if len(ci.Pulls) > 0 && c.Head == "" {
			c.Status, c.Reason = "failed", "head"
		} else {
			c.Status = "running"
		}
	}
	c.Updated = time.Now().UTC()
	if err = studio.Save(ctx, tx, k.ws, k.id, &v); err != nil {
		return nil, err
	}
	if err = tx.Commit(ctx); err != nil {
		return nil, err
	}
	if result == nil && c.Status == "running" {
		return c, nil
	}
	return nil, nil
}

func (h *Handler) browserJob(ctx context.Context) error {
	var k studyKey
	err := h.DB.QueryRow(ctx, `SELECT workspace_id,issue_id FROM issue_studio
 WHERE data#>>'{interface,status}' IN ('queued','running')
 AND (data#>>'{interface,status}'='queued' OR (data#>>'{interface,updated}')::timestamptz < now()-interval '2 minutes')
 ORDER BY updated_at LIMIT 1`).Scan(&k.ws, &k.id)
	if err != nil {
		return err
	}
	c, err := h.browserTransition(ctx, k, nil)
	if err != nil || c == nil {
		return err
	}
	bounded, cancel := context.WithTimeout(ctx, 90*time.Second)
	executeBrowser(bounded, k, c)
	cancel()
	_, err = h.browserTransition(ctx, k, c)
	return err
}

func (h *Handler) RunInterfaceChecks(ctx context.Context) {
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		step, cancel := context.WithTimeout(ctx, 105*time.Second)
		err := h.browserJob(step)
		cancel()
		if err != nil && !errors.Is(err, pgx.ErrNoRows) && ctx.Err() == nil {
			slog.Warn("browser check unavailable", "error", err)
		}
	}
}
