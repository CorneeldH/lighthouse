package collect

import (
	"context"
	"database/sql"
	"fmt"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/telemetry"
	"github.com/CorneeldH/lighthouse/internal/telemetry/reading"
	"github.com/CorneeldH/lighthouse/internal/telemetry/report"
)

const (
	otelSID   = "sess-claude-1"
	otelModel = known + "-2026"
)

// otelSess is the reading an OTel pass hands over for session sid: a user entry, then one
// assistant message of model with a reported cost. issue is the lighthouse.issue attribute, 0
// for none; the harness is claude-code unless harness says otherwise.
func otelSess(sid, harness, model string, issue int) Source {
	cost := 0.25
	rd := reading.Reading{Harness: harness}
	rd.Entries = []reading.Entry{
		{At: base.Add(time.Minute), Type: "user", Issue: issue},
		{At: base.Add(2 * time.Minute), Type: "assistant", Version: "2.1.0"},
	}
	rd.Messages = []reading.Message{{At: base.Add(2 * time.Minute), Model: model, Cost: &cost,
		Tokens: telemetry.Tokens{Input: 7, Output: 70}}}
	rd.Started, rd.Ended = base.Add(time.Minute), base.Add(2*time.Minute)
	src := Source{
		SessionID: sid, TranscriptPath: "otel:" + sid, Reading: &rd, Name: "otel", Harness: harness,
		KeepLink: true, MTime: base.Add(4 * time.Hour), Recorded: base.Add(4 * time.Hour),
	}
	if issue == 0 {
		src.Unlinked = "no_issue_number"
	}
	return src
}

// transcriptS is a transcript session otelSID with a skill load and one known-model message.
func transcriptS(branch string) Source {
	skill := `[{"type":"text","text":"Base directory for this skill: /home/u/.claude/plugins/cache/x/superpowers/5.1.0/skills/subagent-driven-development\nbody\nARGUMENTS: 7"}]`
	return source(otelSID, base.Add(4*time.Hour),
		tline{min: 0, branch: branch},
		tline{min: 0, branch: branch, extra: skill, meta: true},
		tline{min: 1, branch: branch, id: "m1", model: known, out: 50})
}

func otelOpts(t *testing.T) Options { return opts(t.TempDir(), base.Add(5*time.Hour)) }

// usageOf lists "source model cost_kind" of the usage rows of the session, ordered.
func usageOf(t *testing.T, db *sql.DB, sid string) []string {
	t.Helper()
	rows, err := db.Query(`SELECT u.source || ' ' || u.model || ' ' || ifnull(u.cost_kind, '-') FROM usage u
		JOIN sessions s ON s.id = u.session_id WHERE s.session_key = ? ORDER BY u.id`, sid)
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
	return out
}

// setupOf is "source skills_hash" of the one setup of the session.
func setupOf(t *testing.T, db *sql.DB, sid string) string {
	t.Helper()
	var s string
	if err := db.QueryRow(`SELECT st.source || ' ' || ifnull(st.skills_hash, '-') FROM setups st
		JOIN sessions s ON s.id = st.session_id WHERE s.session_key = ?`, sid).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

func addSwitch(t *testing.T, db *sql.DB) {
	t.Helper()
	if _, err := db.Exec(`INSERT INTO setup_switches (setup_id, at, field, from_value, to_value)
		SELECT id, '2026-11-24T10:01:00Z', 'model', 'a', 'b' FROM setups`); err != nil {
		t.Fatal(err)
	}
}

func equalStrings(got []string, want ...string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

func TestOtelOverridesTranscript(t *testing.T) {
	db := openDB(t)
	opt := otelOpts(t)
	process(t, db, transcriptS("main"), opt)
	addSwitch(t, db)
	setupBefore := setupOf(t, db, otelSID)
	process(t, db, otelSess(otelSID, "claude-code", otelModel, 0), opt)
	if got, want := usageOf(t, db, otelSID), []string{"otel " + otelModel + " reported"}; !equalStrings(got, want...) {
		t.Errorf("usage = %v, want %v", got, want)
	}
	if got := setupOf(t, db, otelSID); got != setupBefore || got == "transcript -" {
		t.Errorf("setup = %q, want unchanged %q with skills", got, setupBefore)
	}
	if n := count(t, db, `SELECT count(*) FROM setup_switches`); n != 1 {
		t.Errorf("%d setup switches, want 1", n)
	}
}

func TestTranscriptDoesNotOverrideOtel(t *testing.T) {
	db := openDB(t)
	opt := otelOpts(t)
	process(t, db, otelSess(otelSID, "claude-code", otelModel, 0), opt)
	process(t, db, transcriptS("main"), opt)
	if got, want := usageOf(t, db, otelSID), []string{"otel " + otelModel + " reported"}; !equalStrings(got, want...) {
		t.Errorf("usage = %v, want %v", got, want)
	}
	if got := setupOf(t, db, otelSID); got[:4] != "otel" {
		t.Errorf("setup = %q, want the one of otel kept", got)
	}
}

func TestTranscriptSetupFillsWhenOtelHasNone(t *testing.T) {
	db := openDB(t)
	opt := otelOpts(t)
	process(t, db, otelSess(otelSID, "claude-code", otelModel, 0), opt)
	if _, err := db.Exec(`DELETE FROM setups`); err != nil {
		t.Fatal(err)
	}
	process(t, db, transcriptS("main"), opt)
	if got := setupOf(t, db, otelSID); got[:10] != "transcript" || got == "transcript -" {
		t.Errorf("setup = %q, want one from the transcript with skills", got)
	}
	if got, want := usageOf(t, db, otelSID), []string{"otel " + otelModel + " reported"}; !equalStrings(got, want...) {
		t.Errorf("usage = %v, want %v", got, want)
	}
}

func TestOtelChainPartStored(t *testing.T) {
	db := openDB(t)
	src := otelSess(otelSID, "claude-code", otelModel, 7)
	src.ChainPart = "plan_review"
	process(t, db, src, otelOpts(t))
	var part string
	if err := db.QueryRow(`SELECT chain_part FROM sessions WHERE session_key = ?`, otelSID).Scan(&part); err != nil || part != "plan_review" {
		t.Errorf("chain_part = %q, %v; want plan_review", part, err)
	}
}

func TestAgentsviewAfterOtelKeepsLink(t *testing.T) {
	db := openDB(t)
	opt := otelOpts(t)
	process(t, db, otelSess("raw-1", "codex", otelModel, 7), opt)
	process(t, db, avSource("raw-1", "main", base.Add(4*time.Hour), rdMsg{1, 50}), opt)
	if n := count(t, db, `SELECT count(*) FROM sessions WHERE session_key = 'raw-1' AND trajectory_id IS NOT NULL`); n != 1 {
		t.Errorf("%d linked sessions, want the link kept", n)
	}
	if got, want := usageOf(t, db, "raw-1"), []string{"otel " + otelModel + " reported"}; !equalStrings(got, want...) {
		t.Errorf("usage = %v, want only otel", got)
	}
}

func TestOtelWithoutAttributesKeepsLink(t *testing.T) {
	db := openDB(t)
	opt := otelOpts(t)
	process(t, db, transcriptS("issue-5-x"), opt)
	process(t, db, otelSess(otelSID, "claude-code", otelModel, 0), opt)
	if n := count(t, db, `SELECT count(*) FROM sessions s JOIN trajectories t ON t.id = s.trajectory_id
		WHERE s.session_key = ? AND t.issue = 5`, otelSID); n != 1 {
		t.Errorf("%d sessions linked to issue 5, want the transcript link kept", n)
	}
}

func TestOtelIssueAttributeLinks(t *testing.T) {
	db := openDB(t)
	opt := otelOpts(t)
	process(t, db, otelSess("new-1", "claude-code", otelModel, 7), opt)
	process(t, db, transcriptS("main"), opt)
	process(t, db, otelSess(otelSID, "claude-code", otelModel, 7), opt)
	for _, sid := range []string{"new-1", otelSID} {
		var basis, branch string
		err := db.QueryRow(`SELECT s.link_basis, s.branch FROM sessions s JOIN trajectories t ON t.id = s.trajectory_id
			WHERE s.session_key = ? AND t.issue = 7`, sid).Scan(&basis, &branch)
		if err != nil || basis != "transcript" || branch != "" {
			t.Errorf("session %s: basis %q branch %q err %v; want transcript without branch on issue 7", sid, basis, branch, err)
		}
	}
}

func TestOtelRunSession(t *testing.T) {
	db := openDB(t)
	takeRun(t, db, 7, otelSID, "k1", 0, 60)
	out := process(t, db, otelSess(otelSID, "claude-code", otelModel, 7), otelOpts(t))
	if out.Kind != outcomeRun {
		t.Fatalf("outcome %+v, want a run", out)
	}
	if n := count(t, db, `SELECT count(*) FROM usage WHERE run_id IS NOT NULL AND source = 'otel' AND cost_kind = 'reported'`); n != 1 {
		t.Errorf("%d otel usage rows on the run, want 1", n)
	}
}

// windowedSess is otelSess with one message per minute in mins instead of its own one.
func windowedSess(issue int, mins ...int) Source {
	src := otelSess(otelSID, "claude-code", otelModel, issue)
	msgs := make([]reading.Message, len(mins))
	for i, m := range mins {
		msgs[i] = reading.Message{At: base.Add(time.Duration(m) * time.Minute), Model: otelModel}
	}
	src.Reading.Messages = msgs
	return src
}

// storedWindows writes ws as the window file of otelSID in dir and reads them back.
func storedWindows(t *testing.T, dir string, ws ...Window) []Window {
	t.Helper()
	for _, w := range ws {
		if err := AppendWindow(dir, otelSID, w); err != nil {
			t.Fatal(err)
		}
	}
	got, err := ReadWindows(dir, otelSID)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// partsOf lists the chain part of every message of the source.
func partsOf(src Source) []string {
	out := make([]string, len(src.Reading.Messages))
	for i, m := range src.Reading.Messages {
		out[i] = m.ChainPart
	}
	return out
}

func TestInteractiveSessionSplitsEventsByWindow(t *testing.T) {
	dir := t.TempDir()
	ws := storedWindows(t, dir,
		Window{At: base, Event: WindowSessionStart, Branch: "issue-7-x"},
		Window{At: base.Add(10 * time.Minute), Event: WindowSkill, Skill: "lighthouse-review-spec"},
		Window{At: base.Add(20 * time.Minute), Event: WindowSkill, Skill: "superpowers:brainstorming"},
		Window{At: base.Add(30 * time.Minute), Event: WindowSkill, Skill: "executing-plans"})
	src := windowedSess(7, 5, 12, 25, 31, 40)
	AssignChainParts(src.Reading, ws, "")
	if got := partsOf(src); !equalStrings(got, "", "spec_review", "spec_review", "lane", "lane") {
		t.Errorf("chain parts = %v, want [ spec_review spec_review lane lane]", got)
	}
}

func TestSessionWithoutWindowsKeepsEmptyChainPart(t *testing.T) {
	src := windowedSess(7, 5, 12)
	AssignChainParts(src.Reading, storedWindows(t, t.TempDir()), "")
	if got := partsOf(src); !equalStrings(got, "", "") {
		t.Errorf("chain parts = %v, want both empty", got)
	}
}

func TestAttributeChainPartWinsOverWindow(t *testing.T) {
	ws := storedWindows(t, t.TempDir(),
		Window{At: base, Event: WindowSkill, Skill: "lighthouse-review-spec"})
	src := windowedSess(7, 5, 12)
	src.Reading.Messages[1].ChainPart = "lane"
	AssignChainParts(src.Reading, ws, "plan_review")
	if got := partsOf(src); !equalStrings(got, "plan_review", "lane") {
		t.Errorf("chain parts = %v, want [plan_review lane]: the attribute, and a set part kept", got)
	}
}

func TestSessionWithoutChainSkillLinksByWindowBranch(t *testing.T) {
	db := openDB(t)
	opt := otelOpts(t)
	ws := storedWindows(t, opt.StateDir,
		Window{At: base, Event: WindowSessionStart, Branch: "issue-9-x"},
		Window{At: base.Add(time.Minute), Event: WindowSkill, Skill: "superpowers:brainstorming"})
	src := windowedSess(0, 2)
	AssignChainParts(src.Reading, ws, "")
	if LinkByFirstWindow(src.Reading, ws, opt.DefaultBranch) {
		src.Unlinked = ""
	}
	process(t, db, src, opt)
	var part, basis string
	err := db.QueryRow(`SELECT ifnull(s.chain_part, ''), s.link_basis FROM sessions s JOIN trajectories t ON t.id = s.trajectory_id
		WHERE s.session_key = ? AND t.issue = 9`, otelSID).Scan(&part, &basis)
	if err != nil || part != "" || basis != "branch" {
		t.Errorf("session on issue 9: chain_part %q basis %q err %v; want empty part, linked by branch", part, basis, err)
	}
	if got := partsOf(src); !equalStrings(got, "") {
		t.Errorf("chain parts = %v, want empty", got)
	}
}

func TestDefaultBranchWindowDoesNotLink(t *testing.T) {
	ws := []Window{{At: base, Event: WindowSessionStart, Branch: "main"}}
	src := windowedSess(0, 2)
	if LinkByFirstWindow(src.Reading, ws, "main") {
		t.Error("the default branch linked the session")
	}
	for _, e := range src.Reading.Entries {
		if e.Branch != "" {
			t.Errorf("entry got branch %q, want none", e.Branch)
		}
	}
}

// partsUsage lists "chain_part input_tokens" of the usage rows of otelSID, by part.
func partsUsage(t *testing.T, db *sql.DB) []string {
	t.Helper()
	rows, err := db.Query(`SELECT u.chain_part || ' ' || u.input_tokens FROM usage u
		JOIN sessions s ON s.id = u.session_id WHERE s.session_key = ? ORDER BY u.chain_part`, otelSID)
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
	return out
}

// partedSess is windowedSess with one input token per message and the given part per message.
func partedSess(parts ...string) Source {
	mins := make([]int, len(parts))
	for i := range parts {
		mins[i] = i + 1
	}
	src := windowedSess(7, mins...)
	for i, p := range parts {
		src.Reading.Messages[i].ChainPart, src.Reading.Messages[i].Tokens.Input = p, 1
	}
	return src
}

func TestUsageRowPerChainPart(t *testing.T) {
	db := openDB(t)
	process(t, db, partedSess("", "spec_review", "spec_review", "lane"), otelOpts(t))
	if got := partsUsage(t, db); !equalStrings(got, " 1", "lane 1", "spec_review 2") {
		t.Errorf("usage per part = %v, want [ 1, lane 1, spec_review 2]", got)
	}
}

// TestUsageOfAPartThatMovedIsPruned proves that a later pass whose window moved every message
// out of the empty part leaves no stale row behind: the tokens count once.
func TestUsageOfAPartThatMovedIsPruned(t *testing.T) {
	db := openDB(t)
	opt := otelOpts(t)
	process(t, db, partedSess("", ""), opt)
	process(t, db, partedSess("spec_review", "spec_review"), opt)
	if got := partsUsage(t, db); !equalStrings(got, "spec_review 2") {
		t.Errorf("usage per part = %v, want [spec_review 2]", got)
	}
}

func TestSessionInBothSourcesCountsOnce(t *testing.T) {
	const onlySID = "sess-transcript-only"
	orders := map[string]func(t *testing.T, db *sql.DB, opt Options){
		"transcript_first": func(t *testing.T, db *sql.DB, opt Options) {
			process(t, db, transcriptS("main"), opt)
			process(t, db, otelSess(otelSID, "claude-code", otelModel, 0), opt)
		},
		"otel_first": func(t *testing.T, db *sql.DB, opt Options) {
			process(t, db, otelSess(otelSID, "claude-code", otelModel, 0), opt)
			process(t, db, transcriptS("main"), opt)
		},
	}
	for name, run := range orders {
		t.Run(name, func(t *testing.T) {
			db := openDB(t)
			opt := otelOpts(t)
			run(t, db, opt)
			if n := count(t, db, `SELECT count(*) FROM sessions WHERE session_key = '`+otelSID+`'`); n != 1 {
				t.Errorf("%d sessions, want 1", n)
			}
			if n := count(t, db, `SELECT count(*) FROM usage u JOIN sessions s ON s.id = u.session_id WHERE s.session_key = '`+otelSID+`'`); n != 1 {
				t.Errorf("%d usage rows, want 1 (one model)", n)
			}
			if got, want := usageOf(t, db, otelSID), []string{"otel " + otelModel + " reported"}; !equalStrings(got, want...) {
				t.Errorf("usage = %v, want %v", got, want)
			}
		})
	}

	t.Run("transcript_only_keeps_origin", func(t *testing.T) {
		db := openDB(t)
		process(t, db, source(onlySID, base.Add(4*time.Hour),
			tline{min: 0, branch: "main"},
			tline{min: 1, branch: "main", id: "m1", model: known, out: 50}), otelOpts(t))
		if got, want := usageOf(t, db, onlySID), []string{"transcript " + known + " estimate"}; !equalStrings(got, want...) {
			t.Errorf("usage = %v, want %v", got, want)
		}
	})
}

func TestSecondRunChangesNothing(t *testing.T) {
	snapshot := func(db *sql.DB) [5]string {
		var sum sql.NullString
		if err := db.QueryRow(`SELECT group_concat(source || model || input_tokens || output_tokens || ifnull(cost,''), '|') FROM (SELECT * FROM usage ORDER BY id)`).Scan(&sum); err != nil {
			t.Fatal(err)
		}
		var rows sql.NullString
		if err := db.QueryRow(`SELECT group_concat(ifnull(started_at,'') || ' ' || ifnull(transcript_path,'') || ' ' || ifnull(source,''), '|') FROM (SELECT * FROM sessions ORDER BY id)`).Scan(&rows); err != nil {
			t.Fatal(err)
		}
		return [5]string{
			fmt.Sprint(count(t, db, `SELECT count(*) FROM sessions`)),
			fmt.Sprint(count(t, db, `SELECT count(*) FROM usage`)),
			fmt.Sprint(count(t, db, `SELECT count(*) FROM setups`)),
			sum.String,
			rows.String,
		}
	}
	db := openDB(t)
	opt := otelOpts(t)
	pass := func() {
		process(t, db, transcriptS("main"), opt)
		process(t, db, otelSess(otelSID, "claude-code", otelModel, 0), opt)
	}
	pass()
	before := snapshot(db)
	pass()
	if after := snapshot(db); after != before {
		t.Errorf("second run changed the database: before %v, after %v", before, after)
	}
}

// lateOtelSess is otelSess with every timestamp 9 minutes later: its first message lies 10
// minutes after the start of transcriptS.
func lateOtelSess() Source {
	src := otelSess(otelSID, "claude-code", otelModel, 0)
	shift := func(at time.Time) time.Time { return at.Add(9 * time.Minute) }
	for i := range src.Reading.Entries {
		src.Reading.Entries[i].At = shift(src.Reading.Entries[i].At)
	}
	for i := range src.Reading.Messages {
		src.Reading.Messages[i].At = shift(src.Reading.Messages[i].At)
	}
	src.Reading.Started, src.Reading.Ended = shift(src.Reading.Started), shift(src.Reading.Ended)
	return src
}

// coverageOf is report.Coverage over every repo of db.
func coverageOf(t *testing.T, db *sql.DB) report.CoverageReport {
	t.Helper()
	ctx := context.Background()
	d, err := report.Load(ctx, db, base.Add(5*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	r, err := report.Coverage(ctx, d, db, "")
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// wantCoverageCounts checks the count of every key of want in r.
func wantCoverageCounts(t *testing.T, r report.CoverageReport, want map[string]int) {
	t.Helper()
	got := map[string]*int{}
	for _, l := range r.Lines {
		got[l.Key] = l.Count
	}
	for key, n := range want {
		if c, ok := got[key]; !ok || c == nil || *c != n {
			t.Errorf("coverage line %s = %v (present %v); want count %d", key, c, ok, n)
		}
	}
}

// Red when a session whose transcript starts 10 minutes before its first OTel event does not show
// in coverage as an OTel session and as an incomplete one, in either order of the two passes.
func TestIncompleteOtelVisibleInCoverage(t *testing.T) {
	transcript := func() Source { return transcriptS("main") }
	orders := map[string][]func() Source{
		"otel_first":       {lateOtelSess, transcript},
		"transcript_first": {transcript, lateOtelSess},
	}
	for name, passes := range orders {
		t.Run(name, func(t *testing.T) {
			db := openDB(t)
			opt := otelOpts(t)
			for _, p := range passes {
				process(t, db, p(), opt)
			}
			if _, err := db.Exec(`INSERT INTO otel_events (source_id, harness, session_key, at, model)
				VALUES ('e1', 'claude-code', ?, ?, ?)`, otelSID, base.Add(10*time.Minute).Format(time.RFC3339), otelModel); err != nil {
				t.Fatal(err)
			}
			wantCoverageCounts(t, coverageOf(t, db), map[string]int{
				"sessions_otel_2026-11": 1, "sessions_otel_incomplete_2026-11": 1, "sessions_fallback_2026-11": 0})
		})
	}
}
