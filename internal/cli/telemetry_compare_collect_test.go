package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/store"
)

const (
	cmpSID        = "s1"
	cmpAVID       = cmpAgent + ":" + cmpSID
	cmpAgent      = "claude"
	cmpModel      = "claude-sonnet-5-5"
	cmpDiffRows   = `SELECT session_key || ' ' || field || ' ' || parser_value || ' ' || agentsview_value || ' ' || explanation FROM source_diff ORDER BY session_key, field`
	cmpCompared   = `SELECT session_key FROM source_compare ORDER BY session_key`
	cmpCountDiffs = `SELECT count(*) FROM source_diff`
	cmpCountCmp   = `SELECT count(*) FROM source_compare`
	cmpSidechain  = "agentsview leaves out the subagent (sidechain) messages the parser counts"
)

// claudeAV is the agentsview session of the Claude transcript sid that claudeTranscript writes:
// the same model, input and cache tokens, version and branch. Its output tokens come from out.
func claudeAV(r *tcRig, sid string) avSess {
	return avSess{id: cmpAgent + ":" + sid, agent: cmpAgent, cwd: r.repo, active: tcBase.Add(time.Minute),
		version: "2.1.0", tok: &avTok{model: cmpModel, input: 10, cacheRead: 100, cacheCreation: 20}}
}

// claudeTranscript writes a Claude transcript of sid with one user and one assistant line
// (10 input, 5 output, 100 cache read, 20 cache write tokens).
func (r *tcRig) claudeTranscript(sid string) string {
	return r.project("-repo", sid, r.repo, tcLine(sid, r.repo, 0, ""), tcLine(sid, r.repo, 1, "m1"))
}

// join is the rows of q as one comma-separated string.
func (r *tcRig) join(q string) string {
	r.t.Helper()
	return strings.Join(r.query(q), ",")
}

// migrate creates the database at its current schema, so a dry run has one to read.
func (r *tcRig) migrate() {
	r.t.Helper()
	s, err := store.OpenShared(context.Background(), r.db)
	if err != nil {
		r.t.Fatal(err)
	}
	_ = s.Close()
}

func touch(t *testing.T, path string, at time.Time) {
	t.Helper()
	if err := os.Chtimes(path, at, at); err != nil {
		t.Fatal(err)
	}
}

func TestCompareWritesDifferenceForClaudeSession(t *testing.T) {
	r := newTCRig(t)
	r.claudeTranscript(cmpSID)
	r.withAgentsview(&avFake{sessions: []avSess{claudeAV(r, cmpSID)}, out: map[string][]int64{cmpAVID: {7}}})
	out := r.mustRun(r.base()...)
	if got, want := r.join(cmpDiffRows), "s1 tokens:claude-sonnet-5-5 10/5/100/20/0 10/7/100/20/0 "; got != want {
		t.Errorf("source_diff = %q, want %q\n%s", got, want, out)
	}
	if !strings.Contains(out, "compare: 1 session, 1 difference\n") {
		t.Errorf("output lacks the compare line:\n%s", out)
	}
}

// A session without differences is still marked as compared.
func TestCompareEqualSessionIsMarkedCompared(t *testing.T) {
	r := newTCRig(t)
	r.claudeTranscript(cmpSID)
	r.withAgentsview(&avFake{sessions: []avSess{claudeAV(r, cmpSID)}, out: map[string][]int64{cmpAVID: {5}}})
	out := r.mustRun(r.base()...)
	if !r.empty(cmpCountDiffs) {
		t.Errorf("source_diff = %v, want none for equal readings", r.query(cmpDiffRows))
	}
	if got := r.join(cmpCompared); got != cmpSID {
		t.Errorf("source_compare = %q, want s1", got)
	}
	if !strings.Contains(out, "compare: 1 session, 0 differences\n") {
		t.Errorf("output lacks the compare line:\n%s", out)
	}
}

// A child session in agentsview counts in its root, as the parser counts the subagent file in
// its session; the child is no session of its own.
func TestCompareChildSessionCountsInRoot(t *testing.T) {
	r := newTCRig(t)
	r.claudeTranscript(cmpSID)
	r.write(filepath.Join(r.home, ".claude", "projects", "-repo", cmpSID, "subagents", "agent-a.jsonl"),
		tcLine(cmpSID, r.repo, 2, "m2")+"\n")
	kid := claudeAV(r, "agent-a")
	kid.parent, kid.source = cmpAVID, cmpSID // agentsview may give a child its root's session id
	r.withAgentsview(&avFake{sessions: []avSess{claudeAV(r, cmpSID), kid},
		out: map[string][]int64{cmpAVID: {5}, "claude:agent-a": {5}}})
	out := r.mustRun(r.base()...)
	if !r.empty(cmpCountDiffs) {
		t.Errorf("source_diff = %v, want none: the child counts in its root", r.query(cmpDiffRows))
	}
	if got := r.join(cmpCompared); got != cmpSID {
		t.Errorf("source_compare = %q, want only s1", got)
	}
	if !strings.Contains(out, "compare: 1 session, 0 differences\n") {
		t.Errorf("output lacks the compare line:\n%s", out)
	}
}

// A subagent agentsview does not list is a difference with an explanation, never a failure.
func TestCompareMissingSubagentIsExplained(t *testing.T) {
	r := newTCRig(t)
	r.claudeTranscript(cmpSID)
	r.write(filepath.Join(r.home, ".claude", "projects", "-repo", cmpSID, "subagents", "agent-a.jsonl"),
		tcLine(cmpSID, r.repo, 2, "m2")+"\n")
	r.withAgentsview(&avFake{sessions: []avSess{claudeAV(r, cmpSID)}, out: map[string][]int64{cmpAVID: {5}}})
	out := r.mustRun(r.base()...)
	want := "s1 message_count 2 1 " + cmpSidechain + ",s1 tokens:claude-sonnet-5-5 20/10/200/40/0 10/5/100/20/0 " + cmpSidechain
	if got := r.join(cmpDiffRows); got != want {
		t.Errorf("source_diff = %q, want %q\n%s", got, want, out)
	}
}

func TestCompareSessionNotIndexedWaits(t *testing.T) {
	r := newTCRig(t)
	r.claudeTranscript(cmpSID)
	r.withAgentsview(&avFake{})
	out := r.mustRun(r.base()...)
	if !r.empty(cmpCountCmp) || !r.empty(cmpCountDiffs) {
		t.Errorf("source_compare = %v, source_diff = %v, want none while agentsview lacks the session",
			r.query(cmpCompared), r.query(cmpDiffRows))
	}
	if !strings.Contains(out, "compare: waiting for agentsview: 1\n") {
		t.Errorf("output lacks the waiting line:\n%s", out)
	}
}

// AC 4: without agentsview the Claude session is collected as before and nothing is compared.
func TestCompareNoAgentsviewDoesNothing(t *testing.T) {
	r := newTCRig(t)
	r.claudeTranscript(cmpSID)
	out := r.mustRun(r.base()...)
	if got := r.join(`SELECT session_key FROM sessions WHERE harness = 'claude-code'`); got != cmpSID {
		t.Errorf("claude sessions = %q, want s1", got)
	}
	if !r.empty(cmpCountDiffs) || !r.empty(cmpCountCmp) {
		t.Errorf("a comparison was stored without agentsview")
	}
	if strings.Contains(out, "compare:") || !strings.Contains(out, "agentsview niet ingesteld") {
		t.Errorf("want only the not-configured line, no compare line:\n%s", out)
	}
}

// Under --since-last a pass compares a changed and a new session and leaves an unchanged one alone.
func TestCompareSinceLastComparesChangedSessionOnly(t *testing.T) {
	r := newTCRig(t)
	touch(t, r.claudeTranscript("a"), tcBase)
	changed := r.claudeTranscript("b")
	touch(t, changed, tcBase)
	f := &avFake{sessions: []avSess{claudeAV(r, "a"), claudeAV(r, "b"), claudeAV(r, "c")},
		out: map[string][]int64{"claude:a": {5}, "claude:b": {5}, "claude:c": {5}}}
	r.withAgentsview(f)
	r.mustRun(r.base("--since-last")...)
	first := r.now.Format(time.RFC3339)
	r.now = r.now.Add(time.Hour)
	touch(t, changed, r.now.Add(-30*time.Minute))
	touch(t, r.claudeTranscript("c"), r.now.Add(-30*time.Minute))
	out := r.mustRun(r.base("--since-last")...)
	second := r.now.Format(time.RFC3339)
	got := r.join(`SELECT session_key || ' ' || last_compared FROM source_compare ORDER BY session_key`)
	if want := "a " + first + ",b " + second + ",c " + second; got != want {
		t.Errorf("source_compare = %q, want %q\n%s", got, want, out)
	}
	if !strings.Contains(out, "compare: 2 sessions, 0 differences\n") {
		t.Errorf("output lacks the compare line of two sessions:\n%s", out)
	}
}

func TestCompareDryRunWritesNothing(t *testing.T) {
	r := newTCRig(t)
	r.migrate()
	r.claudeTranscript(cmpSID)
	r.withAgentsview(&avFake{sessions: []avSess{claudeAV(r, cmpSID)}, out: map[string][]int64{cmpAVID: {7}}})
	out := r.mustRun(r.base("--dry-run")...)
	if !r.empty(cmpCountDiffs) || !r.empty(cmpCountCmp) {
		t.Errorf("a dry run stored a comparison: %v", r.query(cmpDiffRows))
	}
	if !strings.Contains(out, "compare: 1 session, 1 difference\n") || strings.Contains(out, "not stored") {
		t.Errorf("a dry run does not report the comparison, or tried to store it:\n%s", out)
	}
}

// claudeDown is a rig whose agentsview answers the collect pass but fails the Claude listing.
func claudeDown(t *testing.T) (*tcRig, string) {
	t.Helper()
	r := newTCRig(t)
	r.claudeTranscript(cmpSID)
	r.withAgentsview(&avFake{sessions: []avSess{claudeAV(r, cmpSID)}, out: map[string][]int64{cmpAVID: {7}},
		failAgent: cmpAgent})
	return r, r.mustRun(r.base()...)
}

func TestCompareAgentsviewDownIsNoFailure(t *testing.T) {
	t.Run("claude listing fails", func(t *testing.T) {
		r, out := claudeDown(t)
		if strings.Contains(out, "fail ") || !strings.Contains(out, "compare: skipped (unreachable)") {
			t.Errorf("want a skipped compare line and no failed transcript:\n%s", out)
		}
		if !r.empty(cmpCountCmp) || r.join(`SELECT session_key FROM sessions`) != cmpSID {
			t.Errorf("source_compare = %v, sessions = %v; want none and s1", r.query(cmpCompared), r.query(`SELECT session_key FROM sessions`))
		}
	})
	t.Run("server down", func(t *testing.T) {
		r := newTCRig(t)
		r.withAgentsview(&avFake{}).Close()
		r.claudeTranscript(cmpSID)
		out := r.mustRun(r.base()...)
		if strings.Contains(out, "fail ") || !strings.Contains(out, "compare: skipped (unreachable)") || !r.empty(cmpCountCmp) {
			t.Errorf("want a skipped compare line, no failed transcript, nothing compared:\n%s", out)
		}
	})
}

// A collect pass whose agentsview read failed leaves the comparison out, though the client is set.
func TestCompareSkipsAfterFailedCollectPass(t *testing.T) {
	r := newTCRig(t)
	r.claudeTranscript(cmpSID)
	r.withAgentsview(&avFake{sessions: []avSess{claudeAV(r, cmpSID)}, out: map[string][]int64{cmpAVID: {7}},
		failAgent: "codex"})
	out := r.mustRun(r.base()...)
	if !strings.Contains(out, "compare: skipped (unreachable)\n") || !r.empty(cmpCountCmp) {
		t.Errorf("want a skipped compare line and nothing compared after a failed pass:\n%s", out)
	}
}

// A failing comparison does not change the agentsview status the collect pass stored.
func TestCompareLeavesSourceStatusAlone(t *testing.T) {
	r, out := claudeDown(t)
	got := r.join(`SELECT state || ' ' || checked_at FROM source_status WHERE repo = 'o/r' AND source = 'agentsview'`)
	if want := "ok " + r.now.Format(time.RFC3339); got != want {
		t.Errorf("source_status = %q, want %q\n%s", got, want, out)
	}
}

// sessionCounts is the number of sessions and usage rows after a pass over one Claude transcript,
// with or without its session in agentsview.
func sessionCounts(t *testing.T, listed bool) string {
	t.Helper()
	r := newTCRig(t)
	r.claudeTranscript(cmpSID)
	f := &avFake{out: map[string][]int64{cmpAVID: {7}}}
	if listed {
		f.sessions = []avSess{claudeAV(r, cmpSID)}
	}
	r.withAgentsview(f)
	r.mustRun(r.base()...)
	return r.join(`SELECT (SELECT count(*) FROM sessions) || '/' || (SELECT count(*) FROM usage)`)
}

func TestCompareNeverWritesSessions(t *testing.T) {
	without, with := sessionCounts(t, false), sessionCounts(t, true)
	if without != "1/1" || with != "1/1" {
		t.Errorf("sessions/usage = %s without and %s with the agentsview session, want 1/1 both", without, with)
	}
}
