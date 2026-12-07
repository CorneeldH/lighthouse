package packcontract

import (
	"regexp"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// The pack unit pack/core/workflows/dependency-review.yml: a pull_request check that reviews
// the dependencies a PR adds. It reads no project value, so it holds no @@<key>@@ placeholder.

const dependencyReviewWorkflow = "core/workflows/dependency-review.yml"

// A parsed YAML step loses its comment, so the pin and its version comment are read from the text.
var pinnedUses = regexp.MustCompile(`(?m)^\s*- uses: ([\w.-]+/[\w.-]+)@[0-9a-f]{40} # v\d+(\.\d+)*\s*$`)

func TestDependencyReviewWorkflow(t *testing.T) {
	raw := readPack(t, dependencyReviewWorkflow)
	if strings.Contains(raw, "@@") {
		t.Fatal("the unit holds an @@ placeholder")
	}
	var wf struct {
		On          map[string]any    `yaml:"on"`
		Permissions map[string]string `yaml:"permissions"`
		Jobs        map[string]struct {
			RunsOn string `yaml:"runs-on"`
			Steps  []struct {
				Uses string `yaml:"uses"`
			} `yaml:"steps"`
		} `yaml:"jobs"`
	}
	if err := yaml.Unmarshal([]byte(raw), &wf); err != nil {
		t.Fatal(err)
	}
	if _, ok := wf.On["pull_request"]; !ok || len(wf.On) != 1 {
		t.Fatalf("on = %v, want only pull_request", wf.On)
	}
	if len(wf.Permissions) != 1 || wf.Permissions["contents"] != "read" {
		t.Fatalf("permissions = %v, want exactly contents: read", wf.Permissions)
	}
	if got, n := pinnedUses.FindAllString(raw, -1), strings.Count(raw, "uses:"); len(got) != n {
		t.Fatalf("%d of %d uses are pinned by a 40-hex SHA with a # vN comment", len(got), n)
	}
	if len(wf.Jobs) != 1 {
		t.Fatalf("%d jobs, want 1", len(wf.Jobs))
	}
	for _, job := range wf.Jobs {
		if job.RunsOn != "ubuntu-latest" {
			t.Fatalf("runs-on = %q", job.RunsOn)
		}
		var checkout, review bool
		for _, s := range job.Steps {
			checkout = checkout || strings.HasPrefix(s.Uses, "actions/checkout@")
			review = review || strings.HasPrefix(s.Uses, "actions/dependency-review-action@")
		}
		if !checkout || !review {
			t.Fatalf("checkout %v, dependency-review-action %v", checkout, review)
		}
	}
}
