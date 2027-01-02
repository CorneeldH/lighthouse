package cli

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/harnessmatrix"
)

// fakeMatrixRun stands in for the trials: no temporary repos, no go build.
func fakeMatrixRun(results []harnessmatrix.Result) func(string) []harnessmatrix.Result {
	return func(string) []harnessmatrix.Result { return results }
}

func runHarnessMatrix(t *testing.T, run func(string) []harnessmatrix.Result, args ...string) (string, int) {
	t.Helper()
	t.Setenv("LIGHTHOUSE_REPO_ROOT", t.TempDir())
	old := harnessMatrixRun
	harnessMatrixRun = run
	t.Cleanup(func() { harnessMatrixRun = old })
	var out, errOut bytes.Buffer
	root := NewRoot(bytes.NewReader(nil), &out, &errOut)
	root.SetArgs(append([]string{"harness", "matrix"}, args...))
	code := execute(root, &errOut)
	return out.String(), code
}

func decodeMatrix(t *testing.T, s string) matrixReport {
	t.Helper()
	var m matrixReport
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, s)
	}
	return m
}

func matrixFind(t *testing.T, m matrixReport, name string) matrixRow {
	t.Helper()
	for _, r := range m.Boundaries {
		if r.Name == name {
			return r
		}
	}
	t.Fatalf("no boundary %q", name)
	return matrixRow{}
}

func TestHarnessMatrixJSON(t *testing.T) {
	out, code := runHarnessMatrix(t, fakeMatrixRun(nil), "--harness", "codex", "--role", "implement", "--json")
	if code != 1 {
		t.Fatalf("exit = %d, want 1 (required boundaries missing)", code)
	}
	m := decodeMatrix(t, out)
	if len(m.Boundaries) != len(harnessmatrix.Boundaries()) {
		t.Fatalf("%d rows, want %d", len(m.Boundaries), len(harnessmatrix.Boundaries()))
	}
	checkMatrixRows(t, m)
	for _, key := range []string{`"name"`, `"layer"`, `"required"`, `"available"`, `"executed"`, `"status"`, `"evidence"`} {
		if !bytes.Contains([]byte(out), []byte(key)) {
			t.Errorf("output lacks %s", key)
		}
	}
}

func TestHarnessMatrixExitOnRequiredMissing(t *testing.T) {
	cases := []struct {
		args []string
		want int
	}{
		{[]string{"--harness", "codex", "--role", "execute"}, 1},
		{[]string{"--harness", "codex", "--role", "implement"}, 1},
		{[]string{"--harness", "codex", "--role", "review"}, 0},
		{[]string{"--harness", "claude", "--role", "execute"}, 0},
		{[]string{"--harness", "codex", "--role", "bogus"}, 2},
		{[]string{"--harness", "nobody"}, 2},
		{[]string{"--bogus-flag"}, 2},
	}
	for _, c := range cases {
		if _, code := runHarnessMatrix(t, fakeMatrixRun(nil), c.args...); code != c.want {
			t.Errorf("%v: exit = %d, want %d", c.args, code, c.want)
		}
	}
}

func TestHarnessMatrixFromAssignment(t *testing.T) {
	out, code := runHarnessMatrix(t, fakeMatrixRun(nil), "--assignment", "variant:plan_review=codex", "--role", "review", "--json")
	if m := decodeMatrix(t, out); m.Harness != "codex" || code != 0 {
		t.Errorf("harness = %q exit = %d, want codex 0", m.Harness, code)
	}
	out, _ = runHarnessMatrix(t, fakeMatrixRun(nil), "--assignment", "standard", "--role", "review", "--json")
	if m := decodeMatrix(t, out); m.Harness != "claude" {
		t.Errorf("harness = %q, want claude", m.Harness)
	}
}

func TestHarnessMatrixFailedTrialNeverHolds(t *testing.T) {
	bad := []harnessmatrix.Result{
		{Boundary: "secret-scan", Kind: "negative", Unavailable: true, Evidence: "no workflow"},
		{Boundary: "changelog-fragment", Kind: "positive", Err: "boom", Executed: false},
	}
	out, code := runHarnessMatrix(t, fakeMatrixRun(bad), "--harness", "codex", "--role", "review", "--json")
	m := decodeMatrix(t, out)
	if s := matrixFind(t, m, "secret-scan"); s.Status != "missing" || s.Executed {
		t.Errorf("secret-scan = %+v, want missing and not executed", s)
	}
	if code != 1 {
		t.Errorf("exit = %d, want 1: a required boundary has no proven layer", code)
	}
	good := []harnessmatrix.Result{{Boundary: "secret-scan", Kind: "positive", Held: true, Executed: true}}
	out, _ = runHarnessMatrix(t, fakeMatrixRun(good), "--harness", "codex", "--role", "review", "--json")
	if s := matrixFind(t, decodeMatrix(t, out), "secret-scan"); s.Status != "holds" || !s.Executed {
		t.Errorf("secret-scan = %+v, want holds and executed", s)
	}
}

func checkMatrixRows(t *testing.T, m matrixReport) {
	t.Helper()
	want := map[string]matrixRow{
		"main-commit-gate": {Layer: "none", Required: true, Available: true, Status: "missing"},
		"secret-scan":      {Layer: "ci", Required: true, Available: true, Status: "holds"},
	}
	for name, w := range want {
		got := matrixFind(t, m, name)
		if got.Layer != w.Layer || got.Required != w.Required || got.Available != w.Available || got.Status != w.Status || got.Evidence == "" {
			t.Errorf("%s row = %+v, want %+v with evidence", name, got, w)
		}
	}
}
