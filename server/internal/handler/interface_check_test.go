package handler

import (
	"bytes"
	"context"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/multica-ai/multica/server/internal/studio"
)

func browserFixture(t *testing.T, id string) studyKey {
	t.Helper()
	root := t.TempDir()
	key := studyKey{parseUUID(testWorkspaceID), parseUUID(id)}
	t.Setenv("MULTICA_BROWSER_PLANS", root)
	dir := interfaceDir(key.ws, key.id)
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "plan.json")
	if err := os.WriteFile(path, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MULTICA_BROWSER_RUNNER", path)
	return key
}

func browserMeasurements(t *testing.T) []studio.BrowserProbe {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, image.NewRGBA(image.Rect(0, 0, 20, 20)), nil); err != nil {
		t.Fatal(err)
	}
	p := studio.BrowserProbe{Width: 1366, Height: 820, Assertions: 2, Motion: "passed", Reduced: "passed", Frames: 30, Changes: 15, Duration: 300, Images: [][]byte{b.Bytes(), b.Bytes(), b.Bytes()}}
	mobile := p
	mobile.Width, mobile.Height = 390, 844
	return []studio.BrowserProbe{p, mobile}
}

func TestBrowserVerdict(t *testing.T) {
	probes := browserMeasurements(t)
	if s, _ := browserVerdict(probes); s != "passed" {
		t.Fatal(s)
	}
	diff := 0.01
	for name, change := range map[string]func(*studio.BrowserProbe){
		"one frame":         func(p *studio.BrowserProbe) { p.Frames = 1 },
		"no motion":         func(p *studio.BrowserProbe) { p.Changes = 0 },
		"errors":            func(p *studio.BrowserProbe) { p.Errors++ },
		"overflow":          func(p *studio.BrowserProbe) { p.Overflow++ },
		"baseline":          func(p *studio.BrowserProbe) { p.Difference = &diff },
		"no images":         func(p *studio.BrowserProbe) { p.Images = nil },
		"no reduced motion": func(p *studio.BrowserProbe) { p.Reduced = "failed" },
		"empty":             func(p *studio.BrowserProbe) { p.Assertions = 0 },
		"layout":            func(p *studio.BrowserProbe) { p.Violations = 1 },
	} {
		copy := browserMeasurements(t)
		change(&copy[1])
		if s, _ := browserVerdict(copy); s != "failed" {
			t.Error(name)
		}
	}
}

func TestBrowserGuards(t *testing.T) {
	ctx := context.Background()
	f := fakeStudy{id: dbfx.Issue(t, "Static preview")}
	v := f.call(t, false, nil, 200)
	f.call(t, false, deliveryCommand(v, "interface_run"), 400)
	key := browserFixture(t, f.id)
	forged := deliveryCommand(v, "interface_run")
	forged["probes"] = browserMeasurements(t)
	f.call(t, false, forged, 400)
	v = f.call(t, false, deliveryCommand(v, "interface_run"), 200)
	blocked := func() {
		t.Helper()
		if _, err := testPool.Exec(ctx, "UPDATE issue SET status='done' WHERE id=$1", f.id); err == nil || !strings.Contains(err.Error(), "studio acceptance required") {
			t.Fatalf("guard %v", err)
		}
	}
	blocked()
	accept := func(result *studio.InterfaceCheck) {
		t.Helper()
		result.Probes = browserMeasurements(t)
		result.Status, result.Reason = browserVerdict(result.Probes)
		if _, err := testHandler.browserTransition(ctx, key, result); err != nil {
			t.Fatal(err)
		}
	}
	claim := func() *studio.InterfaceCheck {
		t.Helper()
		c, err := testHandler.browserTransition(ctx, key, nil)
		if err != nil || c == nil {
			t.Fatalf("claim %v", err)
		}
		if duplicate, err := testHandler.browserTransition(ctx, key, nil); err != nil || duplicate != nil {
			t.Fatal("duplicate claim")
		}
		v = f.call(t, false, nil, 200)
		return c
	}
	first := claim()
	v = f.call(t, false, deliveryCommand(v, "interface_cancel"), 200)
	v = f.call(t, false, deliveryCommand(v, "interface_run"), 200)
	second := claim()
	accept(first)
	blocked()
	accept(second)
	v = f.call(t, false, nil, 200)
	if !v.Ready || v.Interface.RunID != second.RunID {
		t.Fatal("current evidence missing")
	}
	if _, err := testPool.Exec(ctx, "UPDATE issue SET title='New scope' WHERE id=$1", f.id); err != nil {
		t.Fatal(err)
	}
	blocked()
	v = f.call(t, false, nil, 200)
	if v.Ready {
		t.Fatal("accepted old run")
	}
	v = f.call(t, false, deliveryCommand(v, "interface_run"), 200)
	expired := claim()
	if _, err := testPool.Exec(ctx, `UPDATE issue_studio SET data=jsonb_set(data,'{interface,updated}',to_jsonb($1::text)) WHERE issue_id=$2`, time.Now().Add(-3*time.Minute).UTC().Format(time.RFC3339), f.id); err != nil {
		t.Fatal(err)
	}
	if _, err := testHandler.browserTransition(ctx, key, nil); err != nil {
		t.Fatal(err)
	}
	accept(expired)
	v = f.call(t, false, nil, 200)
	if v.Interface.Reason != "timeout" || v.Ready {
		t.Fatal("late result")
	}
	v = f.call(t, false, deliveryCommand(v, "interface_disable"), 200)
	if !v.Ready || v.Interface != nil {
		t.Fatal("removal")
	}
}
