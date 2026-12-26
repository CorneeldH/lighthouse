package triage

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/CorneeldH/lighthouse/internal/fixturesetup"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

func TestSchemaIsValidJSON(t *testing.T) {
	var s struct {
		Required             []string `json:"required"`
		AdditionalProperties bool     `json:"additionalProperties"`
	}
	if err := json.Unmarshal([]byte(Schema), &s); err != nil {
		t.Fatal(err)
	}
	want := []string{"route_line", "gate", "sub", "redundancy", "redundancy_issue",
		"redundancy_evidence", "headless", "headless_reason", "design_questions",
		"estimate_dev", "estimate_agent", "estimate_lead"}
	if !reflect.DeepEqual(s.Required, want) || s.AdditionalProperties {
		t.Errorf("required = %v additional = %v", s.Required, s.AdditionalProperties)
	}
}

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCatalog(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	export := filepath.Join(root, "export")
	writeFile(t, filepath.Join(export, ".claude/skills/lighthouse-a/SKILL.md"),
		"---\nname: lighthouse-a\ndescription: 'It''s a skill — with quote'\n---\nbody\n")
	writeFile(t, filepath.Join(export, ".claude/skills/lighthouse-b/SKILL.md"), "no frontmatter\n")
	// a symlinked SKILL.md that resolves outside the export stays out of the catalog
	outside := filepath.Join(root, "outside.md")
	writeFile(t, outside, "---\nname: x\ndescription: leaked\n---\n")
	if err := os.MkdirAll(filepath.Join(export, ".claude/skills/x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(export, ".claude/skills/x/SKILL.md")); err != nil {
		t.Fatal(err)
	}
	userInstall := filepath.Join(root, "user")
	projInstall := filepath.Join(root, "proj")
	writeFile(t, filepath.Join(userInstall, "skills/stale/SKILL.md"), "---\nname: stale\ndescription: old\n---\n")
	writeFile(t, filepath.Join(projInstall, "skills/brainstorming/SKILL.md"),
		"---\nname: brainstorming\ndescription: \"Think first\"\n---\n")
	plugins := filepath.Join(root, "installed_plugins.json")
	writeFile(t, plugins, `{"version":2,"plugins":{
 "other@x":[{"scope":"user","installPath":"/nope"}],
 "superpowers@x":[
  {"scope":"user","installPath":`+fixturesetup.JSONString(userInstall)+`,"version":"7.0.1"},
  {"scope":"project","projectPath":`+fixturesetup.JSONString(repo)+`,"installPath":`+fixturesetup.JSONString(projInstall)+`,"version":"7.0.1"}]}}`)

	got, warn, err := Catalog(export, repo, plugins)
	if err != nil || warn != "" {
		t.Fatalf("err = %v warn = %q", err, warn)
	}
	want := []Skill{
		{"lighthouse-a", "It's a skill — with quote"},
		{"superpowers:brainstorming", "Think first"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("project entry: got %v want %v", got, want)
	}

	// no project entry for this repo: the user entry is used
	other := filepath.Join(root, "other")
	writeFile(t, filepath.Join(other, ".claude/skills/x/SKILL.md"), "---\nname: x\ndescription: d\n---\n")
	got, _, _ = Catalog(other, other, plugins)
	want = []Skill{{"x", "d"}, {"superpowers:stale", "old"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("user entry: got %v want %v", got, want)
	}

	// no superpowers entry, and no file at all
	writeFile(t, plugins, `{"version":2,"plugins":{"other@x":[]}}`)
	for _, file := range []string{plugins, filepath.Join(root, "missing.json")} {
		got, warn, err = Catalog(export, repo, file)
		if err != nil || warn == "" {
			t.Errorf("%s: err = %v warn = %q, want a warning", file, err, warn)
		}
		if !reflect.DeepEqual(got, []Skill{{"lighthouse-a", "It's a skill — with quote"}}) {
			t.Errorf("%s: got %v, want only repo skills", file, got)
		}
	}
}

func TestCheckRouteSkill(t *testing.T) {
	skill := func(dir string) string { return filepath.Join(dir, ".claude/skills/lighthouse-route-issue/SKILL.md") }
	t.Run("missing", func(t *testing.T) {
		if err := CheckRouteSkill(t.TempDir()); err == nil {
			t.Error("want an error for a missing route skill")
		}
	})
	t.Run("regular file", func(t *testing.T) {
		dir := t.TempDir()
		writeFile(t, skill(dir), "x")
		if err := CheckRouteSkill(dir); err != nil {
			t.Error(err)
		}
	})
	t.Run("directory", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.MkdirAll(skill(dir), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := CheckRouteSkill(dir); err == nil {
			t.Error("want an error for a directory")
		}
	})
	t.Run("symlink inside", func(t *testing.T) {
		dir := t.TempDir()
		writeFile(t, filepath.Join(dir, "real.md"), "x")
		writeFile(t, filepath.Join(dir, ".claude/skills/lighthouse-route-issue/keep"), "")
		if err := os.Symlink(filepath.Join(dir, "real.md"), skill(dir)); err != nil {
			t.Fatal(err)
		}
		if err := CheckRouteSkill(dir); err != nil {
			t.Error(err)
		}
	})
	t.Run("symlink outside", func(t *testing.T) {
		dir := t.TempDir()
		out := filepath.Join(t.TempDir(), "real.md")
		writeFile(t, out, "x")
		writeFile(t, filepath.Join(dir, ".claude/skills/lighthouse-route-issue/keep"), "")
		if err := os.Symlink(out, skill(dir)); err != nil {
			t.Fatal(err)
		}
		if err := CheckRouteSkill(dir); err == nil {
			t.Error("want an error for a symlink leaving the directory")
		}
	})
}

func facts7() Facts {
	return Facts{Number: 7, Title: "t", Labels: []string{"1-loc:container"}}
}

func ctxNL() Context {
	return Context{Language: "nl", Labels: repoconfig.Labels{
		BlockedIssue: "blocked-issue", BlockedExternal: "blocked-external",
		NeedsSession: "needs-session", NeedsAction: "needs-action",
	}}
}

func envelope(t *testing.T, out map[string]any) []byte {
	t.Helper()
	b, err := json.Marshal(map[string]any{"is_error": false, "structured_output": out})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// estimateJSON is the three estimate fields of a valid judgment.
func estimateJSON() map[string]any {
	return map[string]any{
		"estimate_dev":   map[string]any{"size": "S", "reason": "ignored"},
		"estimate_agent": map[string]any{"size": "XS", "reason": ""},
		"estimate_lead":  map[string]any{"size": "M", "reason": ""},
	}
}

func verdict(over map[string]any) map[string]any {
	m := map[string]any{
		"route_line": "#7 Poort 4b: writing-plans — de AC leggen het HOE vast",
		"gate":       4, "sub": "b",
		"redundancy": "none", "redundancy_issue": 0, "redundancy_evidence": "",
		"headless": true, "headless_reason": "",
		"design_questions": []any{},
	}
	for k, v := range estimateJSON() {
		m[k] = v
	}
	for k, v := range over {
		m[k] = v
	}
	return m
}

func questions(n, opts, rec int) []any {
	var qs []any
	for range n {
		o := make([]any, opts)
		for i := range o {
			o[i] = "opt"
		}
		qs = append(qs, map[string]any{"question": "q?", "options": o, "recommended": rec})
	}
	return qs
}

func TestValidateValid(t *testing.T) {
	tests := []struct {
		name     string
		over     map[string]any
		wantGate int
		wantSub  string
		wantQ    int
	}{
		{"4b", nil, 4, "b", 0},
		{"gate 1", map[string]any{
			"route_line": "#7 Poort 1: lighthouse-audit-worktrees — bekend recept",
			"gate":       1, "sub": ""}, 1, "", 0},
		{"4c two questions", map[string]any{
			"route_line": "#7 Poort 4c: superpowers:brainstorming — ontwerp open",
			"sub":        "c", "design_questions": append(questions(1, 2, 1), questions(1, 6, 5)...)}, 4, "c", 2},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			j, err := Validate(envelope(t, verdict(tc.over)), facts7(), ctxNL())
			if err != nil {
				t.Fatal(err)
			}
			if j.Gate != tc.wantGate || j.Sub != tc.wantSub || len(j.Questions) != tc.wantQ || !j.Headless {
				t.Errorf("got %+v", j)
			}
			if tc.wantQ == 2 && (j.Questions[1].Recommended != 5 || j.Questions[0].Text != "q?" || len(j.Questions[1].Options) != 6) {
				t.Errorf("questions = %+v", j.Questions)
			}
		})
	}
}

func TestValidateInvalid(t *testing.T) {
	needsSession := facts7()
	needsSession.Labels = append(needsSession.Labels, "needs-session")
	c4 := map[string]any{"route_line": "#7 Poort 4c: brainstorming — x", "sub": "c"}
	merge := func(extra map[string]any) map[string]any {
		m := map[string]any{}
		for k, v := range c4 {
			m[k] = v
		}
		for k, v := range extra {
			m[k] = v
		}
		return m
	}
	tests := []struct {
		name    string
		f       Facts
		over    map[string]any
		wantErr string
	}{
		{"4 without sub", facts7(), map[string]any{"route_line": "#7 Poort 4: x — y", "sub": ""}, "sub-letter"},
		{"gate 3", facts7(), map[string]any{"route_line": "#7 Poort 3: x — y", "gate": 3, "sub": ""}, "gate 3"},
		{"gate field mismatch", facts7(), map[string]any{"gate": 2}, "field gate 2"},
		{"sub field mismatch", facts7(), map[string]any{"sub": "a"}, "field sub"},
		{"4b with needs-session", needsSession, nil, "needs-session"},
		{"4c without questions", facts7(), c4, "4c needs 1 to 4"},
		{"4c five questions", facts7(), merge(map[string]any{"design_questions": questions(5, 2, 0)}), "4c needs 1 to 4"},
		{"4c one option", facts7(), merge(map[string]any{"design_questions": questions(1, 1, 0)}), "options"},
		{"4c seven options", facts7(), merge(map[string]any{"design_questions": questions(1, 7, 0)}), "options"},
		{"4c recommended out", facts7(), merge(map[string]any{"design_questions": questions(1, 3, 3)}), "recommended"},
		{"4c recommended negative", facts7(), merge(map[string]any{"design_questions": questions(1, 3, -1)}), "recommended"},
		{"questions at 4b", facts7(), map[string]any{"design_questions": questions(1, 2, 0)}, "only belong to 4c"},
		{"gate 0 without Go", facts7(), map[string]any{"route_line": "#7 Poort 0: stop — x", "gate": 0, "sub": ""}, "gate 0 where Go found no gate 0 stop"},
		{"duplicate without issue", facts7(), map[string]any{"redundancy": "duplicate"}, "without redundancy_issue"},
		{"duplicate of itself", facts7(), map[string]any{"redundancy": "duplicate", "redundancy_issue": 7}, "duplicate of #7 itself"},
		{"done without evidence", facts7(), map[string]any{"redundancy": "done"}, "without redundancy_evidence"},
		{"route over limit", facts7(), map[string]any{"route_line": "#7 Poort 4b: " + strings.Repeat("r", MaxRouteRunes+1) + " — x"}, "route"},
		{"reason over limit", facts7(), map[string]any{"route_line": "#7 Poort 4b: writing-plans — " + strings.Repeat("r", MaxRouteReasonRunes+1)}, "reason"},
		{"question over limit", facts7(), merge(map[string]any{"design_questions": []any{map[string]any{
			"question": strings.Repeat("q", MaxQuestionRunes+1), "options": []any{"a", "b"}, "recommended": 0}}}), "design_questions[0]"},
		{"option over limit", facts7(), merge(map[string]any{"design_questions": []any{map[string]any{
			"question": "q?", "options": []any{"a", strings.Repeat("o", MaxOptionRunes+1)}, "recommended": 0}}}), "options[1]"},
		{"evidence prose", factsSha(), done("fixed in abc1234"), "redundancy_evidence"},
		{"evidence unknown sha", factsSha(), done("fff0000"), "not in the git log"},
		{"evidence sha extended", factsSha(), done("abc1234ff"), "not in the git log"},
		{"evidence seven digit issue", factsSha(), done("#1234567"), "redundancy_evidence"},
		{"evidence six refs", factsSha(), done("#1, #2, #3, #4, #5, #6"), "redundancy_evidence"},
		{"evidence empty separator", factsSha(), done("#1 ,, ,#2"), "redundancy_evidence"},
		// the pattern alone bounds the field (see MaxEvidenceRunes); padding is not a reference
		{"evidence padded past the limit", factsSha(), done("#1" + strings.Repeat(" ", MaxEvidenceRunes) + "#2"), "not only references"},
		{"headless false without reason", facts7(), map[string]any{"headless": false}, "without headless_reason"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Validate(envelope(t, verdict(tc.over)), tc.f, ctxNL())
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("err = %v, want it to mention %q", err, tc.wantErr)
			}
		})
	}
}

const testSha = "abc1234def5678abc1234def5678abc1234def56"

func factsSha() Facts {
	f := facts7()
	f.GitShas = []string{testSha}
	return f
}

func done(evidence string) map[string]any {
	return map[string]any{"redundancy": "done", "redundancy_evidence": evidence}
}

func TestValidateLimitsValid(t *testing.T) {
	c4 := map[string]any{"route_line": "#7 Poort 4c: brainstorming — x", "sub": "c", "gate": 4}
	with := func(extra map[string]any) map[string]any {
		m := map[string]any{}
		for k, v := range c4 {
			m[k] = v
		}
		for k, v := range extra {
			m[k] = v
		}
		return m
	}
	oneQuestion := func(q string, opts ...string) []any {
		o := make([]any, len(opts))
		for i, s := range opts {
			o[i] = s
		}
		return []any{map[string]any{"question": q, "options": o, "recommended": 0}}
	}
	tests := []struct {
		name string
		over map[string]any
	}{
		{"route at limit in runes", map[string]any{"route_line": "#7 Poort 4b: " + strings.Repeat("é", MaxRouteRunes) + " — x"}},
		{"reason at limit", map[string]any{"route_line": "#7 Poort 4b: writing-plans — " + strings.Repeat("r", MaxRouteReasonRunes)}},
		{"headless_reason at limit", map[string]any{"headless": false, "headless_reason": strings.Repeat("h", MaxHeadlessReasonRunes)}},
		{"question and option at limit", with(map[string]any{"design_questions": oneQuestion(strings.Repeat("q", MaxQuestionRunes), "a", strings.Repeat("o", MaxOptionRunes))})},
		{"done with evidence skips the design limits", with(map[string]any{"redundancy": "done", "redundancy_evidence": "#12",
			"design_questions": oneQuestion(strings.Repeat("q", 400), "a", "b")})},
		{"headless_reason over limit at gate 1", map[string]any{"route_line": "#7 Poort 1: x — y", "gate": 1, "sub": "",
			"headless": false, "headless_reason": strings.Repeat("h", 400)}},
		{"evidence issue and sha", done("#12, abc1234")},
		{"evidence upper case sha", done("ABC1234")},
		{"evidence space separated", done("#1 #2 #3 #4 #5")},
		{"empty evidence at duplicate", map[string]any{"redundancy": "duplicate", "redundancy_issue": 3}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Validate(envelope(t, verdict(tc.over)), factsSha(), ctxNL()); err != nil {
				t.Error(err)
			}
		})
	}
}

func TestValidateEnvelope(t *testing.T) {
	for _, tc := range []struct{ name, env, want string }{
		{"is_error", `{"is_error":true,"structured_output":{}}`, "claude reported an error"},
		{"no output", `{"is_error":false,"result":"hi"}`, "no structured_output"},
		{"null output", `{"is_error":false,"structured_output":null}`, "no structured_output"},
		{"not json", `oops`, "envelope is not JSON"},
	} {
		_, err := Validate([]byte(tc.env), facts7(), ctxNL())
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want %q", tc.name, err, tc.want)
		}
	}
}

func TestValidateWrongNumber(t *testing.T) {
	_, err := Validate(envelope(t, verdict(map[string]any{"route_line": "#8 Poort 4b: writing-plans — x"})), facts7(), ctxNL())
	if err == nil || !strings.Contains(err.Error(), "#8") {
		t.Errorf("err = %v", err)
	}
}

func TestValidateRedundancyAndHeadless(t *testing.T) {
	j, err := Validate(envelope(t, verdict(map[string]any{
		"redundancy": "duplicate", "redundancy_issue": 3, "redundancy_evidence": "#3",
		"headless": false, "headless_reason": "needs sudo",
	})), facts7(), ctxNL())
	if err != nil {
		t.Fatal(err)
	}
	if j.Redundancy != "duplicate" || j.RedundancyIssue != 3 || j.RedundancyEvidence != "#3" ||
		j.Headless || j.HeadlessReason != "needs sudo" {
		t.Errorf("got %+v", j)
	}
}

// Letter case of a sha is a free bit per hex letter: an accepted sha is published lowercased.
func TestValidateEvidenceLowercased(t *testing.T) {
	j, err := Validate(envelope(t, verdict(done("ABC1234, #12"))), factsSha(), ctxNL())
	if err != nil {
		t.Fatal(err)
	}
	if j.RedundancyEvidence != "abc1234, #12" {
		t.Errorf("RedundancyEvidence = %q, want %q", j.RedundancyEvidence, "abc1234, #12")
	}
}

func TestValidateGate0FromGo(t *testing.T) {
	c := ctxNL()
	c.Gate0 = &Gate0{Blockers: []int{5}}
	// the model says 4b, and even a malformed line: Go's stop wins
	for _, line := range []string{"#7 Poort 4b: writing-plans — x", "garbage"} {
		j, err := Validate(envelope(t, verdict(map[string]any{
			"route_line": line, "redundancy": "done", "redundancy_evidence": "abc1234",
			"headless": false, "headless_reason": "other host",
		})), factsSha(), c)
		if err != nil {
			t.Fatal(err)
		}
		if j.Gate != 0 || j.Sub != "" || j.RouteLine != "#7 Poort 0: stop — #5" {
			t.Errorf("gate 0: %+v", j)
		}
		if j.Redundancy != "done" || j.Headless {
			t.Errorf("model fields lost: %+v", j)
		}
	}
	c.Gate0 = &Gate0{Label: "blocked-external"}
	j, err := Validate(envelope(t, verdict(nil)), facts7(), c)
	if err != nil || j.RouteLine != "#7 Poort 0: stop — blocked-external" {
		t.Errorf("label: %+v %v", j, err)
	}
	c.Gate0 = &Gate0{Blockers: []int{5, 6}, Label: "3-blocked-external"}
	j, err = Validate(envelope(t, verdict(nil)), facts7(), c)
	if err != nil || j.RouteLine != "#7 Poort 0: stop — #5, #6, 3-blocked-external" {
		t.Errorf("both: %+v %v", j, err)
	}
	// the redundancy rules still hold under gate 0
	if _, err := Validate(envelope(t, verdict(map[string]any{"redundancy": "done"})), facts7(), c); err == nil {
		t.Error("done without evidence passed")
	}
}

// A needs-session issue with an open blocker is routed to 4c with "blocker #<x> open" in the reason: Go
// adds it when the model leaves it out, and keeps a reason that has it. Dropping the append turns
// the first case red.
func TestValidateNeedsSessionBlockerReason(t *testing.T) {
	f := facts7()
	f.Labels = append(f.Labels, "needs-session", "blocked-issue")
	f.Blockers = []forge.Blocker{{Issue: 5, State: "OPEN"}, {Issue: 6, State: "CLOSED"}}
	for _, tt := range []struct{ name, line, want string }{
		{"left out", "#7 Poort 4c: brainstorming — x", "#7 Poort 4c: brainstorming — x — blocker #5 open"},
		{"already there", "#7 Poort 4c: brainstorming — blocker #5 open", "#7 Poort 4c: brainstorming — blocker #5 open"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			j, err := Validate(envelope(t, verdict(map[string]any{
				"route_line": tt.line, "gate": 4, "sub": "c", "design_questions": questions(1, 2, 0),
			})), f, ctxNL())
			if err != nil || j.RouteLine != tt.want {
				t.Errorf("RouteLine = %q, %v; want %q", j.RouteLine, err, tt.want)
			}
		})
	}
}

// A fixed-order issue (4b) with an open blocker, where Go found no gate 0 stop, still names the blocker
// in the route line: Go adds it when the model leaves it out, and keeps a reason that has it. Restoring
// the needs_session and 4c condition in withOpenBlockers turns the first case red.
func TestValidateFixedBlockNamesBlocker(t *testing.T) {
	f := facts7()
	f.Labels = append(f.Labels, "blocked-issue")
	f.Blockers = []forge.Blocker{{Issue: 5, State: "OPEN"}}
	c := ctxNL()
	c.Gate0 = nil
	lapsed := []forge.Blocker{{Issue: 5, State: "OPEN", MergedPR: true}}
	for _, tt := range []struct {
		name, line, want string
		blockers         []forge.Blocker // nil keeps the open blocker #5
	}{
		{"left out", "#7 Poort 4b: writing-plans — volgorde ligt vast", "#7 Poort 4b: writing-plans — volgorde ligt vast — blocker #5 open", nil},
		{"already there", "#7 Poort 4b: writing-plans — blocker #5 open", "#7 Poort 4b: writing-plans — blocker #5 open", nil},
		// A blocker that lapsed (open, with a merged PR) is no block: the line stays as it is.
		{"lapsed", "#7 Poort 4b: writing-plans — volgorde ligt vast", "#7 Poort 4b: writing-plans — volgorde ligt vast", lapsed},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if tt.blockers != nil {
				f.Blockers = tt.blockers
			}
			j, err := Validate(envelope(t, verdict(map[string]any{
				"route_line": tt.line, "gate": 4, "sub": "b",
			})), f, c)
			if err != nil {
				t.Fatal(err)
			}
			if j.RouteLine != tt.want || j.Gate != 4 || j.Sub != "b" {
				t.Errorf("got %q gate %d sub %q; want %q gate 4 sub b", j.RouteLine, j.Gate, j.Sub, tt.want)
			}
		})
	}
}

// validateReason validates a judgment that is interactive with the given headless_reason.
func validateReason(t *testing.T, reason string) Judgment {
	t.Helper()
	over := map[string]any{"headless": false, "headless_reason": reason}
	j, err := Validate(envelope(t, verdict(over)), facts7(), ctxNL())
	if err != nil {
		t.Fatal(err)
	}
	return j
}

func requireShortened(t *testing.T, j Judgment) {
	t.Helper()
	if n := utf8.RuneCountInString(j.HeadlessReason); n > MaxHeadlessReasonRunes {
		t.Errorf("reason has %d runes, limit %d", n, MaxHeadlessReasonRunes)
	}
	if !strings.HasSuffix(j.HeadlessReason, "…") {
		t.Errorf("reason %q has no ellipsis", j.HeadlessReason)
	}
	if len(j.Notes) != 1 {
		t.Errorf("notes = %v, want one", j.Notes)
	}
}

func TestValidateShortensHeadlessReasonOnWordBoundary(t *testing.T) {
	j := validateReason(t, strings.TrimSpace(strings.Repeat("woord ", 51))+"x") // 306 runes
	requireShortened(t, j)
	if !strings.HasSuffix(j.HeadlessReason, "woord…") {
		t.Errorf("cut inside a word: %q", j.HeadlessReason)
	}
}

func TestValidateShortensHeadlessReasonWithoutSpaces(t *testing.T) {
	requireShortened(t, validateReason(t, strings.Repeat("é", MaxHeadlessReasonRunes+6)))
}

func TestValidateKeepsShortHeadlessReason(t *testing.T) {
	j := validateReason(t, "kort")
	if j.HeadlessReason != "kort" || len(j.Notes) != 0 {
		t.Errorf("short reason changed: %+v", j)
	}
}

func est(size, reason string) map[string]any {
	return map[string]any{"size": size, "reason": reason}
}

func TestValidateEstimate(t *testing.T) {
	long := strings.Repeat("woord ", 60)
	tests := []struct {
		name      string
		over      map[string]any
		want      [3]Size // dev, agent, lead
		reasons   [3]string
		wantNotes int
	}{
		{"three valid sizes", nil, [3]Size{SizeS, SizeXS, SizeM}, [3]string{"", "", ""}, 0},
		{"unknown with reason", map[string]any{"estimate_agent": est("unknown", " no data ")},
			[3]Size{SizeS, SizeUnknown, SizeM}, [3]string{"", "no data", ""}, 0},
		{"unknown without reason", map[string]any{"estimate_agent": est("unknown", "  ")},
			[3]Size{SizeS, SizeUnknown, SizeM}, [3]string{"", invalidEstimateReason, ""}, 1},
		{"size XXL", map[string]any{"estimate_lead": est("XXL", "big")},
			[3]Size{SizeS, SizeXS, SizeUnknown}, [3]string{"", "", invalidEstimateReason}, 1},
		{"lower case size", map[string]any{"estimate_dev": est("xs", "")},
			[3]Size{SizeUnknown, SizeXS, SizeM}, [3]string{invalidEstimateReason, "", ""}, 1},
		{"reason over limit", map[string]any{"estimate_dev": est("unknown", long)},
			[3]Size{SizeUnknown, SizeXS, SizeM}, [3]string{"", "", ""}, 1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			j, err := Validate(envelope(t, verdict(tc.over)), facts7(), ctxNL())
			if err != nil {
				t.Fatalf("an estimate defect made the judgment invalid: %v", err)
			}
			if len(j.Estimate) != len(ClockKinds) {
				t.Fatalf("estimate = %+v", j.Estimate)
			}
			for i, ce := range j.Estimate {
				if ce.Clock != ClockKinds[i] || ce.Size != tc.want[i] {
					t.Errorf("clock %d = %+v, want %s %s", i, ce, ClockKinds[i], tc.want[i])
				}
				if tc.reasons[i] != "" && ce.Reason != tc.reasons[i] {
					t.Errorf("clock %d reason = %q, want %q", i, ce.Reason, tc.reasons[i])
				}
				if tc.reasons[i] == "" && tc.name != "reason over limit" && ce.Reason != "" {
					t.Errorf("clock %d reason = %q, want empty", i, ce.Reason)
				}
			}
			if len(j.Notes) != tc.wantNotes {
				t.Errorf("notes = %v, want %d", j.Notes, tc.wantNotes)
			}
		})
	}
}

func TestValidateEstimateShortensReason(t *testing.T) {
	j, err := Validate(envelope(t, verdict(map[string]any{
		"estimate_dev": est("unknown", strings.Repeat("woord ", 60))})), facts7(), ctxNL())
	if err != nil {
		t.Fatal(err)
	}
	r := j.Estimate[0].Reason
	if utf8.RuneCountInString(r) > MaxEstimateReasonRunes || !strings.HasSuffix(r, "…") {
		t.Errorf("reason = %q", r)
	}
}

func TestValidateEstimateMissingFieldIsUnknown(t *testing.T) {
	out := verdict(nil)
	delete(out, "estimate_lead")
	// a missing field decodes to an empty size: a defect of the estimate, never of the judgment
	j, err := Validate(envelope(t, out), facts7(), ctxNL())
	if err != nil {
		t.Fatal(err)
	}
	if j.Estimate[2].Size != SizeUnknown || len(j.Notes) != 1 {
		t.Errorf("got %+v notes %v", j.Estimate, j.Notes)
	}
}
