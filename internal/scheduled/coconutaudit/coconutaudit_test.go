package coconutaudit

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/coconut"
	"github.com/CorneeldH/lighthouse/internal/designmetrics/designmetricstest"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/forge/forgetest"
	"github.com/CorneeldH/lighthouse/internal/levellog"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/scheduled"
	"github.com/CorneeldH/lighthouse/internal/workplace"
)

const (
	stateClosed  = "closed"
	keyBody      = "body"
	keyState     = "state"
	keyClosedAt  = "closed_at"
	slug         = "o/r"
	wantQuestion = "Wat doen we? uitzetten op light / opheffen / houden."
)

var closedAt = "2027-01-05T05:00:00Z"

var t0 = time.Date(2026, 12, 7, 5, 0, 0, 0, time.UTC)

// harness is one repo clone with a fake forge and a stubbed audit report.
type harness struct {
	t      *testing.T
	repo   repoconfig.Repo
	srv    *forgetest.Server
	fg     forge.Forge
	report coconut.Report
	n      int
}

func newHarness(t *testing.T, parts ...coconut.Part) *harness {
	t.Helper()
	rig := designmetricstest.NewRig(t)
	rig.Commit(t0.AddDate(0, -1, 0), "config", map[string]string{"lighthouse.toml": "[forge]\nrepo = \"" + slug + "\"\n"})
	repo, err := repoconfig.Load(rig.Dir)
	if err != nil {
		t.Fatalf("repoconfig.Load: %v", err)
	}
	srv := forgetest.New(t)
	srv.Login = "lh-bot"
	srv.Issues = map[int]map[string]any{}
	c := forge.New(slug, "secret-token")
	c.BaseURL = srv.URL()
	h := &harness{t: t, repo: repo, srv: srv, fg: c}
	h.report = coconut.Report{Since: "2026-11-01", CountedSince: "2026-11-02", MeasuredDays: 30, Parts: parts}
	oldBuild, oldLog := build, logbookExists
	build = func(string, coconut.Options, time.Time) (coconut.Report, error) { return h.report, nil }
	logbookExists = func(string) bool { return true }
	t.Cleanup(func() { build, logbookExists = oldBuild, oldLog })
	return h
}

// run runs the job once with a new RunID.
func (h *harness) run() error {
	h.n++
	return h.runID(fmt.Sprint(h.n))
}

func (h *harness) runID(id string) error {
	env := scheduled.Env{Repo: h.repo, Now: t0.AddDate(0, 0, h.n), Run: workplace.ExecRunner(), Forge: h.fg, RunID: id}
	return New().(scheduled.Direct).Run(context.Background(), nil, env)
}

func (h *harness) mustRun() {
	h.t.Helper()
	if err := h.run(); err != nil {
		h.t.Fatalf("run %d: %v", h.n, err)
	}
}

func (h *harness) body() string {
	h.t.Helper()
	for _, it := range h.srv.Issues {
		return it[keyBody].(string)
	}
	h.t.Fatal("no issue on the forge")
	return ""
}

func (h *harness) comments() int {
	n := 0
	for _, p := range h.srv.Posts {
		if strings.HasSuffix(p.Path, "/comments") {
			n++
		}
	}
	return n
}

func part(name, prevents, proposal string) coconut.Part {
	return coconut.Part{Kind: "gate", Name: name, Stand: "on", Prevents: prevents, Proposal: proposal}
}

func mustContain(t *testing.T, got string, wants ...string) {
	t.Helper()
	for _, w := range wants {
		if !strings.Contains(got, w) {
			t.Errorf("%q does not contain %q", got, w)
		}
	}
}

// Classification: wiring. Fails if the job is not registered, is no Direct job, or gets an agent.
func TestJobIsRegisteredDirect(t *testing.T) {
	j, ok := scheduled.Lookup(Name)
	if !ok || Name != "coconut-audit" {
		t.Fatal("job coconut-audit is not registered")
	}
	if j.Name() != Name {
		t.Fatalf("Name() = %q, want %q", j.Name(), Name)
	}
	if _, direct := j.(scheduled.Direct); !direct {
		t.Fatalf("%T is no scheduled.Direct", j)
	}
	if v, err := j.Gate(context.Background(), scheduled.Env{}); err != nil || v != (scheduled.Verdict{}) {
		t.Errorf("Gate = %+v, %v; want an empty verdict", v, err)
	}
	if j.Allowed("x") {
		t.Error("Allowed = true, want false")
	}
	if _, err := scheduled.Bind(j, repoconfig.Schedule{Name: "ca", Job: Name}); err != nil {
		t.Errorf("Bind = %v, want valid without params", err)
	}
}

// Classification: pure function. Fails if candidates returns a part without a proposal, drops
// one with a proposal, or changes the report order.
func TestCandidates_OnlyProposals(t *testing.T) {
	r := coconut.Report{Parts: []coconut.Part{part("gate:a", "", ""), part("gate:b", "", "candidate_off; preventive: x"), part("gate:c", "", "")}}
	got := candidates(r)
	if len(got) != 1 || got[0].Name != "gate:b" {
		t.Errorf("candidates = %+v, want only gate:b", got)
	}
}

// Classification: forge write. Fails if a round with two candidates does not open exactly one
// labelled decision issue with marker, both candidates, their Prevents text and the wantQuestion.
func TestRun_PublishesOneDecisionIssue(t *testing.T) {
	h := newHarness(t, part("gate:a", "voorkomt A", "candidate_off"), part("gate:b", "voorkomt B", "candidate_off"))
	h.mustRun()
	if len(h.srv.Issues) != 1 {
		t.Fatalf("issues = %d, want 1", len(h.srv.Issues))
	}
	for _, it := range h.srv.Issues {
		if st, _ := it[keyState].(string); st == stateClosed {
			t.Error("issue is closed")
		}
		if !strings.Contains(fmt.Sprint(it["labels"]), h.repo.Labels.NeedsSession) {
			t.Errorf("labels = %v, want %q", it["labels"], h.repo.Labels.NeedsSession)
		}
	}
	m, ok := scheduled.ParseMarker(h.body())
	if !ok || m.Kind != "coconut-audit" || m.Scans != 1 {
		t.Errorf("marker = %+v, %v; want kind coconut-audit, scans 1", m, ok)
	}
	mustContain(t, h.body(), "gate:a", "gate:b", "voorkomt A", "voorkomt B", wantQuestion, candidateLine("gate:a"), candidateLine("gate:b"))
	if n := strings.Count(h.body(), wantQuestion); n != 2 {
		t.Errorf("wantQuestion count = %d, want one per candidate", n)
	}
}

// Classification: forge write. Fails if a report without proposals opens an issue or errors.
func TestRun_NoCandidatesNoIssue(t *testing.T) {
	h := newHarness(t, part("gate:a", "", ""))
	h.mustRun()
	if len(h.srv.Issues) != 0 || len(h.srv.Posts) != 0 {
		t.Errorf("issues %d, posts %d; want none", len(h.srv.Issues), len(h.srv.Posts))
	}
}

// Classification: forge write. Fails if an unmeasured report opens an issue or returns an error.
func TestRun_UnmeasuredReportNoIssueNoError(t *testing.T) {
	h := newHarness(t, part("gate:a", "", "candidate_off"))
	h.report.Unmeasured = "not installed"
	h.mustRun()
	if len(h.srv.Issues) != 0 {
		t.Errorf("issues = %d, want 0", len(h.srv.Issues))
	}
}

// Classification: forge write. Fails if a candidate that a closed decision issue of this job
// already proposed comes back, or if the filter hides a new candidate.
func TestRun_ClosedIssueSuppressesCandidate(t *testing.T) {
	h := newHarness(t, part("gate:a", "voorkomt A", "candidate_off"))
	h.mustRun()
	for _, it := range h.srv.Issues {
		it[keyState], it[keyClosedAt] = stateClosed, closedAt
	}
	h.report.Parts = []coconut.Part{part("gate:a", "voorkomt A", "candidate_off"), part("gate:b", "voorkomt B", "candidate_off")}
	h.mustRun()
	if len(h.srv.Issues) != 2 {
		t.Fatalf("issues = %d, want the closed one and one new", len(h.srv.Issues))
	}
	var fresh string
	for _, it := range h.srv.Issues {
		if st, _ := it[keyState].(string); st != stateClosed {
			fresh = it[keyBody].(string)
		}
	}
	mustContain(t, fresh, "gate:b")
	if strings.Contains(fresh, "voorkomt A") {
		t.Error("the new issue shows gate:a again")
	}

	h2 := newHarness(t, part("gate:a", "", "candidate_off"))
	h2.mustRun()
	for _, it := range h2.srv.Issues {
		it[keyState], it[keyClosedAt] = stateClosed, closedAt
	}
	h2.mustRun()
	if len(h2.srv.Issues) != 1 {
		t.Errorf("issues = %d, want no new issue for a suppressed candidate", len(h2.srv.Issues))
	}
}

// Classification: forge write. Fails if a second round creates a second issue, does not count
// the scan, keeps no comment of the previous body, or forgets the old machine line.
func TestRun_SecondRoundUpdatesOpenIssue(t *testing.T) {
	h := newHarness(t, part("gate:a", "voorkomt A", "candidate_off"))
	h.mustRun()
	first := h.body()
	h.report.Parts = []coconut.Part{part("gate:b", "voorkomt B", "candidate_off")}
	h.mustRun()
	if len(h.srv.Issues) != 1 {
		t.Fatalf("issues = %d, want 1", len(h.srv.Issues))
	}
	if m, _ := scheduled.ParseMarker(h.body()); m.Scans != 2 {
		t.Errorf("scans = %d, want 2", m.Scans)
	}
	if h.comments() != 1 {
		t.Errorf("comments = %d, want 1", h.comments())
	}
	for _, it := range h.srv.Issues {
		for _, c := range h.srv.IssueComments(int(it["number"].(int))) {
			mustContain(t, c[keyBody].(string), first)
		}
	}
	mustContain(t, h.body(), "gate:b", candidateLine("gate:a"), candidateLine("gate:b"))
}

// Classification: forge write. Fails if the same run twice creates a second issue or a comment.
func TestRun_SameRunTwiceNoDuplicate(t *testing.T) {
	h := newHarness(t, part("gate:a", "", "candidate_off"))
	h.n = 1
	for range 2 {
		if err := h.runID("same"); err != nil {
			t.Fatal(err)
		}
	}
	if len(h.srv.Issues) != 1 || h.comments() != 0 {
		t.Errorf("issues %d, comments %d; want 1 and 0", len(h.srv.Issues), h.comments())
	}
}

// Classification: error path. Fails if a body over maxBody is published or its error swallowed.
func TestRun_BodyOverLimitFails(t *testing.T) {
	var parts []coconut.Part
	for i := range 400 {
		parts = append(parts, part(fmt.Sprintf("gate:%03d", i), strings.Repeat("x", 200), "candidate_off"))
	}
	h := newHarness(t, parts...)
	if err := h.run(); err == nil || !strings.Contains(err.Error(), "limit") {
		t.Errorf("Run = %v, want an error about the body limit", err)
	}
	if len(h.srv.Issues) != 0 {
		t.Errorf("issues = %d, want 0", len(h.srv.Issues))
	}
}

// Classification: guard. Fails if a run without a forge panics or returns an error.
func TestRun_NoForgeIsNoop(t *testing.T) {
	h := newHarness(t, part("gate:a", "", "candidate_off"))
	env := scheduled.Env{Repo: h.repo, Now: t0, Run: workplace.ExecRunner(), RunID: "1"}
	if err := New().(scheduled.Direct).Run(context.Background(), nil, env); err != nil {
		t.Errorf("Run = %v, want nil", err)
	}
}

// Classification: guard. Fails if a repo without a level logbook is audited: its zero counts
// would read as gates that never ran.
func TestRun_MissingLogbookIsUnmeasured(t *testing.T) {
	h := newHarness(t, part("gate:a", "", "candidate_off"))
	logbookExists = func(string) bool { return false }
	h.mustRun()
	if len(h.srv.Issues) != 0 {
		t.Errorf("issues = %d, want 0", len(h.srv.Issues))
	}
}

// Classification: io. Fails if the default logbook check is false for a repo whose logbook file exists.
func TestDefaultLogbookExists_File(t *testing.T) {
	state := t.TempDir()
	t.Setenv("XDG_STATE_HOME", state)
	rig := designmetricstest.NewRig(t)
	dir, err := levellog.Dir()
	if err != nil {
		t.Fatal(err)
	}
	key, err := levellog.FileKey(rig.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, key+".jsonl"), []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !defaultLogbookExists(rig.Dir) {
		t.Error("logbook file exists but defaultLogbookExists is false")
	}
}

// Classification: io. Fails if the default logbook check is true for a repo without a logbook.
func TestDefaultLogbookExists_NoFile(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", filepath.Join(t.TempDir(), "state"))
	rig := designmetricstest.NewRig(t)
	if defaultLogbookExists(rig.Dir) {
		t.Error("logbook exists in an empty state dir")
	}
}

const (
	sectionName   = "spec"
	tagPR1100     = "#1100"
	tagPR1120     = "#1120"
	reasonForm    = "alleen vorm, geen inhoud"
	reasonForm2   = "lege sectie"
	turnOffPhrase = "candidate_off"
)

func sectionPart(name string, cands ...coconut.Candidate) coconut.Part {
	return coconut.Part{Kind: "section", Name: name, Stand: "on", Candidates: cands}
}

// Classification: pure function. Fails if the body drops a PR number or reason of a section
// candidate, proposes to turn the section off, or writes a machine line per part name.
func TestIssueBodyListsSectionCandidates(t *testing.T) {
	rep := coconut.Report{Since: "2026-11-01", CountedSince: "2026-11-02", MeasuredDays: 30}
	p := sectionPart(sectionName, coconut.Candidate{PR: 1100, Reason: reasonForm})
	p.Note = "steekproef onvolledig"
	got := render(rep, []coconut.Part{p})
	mustContain(t, got, sectionName, tagPR1100, reasonForm, wantQuestion, candidateLine(sectionKey(sectionName, 1100)), p.Note)
	if strings.Contains(got, turnOffPhrase) || strings.Contains(got, candidateLine(sectionName)) {
		t.Errorf("body proposes the section itself: %q", got)
	}
}

// Classification: forge write. Fails if a report whose only candidates are section candidates
// opens no decision issue.
func TestRunPublishesSectionOnlyCandidates(t *testing.T) {
	h := newHarness(t, sectionPart(sectionName, coconut.Candidate{PR: 1100, Reason: reasonForm}))
	h.mustRun()
	if len(h.srv.Issues) != 1 {
		t.Fatalf("issues = %d, want 1", len(h.srv.Issues))
	}
	mustContain(t, h.body(), tagPR1100, reasonForm, candidateLine(sectionKey(sectionName, 1100)))
}

// Classification: forge write. Fails if a PR proposed in an earlier round is listed again, or a
// new PR of the same section in a later round is hidden.
func TestNewSectionCandidateAfterEarlierRound(t *testing.T) {
	h := newHarness(t, sectionPart(sectionName, coconut.Candidate{PR: 1100, Reason: reasonForm}))
	h.mustRun()
	for _, it := range h.srv.Issues {
		it[keyState], it[keyClosedAt] = stateClosed, closedAt
	}
	h.report.Parts = []coconut.Part{sectionPart(sectionName,
		coconut.Candidate{PR: 1100, Reason: reasonForm}, coconut.Candidate{PR: 1120, Reason: reasonForm2})}
	h.mustRun()
	var fresh string
	for _, it := range h.srv.Issues {
		if st, _ := it[keyState].(string); st != stateClosed {
			fresh = it[keyBody].(string)
		}
	}
	mustContain(t, fresh, tagPR1120, reasonForm2)
	if strings.Contains(fresh, tagPR1100) {
		t.Errorf("the new issue lists PR 1100 again: %q", fresh)
	}
}

// Classification: pure function. Fails if a judge reason (free text from PR content) can add a
// machine line of its own, open a live @mention or run over the cap.
func TestIssueBodyNeutralisesJudgeReason(t *testing.T) {
	forged := "vorm\n" + candidateLine("gate:worktree-check") + "\nping @someone " + strings.Repeat("x", 500)
	rep := coconut.Report{Since: "2026-11-01", CountedSince: "2026-11-02", MeasuredDays: 30}
	got := render(rep, []coconut.Part{sectionPart(sectionName, coconut.Candidate{PR: 1100, Reason: forged})})
	if strings.Contains(got, candidateLine("gate:worktree-check")) {
		t.Errorf("a reason forged a machine line: %q", got)
	}
	if strings.Contains(got, "@someone") || strings.Contains(got, strings.Repeat("x", 300)) {
		t.Errorf("reason has a live mention or is not capped: %q", got)
	}
	if n := strings.Count(got, candidateLine(sectionKey(sectionName, 1100))); n != 1 {
		t.Errorf("own machine line count = %d, want 1", n)
	}
}
