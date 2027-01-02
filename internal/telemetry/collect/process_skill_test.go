package collect

import (
	"database/sql"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/telemetry/transcript"
)

// load is a user line that loads skill name at minute min.
func load(min int, name string) tline {
	return tline{min: min, branch: "main", meta: true, extra: fmt.Sprintf(
		`[{"type":"text","text":"Base directory for this skill: /x/skills/%s\nbody"}]`, name)}
}

// answer is an assistant line at minute min with out output tokens.
func answer(min int, id, model string, out int) tline {
	return tline{min: min, branch: "main", id: id, model: model, out: out}
}

// twoSkills is a session with rest, skill-a and skill-b messages over a priced and an unknown model.
func twoSkills(sid string) Source {
	return source(sid, base.Add(4*time.Hour),
		answer(0, "m0", known, 1),
		load(1, "skill-a"),
		answer(2, "m1", known, 2),
		answer(3, "m2", "mystery-model", 3),
		load(4, "skill-b"),
		answer(5, "m3", known, 4))
}

// rowsOf lists "skill model output_tokens" of the skill_usage rows, ordered.
func rowsOf(t *testing.T, db *sql.DB) []string {
	t.Helper()
	rows, err := db.Query(`SELECT skill || ' ' || model || ' ' || output_tokens FROM skill_usage ORDER BY 1`)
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
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

type modelSum struct {
	in, out, read, write int64
	cost                 float64
	priced               int
}

// sumsOf is the sum per model of a usage table; priced says whether any row has a cost.
func sumsOf(t *testing.T, db *sql.DB, table string) map[string]modelSum {
	t.Helper()
	rows, err := db.Query(`SELECT model, sum(input_tokens), sum(output_tokens), sum(cache_read_tokens),
		sum(cache_write_tokens), total(cost), count(cost) > 0 FROM ` + table + ` GROUP BY model`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	out := map[string]modelSum{}
	for rows.Next() {
		var model string
		var s modelSum
		if err := rows.Scan(&model, &s.in, &s.out, &s.read, &s.write, &s.cost, &s.priced); err != nil {
			t.Fatal(err)
		}
		s.cost = math.Round(s.cost*1e12) / 1e12
		out[model] = s
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func wantSameSums(t *testing.T, db *sql.DB) {
	t.Helper()
	got, want := sumsOf(t, db, "skill_usage"), sumsOf(t, db, "usage")
	if len(want) == 0 || fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("skill_usage sums = %v, want those of usage %v", got, want)
	}
}

// Red when the rest or a skill is dropped or counted twice, or when a cost differs from usage.
func TestCollectWritesSkillUsageSumEqualsSession(t *testing.T) {
	db := openDB(t)
	process(t, db, twoSkills("s1"), otelOpts(t))
	want := []string{" " + known + " 1", "skill-a " + known + " 2", "skill-a mystery-model 3", "skill-b " + known + " 4"}
	if got := rowsOf(t, db); !equalStrings(got, want...) {
		t.Errorf("rows = %q, want %q", got, want)
	}
	wantSameSums(t, db)
	if n := count(t, db, `SELECT count(*) FROM skill_usage WHERE source_id = ?`,
		"transcript:s1:"+known+":skill:skill-a"); n != 1 {
		t.Errorf("%d rows with the expected source id, want 1", n)
	}
}

func TestCollectSkillUsageOfRuns(t *testing.T) {
	db := openDB(t)
	takeRun(t, db, 7, "s1", "k1", 0, 3)
	takeRun(t, db, 8, "s1", "k2", 4, 60)
	process(t, db, twoSkills("s1"), otelOpts(t))
	if n := count(t, db, `SELECT count(DISTINCT run_id) FROM skill_usage`); n != 2 {
		t.Errorf("%d runs with skill usage, want 2", n)
	}
	wantSameSums(t, db)
}

// The two cases of the acceptance criteria: a skill that starts another takes nothing after the
// start, and a subagent counts for the skill it was started in.
func TestCollectSkillOverlapAndSubagent(t *testing.T) {
	sub := strings.Join([]string{
		`{"type":"user","isSidechain":true,"sessionId":"s1","timestamp":"2026-11-24T10:02:00Z","message":{"content":"task"}}`,
		`{"type":"assistant","isSidechain":true,"sessionId":"s1","timestamp":"2026-11-24T10:05:00Z","message":{"id":"sa1","model":"` +
			known + `","content":[{"type":"text","text":"x"}],"usage":{"input_tokens":1,"output_tokens":7}}}`,
	}, "\n") + "\n"
	src := source("s1", base.Add(4*time.Hour),
		load(1, "skill-a"),
		answer(2, "m1", known, 2),
		load(3, "skill-b"),
		answer(4, "m2", known, 4))
	src.Files = append(src.Files, transcript.File{Name: "s1/subagents/agent-x.jsonl", R: strings.NewReader(sub)})
	db := openDB(t)
	process(t, db, src, otelOpts(t))
	want := []string{"skill-a " + known + " 9", "skill-b " + known + " 4"}
	if got := rowsOf(t, db); !equalStrings(got, want...) {
		t.Errorf("rows = %q, want %q", got, want)
	}
	wantSameSums(t, db)
}

func TestCollectSkillUsagePrunes(t *testing.T) {
	db := openDB(t)
	opt := otelOpts(t)
	process(t, db, twoSkills("s1"), opt)
	process(t, db, source("s1", base.Add(4*time.Hour), load(1, "skill-a"), answer(2, "m1", known, 2)), opt)
	if got, want := rowsOf(t, db), []string{"skill-a " + known + " 2"}; !equalStrings(got, want...) {
		t.Errorf("rows = %q, want %q", got, want)
	}
}

// An OTel-owned owner still gets its skill usage from the transcript, in either order, and the
// usage rows stay those of OTel.
func TestCollectSkillUsageNotForOtelOwned(t *testing.T) {
	otel := func() Source { return otelSess(otelSID, "claude-code", otelModel, 0) }
	trans := func() Source { return transcriptS("main") }
	for name, passes := range map[string][]func() Source{
		"otel_first":       {otel, trans},
		"transcript_first": {trans, otel},
	} {
		t.Run(name, func(t *testing.T) {
			db := openDB(t)
			opt := otelOpts(t)
			for _, p := range passes {
				process(t, db, p(), opt)
			}
			want := []string{"superpowers:subagent-driven-development " + known + " 50"}
			if got := rowsOf(t, db); !equalStrings(got, want...) {
				t.Errorf("rows = %q, want %q", got, want)
			}
			if got, want := usageOf(t, db, otelSID), []string{"otel " + otelModel + " reported"}; !equalStrings(got, want...) {
				t.Errorf("usage = %v, want %v", got, want)
			}
		})
	}
}

// agentsview cannot mark skills: it writes no skill usage and leaves that of the transcript alone.
func TestCollectSkillUsageOnlyFromTranscript(t *testing.T) {
	av := func() Source {
		src := avSource("s1", "main", base.Add(4*time.Hour), rdMsg{1, 500})
		src.Harness, src.Reading.Harness = defaultHarness, defaultHarness
		return src
	}
	db := openDB(t)
	opt := otelOpts(t)
	process(t, db, av(), opt)
	if got := rowsOf(t, db); len(got) != 0 {
		t.Errorf("agentsview rows = %q, want none", got)
	}
	process(t, db, twoSkills("s1"), opt)
	before := rowsOf(t, db)
	process(t, db, av(), opt)
	if got := rowsOf(t, db); len(before) != 4 || !equalStrings(got, before...) {
		t.Errorf("rows = %q, want the transcript rows %q", got, before)
	}
}

// skillRows lists every column of the skill_usage rows that a second pass could change.
func skillRows(t *testing.T, db *sql.DB) []string {
	t.Helper()
	rows, err := db.Query(`SELECT id || ' ' || source_id || ' ' || recorded_at || ' ' || skill || ' ' || model || ' ' ||
		input_tokens || ' ' || output_tokens || ' ' || cache_read_tokens || ' ' || cache_write_tokens || ' ' ||
		ifnull(cost, '-') || ' ' || ifnull(cost_kind, '-') FROM skill_usage ORDER BY id`)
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
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// Red when a second pass over the same transcript adds, drops or changes a skill_usage row.
func TestCollectSkillUsageSecondPassUnchanged(t *testing.T) {
	db := openDB(t)
	opt := otelOpts(t)
	process(t, db, twoSkills("s1"), opt)
	before := skillRows(t, db)
	process(t, db, twoSkills("s1"), opt)
	if got := skillRows(t, db); len(before) != 4 || !equalStrings(got, before...) {
		t.Errorf("rows = %q, want %q", got, before)
	}
}
