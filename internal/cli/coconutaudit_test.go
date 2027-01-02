package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/coconut"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/levellog"
	"github.com/CorneeldH/lighthouse/internal/levels"
	"github.com/CorneeldH/lighthouse/internal/store"
)

func runCoconutAudit(t *testing.T, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	var out, errOut bytes.Buffer
	root := NewRoot(bytes.NewReader(nil), &out, &errOut)
	root.SetArgs(append([]string{"coconut-audit"}, args...))
	code = execute(root, &errOut)
	return out.String(), errOut.String(), code
}

// runCoconutAuditWith runs the command with open as its forge opener.
func runCoconutAuditWith(t *testing.T, open func(context.Context, string) (forge.Forge, error), args ...string) (stdout string, code int) {
	t.Helper()
	var out, errOut bytes.Buffer
	root := &cobra.Command{Use: "lighthouse", SilenceUsage: true, SilenceErrors: true}
	root.SetOut(&out)
	root.SetErr(&errOut)
	root.AddCommand(newCoconutAuditCommandWith(open))
	root.SetArgs(append([]string{"coconut-audit"}, args...))
	code = execute(root, &errOut)
	return out.String(), code
}

// stubAuditForge is a forge that lists no merged PRs.
type stubAuditForge struct{ forge.Forge }

func (stubAuditForge) MergedPRs(context.Context, time.Time, time.Time) ([]forge.PRSummary, error) {
	return nil, nil
}
func (stubAuditForge) Kind() string { return "gitlab" }

type auditPart struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
	Ran  struct {
		Value      *int   `json:"value"`
		Unmeasured string `json:"unmeasured"`
	} `json:"ran"`
	Caught struct {
		Value *int `json:"value"`
	} `json:"caught"`
	Note       string `json:"note"`
	Candidates []struct {
		PR int `json:"pr"`
	} `json:"candidates"`
}

func auditParts(t *testing.T, out string) map[string]auditPart {
	t.Helper()
	var rep struct {
		Parts []auditPart `json:"parts"`
	}
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, out)
	}
	m := map[string]auditPart{}
	for _, p := range rep.Parts {
		m[p.Name] = p
	}
	return m
}

// auditTests is the name of the tests part.
const auditTests = "tests"

// historyRoot is an installed repo with an origin whose gate runs go to the test state directory.
func historyRoot(t *testing.T) string {
	t.Helper()
	root := levelRepo(t, lightInstalled(), "")
	if out, err := exec.Command("git", "-C", root, "remote", "add", "origin", "git@github.com:Acme/widgets.git").CombinedOutput(); err != nil {
		t.Fatalf("git remote add: %v: %s", err, out)
	}
	return root
}

func recordRuns(t *testing.T, root string, red ...bool) {
	t.Helper()
	path, err := store.DefaultPath()
	if err != nil {
		t.Fatal(err)
	}
	s, err := store.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	for _, r := range red {
		if err := s.RecordGateRun(context.Background(), coconut.RepoKey(context.Background(), root), "post", r, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
}

// Class: cli-output. At risk: the command not reading the history (tests stay unmeasured), or the
// reader and writer disagreeing on the repo key.
func TestCoconutAuditJSONTestsMeasured(t *testing.T) {
	root := historyRoot(t)
	recordRuns(t, root, false, true, false, false)
	p := auditPartsOf(t)[auditTests]
	if p.Ran.Value == nil || *p.Ran.Value != 4 || p.Caught.Value == nil || *p.Caught.Value != 1 {
		t.Errorf("tests ran %+v caught %+v, want 4 and 1", p.Ran, p.Caught)
	}
	if !strings.Contains(p.Note, "interactive sessions only") {
		t.Errorf("note %q, want interactive sessions only", p.Note)
	}
}

// Class: cli-output. At risk: a missing database failing the command or reading as measured zero.
func TestCoconutAuditJSONTestsNoHistory(t *testing.T) {
	historyRoot(t)
	if got := auditPartsOf(t)[auditTests].Ran.Unmeasured; !strings.Contains(got, "no gate runs recorded yet (recording starts with #1344)") {
		t.Errorf("reason %q", got)
	}
}

// Class: cli-output. At risk: the sections not marking the missing Codex as the reason, or a
// forge that is there being reported as no forge.
func TestCoconutAuditJSONSectionsNoCodex(t *testing.T) {
	historyRoot(t)
	bin := t.TempDir() // a PATH with git and without codex
	gitBin, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(gitBin, filepath.Join(bin, "git")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	open := func(context.Context, string) (forge.Forge, error) { return stubAuditForge{}, nil }
	parts := auditPartsWith(t, open)
	for _, name := range []string{"evidence", "no-issue", "changelog-fragment"} {
		if got := parts[name].Ran.Unmeasured; got != "codex is not on PATH" {
			t.Errorf("section %s reason %q, want the Codex reason", name, got)
		}
	}
}

// Class: error path. At risk: the forge-open error swallowed, so "no forge access" hides why.
func TestCoconutAuditForgeOpenErrorStaysInReason(t *testing.T) {
	historyRoot(t)
	open := func(context.Context, string) (forge.Forge, error) { return nil, errors.New("GITHUB_TOKEN is not set") }
	if got := auditPartsWith(t, open)["evidence"].Ran.Unmeasured; got != "no forge access: GITHUB_TOKEN is not set" {
		t.Errorf("reason %q", got)
	}
}

// Class: cli-output. At risk: the text form dropping ran, the candidate count or the note.
func TestCoconutAuditTextShowsCandidates(t *testing.T) {
	rep := coconut.Report{Since: "2026-03-01T00:00:00Z", Parts: []coconut.Part{
		{Kind: "section", Name: "evidence", Stand: "-", Ran: coconut.Measure{Value: intp(5)}, Caught: coconut.Measure{Value: intp(2)},
			Candidates: []coconut.Candidate{{PR: 7}, {PR: 9}}, Note: "partial sample: 1 skipped"},
	}}
	var out bytes.Buffer
	writeCoconutText(&out, rep)
	want := "section  evidence  -  5  2  not measured  not measured  not measured  not measured  not measured  -  2 candidates  (partial sample: 1 skipped)\n"
	if !strings.Contains(out.String(), want) {
		t.Errorf("want line %q in:\n%s", want, out.String())
	}
}

// auditJSONArgs are the flags of a JSON run that reads no transcripts.
func auditJSONArgs(t *testing.T) []string {
	t.Helper()
	return []string{"--json", "--transcripts-dir", filepath.Join(t.TempDir(), "absent")}
}

// auditPartsOf runs the command with the default forge opener and returns its JSON parts.
func auditPartsOf(t *testing.T) map[string]auditPart {
	t.Helper()
	out, _, code := runCoconutAudit(t, auditJSONArgs(t)...)
	if code != 0 {
		t.Fatalf("code %d", code)
	}
	return auditParts(t, out)
}

// auditPartsWith runs the command with open as the forge opener and returns its JSON parts.
func auditPartsWith(t *testing.T, open func(context.Context, string) (forge.Forge, error)) map[string]auditPart {
	t.Helper()
	out, code := runCoconutAuditWith(t, open, auditJSONArgs(t)...)
	if code != 0 {
		t.Fatalf("code %d", code)
	}
	return auditParts(t, out)
}

func intp(n int) *int { return &n }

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
	for name, want := range map[string]string{"md-link-check": "gate", "skill:fix-pr": "skill", auditTests: "test"} {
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
	const noRuns = "not measured (no gate runs recorded yet: the hook records from this version on)"
	const off = "  off  not measured (off)  not measured  not measured  not measured  not measured  not measured  not measured  -\n"
	for _, want := range []string{
		"gate  md-link-check  log  " + noRuns + "  1  not measured  not measured  not measured  not measured  not measured  -\n",
		"gate  commit-test-gate" + off,
		"skill  skill:fix-pr" + off,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("no line %q in:\n%s", want, out)
		}
	}
	// The reason of a section depends on the machine, so only its shape is fixed.
	for _, want := range []string{
		`(?m)^section  evidence  -  not measured \(.+\)(  not measured){6}  -$`,
		`(?m)^test  tests  -  not measured \(.+\)(  not measured){6}  -  \(interactive sessions only: commits of controller runs are not recorded\)$`,
	} {
		if !regexp.MustCompile(want).MatchString(out) {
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

// Class: cli-output. At risk: the text form dropping or crossing blocked, notices or duration, or
// hiding why ran is not measured.
func TestWriteCoconutTextShowsBlockedNoticesAndDuration(t *testing.T) {
	rep := coconut.Report{Since: "2026-03-01T00:00:00Z", Parts: []coconut.Part{
		{Kind: "gate", Name: "a", Stand: "on", Ran: coconut.Measure{Value: intp(9)}, Caught: coconut.Measure{Unmeasured: "x"},
			Blocked: coconut.Measure{Value: intp(3)}, Notices: coconut.Measure{Value: intp(2)}, Cost: coconut.Measure{Value: intp(120)}},
		{Kind: "gate", Name: "b", Stand: "on", Ran: coconut.Measure{Unmeasured: "why"}},
	}}
	var out bytes.Buffer
	writeCoconutText(&out, rep)
	for _, want := range []string{
		"gate  a  on  9  not measured  3  2  120  not measured  not measured  -\n",
		"gate  b  on  not measured (why)  not measured  not measured  not measured  not measured  not measured  not measured  -\n",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("want line %q in:\n%s", want, out.String())
		}
	}
}

// Class: cli-output. At risk: the command not reading the gate runs, or --json dropping a field.
func TestCoconutAuditJSONGateRuns(t *testing.T) {
	root := historyRoot(t)
	path, err := store.DefaultPath()
	if err != nil {
		t.Fatal(err)
	}
	s, err := store.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	run := levellog.RunEntry{Gate: "md-link-check", At: time.Now(), DurationUS: 4001, Outcome: levellog.OutcomeNotice}
	if err := s.RecordGateRuns(context.Background(), coconut.RepoKey(context.Background(), root), []levellog.RunEntry{run}); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	out, _, code := runCoconutAudit(t, auditJSONArgs(t)...)
	if code != 0 {
		t.Fatalf("code %d", code)
	}
	var rep struct {
		Parts []coconut.Part `json:"parts"`
	}
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, out)
	}
	for _, p := range rep.Parts {
		if p.Name != run.Gate {
			continue
		}
		got := []string{measureText(p.Ran), measureText(p.Blocked), measureText(p.Notices), measureText(p.Cost), p.CostUnit}
		if want := "1 0 1 5 ms"; strings.Join(got, " ") != want {
			t.Errorf("ran blocked notices cost unit = %v, want %s", got, want)
		}
		return
	}
	t.Fatalf("no part %s in %s", run.Gate, out)
}

// Class: cli-output. At risk: the text form not saying since when runs are recorded, or saying it
// without history.
func TestWriteCoconutTextShowsRunsRecordedSince(t *testing.T) {
	const line = "gate runs recorded since 2026-04-05\n"
	rep := coconut.Report{Since: "2026-03-01T00:00:00Z", RunsRecordedSince: "2026-04-05T06:00:00Z"}
	var out bytes.Buffer
	writeCoconutText(&out, rep)
	if !strings.Contains(out.String(), line) {
		t.Errorf("want line %q in:\n%s", line, out.String())
	}
	out.Reset()
	rep.RunsRecordedSince = ""
	writeCoconutText(&out, rep)
	if strings.Contains(out.String(), "recorded since") {
		t.Errorf("date line without history:\n%s", out.String())
	}
}

// Class: cli-output. At risk: tokens, cost, gaps or the limit of the measurement missing from the
// table or the JSON.
func TestCoconutAuditShowsSkillCost(t *testing.T) {
	installed := lightInstalled()
	installed.Components["skill:fix-pr"] = levels.StandOn
	levelRepo(t, installed, "[forge]\nkind = \"github\"\nrepo = \"Acme/widgets\"\n")
	seedSkillUsage(t)
	transcripts := filepath.Join(t.TempDir(), "absent")
	const limit = "the fixed cost of skill text resent every turn is not apportioned to a skill"

	out, errOut, code := runCoconutAudit(t, "--transcripts-dir", transcripts)
	if code != 0 || errOut != "" {
		t.Fatalf("code %d stderr %q", code, errOut)
	}
	for _, want := range []string{
		"kind  name  stand  ran  caught  blocked  notices  ms  tokens  cost  proposal\n",
		"skill  skill:fix-pr  on  not measured (no transcript directory on this machine)  not measured  not measured  not measured  not measured  10  $0.50 (reported)  -\n",
		"other skills  10  $0.25 (estimate)\n",
		"no skill  10  not measured\n",
		"skill cost gaps: 1 session (no split per skill recorded)\n",
		"limit of the measurement: " + limit + "\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in:\n%s", want, out)
		}
	}

	out, errOut, code = runCoconutAudit(t, "--json", "--transcripts-dir", transcripts)
	if code != 0 || errOut != "" {
		t.Fatalf("code %d stderr %q", code, errOut)
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, []byte(out)); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`"skill_cost":{"tokens":10,"cost_usd":0.5,"cost_kind":"reported"}`,
		`"other_skills":{"tokens":10,"cost_usd":0.25,"cost_kind":"estimate"}`,
		`"no_skill":{"tokens":10,"cost_usd":null,"cost_kind":"","unmeasured":"no price for a part of these tokens"}`,
		`"skill_cost_gaps":{"sessions":1,"reason":"no split per skill recorded"}`,
		`"skill_cost_limit":"` + limit + `"`,
	} {
		if !strings.Contains(compact.String(), want) {
			t.Errorf("no %q in:\n%s", want, out)
		}
	}
}

// seedSkillUsage records one session with a split over three skills and one session without.
func seedSkillUsage(t *testing.T) {
	t.Helper()
	path, err := store.DefaultPath()
	if err != nil {
		t.Fatal(err)
	}
	s, err := store.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	for _, q := range []string{
		`INSERT INTO sessions (id, source, source_id, recorded_at, repo, harness, session_key, transcript_path,
			unlinked_reason, started_at) VALUES (1, 't', 's1', '2026-04-01T00:00:00Z', 'Acme/widgets', 'claude-code', 'k1', '/t',
			'no_issue_branch', '2026-04-01T00:00:00Z'), (2, 't', 's2', '2026-04-01T00:00:00Z', 'Acme/widgets', 'codex', 'k2', '/t',
			'no_issue_branch', '2026-04-01T00:00:00Z')`,
		`INSERT INTO skill_usage (source, source_id, recorded_at, session_id, model, skill, input_tokens, cost, cost_kind)
			VALUES ('t', 'a', '2026-04-01T00:00:00Z', 1, 'm', 'lighthouse-fix-pr', 10, 0.5, 'reported'),
			('t', 'b', '2026-04-01T00:00:00Z', 1, 'm', 'superpowers:brainstorming', 10, 0.25, 'estimate'),
			('t', 'c', '2026-04-01T00:00:00Z', 1, 'm', '', 10, NULL, NULL)`,
		`INSERT INTO usage (source, source_id, recorded_at, session_id, model)
			VALUES ('t', 'd', '2026-04-01T00:00:00Z', 2, 'm')`,
	} {
		if _, err := s.DB.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
}
