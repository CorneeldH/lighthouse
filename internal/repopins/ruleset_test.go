package repopins

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

const rulesetCheckFile = "ruleset-check.yml"

type rulesetFile struct {
	BypassActors []struct {
		ActorID    int64  `json:"actor_id"`
		ActorType  string `json:"actor_type"`
		BypassMode string `json:"bypass_mode"`
	} `json:"bypass_actors"`
	Rules []struct {
		Type       string `json:"type"`
		Parameters struct {
			Checks []struct {
				Context       string `json:"context"`
				IntegrationID int64  `json:"integration_id"`
			} `json:"required_status_checks"`
		} `json:"parameters"`
	} `json:"rules"`
}

func mainRuleset(t *testing.T) rulesetFile {
	t.Helper()
	var r rulesetFile
	if err := json.Unmarshal([]byte(read(t, ".github", "rulesets", "main.json")), &r); err != nil {
		t.Fatalf("main.json: %v", err)
	}
	return r
}

// workflowTexts returns every workflow of this repository, comment lines removed, by file name.
func workflowTexts(t *testing.T) map[string]string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(repoRoot(t), ".github", "workflows"))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, e := range entries {
		out[e.Name()] = stripComments(workflow(t, e.Name()))
	}
	return out
}

var (
	jobNameRE     = regexp.MustCompile(`(?m)^    name: (.+)$`)
	jobIfRE       = regexp.MustCompile(`(?m)^    if: (.+)$`)
	pullRequestRE = regexp.MustCompile(`(?m)^  pull_request:.*\n((?:    .*\n)*)`)
)

// prNameRE matches a job name that differs between a PR and any other event; group 1 is the PR name.
var prNameRE = regexp.MustCompile(`^\$\{\{ github\.event_name == 'pull_request' && '([^']+)' \|\| '[^']+' \}\}$`)

// checkName is the name GitHub gives the check of a job on a PR: its `name:`, or else its key.
func checkName(key, job string) string {
	m := jobNameRE.FindStringSubmatch(job)
	if m == nil {
		return key
	}
	if pr := prNameRE.FindStringSubmatch(m[1]); pr != nil {
		return pr[1]
	}
	return m[1]
}

type checkJob struct{ file, job string }

// jobsOfCheck returns every job, in any workflow, whose check has this name.
func jobsOfCheck(all map[string]string, context string) []checkJob {
	var out []checkJob
	for file, text := range all {
		for key, job := range jobs(text) {
			if checkName(key, job) == context {
				out = append(out, checkJob{file, job})
			}
		}
	}
	return out
}

// assertUnfilteredPullRequest fails when a PR to main can pass by this workflow without a run.
func assertUnfilteredPullRequest(t *testing.T, file, text string) {
	t.Helper()
	m := pullRequestRE.FindStringSubmatch(onBlock(t, text) + "\n")
	if m == nil {
		t.Errorf("%s makes a required check but has no pull_request trigger", file)
		return
	}
	if filter := strings.TrimSpace(m[1]); filter != "" && filter != "branches: [main]" {
		t.Errorf("%s makes a required check but filters its pull_request trigger: %q", file, filter)
	}
}

// A production change that fails this test: the ruleset requires a check that does not come on
// every PR to main (a renamed job, a paths filter), so no PR can merge any more; or one that a job
// of the same name elsewhere, or a skip by `if:`, can turn green.
func TestRulesetRequiresOnlyChecksThatAlwaysReport(t *testing.T) {
	all := workflowTexts(t)
	var contexts []string
	for _, rule := range mainRuleset(t).Rules {
		for _, c := range rule.Parameters.Checks {
			contexts = append(contexts, c.Context)
			if c.IntegrationID != 15368 {
				t.Errorf("check %s: integration_id %d, want 15368 (GitHub Actions)", c.Context, c.IntegrationID)
			}
		}
	}
	if want := []string{"ci-ok", "cla", "dependency-review"}; !slices.Equal(contexts, want) {
		t.Errorf("required checks = %q, want %q", contexts, want)
	}
	for _, context := range contexts {
		found := jobsOfCheck(all, context)
		if len(found) != 1 {
			t.Errorf("check %s comes from %d jobs, want exactly one: %+v", context, len(found), found)
			continue
		}
		file := found[0].file
		if m := jobIfRE.FindStringSubmatch(found[0].job); m != nil && m[1] != "always()" {
			t.Errorf("%s: job %s has `if: %s`; GitHub counts a skipped job as passed", file, context, m[1])
		}
		assertUnfilteredPullRequest(t, file, all[file])
	}
}

// A production change that fails this test: someone besides the App paia-bot may go around the
// ruleset of main.
func TestRulesetBypassIsOnlyTheApp(t *testing.T) {
	actors := mainRuleset(t).BypassActors
	if len(actors) != 1 {
		t.Fatalf("bypass list has %d entries, want 1: %+v", len(actors), actors)
	}
	if a := actors[0]; a.ActorID != 5252647 || a.ActorType != "Integration" || a.BypassMode != "always" {
		t.Errorf("bypass = %+v, want the App 5252647 (Integration, always)", a)
	}
}

// A production change that fails this test: the weekly check stops running, gets a right it does
// not need, or a workflow starts to write the ruleset.
func TestRulesetCheckWorkflow(t *testing.T) {
	text := stripComments(workflow(t, rulesetCheckFile))
	mustMatch(t, rulesetCheckFile+" on:", onBlock(t, text), `(?s)^  schedule:\n    - cron: "41 4 \* \* 1"\n  workflow_dispatch:`)
	mustMatch(t, rulesetCheckFile, text, `^permissions:\n  contents: read\n\n`)
	if n := strings.Count(text, "permissions:"); n != 1 {
		t.Errorf("%s has %d permissions blocks, want 1", rulesetCheckFile, n)
	}
	if blocks := runBlocks(text); !slices.Equal(blocks, []string{"go run ./ci/ruleset check"}) {
		t.Errorf("%s runs %q, want only the check", rulesetCheckFile, blocks)
	}
	for file, other := range workflowTexts(t) {
		mustNotContain(t, file, other, "ci/ruleset apply")
	}
}
