package checkinstr

import (
	"bytes"
	"io"
	"path/filepath"
	"strings"
	"testing"
)

// Red if a native absolute path (C:\… on Windows) is joined to the repo root again, so the
// mirror check reads a file that does not exist and ignores the exceptions.
func TestExceptionsPathKeepsAbsolutePaths(t *testing.T) {
	native := filepath.Join(t.TempDir(), "mirror-exceptions.txt")
	cases := []struct{ value, want string }{
		{native, native},
		{"/srv/mirror-exceptions.txt", "/srv/mirror-exceptions.txt"},
		{"mirror/exceptions.txt", "/repo/mirror/exceptions.txt"},
	}
	for _, c := range cases {
		if got := exceptionsPath("/repo", c.value); got != c.want {
			t.Errorf("exceptionsPath(%q) = %q, want %q", c.value, got, c.want)
		}
	}
}

// Red when Collect keeps the detail lines of a FAIL out of its message, or when its findings,
// skips or reason differ from what Run prints.
func TestCollectFoldsDetailIntoFinding(t *testing.T) {
	r := &report{out: io.Discard}
	r.fail("head")
	r.line("      detail one\n")
	r.line("      detail two\n")
	r.fail("second")
	r.skip("skipped")
	if got := r.failures; len(got) != 2 || got[0] != "head\n      detail one\n      detail two" || got[1] != "second" {
		t.Errorf("failures = %q", got)
	}
	var errOut bytes.Buffer
	res, code := Collect(t.TempDir()+"/nope", "", &errOut)
	if code != 3 || res.Reason == "" || !strings.Contains(errOut.String(), "COULD NOT CHECK — "+res.Reason) {
		t.Errorf("code %d, reason %q, stderr %q", code, res.Reason, errOut.String())
	}
}

// Red when Collect returns an empty Result for a repo where Run prints a FAIL and a SKIPPED, or
// when its exit code differs from Run's.
func TestCollectMatchesRunOutput(t *testing.T) {
	files := emptySkillRoots().with(
		tree{".claude/skills/a/SKILL.md": skillText("same", "first", nil, "body")},
		tree{".claude/skills/b/SKILL.md": skillText("same", "second", nil, "body")},
	)
	ran := check(t, files, runOptions{})
	if ran.code != 1 || !strings.Contains(ran.stdout, "FAIL") || !strings.Contains(ran.stdout, "SKIPPED") {
		t.Fatalf("setup: exit %d, want 1 with a FAIL and a SKIPPED:\n%s", ran.code, ran.stdout)
	}
	res, code := Collect(ran.root, ran.personal, io.Discard)
	if code != ran.code || len(res.Findings) == 0 || len(res.Skipped) == 0 {
		t.Fatalf("Collect: code %d, result %+v; Run: code %d\n%s", code, res, ran.code, ran.stdout)
	}
	for _, f := range res.Findings {
		if !strings.Contains(ran.stdout, "FAIL  "+f) {
			t.Errorf("finding %q is not a FAIL line of Run:\n%s", f, ran.stdout)
		}
	}
	if !strings.Contains(ran.stdout, "SKIPPED  "+res.Skipped[0]) {
		t.Errorf("skip %q is not a SKIPPED line of Run:\n%s", res.Skipped[0], ran.stdout)
	}
}
