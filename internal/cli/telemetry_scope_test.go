package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/store"
)

const (
	scopeRepo    = "o/r"
	scopePlanRel = "plans/p.md"
	scopeHandoff = `{"type":"assistant","timestamp":"2026-03-01T10:00:00Z","message":{"id":"m1","role":"assistant","content":[{"type":"tool_use","name":"Skill","id":"a","input":{"skill":"lighthouse-write-handoff"}}],"usage":{"input_tokens":1,"output_tokens":1}}}` + "\n"
	scopeLineOne = "#7: files_outside_plan=1 handoffs=1 new_issues=0 ignore_candidates=0"
	scopeNumeric = "scope.files_outside_plan"
	scopeBranch  = "issue-7-x"
)

func scopeNow() time.Time { return time.Date(2026, 3, 10, 0, 0, 0, 0, time.UTC) }

// scopeForge answers the two reads of the command and fails the test on any other call, through
// the nil embedded interface.
type scopeForge struct {
	forge.Forge
	changes   []forge.Change
	paths     map[int][]string
	pathsErr  map[int]error
	asked     []int
	listState string

	comments    []protocol.Comment
	commentsErr error
}

func (f *scopeForge) ListChanges(_ context.Context, state string) ([]forge.Change, error) {
	f.listState = state
	return f.changes, nil
}

func (f *scopeForge) ChangedPaths(_ context.Context, n int) ([]string, error) {
	f.asked = append(f.asked, n)
	return f.paths[n], f.pathsErr[n]
}

// Comments are the comments of every issue; commentsErr, when set, fails the read.
func (f *scopeForge) Comments(context.Context, int) ([]protocol.Comment, error) {
	return f.comments, f.commentsErr
}

// scopeChain is a spec or plan chain of one comment by a trusted author.
func scopeChain(t *testing.T, kind, content string) protocol.Comment {
	t.Helper()
	m := protocol.ArtefactMeta{Kind: kind, Version: 1, Part: 1, Parts: 1, File: kind + ".md",
		Hash: protocol.ArtefactHash([]byte(content))}
	body, err := protocol.RenderArtefactAt(m, content, "en", protocol.Source{Repo: scopeRepo})
	if err != nil {
		t.Fatal(err)
	}
	return protocol.Comment{Author: "owner", Body: body}
}

type scopeRig struct {
	t       *testing.T
	db      string
	repoDir string
	forge   *scopeForge
	// trustForge is the forge the trust function was built over.
	trustForge forge.Forge
}

func newScopeRig(t *testing.T) *scopeRig {
	t.Helper()
	dir := t.TempDir()
	write := func(rel, body string) {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("lighthouse.toml", "[forge]\nrepo = \""+scopeRepo+"\"\n")
	write(scopePlanRel, "Change `a.go`.\n")
	r := &scopeRig{t: t, db: filepath.Join(t.TempDir(), "lighthouse.db"), repoDir: dir, forge: &scopeForge{
		paths:    map[int][]string{12: {"a.go", "b.go"}},
		pathsErr: map[int]error{},
	}}
	return r
}

func (r *scopeRig) exec(q string, args ...any) {
	r.t.Helper()
	st, err := store.OpenShared(context.Background(), r.db)
	if err != nil {
		r.t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	if _, err := st.DB.Exec(q, args...); err != nil {
		r.t.Fatalf("%s: %v", q, err)
	}
}

func (r *scopeRig) count(q string, args ...any) int {
	r.t.Helper()
	st, err := store.OpenShared(context.Background(), r.db)
	if err != nil {
		r.t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	var n int
	if err := st.DB.QueryRow(q, args...).Scan(&n); err != nil {
		r.t.Fatal(err)
	}
	return n
}

// trajectory seeds trajectory id for issue 7 (plan path set when plan is true) with the sessions
// that point at the transcript paths, and a merged pull request 12 from scopeBranch.
func (r *scopeRig) trajectory(id int, plan bool, transcripts ...string) {
	r.t.Helper()
	r.exec(`INSERT INTO trajectories (id, repo, issue, created_at) VALUES (?, ?, 7, '2026-03-01T09:00:00Z')`, id, scopeRepo)
	if plan {
		r.exec(`UPDATE trajectories SET plan_path = ? WHERE id = ?`, scopePlanRel, id)
	}
	for i, p := range transcripts {
		key := "s" + strconv.Itoa(i)
		r.exec(`INSERT INTO sessions (source, source_id, recorded_at, repo, harness, session_key, transcript_path,
			branch, trajectory_id, link_basis, started_at) VALUES ('collect', ?, '2026-03-01T09:00:00Z', ?, 'claude-code', ?, ?, ?, ?, 'branch', ?)`,
			key, scopeRepo, key, p, scopeBranch, id, "2026-03-01T09:0"+strconv.Itoa(i)+":00Z")
	}
	r.forge.changes = []forge.Change{{Number: 12, HeadRef: scopeBranch, MergedAt: scopeNow().Add(-24 * time.Hour)}}
}

func (r *scopeRig) transcript(body string) string {
	r.t.Helper()
	p := filepath.Join(r.t.TempDir(), "sess.jsonl")
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		r.t.Fatal(err)
	}
	return p
}

func (r *scopeRig) run(args ...string) (int, string, string) {
	r.t.Helper()
	env := scopeEnv{
		DBPath: func() (string, error) { return r.db, nil },
		Now:    scopeNow,
		Forge:  func(context.Context, string) (forge.Forge, error) { return r.forge, nil },
		Trust: func(f forge.Forge) func(string) (bool, error) {
			r.trustForge = f
			return func(string) (bool, error) { return true, nil }
		},
		Getenv: func(string) string { return "" },
	}
	var out, errOut bytes.Buffer
	root := &cobra.Command{Use: "lighthouse", SilenceUsage: true, SilenceErrors: true}
	tel := &cobra.Command{Use: "telemetry"}
	tel.AddCommand(newTelemetryScopeCommand(env))
	root.AddCommand(tel)
	root.SetOut(&out)
	root.SetErr(&errOut)
	root.SetArgs(append([]string{"telemetry", "scope", "--repo-dir", r.repoDir}, args...))
	return execute(root, &errOut), out.String(), errOut.String()
}

func (r *scopeRig) mustRun(args ...string) string {
	r.t.Helper()
	code, out, errOut := r.run(args...)
	if code != 0 {
		r.t.Fatalf("exit %d, stderr %q, stdout %q", code, errOut, out)
	}
	return out
}

func (r *scopeRig) scores() int {
	return r.count(`SELECT COUNT(*) FROM scores WHERE name LIKE 'scope.%'`)
}

func TestScopeCommandDryRunWritesNothing(t *testing.T) {
	r := newScopeRig(t)
	r.trajectory(1, true, r.transcript(scopeHandoff))
	out := r.mustRun("--dry-run")
	if !strings.Contains(out, scopeLineOne+"\n") {
		t.Errorf("no measured line in:\n%s", out)
	}
	if n := r.scores(); n != 0 {
		t.Errorf("dry run wrote %d scores", n)
	}
	if r.forge.listState != "merged" {
		t.Errorf("listed %q changes, want merged", r.forge.listState)
	}
}

func TestScopeCommandWritesRecordsOnce(t *testing.T) {
	r := newScopeRig(t)
	r.trajectory(1, true, r.transcript(scopeHandoff))
	r.mustRun()
	if n := r.scores(); n != 4 {
		t.Fatalf("first run wrote %d scores, want 4", n)
	}
	out := r.mustRun()
	if n := r.scores(); n != 4 {
		t.Errorf("second run left %d scores, want 4", n)
	}
	if strings.Contains(out, "#7") {
		t.Errorf("second run measured the trajectory again:\n%s", out)
	}
}

func TestScopeCommandUnmeasurableLine(t *testing.T) {
	r := newScopeRig(t)
	r.trajectory(1, false, r.transcript(scopeHandoff))
	out := r.mustRun()
	if !strings.Contains(out, "#7: niet te meten (no_plan)\n") {
		t.Errorf("no unmeasurable line in:\n%s", out)
	}
	if n := r.count(`SELECT COUNT(*) FROM scores WHERE name = 'scope.unmeasurable' AND label = 'no_plan'`); n != 1 {
		t.Errorf("%d unmeasurable records, want 1", n)
	}
	r.mustRun()
	if n := r.scores(); n != 1 {
		t.Errorf("second run left %d scores, want 1", n)
	}
}

func TestScopeCommandJSON(t *testing.T) {
	r := newScopeRig(t)
	r.trajectory(1, true, r.transcript(scopeHandoff))
	var got struct {
		Trajectories []struct {
			Issue  int
			Status string
			Scores map[string]int
		}
		Total struct{ Measured, Unmeasurable, Failed int }
	}
	if err := json.Unmarshal([]byte(r.mustRun("--json", "--dry-run")), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Trajectories) != 1 || got.Trajectories[0].Issue != 7 || got.Trajectories[0].Status != "measured" ||
		got.Trajectories[0].Scores["files_outside_plan"] != 1 || got.Trajectories[0].Scores["handoffs"] != 1 {
		t.Errorf("trajectories = %+v", got.Trajectories)
	}
	if got.Total.Measured != 1 {
		t.Errorf("total = %+v", got.Total)
	}
}

func TestScopeCommandSkipsTrajectoryWithNumericRecords(t *testing.T) {
	r := newScopeRig(t)
	r.trajectory(1, true, r.transcript(scopeHandoff))
	r.mustRun()
	r.forge.pathsErr[12] = errors.New("must not be asked again")
	r.forge.asked = nil
	out := r.mustRun()
	if len(r.forge.asked) != 0 || strings.Contains(out, "#7") {
		t.Errorf("measured again: asked %v, output:\n%s", r.forge.asked, out)
	}
	if !strings.Contains(out, "1 al gemeten") {
		t.Errorf("total line does not count the skipped trajectory:\n%s", out)
	}
}

func TestScopeCommandPartlyUnreadableSessionsCountTheReadable(t *testing.T) {
	r := newScopeRig(t)
	r.trajectory(1, true, r.transcript(scopeHandoff), "workplace:ws/abc.jsonl", "agentsview:xyz")
	out := r.mustRun()
	if !strings.Contains(out, scopeLineOne+" (1 van 3 sessies leesbaar:") {
		t.Errorf("no numeric line with the reason in:\n%s", out)
	}
	if n := r.count(`SELECT COUNT(*) FROM scores WHERE name = ? AND value IS NOT NULL`, scopeNumeric); n != 1 {
		t.Errorf("%d numeric records, want 1", n)
	}
	if n := r.scores(); n != 4 {
		t.Errorf("%d scores, want 4", n)
	}
}

func TestScopeCommandNoReadableSessionIsUnmeasurable(t *testing.T) {
	r := newScopeRig(t)
	r.trajectory(1, true, "workplace:ws/abc.jsonl")
	out := r.mustRun()
	if !strings.Contains(out, "#7: niet te meten (no_session)") || !strings.Contains(out, "0 van 1 sessies leesbaar") {
		t.Errorf("unexpected output:\n%s", out)
	}
}

func TestScopeCommandOneFailureStopsNoOther(t *testing.T) {
	r := newScopeRig(t)
	r.trajectory(1, true, r.transcript(scopeHandoff))
	r.exec(`INSERT INTO trajectories (id, repo, issue, created_at, plan_path) VALUES (2, ?, 8, '2026-03-01T09:00:00Z', ?)`, scopeRepo, scopePlanRel)
	r.exec(`INSERT INTO sessions (source, source_id, recorded_at, repo, harness, session_key, transcript_path,
		branch, trajectory_id, link_basis, started_at) VALUES ('collect', 'b', '2026-03-01T09:00:00Z', ?, 'claude-code', 'b', ?, 'issue-8-y', 2, 'branch', '2026-03-01T09:00:00Z')`,
		scopeRepo, r.transcript(scopeHandoff))
	r.forge.changes = append(r.forge.changes, forge.Change{Number: 13, HeadRef: "issue-8-y", MergedAt: scopeNow().Add(-time.Hour)})
	r.forge.pathsErr[13] = errors.New("boom")
	code, out, _ := r.run()
	if code == 0 {
		t.Error("exit 0 although a trajectory failed")
	}
	if !strings.Contains(out, "#8: fout: boom") || !strings.Contains(out, scopeLineOne) {
		t.Errorf("unexpected output:\n%s", out)
	}
}

func TestScopeCommandLeavesOldMergesOut(t *testing.T) {
	r := newScopeRig(t)
	r.trajectory(1, true, r.transcript(scopeHandoff))
	r.forge.changes[0].MergedAt = scopeNow().Add(-40 * 24 * time.Hour)
	if out := r.mustRun(); strings.Contains(out, "#7") {
		t.Errorf("a merge outside --since was measured:\n%s", out)
	}
	if out := r.mustRun("--since", "1000h"); !strings.Contains(out, "#7") {
		t.Errorf("--since 1000h did not reach the merge:\n%s", out)
	}
}

func TestScopeCommandChainReadErrorIsFailureNotAGap(t *testing.T) {
	r := newScopeRig(t)
	r.trajectory(1, true, r.transcript(scopeHandoff))
	r.forge.commentsErr = errors.New("comments down")
	code, out, _ := r.run()
	if code == 0 || !strings.Contains(out, "#7: fout: ") || !strings.Contains(out, "comments down") {
		t.Errorf("exit %d, want a fout line:\n%s", code, out)
	}
	if n := r.scores(); n != 0 {
		t.Errorf("%d scores written for a failed trajectory", n)
	}
}

func TestScopeCommandChainErrorLeavesOtherTrajectoriesAlone(t *testing.T) {
	r := newScopeRig(t)
	r.trajectory(1, true, r.transcript(scopeHandoff))
	r.forge.commentsErr = errors.New("comments down")
	r.exec(`INSERT INTO trajectories (id, repo, issue, created_at) VALUES (2, ?, 8, '2026-03-01T09:00:00Z')`, scopeRepo)
	_, out, _ := r.run()
	if !strings.Contains(out, "#7: fout: ") || !strings.Contains(out, "totaal: 0 gemeten, 0 niet te meten, 1 fout") {
		t.Errorf("unexpected output:\n%s", out)
	}
}

func TestScopeCommandSpecChainNamesTheExtraFile(t *testing.T) {
	r := newScopeRig(t)
	r.trajectory(1, true, r.transcript(scopeHandoff))
	r.forge.comments = []protocol.Comment{scopeChain(t, "spec", "Also change `b.go`.\n")}
	out := r.mustRun("--dry-run")
	if !strings.Contains(out, "#7: files_outside_plan=0 handoffs=1") {
		t.Errorf("spec chain did not cover b.go:\n%s", out)
	}
}

func TestScopeCommandNewestMergeOfASharedBranchDecides(t *testing.T) {
	r := newScopeRig(t)
	r.trajectory(1, true, r.transcript(scopeHandoff))
	r.forge.changes = []forge.Change{
		{Number: 20, HeadRef: scopeBranch, MergedAt: scopeNow().Add(-48 * time.Hour)},
		{Number: 12, HeadRef: scopeBranch, MergedAt: scopeNow().Add(-24 * time.Hour)},
		{Number: 21, HeadRef: scopeBranch, MergedAt: scopeNow().Add(-72 * time.Hour)},
	}
	r.mustRun("--dry-run")
	if len(r.forge.asked) != 1 || r.forge.asked[0] != 12 {
		t.Errorf("asked the files of %v, want only 12", r.forge.asked)
	}
}

// The trust of the plan and spec chains is built over the forge of --repo-dir, not of the cwd.
func TestScopeCommandBuildsTrustOverRepoDirForge(t *testing.T) {
	r := newScopeRig(t)
	r.trajectory(1, true, r.transcript(scopeHandoff))
	r.mustRun("--dry-run")
	if r.trustForge != forge.Forge(r.forge) {
		t.Errorf("trust built over %v, want the forge of --repo-dir", r.trustForge)
	}
}
