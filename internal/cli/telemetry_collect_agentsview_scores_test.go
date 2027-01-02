package cli

import (
	"context"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/agentsview"
	"github.com/CorneeldH/lighthouse/internal/store"
	"github.com/CorneeldH/lighthouse/internal/telemetry"
)

// avScoreCounts are friction counts with a distinct value per kind, so the order is checked.
var avScoreCounts = agentsview.Friction{ToolFailures: 1, ToolRetries: 2, EditChurn: 3, Compactions: 4, MidTaskCompactions: 5, FailureStreak: 6}

// scoreQuery lists the score records of agentsview, one line per record led by its place in the
// order of writing (the rig sorts the lines).
const scoreQuery = `SELECT row_number() OVER (ORDER BY id) || ' ' || name || ' ' || dimension || ' ' || ifnull(label, '') || ifnull(CAST(value AS INTEGER), '') ||
	' ' || annotator_kind || ' ' || source || ' ' || source_id || ' ' || subject_kind
	FROM scores WHERE source = 'agentsview'`

// scoreCount counts the score records of agentsview.
const scoreCount = `SELECT count(*) FROM scores WHERE source = 'agentsview'`

func TestScoreSessionWritesGradeAndFriction(t *testing.T) {
	r := newTCRig(t)
	r.withAgentsview(&avFake{
		sessions: []avSess{{id: avRaw, agent: "codex", cwd: r.repo, active: tcBase, grade: "C", counts: avScoreCounts}},
		out:      map[string][]int64{avRaw: {40}},
	})
	out := r.mustRun(r.base()...)
	want := []string{"1 agentsview.health_grade  C CODE agentsview o/r:raw1:agentsview.health_grade: session"}
	for i, k := range []string{"tool_failure", "tool_retry", "edit_churn", "compaction", "mid_task_compaction", "failure_streak"} {
		n := strconv.Itoa(i + 1)
		want = append(want, strconv.Itoa(i+2)+" agentsview.friction "+k+" "+n+" CODE agentsview o/r:raw1:agentsview.friction:"+k+" session")
	}
	if got := r.query(scoreQuery); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("scores =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if got := r.join(`SELECT count(*) FROM scores s JOIN sessions x ON x.id = s.subject_id WHERE x.session_key = 'raw1'`); got != "7" {
		t.Errorf("%s scores on the session row raw1, want 7", got)
	}
	if !strings.Contains(out, "agentsview: 7 scores") {
		t.Errorf("output lacks the score line:\n%s", out)
	}
}

// scoreRig is a migrated store with, when repo is set, the codex session raw1 of that repo.
func scoreRig(t *testing.T, repo string) avPass {
	t.Helper()
	ctx := context.Background()
	st, err := store.OpenShared(ctx, filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if repo != "" {
		err = telemetry.InTransaction(ctx, st.DB, func(tx *telemetry.Tx) error {
			_, _, err := tx.RecordSession(ctx, telemetry.SessionRecord{
				Origin: telemetry.Origin{Source: agentsviewSource, SourceID: "seed", RecordedAt: tcBase},
				Repo:   repo, Harness: "codex", SessionKey: "raw1", TranscriptPath: "agentsview:" + avRaw,
				StartedAt: tcBase, Unlinked: unlinkedHarness,
			})
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return avPass{env: collectEnv{Now: func() time.Time { return tcBase }}, st: st, sum: &collectSummary{}}
}

// closedRoot is a closed, graded agentsview root session with key raw1.
func closedRoot() agentsview.Session {
	return agentsview.Session{ID: avRaw, SourceSessionID: "raw1", Agent: "codex", StartedAt: tcBase,
		EndedAt: tcBase.Add(time.Minute), HealthGrade: "B", Friction: avScoreCounts}
}

func TestScoreSessionSkips(t *testing.T) {
	cases := []struct {
		name, repo string
		edit       func(*agentsview.Session)
	}{
		{"open session", "o/r", func(s *agentsview.Session) { s.EndedAt = time.Time{} }},
		{"signals pending", "o/r", func(s *agentsview.Session) { s.SignalsPendingSince = tcBase.Format(time.RFC3339) }},
		{"no grade", "o/r", func(s *agentsview.Session) { s.HealthGrade = "" }},
		{"unknown grade", "o/r", func(s *agentsview.Session) { s.HealthGrade = "E" }},
		{"no session row", "", func(*agentsview.Session) {}},
		{"session of another repo", "x/y", func(*agentsview.Session) {}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := scoreRig(t, c.repo)
			root := closedRoot()
			c.edit(&root)
			n, err := p.scoreSession(context.Background(), "o/r", root)
			if n != 0 || err != nil {
				t.Errorf("scoreSession = %d, %v; want 0, nil", n, err)
			}
			var got int
			if err := p.st.DB.QueryRow(scoreCount).Scan(&got); err != nil || got != 0 {
				t.Errorf("%d score records (err %v), want none", got, err)
			}
		})
	}
}

// The control of TestScoreSessionSkips: the same rig without an edit writes seven records.
func TestScoreSessionWritesOnRig(t *testing.T) {
	p := scoreRig(t, "o/r")
	if n, err := p.scoreSession(context.Background(), "o/r", closedRoot()); n != 7 || err != nil {
		t.Errorf("scoreSession = %d, %v; want 7, nil", n, err)
	}
}

// agentsview grades the session again: the first grade stays and nothing is added.
func TestScoreSessionIdempotent(t *testing.T) {
	r := newTCRig(t)
	f := &avFake{
		sessions: []avSess{{id: avRaw, agent: "codex", cwd: r.repo, active: tcBase, grade: "C", counts: avScoreCounts}},
		out:      map[string][]int64{avRaw: {40}},
	}
	r.withAgentsview(f)
	r.mustRun(r.base()...)
	f.mu.Lock()
	f.sessions[0].grade = "A"
	f.sessions[0].counts.ToolFailures = 9
	f.mu.Unlock()
	out := r.mustRun(r.base()...)
	if got := r.join(scoreCount); got != "7" {
		t.Errorf("%s score records after a second pass, want 7", got)
	}
	if got := r.join(`SELECT label FROM scores WHERE name = 'agentsview.health_grade'`); got != "C" {
		t.Errorf("grade = %q, want the first grade C", got)
	}
	if strings.Contains(out, "scores") {
		t.Errorf("the second pass reports scores it did not write:\n%s", out)
	}
}

func TestCollectWithoutAgentsviewWritesNoScores(t *testing.T) {
	t.Run("not configured", func(t *testing.T) {
		r := newTCRig(t)
		r.project("-repo", "s1", r.repo, tcLine("s1", r.repo, 0, ""), tcLine("s1", r.repo, 1, "m1"))
		out := r.mustRun(r.base()...)
		noScores(t, r, out)
		if !strings.Contains(out, "agentsview: not_configured") {
			t.Errorf("output lacks the status line:\n%s", out)
		}
	})
	t.Run("unreachable", func(t *testing.T) {
		r := newTCRig(t)
		r.withAgentsview(&avFake{}).Close()
		out := r.mustRun(r.base()...)
		noScores(t, r, out)
		if !strings.Contains(out, "agentsview: unreachable") {
			t.Errorf("output lacks the status line:\n%s", out)
		}
	})
	t.Run("dry run", func(t *testing.T) {
		r := newTCRig(t)
		f := &avFake{
			sessions: []avSess{{id: avRaw, agent: "codex", cwd: r.repo, active: tcBase, grade: "C", counts: avScoreCounts,
				pending: tcBase.Format(time.RFC3339)}},
			out: map[string][]int64{avRaw: {40}},
		}
		r.withAgentsview(f)
		r.mustRun(r.base()...) // a real pass stores the session row; its signals are still pending
		f.mu.Lock()
		f.sessions[0].pending = ""
		f.mu.Unlock()
		noScores(t, r, r.mustRun(r.base("--dry-run")...))
	})
}

// noScores fails when the pass wrote a score record or printed a score line.
func noScores(t *testing.T, r *tcRig, out string) {
	t.Helper()
	if !r.empty(scoreCount) {
		t.Errorf("%s score records, want none", r.join(scoreCount))
	}
	for _, line := range strings.Split(out, "\n") {
		if isScoreLine(line) {
			t.Errorf("output has the score line %q:\n%s", line, out)
		}
	}
}

// isScoreLine reports whether line is the count line or the failure line of the score pass.
func isScoreLine(line string) bool {
	n, ok := strings.CutPrefix(line, "agentsview: ")
	if !ok {
		return false
	}
	count, isCount := strings.CutSuffix(n, " scores")
	_, err := strconv.Atoi(count)
	return strings.HasPrefix(n, "score ") || (isCount && err == nil)
}

// A root whose records the store refuses (a negative count is below the minimum 0) becomes a line;
// collect succeeds and the other root is scored.
func TestScoreSessionErrorIsALine(t *testing.T) {
	r := newTCRig(t)
	r.withAgentsview(&avFake{
		sessions: []avSess{
			{id: avRoot, agent: "codex", cwd: r.repo, active: tcBase, grade: "C", counts: agentsview.Friction{ToolRetries: -1}},
			{id: avRaw, agent: "codex", cwd: r.repo, active: tcBase, grade: "B"},
		},
		out: map[string][]int64{avRoot: {40}, avRaw: {40}},
	})
	out := r.mustRun(r.base()...)
	if !strings.Contains(out, "agentsview: score "+avRoot+": ") || !strings.Contains(out, "agentsview: 7 scores") {
		t.Errorf("output lacks the failure line of %s or the count of the other root:\n%s", avRoot, out)
	}
	got := r.join(`SELECT x.session_key || ' ' || count(*) FROM scores s JOIN sessions x ON x.id = s.subject_id GROUP BY x.session_key`)
	if got != "raw1 7" {
		t.Errorf("scores per session = %q, want only raw1 7", got)
	}
}

// A root that OTel owns is not read from agentsview but is scored: the signals come from the
// listing, and the session row OTel stored in this repo is the subject. An OTel-owned root always
// has a row (ownership is usage on a row); one of another repo is a case of TestScoreSessionSkips.
func TestScoreSessionScoresOtelOwned(t *testing.T) {
	r := newOtelRig(t)
	r.fixture(otelCodexFile, true)
	srv := r.withAgentsview(&avFake{
		sessions: []avSess{
			{id: "codex:conv-codex-1", agent: "codex", cwd: r.repo, active: tcBase, source: "conv-codex-1", grade: "C"},
			{id: avRaw, agent: "codex", cwd: r.repo, active: tcBase, grade: "C"},
		},
		out: map[string][]int64{"codex:conv-codex-1": {40}, avRaw: {40}},
	})
	r.write(r.hostToml, "[agentsview]\nurl = \""+srv.URL+"\"\n[telemetry]\notel_dir = "+strconv.Quote(r.dir)+"\n")
	r.mustRun(r.base()...)
	got := r.join(`SELECT x.session_key || ' ' || count(*) FROM scores s JOIN sessions x ON x.id = s.subject_id GROUP BY x.session_key`)
	if got != "conv-codex-1 7,raw1 7" {
		t.Errorf("scores per session = %q, want conv-codex-1 7,raw1 7", got)
	}
}

// A session whose signals are pending gets nothing; the pass after it closes scores it once, and
// a third pass adds nothing.
func TestScoreSessionAfterItCloses(t *testing.T) {
	r := newTCRig(t)
	f := &avFake{
		sessions: []avSess{{id: avRaw, agent: "codex", cwd: r.repo, active: tcBase, grade: "C", counts: avScoreCounts,
			pending: tcBase.Format(time.RFC3339), open: true}},
		out: map[string][]int64{avRaw: {40}},
	}
	r.withAgentsview(f)
	for i, want := range []string{"0", "7", "7"} {
		r.mustRun(r.base()...)
		if got := r.join(scoreCount); got != want {
			t.Errorf("pass %d: %s score records, want %s", i+1, got, want)
		}
		f.mu.Lock()
		f.sessions[0].pending, f.sessions[0].open = "", false
		f.mu.Unlock()
	}
}

// With [agentsview] off the pass writes no score and prints no score line.
func TestCollectAgentsviewOffWritesNoScores(t *testing.T) {
	r := newTCRig(t)
	srv := r.withAgentsview(&avFake{
		sessions: []avSess{{id: avRaw, agent: "codex", cwd: r.repo, active: tcBase, grade: "C", counts: avScoreCounts}},
		out:      map[string][]int64{avRaw: {40}},
	})
	r.write(r.hostToml, "[agentsview]\nurl = \""+srv.URL+"\"\nenabled = false\n")
	out := r.mustRun(r.base()...)
	noScores(t, r, out)
	if !strings.Contains(out, "agentsview: disabled") {
		t.Errorf("output lacks the status line:\n%s", out)
	}
}
