package roborev

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

func strp(s string) *string { return &s }
func intp(n int) *int       { return &n }

var testNow = time.Date(2026, 12, 19, 10, 30, 5, 0, time.UTC)

func readReviewRecord(t *testing.T, path string) map[string]any {
	t.Helper()
	text, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var rec map[string]any
	if err := json.Unmarshal(text, &rec); err != nil {
		t.Fatal(err)
	}
	return rec
}

func TestWriteReviewRecordShape(t *testing.T) {
	root := t.TempDir()
	in := ReviewRecordInput{
		Repo: "acme/widget", Branch: "issue-723-x", ReviewedSHA: "abc1234", Now: testNow,
		Findings: []Finding{
			{Path: strp("a.go"), Line: intp(3), Severity: "high", Text: "nil deref"},
			{Path: strp("b.go"), Line: intp(4), Severity: "low", Text: "naming"},
			{Severity: "medium", Text: "general"},
		},
		Decisions: []Decision{
			{Path: strp("b.go"), Line: intp(4), Severity: "low", Decision: "refuted"},
			{Path: strp("a.go"), Line: intp(3), Severity: "high", Decision: "fixed"},
			{Severity: "medium", Decision: "left"},
		},
	}
	path, err := WriteReviewRecord(root, in)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(root, "roborev-review", "acme-widget--issue-723-x--abc1234"); filepath.Dir(filepath.Dir(path)) != want {
		t.Errorf("path = %s, want chain dir %s", path, want)
	}
	rec := readReviewRecord(t, path)
	if rec["schema_version"] != float64(1) || rec["reviewed_sha"] != "abc1234" || rec["written_at"] != "2026-12-19T10:30:05Z" {
		t.Errorf("header = %v", rec)
	}
	if want := (map[string]any{"repo": "acme/widget", "branch": "issue-723-x", "sha": "abc1234"}); !jsonEqual(rec["chain_key"], want) {
		t.Errorf("chain_key = %v", rec["chain_key"])
	}
	if want := (map[string]any{"repo": "acme/widget", "issue": float64(723)}); !jsonEqual(rec["trajectory"], want) {
		t.Errorf("trajectory = %v", rec["trajectory"])
	}
	want := []any{
		wantFinding("f1", "a.go", 3, "high", "adopted", "nil deref"),
		wantFinding("f2", "b.go", 4, "low", "rejected", "naming"),
		wantFinding("f3", nil, nil, "medium", "left_open", "general"),
	}
	if got := findingsOf(rec); !jsonEqual(got, want) {
		t.Errorf("findings = %v, want %v", got, want)
	}
}

func jsonEqual(a, b any) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

func TestReviewChainIsOneSegment(t *testing.T) {
	chain := ReviewChain("a/b", "issue-723/x", "abc1234")
	if strings.Contains(chain, "/") || chain != "a-b--issue-723-x--abc1234" {
		t.Errorf("chain = %q", chain)
	}
}

func TestWriteReviewRecordDuplicateTriple(t *testing.T) {
	root := t.TempDir()
	same := func(text string) Finding {
		return Finding{Path: strp("a.go"), Line: intp(1), Severity: "low", Text: text}
	}
	dec := func(d string) Decision {
		return Decision{Path: strp("a.go"), Line: intp(1), Severity: "low", Decision: d}
	}
	path, err := WriteReviewRecord(root, ReviewRecordInput{
		Repo: "a/b", Branch: "issue-1-x", ReviewedSHA: "abc1234", Now: testNow,
		Findings:  []Finding{same("first"), same("second")},
		Decisions: []Decision{dec("fixed"), dec("refuted")},
	})
	if err != nil {
		t.Fatal(err)
	}
	got := findingsOf(readReviewRecord(t, path)).([]any)
	for i, want := range []string{"adopted", "rejected"} {
		if id, decision := idAndDecision(got[i]); decision != want || id != "f"+string(rune('1'+i)) {
			t.Errorf("finding %d = %v, want decision %s", i, got[i], want)
		}
	}
}

func TestNoTrajectoryNoRecord(t *testing.T) {
	root := t.TempDir()
	for _, in := range []ReviewRecordInput{
		{Repo: "a/b", Branch: "fix-x", ReviewedSHA: "abc1234", Now: testNow},
		{Repo: "", Branch: "issue-5-x", ReviewedSHA: "abc1234", Now: testNow},
	} {
		path, err := WriteReviewRecord(root, in)
		if path != "" || err != nil {
			t.Errorf("%+v: path %q, err %v", in, path, err)
		}
	}
	if entries, _ := os.ReadDir(root); len(entries) != 0 {
		t.Errorf("data root not empty: %v", entries)
	}
}

func TestStagingThenRename(t *testing.T) {
	root := t.TempDir()
	path, err := WriteReviewRecord(root, ReviewRecordInput{Repo: "a/b", Branch: "issue-5-x", ReviewedSHA: "abc1234", Now: testNow})
	if err != nil {
		t.Fatal(err)
	}
	attempt := filepath.Base(filepath.Dir(path))
	if !regexp.MustCompile(`^\d{8}T\d{6}Z`).MatchString(attempt) || !strings.HasPrefix(attempt, "20261219T103005Z") {
		t.Errorf("attempt = %q", attempt)
	}
	entries, _ := os.ReadDir(filepath.Dir(filepath.Dir(path)))
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".tmp") {
			t.Errorf("staging left behind: %s", e.Name())
		}
	}
}

// wantFinding is a finding of a record as it reads back from JSON: numbers are float64.
func wantFinding(id string, path, line any, severity, decision, problem string) map[string]any {
	if n, ok := line.(int); ok {
		line = float64(n)
	}
	return map[string]any{"finding_id": id, "path": path, "line": line, "severity": severity, "decision": decision, "problem": problem}
}

// findingsOf is the findings of a record read back from JSON.
func findingsOf(rec map[string]any) any { return rec["findings"] }

// idAndDecision is the finding_id and the decision of one finding read back from JSON.
func idAndDecision(f any) (id, decision any) {
	m := f.(map[string]any)
	return m["finding_id"], m["decision"]
}

// Fails if a decision with path "" and line 0, which validation pairs with a finding that has no
// location, is left unpaired here: the finding would have no decision and review-index would skip
// the whole record.
func TestWriteReviewRecordEmptyLocationPairs(t *testing.T) {
	path, err := WriteReviewRecord(t.TempDir(), ReviewRecordInput{
		Repo: "a/b", Branch: "issue-1-x", ReviewedSHA: "abc1234", Now: testNow,
		Findings:  []Finding{{Severity: "low", Text: "general"}},
		Decisions: []Decision{{Path: strp(""), Line: intp(0), Severity: "low", Decision: "fixed"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	got := findingsOf(readReviewRecord(t, path)).([]any)
	if _, decision := idAndDecision(got[0]); decision != "adopted" {
		t.Errorf("finding = %v, want decision adopted", got[0])
	}
}

// Fails if a reviewed sha that is no lowercase hex commit sha reaches the chain path: `../x` or a
// slash would leave the chain directory.
func TestWriteReviewRecordRejectsBadSHA(t *testing.T) {
	for _, sha := range []string{"../x", "abc1234/x", "ABC1234", "abc12", ""} {
		root := t.TempDir()
		path, err := WriteReviewRecord(root, ReviewRecordInput{Repo: "a/b", Branch: "issue-1-x", ReviewedSHA: sha, Now: testNow})
		if err == nil || path != "" {
			t.Errorf("sha %q: path %q, err %v; want an error", sha, path, err)
		}
		if entries, _ := os.ReadDir(root); len(entries) != 0 {
			t.Errorf("sha %q: data root not empty: %v", sha, entries)
		}
	}
}
