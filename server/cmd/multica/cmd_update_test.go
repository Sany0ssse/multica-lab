// Modified by Multica community fork contributors.
package main

import (
	"strings"
	"testing"
)

func TestRunUpdateRejectsNonPositiveDownloadTimeout(t *testing.T) {
	orig := updateDownloadTimeout
	updateDownloadTimeout = 0
	t.Cleanup(func() { updateDownloadTimeout = orig })

	err := runUpdate(nil, nil)
	if err == nil || !strings.Contains(err.Error(), "download timeout must be greater than zero") {
		t.Fatalf("runUpdate error = %v, want download timeout validation", err)
	}
}

func TestRunUpdateRequiresForkChannel(t *testing.T) {
	t.Setenv("MULTICA_RELEASE_REPOSITORY", "")
	if err := runUpdate(nil, nil); err == nil || !strings.Contains(err.Error(), "scripts/install") {
		t.Fatalf("expected instructions for building locally, got %v", err)
	}
}
