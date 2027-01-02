package repopins

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// changelogScript returns the run script of the changelog job in ci.yml, the one that calls the
// fragment check.
func changelogScript(t *testing.T) string {
	t.Helper()
	for _, block := range runBlocks(ciJob(t, "changelog")) {
		if strings.Contains(block, "go run ./ci/changelog check") {
			return block
		}
	}
	t.Fatal("the changelog job has no run script that calls ./ci/changelog check")
	return ""
}

// runChangelogScript runs the script of the changelog job with bash and the given PR fields. A
// shell function stands in for `go`, so the fragment check itself never runs: it prints a marker
// and fails, as the real check does for a PR without a fragment.
func runChangelogScript(t *testing.T, headRef, headRepo, author, title string) (string, error) {
	t.Helper()
	return runChangelogScriptFixed(t, headRef, headRepo, author, title, fixesNone, false)
}

const (
	fixesNone      = "fixes: none"
	fixesOne       = "fixes: GHSA-xxxx-yyyy-zzzz example.com/pkg go.mod"
	dependabotRef  = "dependabot/go_modules/all-6cd76de7e0"
	dependabotBot  = "dependabot[bot]"
	changelogRepo  = "CorneeldH/lighthouse"
	fragmentRan    = "FRAGMENT CHECK RAN"
	couldNotCheck  = "COULD NOT CHECK"
	dependabotBump = "chore(deps): bump the all group with 3 updates"
)

// runChangelogScriptFixed is runChangelogScript with the stub for `vuln-scan fixed`: it prints fixed,
// or fails when fail is set. The stub of `ci/changelog check` prints a marker with its arguments.
func runChangelogScriptFixed(t *testing.T, headRef, headRepo, author, title, fixed string, fail bool) (string, error) {
	t.Helper()
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash not found")
	}
	script := `go() {
  case "$*" in
    *"vuln-scan fixed"*) [ -z "$FIXED_FAIL" ] || return 1; printf '%s\n' "$FIXED_OUT"; return 0;;
    *"--require-type security"*) echo 'FRAGMENT CHECK RAN require security'; exit 1;;
    *) echo 'FRAGMENT CHECK RAN'; exit 1;;
  esac
}
DEFAULT=main
` + changelogScript(t)
	failEnv := ""
	if fail {
		failEnv = "1"
	}
	cmd := exec.Command(bash, "-c", script)
	// Later entries win over the same name in os.Environ().
	cmd.Env = append(os.Environ(),
		"BASE=0000000", "HEAD=1111111",
		"HEAD_REF="+headRef,
		"HEAD_REPO="+headRepo,
		"REPO=CorneeldH/lighthouse",
		"AUTHOR="+author,
		"TITLE="+title,
		"FIXED_OUT="+fixed,
		"FIXED_FAIL="+failEnv,
	)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// A production change that fails this test: the Dependabot branch drops one of its three
// conditions (branch prefix, same repository, author dependabot[bot]), loses its one-line notice,
// or the AUTHOR variable stops coming from the PR author.
func TestCIChangelogExemptsOnlyDependabotsOwnPR(t *testing.T) {
	assertContains(t, "changelog", ciJob(t, "changelog"),
		"AUTHOR: ${{ github.event.pull_request.user.login }}")

	const bump = dependabotBump
	out, err := runChangelogScript(t, dependabotRef, changelogRepo, dependabotBot, bump)
	if err != nil || strings.TrimSpace(out) != "changelog: Dependabot PR fixes no known vulnerability, no new fragment needed" {
		t.Errorf("Dependabot's own PR: err %v, output %q; want exit 0 and the one-line notice", err, out)
	}

	needFragment := []struct {
		name, headRef, headRepo, author string
	}{
		{"another author on a dependabot/ branch", "dependabot/go_modules/all-6cd76de7e0", "CorneeldH/lighthouse", "CorneeldH"},
		{"a fork on a dependabot/ branch", "dependabot/go_modules/all-6cd76de7e0", "someone/lighthouse", "dependabot[bot]"},
		{"dependabot[bot] on another branch", "deps-update", "CorneeldH/lighthouse", "dependabot[bot]"},
		{"an author whose name only starts like the bot", "dependabot/go_modules/all-6cd76de7e0", "CorneeldH/lighthouse", "dependabot[bot]x"},
	}
	for _, c := range needFragment {
		out, err := runChangelogScript(t, c.headRef, c.headRepo, c.author, bump)
		if err == nil || !strings.Contains(out, "FRAGMENT CHECK RAN") {
			t.Errorf("%s: err %v, output %q; want the fragment check to run and fail", c.name, err, out)
		}
	}
}

// A production change that fails this test: the Dependabot branch turns green on anything but an exact
// `fixes: none` (a failed scan, empty or odd output), or a PR that fixes a vulnerability stops
// requiring a fragment of type security.
func TestCIChangelogDependabotFixesNeedSecurityFragment(t *testing.T) {
	cases := []struct {
		name, fixed string
		fail        bool
		want        string
	}{
		{"scan failed", "", true, couldNotCheck},
		{"empty output", "", false, couldNotCheck},
		{"unexpected output", "all fine", false, couldNotCheck},
		{"none with a tail is no green", fixesNone + " extra", false, fragmentRan + " require security"},
		{"a fix", fixesOne, false, fragmentRan + " require security"},
	}
	for _, c := range cases {
		out, err := runChangelogScriptFixed(t, dependabotRef, changelogRepo, dependabotBot, dependabotBump, c.fixed, c.fail)
		if err == nil || !strings.Contains(out, c.want) {
			t.Errorf("%s: err %v, output %q; want a red check containing %q", c.name, err, out, c.want)
		}
	}
}

// A production change that fails this test: the release PR branch stops exempting the release
// train's own PR, or starts exempting a release-bot/ branch with another title.
func TestCIChangelogRunExemptsTheBotReleasePR(t *testing.T) {
	out, err := runChangelogScript(t, "release-bot/v0.9.0", "CorneeldH/lighthouse",
		"github-actions[bot]", "chore(release): v0.9.0")
	if err != nil || strings.TrimSpace(out) != "changelog: release PR, no new fragment needed" {
		t.Errorf("release PR: err %v, output %q; want exit 0 and the one-line notice", err, out)
	}
	out, err = runChangelogScript(t, "release-bot/v0.9.0", "CorneeldH/lighthouse",
		"github-actions[bot]", "feat: something")
	if err == nil || !strings.Contains(out, "FRAGMENT CHECK RAN") {
		t.Errorf("release-bot/ branch with another title: err %v, output %q; want the fragment check", err, out)
	}
}

// A production change that fails this test: the scheduled-run branch stops exempting the PR the
// dispatcher opens for a map-review run (a branch of this repo, `scheduled/map-review-*`, titled
// `chore: geplande run map-review (<slot>)`), or starts exempting a fork, another title or
// another scheduled job.
func TestCIChangelogExemptsTheMapReviewRunPR(t *testing.T) {
	const (
		branch = "scheduled/map-review-20261214T0400-1"
		title  = "chore: geplande run map-review (20261214T0400)"
	)
	out, err := runChangelogScript(t, branch, "CorneeldH/lighthouse", "lh-bot", title)
	if err != nil || strings.TrimSpace(out) != "changelog: scheduled map-review run, no new fragment needed" {
		t.Errorf("map-review run PR: err %v, output %q; want exit 0 and the one-line notice", err, out)
	}
	needFragment := []struct {
		name, headRef, headRepo, title string
	}{
		{"a fork", branch, "someone/lighthouse", title},
		{"another title", branch, "CorneeldH/lighthouse", "feat: something"},
		{"a title with a tail", branch, "CorneeldH/lighthouse", title + " and more"},
		{"another job", "scheduled/map-planned-20261214T0500-1", "CorneeldH/lighthouse", "chore: geplande run map-planned (20261214T0500)"},
		{"the title on another branch", "map-review-fix", "CorneeldH/lighthouse", title},
	}
	for _, c := range needFragment {
		out, err := runChangelogScript(t, c.headRef, c.headRepo, "lh-bot", c.title)
		if err == nil || !strings.Contains(out, "FRAGMENT CHECK RAN") {
			t.Errorf("%s: err %v, output %q; want the fragment check to run and fail", c.name, err, out)
		}
	}
}
