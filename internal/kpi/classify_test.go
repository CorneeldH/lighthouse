package kpi

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

type classifyRow struct {
	Fn    string `json:"fn"`
	Input string `json:"input"`
	Want  any    `json:"want"`
	From  string `json:"from"`
}

// knownDivergence lists the rows where Go deliberately differs from Python (see the package
// comment): Go's \b is ASCII-only, so a pattern that ends on a non-ASCII digit does not match.
// The value is what Go answers; the row's own "want" is Python's answer.
var knownDivergence = map[string]any{
	"fix_pr\x00fix ١٢٣": false,
}

func TestClassifyParity(t *testing.T) {
	fixtures, err := filepath.Abs("../../tests/pack/fixtures/kpi")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("LIGHTHOUSE_HEADINGS", filepath.Join(fixtures, "headings.toml"))
	t.Setenv("LIGHTHOUSE_REPO_ROOT", fixtures)
	data, err := os.ReadFile(filepath.Join(fixtures, "classify.json"))
	if err != nil {
		t.Fatal(err)
	}
	var rows []classifyRow
	if err := json.Unmarshal(data, &rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) == 0 {
		t.Fatal("classify.json has no rows")
	}
	hr, err := loadHeadingRes()
	if err != nil {
		t.Fatal(err)
	}
	exempt := 0
	for _, r := range rows {
		got, ok := classifyGot(hr, r)
		if !ok {
			t.Errorf("unknown fn %q (from %s)", r.Fn, r.From)
			continue
		}
		want := r.Want
		if v, ok := knownDivergence[r.Fn+"\x00"+r.Input]; ok {
			if r.Want != true {
				t.Errorf("%s(%q): row says %v, a divergence must start from Python's true", r.Fn, r.Input, r.Want)
			}
			want = v
			exempt++
		}
		if got != want {
			t.Errorf("%s(%q) = %v, want %v (from %s)", r.Fn, r.Input, got, want, r.From)
		}
	}
	if exempt != len(knownDivergence) {
		t.Errorf("%d of %d known divergences found in classify.json", exempt, len(knownDivergence))
	}
}

// classifyGot is what Go answers for one fixture row; ok is false for an unknown fn.
func classifyGot(hr headingRes, r classifyRow) (got any, ok bool) {
	bash := func(cmd string) map[string]any { return map[string]any{"command": cmd} }
	switch r.Fn {
	case "pickup":
		return isPickup(r.Input), true
	case "fix_pr":
		return isFixRequest(r.Input), true
	case "names_skill":
		return namesASkill(r.Input), true
	case "has_issue_number":
		return hasIssueNumber(r.Input), true
	case "mutating":
		return isMutating("Bash", bash(r.Input)), true
	case "diagnostic":
		return isDiagnostic("Bash", bash(r.Input)), true
	case "gate":
		if g, found := hr.gate(r.Input); found {
			return float64(g), true
		}
		return nil, true
	case "subgate":
		if sg, found := hr.subgate(r.Input); found {
			return sg, true
		}
		return nil, true
	case "skip_reason":
		return hr.skipReasonOK(r.Input), true
	}
	return nil, false
}

func TestNamesASkillEdges(t *testing.T) {
	cases := []struct {
		text string
		want bool
	}{
		{"", false},
		{"/", false},
		{"/foo", true},
		{"/foo bar", true},
		{"x /foo", true},
		{"a/foo", false},
		{"1/foo", false},
		{"_/foo", false},
		{"//foo", false},
		{"/Foo", false},
		{"/{foo", false},
		{"/1a", false},
		{"/-a", false},
		{"/foo/", false},
		{"/foo/bar", false},
		{"/foo_", false},
		{"/fooé", false},
		{"/a-b/", true},
		{"/ab/", false},
		{"/foo:bar", true},
		{"/foo:bar/", true},
		{"/foo:", true},
		{"/foo:/", true},
		{"/foo.", true},
		{"/foo-bar baz", true},
		{"/a/b /c", true},
	}
	for _, c := range cases {
		if got := namesASkill(c.text); got != c.want {
			t.Errorf("namesASkill(%q) = %v, want %v", c.text, got, c.want)
		}
	}
}

func TestToolClassification(t *testing.T) {
	for _, name := range []string{"Write", "Edit", "NotebookEdit"} {
		if !isMutating(name, nil) {
			t.Errorf("%s must be mutating", name)
		}
		if isDiagnostic(name, nil) {
			t.Errorf("%s must not be diagnostic", name)
		}
	}
	if isMutating("Read", map[string]any{"command": "git add ."}) {
		t.Error("a non-Bash tool with a command field is not mutating")
	}
	if isMutating("Bash", map[string]any{"command": 5.0}) || isDiagnostic("Bash", map[string]any{}) {
		t.Error("a missing or non-string command counts as empty")
	}
	if isDiagnostic("Bash", map[string]any{"command": "git status && git add ."}) {
		t.Error("a mutating command is never diagnostic")
	}
}

func TestIsDiagnosticForgePR(t *testing.T) {
	cases := []struct {
		command    string
		diagnostic bool
		mutating   bool
	}{
		{"lighthouse forge pr view 12", true, false},
		{"lighthouse forge pr checks 12 --failed-log", true, false},
		{"lighthouse forge pr create --title x", false, false},
		{"lighthouse forge api -X POST projects/1/jobs/2/retry", false, true},
		{"lighthouse forge pr comment 12 --body x", false, true},
		{"lighthouse forge pr view 12 && lighthouse forge pr comment 12", false, true},
	}
	for _, c := range cases {
		in := map[string]any{"command": c.command}
		if got := isDiagnostic("Bash", in); got != c.diagnostic {
			t.Errorf("isDiagnostic(%q) = %v, want %v", c.command, got, c.diagnostic)
		}
		if got := isMutating("Bash", in); got != c.mutating {
			t.Errorf("isMutating(%q) = %v, want %v", c.command, got, c.mutating)
		}
	}
}
