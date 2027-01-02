package repopins

import (
	"regexp"
	"strings"
	"testing"
)

// TestVulnwatchWorkflow pins what the daily govulncheck workflow must keep: a schedule and a manual
// trigger, no overlapping runs, the toolchain of go.mod, and a pinned govulncheck.
func TestVulnwatchWorkflow(t *testing.T) {
	text := read(t, ".github", "workflows", "vulnwatch.yml")
	for _, want := range []string{
		"schedule:", "workflow_dispatch:", "cancel-in-progress: false", "timeout-minutes: 20",
		"go-version-file: go.mod", "GOTOOLCHAIN: local", "--scan main=", "--scan release=",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("vulnwatch.yml lacks %q", want)
		}
	}
	if !regexp.MustCompile(`(?m)^\s+GOVULNCHECK_VERSION: v\d+\.\d+\.\d+$`).MatchString(text) {
		t.Error("vulnwatch.yml pins no GOVULNCHECK_VERSION of the form vX.Y.Z")
	}
	if strings.Contains(text, "@latest") {
		t.Error("vulnwatch.yml uses @latest")
	}
}
