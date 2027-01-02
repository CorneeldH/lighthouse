package coconut_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/coconut"
	"github.com/CorneeldH/lighthouse/internal/levelreport"
	"github.com/CorneeldH/lighthouse/internal/levels"
	"github.com/CorneeldH/lighthouse/internal/store"
)

func usd(v float64) *float64 { return &v }

// skillLevel has the skills start-issue and fix-pr on and write-pr off.
func skillLevel() levelreport.LevelReport {
	return level(40, nil,
		levelreport.Component{Name: startPartName, Stand: levels.StandOn},
		levelreport.Component{Name: "skill:fix-pr", Stand: levels.StandOn},
		levelreport.Component{Name: "skill:write-pr", Stand: levels.StandOff})
}

// The start-issue skill as the transcripts and as the report name it.
const (
	startSkill    = "lighthouse-start-issue"
	startPartName = "skill:start-issue"
)

// Class: report assembly. At risk: a measured skill staying unmeasured, or rows without a
// component row (superpowers, off skills, the rest) being lost.
func TestAssessSkillCostMeasured(t *testing.T) {
	in := coconut.Inputs{Level: skillLevel(), SkillCost: map[string]coconut.SkillCost{
		startSkill:               {Tokens: 100, Cost: usd(1), CostKind: "reported"},
		"lighthouse-write-pr":    {Tokens: 5, Cost: usd(1), CostKind: "reported"},
		"superpowers:brainstorm": {Tokens: 7, Cost: usd(2), CostKind: "estimate"},
		"":                       {Tokens: 11},
	}}
	rep := coconut.Assess(in, time.Time{}, now)
	p := part(t, rep, startPartName)
	if p.Cost.Unmeasured != "" {
		t.Errorf("start-issue cost %+v, want measured", p.Cost)
	}
	wantSkillCost(t, "start-issue", p.SkillCost, 100, usd(1), "reported")
	q := part(t, rep, "skill:fix-pr")
	if got := unmeasured(t, q.Cost); got != "no usage of this skill recorded in the period" || q.SkillCost != nil {
		t.Errorf("fix-pr without rows: %q %+v", got, q.SkillCost)
	}
	wantSkillCost(t, "other skills", rep.OtherSkills, 12, usd(3), "estimate")
	wantSkillCost(t, "no skill", rep.NoSkill, 11, nil, "")
	if !strings.Contains(rep.SkillCostLimit, "not apportioned") {
		t.Errorf("limit %q", rep.SkillCostLimit)
	}
}

func wantSkillCost(t *testing.T, what string, got *coconut.SkillCostMeasure, tokens int64, cost *float64, kind string) {
	t.Helper()
	want := coconut.SkillCostMeasure{Tokens: tokens, CostUSD: cost, CostKind: kind}
	if cost == nil {
		want.Unmeasured = "no price for a part of these tokens"
	}
	if !reflect.DeepEqual(got, &want) {
		b, _ := json.Marshal(got)
		t.Errorf("%s: %s, want %d tokens, cost %v %q", what, b, tokens, cost != nil, kind)
	}
}

// Class: report assembly. At risk: sessions without a split reading as zero.
func TestAssessSkillCostGapsReported(t *testing.T) {
	in := coconut.Inputs{Level: skillLevel(), SkillCostGaps: 3, SkillCostGapReason: "no split per skill recorded"}
	rep := coconut.Assess(in, time.Time{}, now)
	if rep.SkillCostGaps.Sessions != 3 || rep.SkillCostGaps.Reason != "no split per skill recorded" {
		t.Errorf("gaps %+v", rep.SkillCostGaps)
	}
	if rep.NoSkill != nil || rep.OtherSkills != nil {
		t.Errorf("totals %+v %+v, want none", rep.OtherSkills, rep.NoSkill)
	}
	b, err := json.Marshal(rep)
	if err != nil {
		t.Fatal(err)
	}
	if want := `"skill_cost_gaps":{"sessions":3,"reason":"no split per skill recorded"}`; !strings.Contains(string(b), want) {
		t.Errorf("no %s in %s", want, b)
	}
}

const slugTOML = "[forge]\nkind = \"github\"\nrepo = \"Acme/widgets\"\n"

// skillRepo is an installed repo whose [forge] repo is Acme/widgets.
func skillRepo(t *testing.T) string {
	t.Helper()
	base := machine(t)
	root := installedRepo(t, filepath.Join(base, "repo"))
	if err := os.WriteFile(filepath.Join(root, "lighthouse.toml"), []byte(slugTOML), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func buildSkillReport(t *testing.T, root string) coconut.Report {
	t.Helper()
	rep, err := coconut.Build(root, coconut.Options{TranscriptDir: filepath.Join(t.TempDir(), "absent")}, now)
	if err != nil {
		t.Fatal(err)
	}
	return rep
}

// Class: error path. At risk: a missing database failing the audit or reading as zero.
func TestAssessSkillCostNoDB(t *testing.T) {
	rep := buildSkillReport(t, skillRepo(t))
	p := part(t, rep, skillComp)
	if got := unmeasured(t, p.Cost); !strings.Contains(got, "no database") || p.SkillCost != nil {
		t.Errorf("reason %q skill_cost %+v", got, p.SkillCost)
	}
	if rep.SkillCostGaps.Sessions != 0 || !strings.Contains(rep.SkillCostGaps.Reason, "no database") {
		t.Errorf("gaps %+v", rep.SkillCostGaps)
	}
}

// seed runs the statements on the migrated database of the test state directory.
func seed(t *testing.T, statements ...string) {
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
	for _, q := range statements {
		if _, err := s.DB.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
}

// Class: database read. At risk: the query keyed on the origin form instead of the slug, runs
// left out, other repos or older sessions counted, mixed cost kinds reported as reported, an
// unpriced row hidden in a sum, and usage without a split not counted as a gap.
func TestBuildSkillCostFromDatabase(t *testing.T) {
	root := skillRepo(t)
	session := func(id, repo, started string) string {
		return `INSERT INTO sessions (id, source, source_id, recorded_at, repo, harness, session_key, transcript_path,
			unlinked_reason, started_at) VALUES (` + id + `, 't', 's` + id + `', '` + started + `', '` + repo +
			`', 'claude-code', 'k` + id + `', '/t', 'no_issue_branch', '` + started + `')`
	}
	skill := func(id, runID, sessionID, name, cost, kind string) string {
		return `INSERT INTO skill_usage (source, source_id, recorded_at, run_id, session_id, model, skill,
			input_tokens, output_tokens, cache_read_tokens, cache_write_tokens, cost, cost_kind)
			VALUES ('t', 'u` + id + `', '2026-12-01T00:00:00Z', ` + runID + `, ` + sessionID + `, 'm', '` + name +
			`', 1, 2, 3, 4, ` + cost + `, ` + kind + `)`
	}
	usage := func(id, sessionID string) string {
		return `INSERT INTO usage (source, source_id, recorded_at, session_id, model)
			VALUES ('t', 'g` + id + `', '2026-12-01T00:00:00Z', ` + sessionID + `, 'm')`
	}
	seed(t,
		session("1", "acme/widgets", "2026-12-01T00:00:00Z"),
		session("2", "Other/repo", "2026-12-01T00:00:00Z"),
		session("3", "Acme/widgets", "2026-10-01T00:00:00Z"), // before the install
		session("4", "Acme/widgets", "2026-12-02T00:00:00Z"), // usage, no split
		session("5", "Acme/widgets", "2026-12-02T00:00:00Z"),
		`INSERT INTO runs (id, repo, issue, session_id, mode, trigger, trigger_key, attempt, started_at)
			VALUES (1, 'Acme/widgets', 7, 'x', 'start', 'handoff', 'h', 1, '2026-12-01T00:00:00Z')`,
		skill("1", "NULL", "1", startSkill, "0.5", "'reported'"),
		skill("2", "1", "NULL", startSkill, "0.25", "'estimate'"),
		skill("3", "NULL", "2", startSkill, "9", "'reported'"),
		skill("4", "NULL", "3", startSkill, "9", "'reported'"),
		skill("5", "NULL", "1", "", "0.5", "'reported'"),
		skill("6", "NULL", "5", "", "NULL", "NULL"),
		usage("1", "1"), usage("4", "4"),
	)
	rep := buildSkillReport(t, root)
	wantSkillCost(t, "start-issue", part(t, rep, skillComp).SkillCost, 20, usd(0.75), "estimate")
	wantSkillCost(t, "no skill", rep.NoSkill, 20, nil, "")
	if want := (coconut.SkillCostGaps{Sessions: 1, Reason: "no split per skill recorded"}); rep.SkillCostGaps != want {
		t.Errorf("gaps %+v, want %+v", rep.SkillCostGaps, want)
	}
}

// Class: report assembly. At risk: a total or part without a price giving no reason.
func TestAssessSkillCostUnpricedHasReason(t *testing.T) {
	in := coconut.Inputs{Level: skillLevel(), SkillCost: map[string]coconut.SkillCost{
		startSkill:      {Tokens: 1},
		"superpowers:a": {Tokens: 2, Cost: usd(1), CostKind: "reported"},
		"superpowers:b": {Tokens: 3},
	}}
	rep := coconut.Assess(in, time.Time{}, now)
	wantSkillCost(t, "start-issue", part(t, rep, startPartName).SkillCost, 1, nil, "")
	wantSkillCost(t, "other skills", rep.OtherSkills, 5, nil, "")
}

// Class: report assembly. At risk: a skill with recorded tokens proposed to be switched off,
// because the transcripts that loaded it are gone from this machine.
func TestAssessSkillCostKeepsUsedSkill(t *testing.T) {
	in := coconut.Inputs{Level: skillLevel(), SkillLoads: map[string]int{}}
	before := part(t, coconut.Assess(in, time.Time{}, now), startPartName)
	if !strings.HasPrefix(before.Proposal, "candidate_off") {
		t.Fatalf("proposal without usage %q, want candidate_off", before.Proposal)
	}
	in.SkillCost = map[string]coconut.SkillCost{startSkill: {Tokens: 100}}
	if got := part(t, coconut.Assess(in, time.Time{}, now), startPartName).Proposal; got != "" {
		t.Errorf("proposal with recorded tokens %q, want none", got)
	}
}
