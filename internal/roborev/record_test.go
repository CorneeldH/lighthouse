package roborev

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/dirglob"
	"github.com/CorneeldH/lighthouse/internal/orderedjson"
)

func decisionObj(t *testing.T, text string) any {
	t.Helper()
	v, err := orderedjson.Parse([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	return v
}

const decRefuted = `{"path": "a.go", "line": 1, "severity": "low", "uitkomst": "refuted", "commit": null, "reden": "no"}`

func TestValidateRefusesBadDecisions(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"not an object", `"x"`, "decision is not a JSON object: 'x'"},
		{"unknown outcome", `{"path": "a.go", "line": 1, "uitkomst": "maybe"}`, "a.go:1: uitkomst must be one of fixed, refuted, left, not 'maybe'"},
		{"outcome missing", `{"path": "a.go", "line": 1}`, "a.go:1: uitkomst must be one of fixed, refuted, left, not None"},
		{"fixed without commit", `{"path": "a.go", "line": 1, "uitkomst": "fixed", "commit": "", "reden": null}`, "a.go:1: fixed needs a commit and reden null"},
		{"fixed with reden", `{"path": "a.go", "line": 1, "uitkomst": "fixed", "commit": "c", "reden": "x"}`, "a.go:1: fixed needs a commit and reden null"},
		{"left without reden", `{"path": "a.go", "line": 1, "uitkomst": "left", "commit": null, "reden": ""}`, "a.go:1: left needs a reden and commit null"},
		{"refuted with commit", `{"path": "a.go", "line": 1, "uitkomst": "refuted", "commit": "c", "reden": "x"}`, "a.go:1: refuted needs a reden and commit null"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := validate([]any{decisionObj(t, c.in)}, nil, false)
			var ve *ValueError
			if err == nil || !errorsAs(err, &ve) || ve.Msg != c.want {
				t.Fatalf("err = %v, want value error %q", err, c.want)
			}
		})
	}
}

func errorsAs(err error, target **ValueError) bool {
	v, ok := err.(*ValueError)
	if ok {
		*target = v
	}
	return ok
}

func TestValidateKeepsOrderAndRowKeys(t *testing.T) {
	in := `{"extra": 1, "reden": "no", "commit": null, "uitkomst": "refuted", "severity": "low", "line": 1, "path": "a.go"}`
	clean, err := validate([]any{decisionObj(t, in)}, nil, false)
	if err != nil || len(clean) != 1 {
		t.Fatalf("clean %v, err %v", clean, err)
	}
	keys := clean[0].(*orderedjson.Object).Keys()
	if strings.Join(keys, ",") != "path,line,severity,uitkomst,commit,reden" {
		t.Errorf("keys %v", keys)
	}
}

func TestValidateChecksOneToOne(t *testing.T) {
	p, n := strPtr("a.go"), intPtr(1)
	good := []Finding{{Severity: "low"}, {Path: p, Line: n, Severity: "low"}}
	decs := []any{
		decisionObj(t, decRefuted),
		decisionObj(t, `{"path": null, "line": null, "severity": "low", "uitkomst": "left", "commit": null, "reden": "x"}`),
	}
	if _, err := validate(decs, good, true); err != nil {
		t.Fatalf("matching findings: %v", err)
	}
	_, err := validate(decs[:1], good, true)
	want := "decisions do not match the findings one to one: want [('', 0, 'low'), ('a.go', 1, 'low')], got [('a.go', 1, 'low')]"
	if err == nil || err.Error() != want {
		t.Fatalf("err = %v, want %q", err, want)
	}
	if _, err := validate(decs[:1], good, false); err != nil {
		t.Fatalf("check off must not compare: %v", err)
	}
}

func recordTarget(t *testing.T, r *pushGateRepo) string {
	t.Helper()
	return filepath.Join(r.stateDir(), "rec.json")
}

func recordErr(t *testing.T, root string, o RecordOptions, want string) {
	t.Helper()
	_, err := Record(root, o)
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("err = %v, want %q", err, want)
	}
}

func TestRecordRefusesBadArguments(t *testing.T) {
	r := newPushGateRepo(t)
	skip, sha, bad := "why", "abc", "nope"
	recordErr(t, r.root, RecordOptions{}, "give either skip or sha")
	recordErr(t, r.root, RecordOptions{Skip: &skip, Sha: &sha}, "give either skip or sha")
	recordErr(t, r.root, RecordOptions{Skip: &skip, Range: &bad}, "--range must be <base>..<head> as gate printed it, not 'nope'")
	recordErr(t, r.root, RecordOptions{Skip: &skip, Raw: filepath.Join(r.root, "missing.md")}, "no such raw review")
	recordErr(t, filepath.Join(r.root, "nowhere"), RecordOptions{Skip: &skip}, "git ")
}

func TestRecordWritesSkipWithRangeOfNow(t *testing.T) {
	r := newPushGateRepo(t)
	skip := "te klein"
	out := recordTarget(t, r)
	got, err := Record(r.root, RecordOptions{Skip: &skip, Out: out})
	if err != nil || got != out {
		t.Fatalf("Record = %q, %v", got, err)
	}
	text, _ := os.ReadFile(out)
	want := r.git(r.root, "merge-base", "origin/main", "HEAD") + ".." + r.git(r.root, "rev-parse", "HEAD")
	for _, s := range []string{`"range": "` + want + `"`, `"uitkomst": "skip"`, `"reden": "te klein"`} {
		if !strings.Contains(string(text), s) {
			t.Errorf("record lacks %s: %s", s, text)
		}
	}
}

func TestRecordDefaultTargetIsBranchState(t *testing.T) {
	r := newPushGateRepo(t)
	skip, rng := "x", "aaaaaaa..bbbbbbb"
	got, err := Record(r.root, RecordOptions{Skip: &skip, Range: &rng})
	if want := filepath.Join(r.stateDir(), "feat.json"); err != nil || got != want {
		t.Fatalf("Record = %q, %v, want %q", got, err, want)
	}
}

func TestRecordDoneWithoutRawTakesDecisionsUnchecked(t *testing.T) {
	r := newPushGateRepo(t)
	sha, rng := "abc", "aaaaaaa..bbbbbbb"
	out := recordTarget(t, r)
	_, err := Record(r.root, RecordOptions{Sha: &sha, Out: out, Range: &rng, Decisions: []any{decisionObj(t, decRefuted)}})
	if err != nil {
		t.Fatal(err)
	}
	text, _ := os.ReadFile(out)
	for _, s := range []string{`"uitkomst": "done"`, `"sha": "abc"`, `"path": "a.go"`} {
		if !strings.Contains(string(text), s) {
			t.Errorf("record lacks %s: %s", s, text)
		}
	}
	if strings.Contains(string(text), `"agent"`) {
		t.Errorf("agent without raw: %s", text)
	}
}

func TestRecordDoneChecksAgainstRaw(t *testing.T) {
	r := newPushGateRepo(t)
	rng := "aaaaaaa..bbbbbbb"
	raw := filepath.Join(r.stateDir(), "raw.md")
	r.writeAbs(raw, "## roborev: Review Complete (`abc1234`)\n\n### Low\n\n- a.go:1: x\n")
	out := recordTarget(t, r)
	sha, other := "abc1234", "def5678"
	opts := func(s *string, decs ...any) RecordOptions {
		return RecordOptions{Sha: s, Out: out, Raw: raw, Range: &rng, Decisions: decs}
	}
	recordErr(t, r.root, opts(&other), "--done def5678 is not the reviewed sha abc1234")
	recordErr(t, r.root, opts(&sha), "decisions do not match the findings one to one")
	if _, err := Record(r.root, opts(&sha, decisionObj(t, decRefuted))); err != nil {
		t.Fatal(err)
	}
	r.writeAbs(raw, "geen review hier\n")
	recordErr(t, r.root, opts(&sha), "no review to record as done (review faalde: geen review hier)")
}

func TestRecordDoneDefaultsToLocalRaw(t *testing.T) {
	r := newPushGateRepo(t)
	rng, sha := "aaaaaaa..bbbbbbb", "abc1234"
	r.writeAbs(filepath.Join(r.stateDir(), "feat.md"), "## roborev: Review Complete (`abc1234`)\n\n### Low\n\n- a.go:1: x\n")
	recordErr(t, r.root, RecordOptions{Sha: &sha, Range: &rng}, "decisions do not match the findings one to one")
	// With Out the local review is not about this record: no check.
	if _, err := Record(r.root, RecordOptions{Sha: &sha, Range: &rng, Out: recordTarget(t, r)}); err != nil {
		t.Fatal(err)
	}
}

func TestRecordReportsUnwritableState(t *testing.T) {
	r := newPushGateRepo(t)
	skip, rng := "x", "aaaaaaa..bbbbbbb"
	out := filepath.Join(r.stateDir(), "dir.json")
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	recordErr(t, r.root, RecordOptions{Skip: &skip, Range: &rng, Out: out}, "dir.json")
}

const (
	securityText  = "draait: internal/auth/x.go"
	securityLine  = "\nRoborev security-review: " + securityText
	securityField = `"beveiliging": "` + securityText + `"`
)

func TestRecordDoneWritesSecurity(t *testing.T) {
	r := newPushGateRepo(t)
	sha, rng, sec := "abc", "aaaaaaa..bbbbbbb", securityText
	out := recordTarget(t, r)
	_, err := Record(r.root, RecordOptions{Sha: &sha, Out: out, Range: &rng, Security: &sec, Decisions: []any{decisionObj(t, decRefuted)}})
	if err != nil {
		t.Fatal(err)
	}
	if text, _ := os.ReadFile(out); !strings.Contains(string(text), securityField) {
		t.Errorf("record lacks %s: %s", securityField, text)
	}
}

func TestRecordSkipIgnoresSecurity(t *testing.T) {
	r := newPushGateRepo(t)
	skip, sec := "x", securityText
	out := recordTarget(t, r)
	if _, err := Record(r.root, RecordOptions{Skip: &skip, Out: out, Security: &sec}); err != nil {
		t.Fatal(err)
	}
	if text, _ := os.ReadFile(out); strings.Contains(string(text), "beveiliging") {
		t.Errorf("skip record carries the security text: %s", text)
	}
}

// The security text is a second body line, after the marker: no parser reads the marker from a
// PR body (the pusher reads the state file), so the marker line itself stays as it was.
func TestBodyLinesCarrySecurityAfterMarker(t *testing.T) {
	r := newPushGateRepo(t)
	head := r.git(r.root, "rev-parse", "HEAD")
	marker := "<!-- roborev-lokaal: " + head + " -->"
	write := func(path, extra string) {
		r.writeAbs(path, `{"range": "a..b", "uitkomst": "done", "sha": "`+head+`", `+extra+`"bevindingen": []}`)
	}
	push := filepath.Join(r.stateDir(), "push-"+head+".json")
	branch := filepath.Join(r.stateDir(), "feat.json")
	cases := []struct{ name, extra, want string }{
		{"with security", securityField + ", ", marker + securityLine},
		{"without security", "", marker},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			write(push, c.extra)
			write(branch, c.extra)
			for name, fn := range map[string]func(string) (string, error){"BodyLine": BodyLine, "BodyLinePush": BodyLinePush} {
				if got, err := fn(r.root); err != nil || got != c.want {
					t.Errorf("%s = %q, %v; want %q", name, got, err, c.want)
				}
			}
		})
	}
}

func TestBodyLinePushCoveringRecordCarriesSecurity(t *testing.T) {
	r := newPushGateRepo(t)
	old := r.git(r.root, "rev-parse", "HEAD")
	r.commitLines("fix2.go", 2)
	fix := r.git(r.root, "rev-parse", "HEAD")
	r.writeAbs(filepath.Join(r.stateDir(), "push-"+old+".json"),
		`{"range": "a..b", "uitkomst": "done", "sha": "`+old+`", `+securityField+`, "bevindingen": [{"uitkomst": "fixed", "commit": "`+fix[:10]+`"}]}`)
	want := "<!-- roborev-lokaal: " + old + " -->" + securityLine
	if got, err := BodyLinePush(r.root); err != nil || got != want {
		t.Errorf("BodyLinePush = %q, %v; want %q", got, err, want)
	}
}

func TestWithSecurityKeepsOneExtraLine(t *testing.T) {
	got := withSecurity("marker", "draait: a\nb\r\nc.go  +1 meer\r")
	want := "marker\nRoborev security-review: draait: a b c.go +1 meer"
	if got != want {
		t.Errorf("withSecurity = %q, want %q", got, want)
	}
	if n := strings.Count(got, "\n"); n != 1 {
		t.Errorf("%d newlines, want 1", n)
	}
}

// reviewRecordRepo is a fixture repo on an issue branch with a raw review of one finding, and a
// target that writes into a temp data root and collects its stderr.
func reviewRecordRepo(t *testing.T) (r *pushGateRepo, raw string, target *ReviewRecordTarget, stderr *strings.Builder, dataRoot string) {
	t.Helper()
	r = newPushGateRepo(t)
	r.git(r.root, "checkout", "-q", "-b", "issue-723-x")
	raw = filepath.Join(r.stateDir(), "raw.md")
	r.writeAbs(raw, "## roborev: Review Complete (`abc1234`)\n\n### Low\n\n- a.go:1: x\n")
	dataRoot = t.TempDir()
	stderr = &strings.Builder{}
	target = &ReviewRecordTarget{
		DataRoot: func() (string, error) { return dataRoot, nil },
		Repo:     "acme/widget", Stderr: stderr,
	}
	return r, raw, target, stderr, dataRoot
}

func countReviewRecords(t *testing.T, dataRoot string) int {
	t.Helper()
	found, _ := dirglob.Glob(dataRoot, "roborev-review/*/*/record.json")
	return len(found)
}

func TestRecordDoneWritesReviewRecord(t *testing.T) {
	r, raw, target, stderr, dataRoot := reviewRecordRepo(t)
	var written string
	target.Written = func(p string) { written = p }
	sha, rng := "abc1234", "aaaaaaa..bbbbbbb"
	_, err := Record(r.root, RecordOptions{Sha: &sha, Out: recordTarget(t, r), Raw: raw, Range: &rng,
		Decisions: []any{decisionObj(t, decRefuted)}, ReviewRecord: target})
	if err != nil || stderr.Len() != 0 {
		t.Fatalf("err %v, stderr %q", err, stderr)
	}
	if countReviewRecords(t, dataRoot) != 1 || written == "" {
		t.Fatalf("records = %d, written %q", countReviewRecords(t, dataRoot), written)
	}
	f := readReviewRecord(t, written)["findings"].([]any)[0].(map[string]any)
	if f["decision"] != "rejected" || f["problem"] != "x" {
		t.Errorf("finding = %v", f)
	}
}

func TestRecordDoneWithoutRawWritesNoReviewRecord(t *testing.T) {
	r, _, target, stderr, dataRoot := reviewRecordRepo(t)
	sha, rng := "abc1234", "aaaaaaa..bbbbbbb"
	_, err := Record(r.root, RecordOptions{Sha: &sha, Out: recordTarget(t, r), Range: &rng,
		Decisions: []any{decisionObj(t, decRefuted)}, ReviewRecord: target})
	if err != nil || stderr.Len() != 0 || countReviewRecords(t, dataRoot) != 0 {
		t.Errorf("err %v, stderr %q, records %d", err, stderr, countReviewRecords(t, dataRoot))
	}
}

func TestRecordSkipWritesNoReviewRecord(t *testing.T) {
	r, _, target, stderr, dataRoot := reviewRecordRepo(t)
	skip := "te klein"
	if _, err := Record(r.root, RecordOptions{Skip: &skip, Out: recordTarget(t, r), ReviewRecord: target}); err != nil {
		t.Fatal(err)
	}
	if stderr.Len() != 0 || countReviewRecords(t, dataRoot) != 0 {
		t.Errorf("stderr %q, records %d", stderr, countReviewRecords(t, dataRoot))
	}
}

func TestRecordReviewRecordFailureIsWarning(t *testing.T) {
	r, raw, target, stderr, _ := reviewRecordRepo(t)
	file := filepath.Join(t.TempDir(), "plain")
	r.writeAbs(file, "x")
	target.DataRoot = func() (string, error) { return filepath.Join(file, "sub"), nil } // MkdirAll fails, also as root
	out := recordTarget(t, r)
	sha, rng := "abc1234", "aaaaaaa..bbbbbbb"
	got, err := Record(r.root, RecordOptions{Sha: &sha, Out: out, Raw: raw, Range: &rng,
		Decisions: []any{decisionObj(t, decRefuted)}, ReviewRecord: target})
	if err != nil || got != out {
		t.Fatalf("Record = %q, %v", got, err)
	}
	if !strings.Contains(stderr.String(), "roborev review record not written") {
		t.Errorf("stderr = %q", stderr)
	}
	if _, err := os.Stat(out); err != nil {
		t.Errorf("state not written: %v", err)
	}
}
