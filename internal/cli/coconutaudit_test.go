package cli

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/levellog"
)

func runCoconutAudit(t *testing.T, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	var out, errOut bytes.Buffer
	root := NewRoot(bytes.NewReader(nil), &out, &errOut)
	root.SetArgs(append([]string{"coconut-audit"}, args...))
	code = execute(root, &errOut)
	return out.String(), errOut.String(), code
}

// Classification: a cli-output change; the surface is the --json document. It fails when the
// command prints no JSON, drops parts, drops the fixed section parts or their unmeasured reason,
// or errors on a missing transcript directory instead of marking the skills unmeasured.
func TestCoconutAuditJSON(t *testing.T) {
	levelRepo(t, lightInstalled(), "")
	missing := filepath.Join(t.TempDir(), "absent")
	out, errOut, code := runCoconutAudit(t, "--json", "--transcripts-dir", missing)
	if code != 0 || errOut != "" {
		t.Fatalf("code %d stderr %q", code, errOut)
	}
	var rep struct {
		Parts []struct {
			Kind   string `json:"kind"`
			Name   string `json:"name"`
			Caught struct {
				Unmeasured string `json:"unmeasured"`
			} `json:"caught"`
		} `json:"parts"`
	}
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, out)
	}
	sections := 0
	kinds := map[string]string{}
	for _, p := range rep.Parts {
		kinds[p.Name] = p.Kind
		if p.Kind == "section" {
			sections++
			if p.Caught.Unmeasured == "" {
				t.Errorf("section %s has no unmeasured reason", p.Name)
			}
		}
	}
	if sections != 3 {
		t.Errorf("want 3 section parts, got %d:\n%s", sections, out)
	}
	for name, want := range map[string]string{"md-link-check": "gate", "skill:fix-pr": "skill", "tests": "test"} {
		if kinds[name] != want {
			t.Errorf("part %s has kind %q, want %q", name, kinds[name], want)
		}
	}
}

// Classification: a cli-output change; the surface is the exit code on a bad --since. It fails
// when the command accepts a moment it cannot parse.
func TestCoconutAuditBadSince(t *testing.T) {
	levelRepo(t, lightInstalled(), "")
	out, errOut, code := runCoconutAudit(t, "--since", "nonsense")
	if code != 1 || out != "" || !strings.Contains(errOut, "nonsense") {
		t.Errorf("code %d out %q err %q, want exit 1 with an error", code, out, errOut)
	}
}

// Classification: a cli-output change; the surface is the text form, one line per part with
// kind, name, stand, caught and proposal. It fails when a column is dropped or reordered, when
// the log count of a gate on log is not shown, or when an empty value is left blank.
func TestCoconutAuditText(t *testing.T) {
	root := levelRepo(t, lightInstalled(), "")
	if err := levellog.Append(root, "md-link-check", "broken link", time.Now()); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(t.TempDir(), "absent")
	out, errOut, code := runCoconutAudit(t, "--transcripts-dir", missing)
	if code != 0 || errOut != "" {
		t.Fatalf("code %d stderr %q", code, errOut)
	}
	for _, want := range []string{
		"gate  md-link-check  log  1  -",
		"gate  commit-test-gate  off  not measured  -",
		"skill  skill:fix-pr  off  not measured  -",
		"section  evidence  -  not measured  -",
		"test  tests  -  not measured  -",
	} {
		if !strings.Contains(out, want+"\n") {
			t.Errorf("no line %q in:\n%s", want, out)
		}
	}
	if !strings.HasPrefix(out, "coconut audit since 2026-03-01 (") {
		t.Errorf("first line is not the period:\n%s", out)
	}
}

// Classification: a cli-output change; the surface is a repo without components.toml. It fails
// when the command errors or does not print the reason the report is unmeasured.
func TestCoconutAuditNotInstalled(t *testing.T) {
	levelRepo(t, nil, "")
	out, errOut, code := runCoconutAudit(t)
	if code != 0 || errOut != "" || !strings.Contains(out, "not measured: lighthouse is not installed") {
		t.Errorf("code %d out %q err %q", code, out, errOut)
	}
}
