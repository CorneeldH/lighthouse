package collect

import (
	"database/sql"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/telemetry"
	"github.com/CorneeldH/lighthouse/internal/telemetry/reading"
)

// rdMsg is one assistant message of a codex reading at base+min with out output tokens.
type rdMsg struct {
	min int
	out int64
}

// avSource is an agentsview source of session sid: a user entry at base, then one assistant entry
// and usage message per msg, all on branch.
func avSource(sid, branch string, mtime time.Time, msgs ...rdMsg) Source {
	rd := reading.Reading{Harness: "codex"}
	rd.Entries = append(rd.Entries, reading.Entry{At: base, Type: "user", Branch: branch, Version: "0.9.0"})
	for _, m := range msgs {
		at := base.Add(time.Duration(m.min) * time.Minute)
		rd.Entries = append(rd.Entries, reading.Entry{At: at, Type: "assistant", Branch: branch, Version: "0.9.0",
			Writes: []string{"design/plans/2026-11-24-issue-123-x.md"}})
		rd.Messages = append(rd.Messages, reading.Message{At: at, Model: known,
			Tokens: telemetry.Tokens{Input: 10, Output: m.out}})
	}
	rd.Started, rd.Ended = base, base
	if len(msgs) > 0 {
		rd.Ended = base.Add(time.Duration(msgs[len(msgs)-1].min) * time.Minute)
	}
	return Source{
		SessionID: sid, TranscriptPath: "agentsview:codex:" + sid, Reading: &rd,
		Name: "agentsview", Harness: "codex", Unlinked: "harness_not_linked",
		MTime: mtime, Recorded: base.Add(3 * time.Hour),
	}
}

func TestProcessReadingSourceAgentsview(t *testing.T) {
	db := openDB(t)
	now := base.Add(5 * time.Hour)
	out := process(t, db, avSource("raw-1", "main", now.Add(-10*time.Minute), rdMsg{1, 50}), opts(t.TempDir(), now))
	if out.Kind != outcomeSess || out.SessionID == 0 {
		t.Fatalf("outcome %+v", out)
	}
	var source, harness, key, srcID, reason string
	var traj sql.NullInt64
	if err := db.QueryRow(`SELECT source, harness, session_key, source_id, unlinked_reason, trajectory_id
		FROM sessions WHERE id = ?`, out.SessionID).Scan(&source, &harness, &key, &srcID, &reason, &traj); err != nil {
		t.Fatal(err)
	}
	got := []string{source, harness, key, srcID, reason}
	want := []string{"agentsview", "codex", "raw-1", "agentsview:raw-1", "harness_not_linked"}
	if !slices.Equal(got, want) || traj.Valid {
		t.Errorf("session row %v trajectory %v; want %v and no trajectory", got, traj, want)
	}
	if n := count(t, db, `SELECT count(*) FROM setups WHERE session_id = ? AND source = 'agentsview'
		AND source_id = 'agentsview:raw-1' AND harness = 'codex'`, out.SessionID); n != 1 {
		t.Errorf("%d agentsview setups rows, want 1", n)
	}
	if n := count(t, db, `SELECT count(*) FROM usage WHERE session_id = ? AND source = 'agentsview'
		AND source_id = 'agentsview:raw-1:`+known+`' AND output_tokens = 50`, out.SessionID); n != 1 {
		t.Errorf("%d agentsview usage rows, want 1", n)
	}
	if n := count(t, db, `SELECT count(*) FROM sessions WHERE source = 'transcript'`); n != 0 {
		t.Errorf("%d transcript sessions, want none", n)
	}
}

// An issue branch and a closed session with a written plan still give no trajectory, no plan and
// no events: a Codex or OpenCode session is never linked in step 1.
func TestProcessAgentsviewBranchDoesNotLink(t *testing.T) {
	db := openDB(t)
	dir := t.TempDir()
	writePlan(t, dir, "2026-11-24-issue-123-x.md", "### Task 1: a\n")
	now := base.Add(5 * time.Hour)
	out := process(t, db, avSource("raw-2", "issue-123-x", now.Add(-2*time.Hour), rdMsg{1, 50}), opts(dir, now))
	if out.Kind != outcomeSess {
		t.Fatalf("outcome %+v", out)
	}
	if n := count(t, db, `SELECT count(*) FROM sessions WHERE trajectory_id IS NULL AND unlinked_reason = 'harness_not_linked'`); n != 1 {
		t.Errorf("%d unlinked sessions, want 1", n)
	}
	for _, q := range []string{`SELECT count(*) FROM trajectories`, `SELECT count(*) FROM trajectory_events`} {
		if n := count(t, db, q); n != 0 {
			t.Errorf("%s = %d, want 0", q, n)
		}
	}
}

// skipReason looks the session up under its own harness: a codex session with the same key as a
// Claude session is not skipped because of the Claude row, and a second pass skips the codex one.
func TestProcessAgentsviewSinceLast(t *testing.T) {
	db := openDB(t)
	dir := t.TempDir()
	now := base.Add(5 * time.Hour)
	o := opts(dir, now)
	o.SinceLast = true
	mtime := now.Add(-10 * time.Minute)
	claude := source("same", mtime, sessionBranchLines()...)
	claude.Recorded = now
	process(t, db, claude, o)
	codex := avSource("same", "main", mtime, rdMsg{1, 50})
	codex.Recorded = now
	// The fresh Claude row would skip the codex session if the lookup ignored the harness.
	if out := process(t, db, codex, o); out.Kind != outcomeSess {
		t.Fatalf("first codex pass: %+v, want a session (the Claude row is another harness)", out)
	}
	if out := process(t, db, codex, o); out.Kind != outcomeSkips {
		t.Errorf("second codex pass: %+v, want skipped", out)
	}
	if n := count(t, db, `SELECT count(*) FROM sessions WHERE session_key = 'same'`); n != 2 {
		t.Errorf("%d sessions with key same, want one per harness", n)
	}
}

func TestProcessAgentsviewGrowsBetweenPasses(t *testing.T) {
	db := openDB(t)
	dir := t.TempDir()
	first := base.Add(2 * time.Hour)
	o := opts(dir, first)
	o.SinceLast = true
	src := avSource("raw-3", "main", first.Add(-time.Minute), rdMsg{1, 50})
	src.Recorded = first
	process(t, db, src, o)
	ended := func() sql.NullString {
		var s sql.NullString
		if err := db.QueryRow(`SELECT ended_at FROM sessions`).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	if e := ended(); e.Valid {
		t.Fatalf("ended_at %q on a fresh session", e.String)
	}
	second := first.Add(10 * time.Minute)
	o.Now = func() time.Time { return second }
	src = avSource("raw-3", "main", second.Add(-time.Minute), rdMsg{1, 50}, rdMsg{2, 7})
	src.Recorded = second
	if out := process(t, db, src, o); out.Kind != outcomeSess {
		t.Fatalf("grown session: %+v, want rewritten", out)
	}
	if n := count(t, db, `SELECT output_tokens FROM usage WHERE source = 'agentsview'`); n != 57 {
		t.Errorf("output tokens %d, want 57 with the new message", n)
	}
	if e := ended(); e.Valid {
		t.Errorf("ended_at %q within the hour, want NULL", e.String)
	}
	later := second.Add(2 * time.Hour)
	o.Now = func() time.Time { return later }
	src.Recorded = later
	process(t, db, src, o)
	if e := ended(); e.String != "2026-11-24T10:02:00Z" {
		t.Errorf("ended_at %v after closeAfter, want the last message", e)
	}
}

// A reading without entries and messages (agentsview had no messages; the adapter still gives the
// session start as bounds) is skipped, not written as an empty session.
func TestProcessEmptyReadingSkipped(t *testing.T) {
	db := openDB(t)
	now := base.Add(5 * time.Hour)
	rd := reading.Reading{Harness: "codex", Started: base, Ended: base}
	src := Source{SessionID: "raw-4", TranscriptPath: "agentsview:codex:raw-4", Reading: &rd,
		Name: "agentsview", Harness: "codex", Unlinked: "harness_not_linked", MTime: base}
	out := process(t, db, src, opts(t.TempDir(), now))
	if out.Kind != outcomeSkips || out.Reason != "transcript has no lines" {
		t.Errorf("outcome %+v, want skipped: transcript has no lines", out)
	}
	if n := count(t, db, `SELECT count(*) FROM sessions`); n != 0 {
		t.Errorf("%d sessions, want none", n)
	}
}

// A Source without Name and Harness is a Claude transcript: the existing tests keep their Sources.
func TestProcessClaudeUnchanged(t *testing.T) {
	db := openDB(t)
	now := base.Add(5 * time.Hour)
	out := process(t, db, source("c1", now.Add(-10*time.Minute), sessionBranchLines()...), opts(t.TempDir(), now))
	var source, harness, srcID string
	if err := db.QueryRow(`SELECT source, harness, source_id FROM sessions WHERE id = ?`, out.SessionID).
		Scan(&source, &harness, &srcID); err != nil {
		t.Fatal(err)
	}
	if got := []string{source, harness, srcID}; !slices.Equal(got, []string{"transcript", "claude-code", "transcript:c1"}) {
		t.Errorf("session row %v", got)
	}
	if n := count(t, db, `SELECT count(*) FROM trajectories WHERE issue = 7`); n != 1 {
		t.Errorf("%d trajectories of issue 7, want the Claude session linked", n)
	}
	if n := count(t, db, `SELECT count(*) FROM setups WHERE session_id = ? AND source = 'transcript'
		AND source_id = 'transcript:c1' AND harness = 'claude-code'`, out.SessionID); n != 1 {
		t.Errorf("%d setups rows, want 1 with source transcript and harness claude-code", n)
	}
	// The fixed transcript: m1 is a known model (50 output tokens), m2 an unpriced one (30).
	rows, err := db.Query(`SELECT source || '|' || source_id || '|' || input_tokens || '|' || output_tokens || '|' ||
		cache_read_tokens || '|' || cache_write_tokens || '|' || (cost IS NOT NULL) FROM usage
		WHERE session_id = ? ORDER BY source_id`, out.SessionID)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var got []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		got = append(got, s)
	}
	want := []string{
		"transcript|transcript:c1:" + known + "|10|50|100|20|1",
		"transcript|transcript:c1:mystery-model|10|30|100|20|0",
	}
	if !slices.Equal(got, want) {
		t.Errorf("usage rows %v, want %v", got, want)
	}
}

// trajectoryFacts is what a trajectory shows of its sessions: the harnesses of its linked
// sessions and their usage rows with cost.
func trajectoryFacts(t *testing.T, db *sql.DB) (harnesses, usage string) {
	t.Helper()
	q := func(query string) string {
		rows, err := db.Query(query)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = rows.Close() }()
		var out []string
		for rows.Next() {
			var s string
			if err := rows.Scan(&s); err != nil {
				t.Fatal(err)
			}
			out = append(out, s)
		}
		return strings.Join(out, ",")
	}
	harnesses = q(`SELECT DISTINCT harness FROM sessions WHERE trajectory_id IS NOT NULL ORDER BY 1`)
	usage = q(`SELECT u.source_id || ':' || u.output_tokens || ':' || ifnull(u.cost, 'nil') FROM usage u
		JOIN sessions s ON s.id = u.session_id WHERE s.trajectory_id IS NOT NULL ORDER BY 1`)
	return harnesses, usage
}

// A Codex session on the branch of a trajectory with a Claude Code lane leaves the trajectory
// as it was: same harness (not mixed), same usage and cost; the Codex session stays unlinked.
func TestProcessAgentsviewSameBranchKeepsTrajectory(t *testing.T) {
	db := openDB(t)
	dir := t.TempDir()
	now := base.Add(5 * time.Hour)
	o := opts(dir, now)
	process(t, db, source("c1", now.Add(-10*time.Minute), sessionBranchLines()...), o)
	wantH, wantU := trajectoryFacts(t, db)
	if wantH != "claude-code" || wantU == "" {
		t.Fatalf("before: harnesses %q usage %q, want a Claude trajectory with usage", wantH, wantU)
	}
	if n := count(t, db, `SELECT count(*) FROM trajectories`); n != 1 {
		t.Fatalf("%d trajectories, want 1", n)
	}

	out := process(t, db, avSource("raw-5", "issue-7-x", now.Add(-10*time.Minute), rdMsg{1, 50}), o)
	if out.Kind != outcomeSess {
		t.Fatalf("Codex session on the issue branch: outcome %+v", out)
	}
	gotH, gotU := trajectoryFacts(t, db)
	if gotH != wantH || gotU != wantU {
		t.Errorf("trajectory changed: harnesses %q usage %q, want %q and %q", gotH, gotU, wantH, wantU)
	}
	if n := count(t, db, `SELECT count(*) FROM sessions WHERE harness = 'codex' AND trajectory_id IS NULL
		AND unlinked_reason = 'harness_not_linked'`); n != 1 {
		t.Errorf("%d unlinked Codex sessions, want 1", n)
	}
	if n := count(t, db, `SELECT count(*) FROM trajectories`); n != 1 {
		t.Errorf("%d trajectories, want still 1", n)
	}
}
