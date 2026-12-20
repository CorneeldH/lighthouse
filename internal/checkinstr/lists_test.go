package checkinstr

import (
	"reflect"
	"strings"
	"testing"
)

// hooksJSONFor is a hooks.json that registers each command as one entry.
func hooksJSONFor(commands ...string) string {
	var entries []string
	for _, c := range commands {
		entries = append(entries, `{"hooks":[{"type":"command","command":"${CLAUDE_PLUGIN_ROOT}/hooks/run.sh `+c+`"}]}`)
	}
	return `{"hooks":{"PreToolUse":[` + strings.Join(entries, ",") + `]}}`
}

// listsTree is a repo whose pack has the given hooks.json commands and base, and whose three
// documents list claudeHooks, levelsList and installList.
func listsTree(packCommands, base, claudeHooks, levelsList, installList []string) tree {
	var md strings.Builder
	md.WriteString("# Hooks\n\n")
	for _, h := range claudeHooks {
		md.WriteString("- `" + h + "` (`run.sh " + h + "`) — does a thing.\n")
	}
	quoted := func(names []string) string {
		var q []string
		for _, n := range names {
			q = append(q, "`"+n+"`")
		}
		return strings.Join(q, ", ")
	}
	var tomlBase []string
	prevents := "[prevents]\n"
	docPrevents := ""
	for _, n := range base {
		tomlBase = append(tomlBase, `"`+n+`"`)
		prevents += `"` + n + `" = "Stops ` + n + `."` + "\n"
		docPrevents += "Stops " + n + ".\n"
	}
	return emptySkillRoots().with(tree{
		"pack/core/hooks/hooks.json": hooksJSONFor(packCommands...),
		"pack/core/levels.toml":      "base = [" + strings.Join(tomlBase, ", ") + "]\n" + prevents,
		"CLAUDE.md":                  md.String(),
		"docs/levels.md":             "The base components (" + quoted(levelsList) + ") are never switched.\n" + docPrevents,
		"docs/install.md":            "The base components (" + quoted(installList) + ") cannot be overridden.\n",
	})
}

var listsOpts = runOptions{toml: "[project]\ninstructions_word_ceiling = 100000\n"}

// Every list equals the pack: one ok line per list, exit 0.
// Class: cli-output. At risk: a list that equals the pack reported as drifted, or the check not running.
func TestListsGreen(t *testing.T) {
	hooks := []string{"code-language-check", "main-commit-gate"}
	base := []string{"run.sh", "blocking"}
	r := check(t, listsTree(hooks, base, hooks, base, base), listsOpts)
	if r.code != 0 || !strings.Contains(r.stdout, "ok    lists:") {
		t.Errorf("code %d, want 0 and an ok lists line\n%s%s", r.code, r.stdout, r.stderr)
	}
}

// The canary: a hook in hooks.json that CLAUDE.md does not name is a FAIL.
// Class: cli-output. At risk: a new hook missing from the CLAUDE.md list going unnoticed.
func TestListsCanaryMissingHook(t *testing.T) {
	base := []string{"run.sh"}
	r := check(t, listsTree([]string{"code-language-check", "main-commit-gate"}, base,
		[]string{"main-commit-gate"}, base, base), listsOpts)
	assertVerdict(t, r, verdict{code: 1, lines: []string{
		"FAIL  lists: 'CLAUDE.md' does not name hook 'code-language-check' (registered in pack/core/hooks/hooks.json)"}})
}

// A base component missing from both documents gives one FAIL per document.
// Class: cli-output. At risk: a base component missing from one of the two documents going unnoticed.
func TestListsMissingBaseComponent(t *testing.T) {
	hooks := []string{"main-commit-gate"}
	r := check(t, listsTree(hooks, []string{"run.sh", "telemetry-collect-check"}, hooks,
		[]string{"run.sh"}, []string{"run.sh"}), listsOpts)
	assertVerdict(t, r, verdict{code: 1, lines: []string{
		"FAIL  lists: 'docs/levels.md' does not name base component 'telemetry-collect-check' (registered in pack/core/levels.toml)",
		"FAIL  lists: 'docs/install.md' does not name base component 'telemetry-collect-check' (registered in pack/core/levels.toml)"}})
}

// A document that names something the pack does not register is a FAIL.
// Class: cli-output. At risk: a removed hook staying in the documents.
func TestListsExtraName(t *testing.T) {
	base := []string{"run.sh"}
	r := check(t, listsTree([]string{"main-commit-gate"}, base,
		[]string{"main-commit-gate", "gone-gate"}, base, base), listsOpts)
	assertVerdict(t, r, verdict{code: 1, lines: []string{
		"FAIL  lists: 'CLAUDE.md' names 'gone-gate', which is not registered in pack/core/hooks/hooks.json"}})
}

// One hook registered twice with different arguments is one name.
// Class: cli-output. At risk: arguments of a command counted as part of the name or as a second hook.
func TestListsDedupAndArgs(t *testing.T) {
	base := []string{"run.sh"}
	r := check(t, listsTree([]string{"commit-test-gate pre", "commit-test-gate post"}, base,
		[]string{"commit-test-gate"}, base, base), listsOpts)
	assertVerdict(t, r, verdict{code: 0, lines: []string{
		"ok    lists: 'CLAUDE.md' names the hooks of pack/core/hooks/hooks.json"}})
	got, err := packHooks([]byte(hooksJSONFor("commit-test-gate pre", "commit-test-gate post")))
	if err != nil || !reflect.DeepEqual(got, []string{"commit-test-gate"}) {
		t.Errorf("packHooks = %v, %v, want [commit-test-gate]", got, err)
	}
}

// A base list wrapped over three lines is read whole.
// Class: cli-output. At risk: a line break in the document hiding names from the check.
func TestListsWrappedBaseList(t *testing.T) {
	hooks := []string{"main-commit-gate"}
	base := []string{"run.sh", "blocking", "usage-gate"}
	tr := listsTree(hooks, base, hooks, base, base)
	tr["docs/levels.md"] = "The base components (`run.sh`,\n`blocking`,\n`usage-gate`) are never switched.\nStops run.sh.\nStops blocking.\nStops usage-gate.\n"
	r := check(t, tr, listsOpts)
	assertVerdict(t, r, verdict{code: 0, lines: []string{
		"ok    lists: 'docs/levels.md' names the base components of pack/core/levels.toml"}})
}

// Outside lighthouse itself there is no pack to compare with: SKIPPED, exit 0.
// Class: cli-output. At risk: every other repo failing check 15, or the skip being silent.
func TestListsSkippedOutsideLighthouse(t *testing.T) {
	r := check(t, emptySkillRoots(), listsOpts)
	if r.code != 0 || !strings.Contains(r.stdout, "SKIPPED  lists:") {
		t.Errorf("code %d, want 0 and a SKIPPED lists line\n%s%s", r.code, r.stdout, r.stderr)
	}
}

// preventsTree is a repo whose pack has one component "alpha" and the flag "beta", with the
// given [prevents] table and docs/levels.md text.
func preventsTree(prevents, docs string) tree {
	return emptySkillRoots().with(tree{
		"pack/core/hooks/hooks.json": hooksJSONFor("alpha"),
		"pack/core/levels.toml":      "base = [\"run.sh\"]\non = [\"alpha\"]\n[light.flags]\nbeta = false\n" + prevents,
		"CLAUDE.md":                  "- `alpha` (`run.sh alpha`) — x.\n",
		levelsDoc:                    "The base components (`run.sh`) are never.\n" + docs,
		"docs/install.md":            "The base components (`run.sh`) cannot be overridden.\n",
	})
}

const preventsFull = "[prevents]\n\"run.sh\" = \"Stops run.\"\nalpha = \"Stops alpha.\"\nbeta = \"Stops beta.\"\n"

// Class: cli-output. At risk: a component or flag without a prevents sentence going unnoticed.
func TestPreventsMissing(t *testing.T) {
	r := check(t, preventsTree("[prevents]\n\"run.sh\" = \"Stops run.\"\nalpha = \"Stops alpha.\"\n", "Stops run. Stops alpha. Stops beta.\n"), listsOpts)
	wantPreventsFail(t, r, "lists: 'pack/core/levels.toml' has no prevents for 'beta'")
}

// Class: cli-output. At risk: a prevents key for a name the pack lacks going unnoticed.
func TestPreventsUnknownKey(t *testing.T) {
	r := check(t, preventsTree(preventsFull+"gamma = \"Stops gamma.\"\n", "Stops run. Stops alpha. Stops beta. Stops gamma.\n"), listsOpts)
	wantPreventsFail(t, r, "lists: 'pack/core/levels.toml' has prevents for 'gamma', which the pack does not have")
}

// Class: cli-output. At risk: a prevents text that drifted from docs/levels.md going unnoticed.
func TestPreventsNotInDocs(t *testing.T) {
	r := check(t, preventsTree(preventsFull, "Stops run. Stops alpha. Something else.\n"), listsOpts)
	wantPreventsFail(t, r, "lists: 'docs/levels.md' does not contain the prevents text of 'beta' (pack/core/levels.toml)")
}

// Class: cli-output. At risk: matching prevents texts reported as drift, or the check not running.
func TestPreventsOK(t *testing.T) {
	r := check(t, preventsTree(preventsFull, "Stops run. Stops alpha. Stops beta.\n"), listsOpts)
	if r.code != 0 || !strings.Contains(r.stdout, "ok    lists: 'docs/levels.md' carries the prevents text of pack/core/levels.toml") {
		t.Errorf("code %d\n%s", r.code, r.stdout)
	}
}

// wantPreventsFail requires a failing run whose stdout has line.
func wantPreventsFail(t *testing.T, r result, line string) {
	t.Helper()
	if r.code == 0 || !strings.Contains(r.stdout, line) {
		t.Errorf("code %d, want a failure with %q\n%s", r.code, line, r.stdout)
	}
}
