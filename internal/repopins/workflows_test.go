package repopins

import (
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/secretscan"
)

// gateGoFlags returns the flags of the Go part of [test_gate] command in lighthouse.toml
// (`lighthouse gate go -- go test ...`).
func gateGoFlags(t *testing.T) []string {
	t.Helper()
	toml := read(t, "lighthouse.toml")
	m := regexp.MustCompile(`lighthouse gate go --\s+(go test[^&]*?)\s*(?:&&|")`).FindStringSubmatch(toml)
	if m == nil {
		t.Fatal("no `lighthouse gate go -- go test ...` in [test_gate] command of lighthouse.toml")
	}
	var flags []string
	for _, tok := range strings.Fields(m[1]) {
		if strings.HasPrefix(tok, "-") {
			flags = append(flags, tok)
		}
	}
	if len(flags) == 0 {
		t.Fatalf("the Go part of the gate has no flags to pin: %q", m[1])
	}
	return flags
}

// goTestCommands returns every `go test` run of a workflow, over all its jobs, but not the fuzz runs: those are
// no gate runs and are pinned by fuzzCommands.
func goTestCommands(t *testing.T, workflow string) []string {
	t.Helper()
	return slices.DeleteFunc(goTestLines(t, workflow), isFuzzRun)
}

// fuzzCommands returns the `go test` runs of a workflow that carry `-fuzz`.
func fuzzCommands(t *testing.T, workflow string) []string {
	t.Helper()
	return slices.DeleteFunc(goTestLines(t, workflow), func(line string) bool { return !isFuzzRun(line) })
}

func isFuzzRun(line string) bool {
	return slices.Contains(strings.Fields(line), "-fuzz")
}

// goTestLines returns every line that starts a `go test` run, over all jobs of a workflow.
func goTestLines(t *testing.T, workflow string) []string {
	t.Helper()
	var out []string
	for _, body := range jobs(read(t, ".github", "workflows", workflow)) {
		for _, run := range runBlocks(body) {
			for _, line := range strings.Split(run, "\n") {
				if line = strings.TrimSpace(line); strings.HasPrefix(line, "go test ") {
					out = append(out, line)
				}
			}
		}
	}
	return out
}

func assertGateFlags(t *testing.T, workflow string, want int) {
	t.Helper()
	assertGateFlagsExcept(t, workflow, want, "")
}

// assertGateFlagsExcept is assertGateFlags without the runs that equal skip. With a skip, that run must occur exactly
// once; with skip == "" nothing is excepted and nothing is counted.
func assertGateFlagsExcept(t *testing.T, workflow string, want int, skip string) {
	t.Helper()
	flags := gateGoFlags(t)
	runs := goTestCommands(t, workflow)
	if skip != "" {
		if n := slices.Index(runs, skip); n < 0 || slices.Index(runs[n+1:], skip) >= 0 {
			t.Fatalf("%s must hold the run %q exactly once, got %q", workflow, skip, runs)
		}
		runs = slices.DeleteFunc(runs, func(r string) bool { return r == skip })
	}
	if len(runs) != want {
		t.Fatalf("%s has %d `go test` runs, want %d: %q", workflow, len(runs), want, runs)
	}
	for _, run := range runs {
		words := strings.Fields(run)
		for _, flag := range flags {
			found := false
			for _, w := range words {
				found = found || w == flag
			}
			if !found {
				t.Errorf("%s: %q lacks the gate flag %s", workflow, run, flag)
			}
		}
	}
}

func hasLine(text, want string) bool {
	for _, line := range strings.Split(text, "\n") {
		if strings.TrimSpace(line) == want {
			return true
		}
	}
	return false
}

// A drift between the pin and the lint action would show only as a different lint result on CI.
func TestGolangciPinMatchesCI(t *testing.T) {
	pin := strings.TrimSpace(read(t, ".golangci-version"))
	ci := read(t, ".github", "workflows", "ci.yml")
	all := regexp.MustCompile(`(?s)uses: golangci/golangci-lint-action@\S+.*?\n\s+with:\n\s+version: (\S+)`).FindAllStringSubmatch(ci, -1)
	if len(all) == 0 {
		t.Fatal("no golangci-lint-action step with a version in ci.yml")
	}
	for _, m := range all {
		if m[1] != pin {
			t.Errorf("ci.yml lints with %s, .golangci-version pins %s", m[1], pin)
		}
	}
}

// A `go test` step without a flag of the gate runs a weaker test than the commit gate does.
//
// The PR step of go-test deliberately deviates from the gate (no -race, #1118): TestCIPRGoTestRunsWithoutRace and
// TestGoRaceWorkflowRunsRaceOnMain guard the rest.
func TestEveryCIGoTestHasGateFlags(t *testing.T) {
	assertGateFlagsExcept(t, "ci.yml", 7, prGoTestRun) // e2e, the uv e2e of pack-python, the three canary steps, checkpointscan and the hook e2e with gitleaks
}

// prGoTestRun is the unit-test step of the PR job go-test: the race suite runs on main after the merge (#1118).
const prGoTestRun = "go test -shuffle=on ./..."

// A production change that fails this test: -race returns to the PR job go-test without this rule changing.
func TestCIPRGoTestRunsWithoutRace(t *testing.T) {
	job := ciJob(t, "go-test")
	assertContains(t, "job go-test", job, "- run: "+prGoTestRun)
	assertNotContains(t, "job go-test", job, "-race")
}

// A production change that fails this test: go-race.yml loses its single `go test -race -shuffle=on -timeout 20m ./...` run, the
// gate flags, the push-to-main or workflow_dispatch trigger (or gains a `paths:` filter), the 30 minute timeout or the hostile TMPDIR; or it
// gains a pull_request trigger (the race suite would block PRs again) or `-tags e2e` (#1118).
func TestGoRaceWorkflowRunsRaceOnMain(t *testing.T) {
	const run = "go test -race -shuffle=on -timeout 20m ./..."
	assertGateFlags(t, "go-race.yml", 1)
	if got := goTestCommands(t, "go-race.yml"); len(got) != 1 || got[0] != run {
		t.Errorf("go-race.yml runs %q, want exactly %q", got, run)
	}
	text := stripComments(read(t, ".github", "workflows", "go-race.yml"))
	assertContains(t, "go-race.yml", text, "push:", "branches: [main]", "workflow_dispatch:", "timeout-minutes: 30",
		"- run: "+run)
	// No paths filter: ./... also tests ci/** and tools/**, so a filter would miss a race caused by a push there.
	assertNotContains(t, "go-race.yml", text, "pull_request", "-tags e2e", "paths:")
	body, ok := jobs(text)["race"]
	if !ok {
		t.Fatal("go-race.yml has no job \"race\"")
	}
	steps := stepsOf(body)
	at := stepIndex(steps, "- run: "+run)
	if at < 0 {
		t.Fatalf("race: no step %q", run)
	}
	assertContains(t, "race", steps[at], `          TMPDIR: '${{ runner.temp }}/lh link\x'`, `          GOTMPDIR: '${{ runner.temp }}/lh link\x'`)
	assertHostileLinkBefore(t, "race", steps[:at])
}

// A production change that fails this test: a `-fuzz` run in ci.yml loses its `-fuzztime=` (the engine then fuzzes
// until the job times out), or the four fuzz runs of the parsers (#856) drop out of ci.yml.
func TestCIFuzzRunsAreBounded(t *testing.T) {
	runs := fuzzCommands(t, "ci.yml")
	if len(runs) != 4 {
		t.Fatalf("ci.yml has %d `-fuzz` runs, want 4: %q", len(runs), runs)
	}
	for _, run := range runs {
		if !slices.ContainsFunc(strings.Fields(run), func(w string) bool { return strings.HasPrefix(w, "-fuzztime=") }) {
			t.Errorf("ci.yml: %q has -fuzz but no -fuzztime=", run)
		}
		assertFuzzTargetExists(t, run)
	}
}

var fuzzRunRe = regexp.MustCompile(`^go test \./(\S+?)/? .*-fuzz '\^(\w+)\$'`)

// assertFuzzTargetExists fails when the package of a -fuzz run has no `func <Name>(f *testing.F)` in a _test.go file:
// `go test -fuzz` matching no target only warns and exits 0, so CI would stay green fuzzing nothing.
func assertFuzzTargetExists(t *testing.T, run string) {
	t.Helper()
	m := fuzzRunRe.FindStringSubmatch(run)
	if m == nil {
		t.Errorf("ci.yml: cannot read the package and target of %q", run)
		return
	}
	decl := regexp.MustCompile(`(?m)^func ` + m[2] + `\(\w+ \*testing\.F\)`)
	files, _ := filepath.Glob(filepath.Join(repoRoot(t), m[1], "*_test.go"))
	for _, file := range files {
		if b, err := os.ReadFile(file); err == nil && decl.Match(b) {
			return
		}
	}
	t.Errorf("ci.yml: %q fuzzes %s, which no _test.go file of %s declares", run, m[2], m[1])
}

// A production change that fails this test: macos.yml grows a second job, a matrix, a shard variable or -race again
// (macOS runners are scarce: three parallel jobs waited 15 minutes for a runner, #779), or one of its three runs
// (ci/platform-tests.sh, the e2e tests, pytest of pack/python) is dropped, reordered, or no longer runs after an
// earlier run failed.
func TestMacOSIsOneJob(t *testing.T) {
	all := jobs(stripComments(read(t, ".github", "workflows", "macos.yml")))
	job, ok := all["platform"]
	if len(all) != 1 || !ok {
		t.Fatalf("macos.yml has jobs %v, want only `platform`", slices.Collect(maps.Keys(all)))
	}
	for _, bad := range []string{"strategy:", "matrix", "LIGHTHOUSE_PYTEST_SHARD", "-race"} {
		if strings.Contains(job, bad) {
			t.Errorf("macos.yml platform contains %q:\n%s", bad, job)
		}
	}
	inOrder(t, "macos.yml platform", job, "run: ci/platform-tests.sh",
		"go test -shuffle=on -tags e2e ./e2e/ -v", "uv run pytest -n auto tests/pack/python/ tests/pack/demo_video/")
	for _, run := range []string{"go test -shuffle=on -tags e2e", "uv run pytest -n auto"} {
		mustMatch(t, "macos.yml step with "+run, stepUsing(t, job, run), `^\s+(- )?if: \$\{\{ !cancelled\(\) \}\}\s*$`)
	}
	if runs := goTestCommands(t, "macos.yml"); len(runs) != 1 {
		t.Errorf("macos.yml has %d `go test` runs, want 1: %q", len(runs), runs)
	}
}

// A production change that fails this test: the `CGO_ENABLED=0 go build ./...` step in ci.yml is removed or loses its
// `CGO_ENABLED=0` prefix.
func TestCIBuildsWithoutCGO(t *testing.T) {
	runs := runBlocks(read(t, ".github", "workflows", "ci.yml"))
	for _, run := range runs {
		if run == "CGO_ENABLED=0 go build ./..." {
			return
		}
	}
	t.Errorf("ci.yml has no `CGO_ENABLED=0 go build ./...` step, got runs %q", runs)
}

// A platform-only break would otherwise show first at the release.
func TestCICrossBuildsReleaseTargets(t *testing.T) {
	runs := runBlocks(read(t, ".github", "workflows", "ci.yml"))
	for _, target := range []string{"GOOS=windows GOARCH=amd64", "GOOS=darwin GOARCH=arm64"} {
		want := target + " CGO_ENABLED=0 go build ./..."
		found := false
		for _, run := range runs {
			found = found || run == want
		}
		if !found {
			t.Errorf("ci.yml has no %q step", want)
		}
	}
}

// A production change that fails this test: pages.yml publishes another folder than `path: docs/site`.
func TestPagesPublishesTheSiteFolder(t *testing.T) {
	if !hasLine(read(t, ".github", "workflows", "pages.yml"), "path: docs/site") {
		t.Error("pages.yml does not publish `path: docs/site`")
	}
}

// A production change that fails this test: pages.yml drops the `main` branch, the `docs/site/**` path filter or
// `workflow_dispatch`, so a site change no longer reaches Pages.
func TestPagesRunsOnSiteChangesOnMain(t *testing.T) {
	text := read(t, ".github", "workflows", "pages.yml")
	for _, want := range []string{"branches: [main]", `- "docs/site/**"`, "workflow_dispatch:"} {
		if !hasLine(text, want) {
			t.Errorf("pages.yml lacks the line %q", want)
		}
	}
}

// A production change that fails this test: pages.yml gets a `workflow_call:` trigger again (release.yml dispatches it), runs `go run ./ci/guidepin --tag` outside
// the span between the first checkout and `actions/upload-pages-artifact`, runs it before the release checkout into
// `release-src`, lets the first checkout leave `ref: main`, lets that second checkout take its `ref` from anything but
// `steps.branch.outputs.branch`, or lets the guidepin `TAG` come from anything but `steps.latest.outputs.tag`.
func TestPagesTakesGuideOfLatestRelease(t *testing.T) {
	text := read(t, ".github", "workflows", "pages.yml")
	if hasLine(text, "workflow_call:") {
		t.Errorf("pages.yml has the line %q", "workflow_call:")
	}
	checkout := strings.Index(text, "actions/checkout@")
	src := strings.Index(text, "path: release-src")
	pin := strings.Index(text, "go run ./ci/guidepin --tag")
	upload := strings.Index(text, "actions/upload-pages-artifact@")
	if checkout < 0 || checkout >= src || src >= pin || pin >= upload {
		t.Errorf("pages.yml order must be checkout, release-src checkout, guidepin, upload (%d, %d, %d, %d)", checkout, src, pin, upload)
	}
	first := stepWith(text, "actions/checkout@")
	second := stepWith(text, "path: release-src")
	stamp := stepWith(text, "go run ./ci/guidepin --tag")
	if !strings.Contains(first, "ref: main") {
		t.Errorf("the first checkout must take `ref: main`:\n%s", first)
	}
	if !strings.Contains(stamp, "TAG: ${{ steps.latest.outputs.tag }}") {
		t.Errorf("the guidepin step must take TAG from steps.latest.outputs.tag:\n%s", stamp)
	}
	if !strings.Contains(second, "ref: ${{ steps.branch.outputs.branch }}") {
		t.Errorf("the release-src checkout must take `ref` from steps.branch.outputs.branch:\n%s", second)
	}
}

// stepWith returns the first step of a workflow whose text has needle, or "".
func stepWith(text, needle string) string {
	for _, step := range strings.Split(text, "\n      - ") {
		if strings.Contains(step, needle) {
			return step
		}
	}
	return ""
}

// A production change that fails this test: pages.yml drops `pages: write`, `id-token: write` or `contents: read`, so the deploy
// fails at run time.
func TestPagesPermissions(t *testing.T) {
	text := read(t, ".github", "workflows", "pages.yml")
	for _, want := range []string{"pages: write", "id-token: write", "contents: read"} {
		if !hasLine(text, want) {
			t.Errorf("pages.yml lacks the permission %q", want)
		}
	}
}

// A tag can move; only a full commit SHA, with its tag as a comment, pins an action.
func TestEveryWorkflowPinsActionsBySHA(t *testing.T) {
	files, err := filepath.Glob(filepath.Join(repoRoot(t), ".github", "workflows", "*.yml"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no workflow files found: %v", err)
	}
	uses := regexp.MustCompile(`^\s*(?:- )?uses:\s*(\S+)`)
	pinned := regexp.MustCompile(`@[0-9a-f]{40} # v\d+(\.\d+)*\s*$`)
	for _, file := range files {
		rel := filepath.Base(file)
		for _, line := range strings.Split(read(t, ".github", "workflows", rel), "\n") {
			m := uses.FindStringSubmatch(line)
			if m == nil || strings.HasPrefix(m[1], "./.github/workflows/") {
				continue
			}
			if !pinned.MatchString(line) {
				t.Errorf("%s: action not pinned by SHA with a version comment: %s", rel, strings.TrimSpace(line))
			}
		}
	}
}

// ciText is ci.yml without its comment lines, so a pin cannot be satisfied by prose.
func ciText(t *testing.T) string {
	t.Helper()
	return stripComments(read(t, ".github", "workflows", "ci.yml"))
}

func stripComments(text string) string {
	var out []string
	for _, line := range strings.Split(text, "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), "#") {
			out = append(out, line)
		}
	}
	return strings.Join(out, "\n")
}

// ciJobs returns the jobs of ci.yml, comment lines removed.
func ciJobs(t *testing.T) map[string]string {
	t.Helper()
	return jobs(ciText(t))
}

// ciJob returns one job of ci.yml and fails when it is gone.
func ciJob(t *testing.T, name string) string {
	t.Helper()
	body, ok := ciJobs(t)[name]
	if !ok {
		t.Fatalf("ci.yml has no job %q", name)
	}
	return body
}

// ciGoJobs returns `go` and every job split off from it (`go-*`).
func ciGoJobs(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{}
	for name, body := range ciJobs(t) {
		if name == "go" || strings.HasPrefix(name, "go-") {
			out[name] = body
		}
	}
	return out
}

// stepsOf cuts a job into its steps: each starts with a `      - ` line.
func stepsOf(body string) []string {
	var steps []string
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(line, "      - ") {
			steps = append(steps, line)
		} else if len(steps) > 0 {
			steps[len(steps)-1] += "\n" + line
		}
	}
	return steps
}

func stepsWith(body, needle string) []string {
	var out []string
	for _, s := range stepsOf(body) {
		if strings.Contains(s, needle) {
			out = append(out, s)
		}
	}
	return out
}

func assertContains(t *testing.T, what, text string, needles ...string) {
	t.Helper()
	for _, n := range needles {
		if !strings.Contains(text, n) {
			t.Errorf("%s lacks %q", what, n)
		}
	}
}

func assertMatches(t *testing.T, what, text, pattern string) []int {
	t.Helper()
	loc := regexp.MustCompile(pattern).FindStringIndex(text)
	if loc == nil {
		t.Errorf("%s does not match %s", what, pattern)
	}
	return loc
}

// A production change that fails this test: a `paths:` filter returns to the `on:` block of ci.yml.
func TestCINoPathsFilter(t *testing.T) {
	on, _, _ := strings.Cut(ciText(t), "\npermissions:")
	if strings.Contains(on, "paths") {
		t.Errorf("the `on:` block of ci.yml has a paths filter:\n%s", on)
	}
}

// A production change that fails this test: a domain job runs without consulting the `changes` job.
func TestCIDomainJobsWaitForChanges(t *testing.T) {
	for _, name := range []string{"pack-python", "go", "web"} {
		body := ciJob(t, name)
		assertContains(t, name, body, "needs: changes", "needs.changes.outputs."+name+" == 'true'")
	}
}

// A production change that fails this test: the canary job drops a canary, a setup action or its gate on the `changes` job.
func TestCICanaryRunsBothCanariesWithEveryTool(t *testing.T) {
	canary := ciJob(t, "canary")
	assertContains(t, "canary", canary,
		"needs: changes",
		"needs.changes.outputs.go == 'true'",
		"needs.changes.outputs.pack-python == 'true'",
		"- run: go test -race -tags canary ./internal/importcheck/",
		"- run: go test -race -tags canary ./internal/complexity/",
		"- run: uv run pytest -q tests/pack/python/test_imports_gate_canary.py")
	for _, action := range []string{"setup-go", "setup-uv", "setup-node"} {
		assertMatches(t, "canary action "+action, canary, `uses: \S*`+action+`@[0-9a-f]{40} # v[\d.]+`)
	}
}

// A production change that fails this test: the `changes` job stops classifying the diff with ci/domains, or loses
// `shell: bash` (without it `git diff | classify` has no pipefail).
func TestCIChangesJobClassifies(t *testing.T) {
	changes := ciJob(t, "changes")
	assertContains(t, "changes", changes, "fetch-depth: 0", "--no-renames", " -z ", "go run ./ci/domains classify")
	assertMatches(t, "changes", changes, `(?m)^        shell: bash\s*$`)
	assertContains(t, "changes", changes, "pack-python: ${{ steps.domains.outputs.pack-python }}")
}

// A production change that fails this test: the no-python job stops running for a go or a pack-python change.
func TestCINoPythonRunsOnGoAndPackPythonChanges(t *testing.T) {
	assertContains(t, "no-python", ciJob(t, "no-python"),
		"needs: changes",
		"needs.changes.outputs.go == 'true'",
		"needs.changes.outputs.pack-python == 'true'")
}

// A production change that fails this test: the web job drops a check or the generated-client drift test.
func TestCIWebJobRunsEveryCheck(t *testing.T) {
	assertContains(t, "web", ciJob(t, "web"),
		"node-version-file: web/.nvmrc", "npm ci", "npm run lint", "npm run typecheck", "npm test",
		"npm run gen", "git status --porcelain -- src/api", "npm run build")
}

// A production change that fails this test: the pack-python job drops its Go setup before pytest, so the
// `lighthouse_bin` fixture cannot build the binary (#274).
func TestCIPackPythonJobSetsUpGoBeforePytest(t *testing.T) {
	job := ciJob(t, "pack-python")
	loc := assertMatches(t, "pack-python", job,
		`uses: actions/setup-go@[0-9a-f]{40} # v[\d.]+\n\s+with:\n\s+go-version-file: go.mod`)
	pytest := strings.Index(job, "run: uv run pytest ")
	if loc == nil || pytest < 0 || loc[0] > pytest {
		t.Errorf("pack-python does not set up Go before `uv run pytest`:\n%s", job)
	}
}

// A production change that fails this test: pack-python gets a matrix or a shard variable again, so the suite is split
// over parallel jobs (#370), or it stops running pytest on tests/pack/python/.
func TestCIPackPythonIsOnePytestRun(t *testing.T) {
	job := ciJob(t, "pack-python")
	for _, bad := range []string{"strategy:", "matrix", "LIGHTHOUSE_PYTEST_SHARD"} {
		if strings.Contains(job, bad) {
			t.Errorf("pack-python contains %q:\n%s", bad, job)
		}
	}
	assertMatches(t, "pack-python", job, `(?m)^      - run: uv run pytest [^\n]*tests/pack/python/( tests/pack/demo_video/)?\s*$`)
}

// A production change that fails this test: a PR job runs on macOS again; macOS is the gate before the release (#337).
func TestCIPRRunsNoMacOSJob(t *testing.T) {
	if strings.Contains(ciText(t), "macos-latest") {
		t.Error("ci.yml runs a job on macos-latest")
	}
	for _, name := range []string{"pack-python", "go-test", "go-e2e"} {
		body := ciJob(t, name)
		assertMatches(t, name, body, `(?m)^    runs-on: ubuntu-latest\s*$`)
		if strings.Contains(body, "matrix.os") {
			t.Errorf("%s uses matrix.os", name)
		}
	}
}

// A production change that fails this test: web or binary stops caching the npm download for `npm ci`.
func TestCINodeJobsCacheNpm(t *testing.T) {
	for _, name := range []string{"web", "binary"} {
		setup := stepsWith(ciJob(t, name), "actions/setup-node")
		if len(setup) != 1 {
			t.Errorf("%s has %d setup-node steps, want 1", name, len(setup))
			continue
		}
		assertMatches(t, name, setup[0], `(?m)^\s+cache: npm\s*$`)
		assertContains(t, name, setup[0], "cache-dependency-path: web/package-lock.json")
	}
}

// A production change that fails this test: binary waits for web again, or stops building the SPA, the binary or the smoke.
func TestCIBinaryRunsWithoutWeb(t *testing.T) {
	binary := ciJob(t, "binary")
	assertMatches(t, "binary", binary, `(?m)^    needs: changes\s*$`)
	if strings.Contains(binary, "needs.web") {
		t.Error("binary needs the web job")
	}
	assertContains(t, "binary", binary,
		"outputs.web == 'true'", "outputs.go == 'true'", "CGO_ENABLED=0 go build ./cmd/lighthouse", "ci/spa-smoke.sh")
	var build []string
	for _, s := range stepsOf(binary) {
		if regexp.MustCompile(`(?m)run: npm run build\s*$`).MatchString(s) {
			build = append(build, s)
		}
	}
	if len(build) != 1 || regexp.MustCompile(`(?m)^\s*if:`).MatchString(build[0]) {
		t.Errorf("want one unconditional `npm run build` step, got %q", build)
	}
	ci, run, goBuild := strings.Index(binary, "run: npm ci"), strings.Index(binary, "run: npm run build"), strings.Index(binary, "go build ./cmd/lighthouse")
	if ci < 0 || run < ci || goBuild < run {
		t.Errorf("binary does not run npm ci, npm run build and go build in that order (%d, %d, %d)", ci, run, goBuild)
	}
	if strings.Contains(ciText(t), "web-dist") {
		t.Error("ci.yml hands a web-dist artifact around again")
	}
}

// A production change that fails this test: a job split off from `go` runs without the go output of the `changes` job.
func TestCIGoJobsWaitForChanges(t *testing.T) {
	goJobs := ciGoJobs(t)
	if len(goJobs) < 2 {
		t.Fatalf("want at least 2 go jobs, got %d", len(goJobs))
	}
	for name, body := range goJobs {
		assertMatches(t, name, body, `(?m)^    needs: changes\s*$`)
		assertContains(t, name, body, "if: needs.changes.outputs.go == 'true'")
	}
}

// A production change that fails this test: a Go check drops out of every go job while the go jobs are split.
func TestCIGoLintGatesStayInGoJobs(t *testing.T) {
	var all []string
	for _, body := range ciGoJobs(t) {
		all = append(all, body)
	}
	assertContains(t, "the go jobs", strings.Join(all, "\n"),
		"golangci/golangci-lint-action@",
		"- run: CGO_ENABLED=0 go build ./...",
		"- run: GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build ./...",
		"- run: GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 go build ./...",
		"- run: go test -shuffle=on ./...",
		"- run: go test -race -shuffle=on -tags e2e ./e2e/ -skip ",
		"name: installed pack/core matches pack/")
}

// A production change that fails this test: a go test step of go-test, secret-scan or go-e2e loses the hostile TMPDIR
// (a space and a backslash behind a symlink, #651), or the link step and the TMPDIR value drift apart, so the
// tests run in a plain temp directory again and stay green on a path that breaks on a developer machine.
func TestCIGoTestStepsRunUnderAHostileTmpdir(t *testing.T) {
	const tmp = `          TMPDIR: '${{ runner.temp }}/lh link\x'`
	const gotmp = `          GOTMPDIR: '${{ runner.temp }}/lh link\x'`
	cases := []struct {
		job, run string
		gitleaks bool
	}{
		{"go-test", "- run: go test -shuffle=on ./...", false},
		{"secret-scan", "- run: go test -race -shuffle=on ./internal/checkpointscan/...", true},
		{"go-e2e", "- run: go test -race -shuffle=on -tags e2e ./e2e/ -skip ", false},
	}
	for _, c := range cases {
		steps := stepsOf(ciJob(t, c.job))
		at := stepIndex(steps, c.run)
		if at < 0 {
			t.Fatalf("%s: no step %q", c.job, c.run)
		}
		assertContains(t, c.job+" go test step", steps[at], "\n        env:\n", tmp, gotmp)
		if c.gitleaks {
			assertContains(t, c.job+" go test step", steps[at], `LIGHTHOUSE_REQUIRE_GITLEAKS: "1"`)
		}
		assertHostileLinkBefore(t, c.job, steps[:at])
	}
	for _, s := range stepsWith(ciJob(t, "secret-scan"), "-tags e2e") {
		assertNotContains(t, "the secret-scan e2e step", s, "TMPDIR")
	}
}

// stepIndex returns the index of the step that starts with run, or -1.
func stepIndex(steps []string, run string) int {
	return slices.IndexFunc(steps, func(s string) bool { return strings.HasPrefix(s, "      "+run) })
}

// assertHostileLinkBefore fails unless one of the earlier steps makes the symlink the TMPDIR value points at.
func assertHostileLinkBefore(t *testing.T, job string, before []string) {
	t.Helper()
	const link = `- name: hostile TMPDIR` + "\n" +
		`        run: mkdir "$RUNNER_TEMP/real" && ln -s real "$RUNNER_TEMP/lh link\\x"`
	if !slices.ContainsFunc(before, func(s string) bool { return strings.Contains(s, link) }) {
		t.Errorf("%s: no step before the go test step contains %q", job, link)
	}
}

// A production change that fails this test: the e2e run moves back into the job of the unit tests (go-test), which made
// that job the slowest.
func TestCIE2ERunsApartFromUnitTests(t *testing.T) {
	goJobs := ciGoJobs(t)
	var unit, e2e []string
	for name, body := range goJobs {
		if strings.Contains(body, "- run: go test -shuffle=on ./...") {
			unit = append(unit, name)
		}
		if strings.Contains(body, "- run: go test -race -shuffle=on -tags e2e ./e2e/ -skip ") {
			e2e = append(e2e, name)
		}
	}
	if len(unit) != 1 || len(e2e) != 1 || unit[0] == e2e[0] {
		t.Fatalf("want the unit tests and the e2e in two different jobs, got unit %q, e2e %q", unit, e2e)
	}
}

// A production change that fails this test: go-e2e gets setup-uv back (the uv tests then run twice, #370), or a go
// job other than go-e2e installs uv.
func TestCIGoJobsHaveNoUV(t *testing.T) {
	for name, body := range ciGoJobs(t) {
		if strings.Contains(body, "astral-sh/setup-uv@") {
			t.Errorf("%s installs uv; the uv e2e tests run in pack-python", name)
		}
	}
	if !strings.Contains(ciJob(t, "pack-python"), "astral-sh/setup-uv@") {
		t.Error("pack-python does not install uv")
	}
}

var needUVCalls = regexp.MustCompile(`(?m)^func (Test\w+)\(t \*testing\.T\) \{\n\tneedUV\(t\)`)

// ciE2ELists returns the test names of the `-run` list in pack-python and of the `-skip` list in go-e2e.
func ciE2ELists(t *testing.T) (run, skip []string) {
	t.Helper()
	r := regexp.MustCompile(`-tags e2e \./e2e/ -run '([^']*)'`).FindStringSubmatch(ciJob(t, "pack-python"))
	k := regexp.MustCompile(`-tags e2e \./e2e/ -skip '([^']*)'`).FindStringSubmatch(ciJob(t, "go-e2e"))
	if r == nil || k == nil {
		t.Fatalf("pack-python has no `-run '<names>'` e2e step (%v) or go-e2e no `-skip '<names>'` (%v)", r, k)
	}
	return strings.Split(r[1], "|"), strings.Split(k[1], "|")
}

// A production change that fails this test: a test that calls needUV is in neither or only one of the lists, so it
// runs in no job (it would fail on CI without uv) or in go-e2e, where uv is missing and CI makes it a t.Fatal; or a
// list names a test that no longer exists, so `-run` matches nothing.
func TestCIUVE2ETestsRunOnlyInPackPython(t *testing.T) {
	src := read(t, "e2e", "e2e_test.go")
	var want []string
	for _, m := range needUVCalls.FindAllStringSubmatch(src, -1) {
		want = append(want, m[1])
	}
	if len(want) == 0 {
		t.Fatal("no test in e2e/e2e_test.go calls needUV")
	}
	run, skip := ciE2ELists(t)
	slices.Sort(want)
	slices.Sort(run)
	slices.Sort(skip)
	if !slices.Equal(run, want) || !slices.Equal(skip, want) {
		t.Errorf("tests that call needUV: %q; pack-python -run: %q; go-e2e -skip: %q", want, run, skip)
	}
}

// A production change that fails this test: a literal-grep call leaves the go job (the pack-python job would run it
// only for Python changes) or one of the two calls is dropped.
func TestCILiteralGrepRunsTwiceInGoJob(t *testing.T) {
	assertContains(t, "go", ciJob(t, "go"),
		"ci/literal-grep.sh\n",
		"LITERAL_DENYLIST=ci/literal-denylist-go.txt LITERAL_SKIP_TESTS=1 ci/literal-grep.sh internal cmd")
	if n := strings.Count(ciText(t), "ci/literal-grep.sh"); n != 2 {
		t.Errorf("ci.yml calls ci/literal-grep.sh %d times, want 2", n)
	}
}

// A production change that fails this test: ci.yml gets a different number of action references, so a new `uses:`
// slipped in unnoticed. TestEveryWorkflowPinsActionsBySHA checks each one for its SHA.
func TestCIPinsEveryActionCount(t *testing.T) {
	uses := regexp.MustCompile(`(?m)^\s*(?:- )?uses: (\S+)`).FindAllStringSubmatch(ciText(t), -1)
	if len(uses) != 38 {
		t.Errorf("ci.yml has %d actions, want 38", len(uses))
	}
}

// A production change that fails this test: the go job stops checking the complexity limit of lighthouse's
// Go, or the web job stops checking it on the Node roots, sets up no Go for it, or runs it inside web/
// instead of the repository root (#384), or either step omits --require-tight, so a lowered counter no
// longer turns the PR red (#761).
func TestCIChecksComplexityInGoAndWeb(t *testing.T) {
	assertContains(t, "go", ciJob(t, "go"), "- run: go run ./cmd/lighthouse complexity check --lang go --require-tight")
	web := ciJob(t, "web")
	assertContains(t, "web", web, "go-version-file: go.mod",
		"- run: go run ./cmd/lighthouse complexity check --lang node --require-tight\n        working-directory: .\n")
	setupGo := regexp.MustCompile(`uses: actions/setup-go@([0-9a-f]{40}) # v[\d.]+`)
	goSHA, webSHA := setupGo.FindStringSubmatch(ciJob(t, "go")), setupGo.FindStringSubmatch(web)
	if goSHA == nil || webSHA == nil {
		t.Errorf("go job and web job must both pin actions/setup-go by SHA: go %v, web %v", goSHA, webSHA)
	} else if goSHA[1] != webSHA[1] {
		t.Errorf("web setup-go SHA %s differs from the go job's %s", webSHA[1], goSHA[1])
	}
	if ci, npm := strings.Index(web, "complexity check --lang node"), strings.Index(web, "- run: npm ci"); ci < npm {
		t.Errorf("the web job checks the complexity before npm ci: eslint is not installed yet")
	}
}

// A production change that fails this test: the fragment check starts depending on the domains of the change, or loses
// its Go setup (without a build cache, so it cannot lock out the others).
func TestCIChangelogJobRunsOnEveryPR(t *testing.T) {
	job := ciJob(t, "changelog")
	if strings.Contains(job, "needs:") || strings.Contains(job, "needs.changes") {
		t.Error("changelog depends on another job")
	}
	ifs := regexp.MustCompile(`(?m)^\s+if: .*$`).FindAllString(job, -1)
	if len(ifs) != 1 || ifs[0] != "    if: github.event_name == 'pull_request'" {
		t.Errorf("changelog conditions = %q, want only the pull_request one", ifs)
	}
	assertContains(t, "changelog", job, "runs-on: ubuntu-latest", "fetch-depth: 0",
		`go run ./ci/changelog check --base "$BASE" --head "$HEAD"`)
	loc := assertMatches(t, "changelog", job,
		`uses: actions/setup-go@[0-9a-f]{40} # v[\d.]+\n\s+with:\n\s+go-version-file: go.mod\n\s+cache: false`)
	if loc != nil && loc[0] > strings.Index(job, "go run ./ci/changelog") {
		t.Error("changelog sets up Go after `go run ./ci/changelog`")
	}
}

// A production change that fails this test: a manual run stops enabling web, pack-python and go, or loses the all-domains input.
func TestCIDispatchTurnsOnEveryDomain(t *testing.T) {
	text := ciText(t)
	assertContains(t, "ci.yml", text, "workflow_dispatch:", "all-domains:")
	block, _, _ := strings.Cut(text[strings.Index(text, "all-domains:"):], "permissions:")
	assertContains(t, "the all-domains input", block, "type: boolean", "default: true")
	assertContains(t, "changes", ciJob(t, "changes"), "web=$ALL", "pack-python=$ALL", "go=$ALL")
}

// A production change that fails this test: binary stops running Playwright after the smoke, or Node and `npm ci` can
// be skipped.
func TestCIBinaryRunsPlaywright(t *testing.T) {
	binary := ciJob(t, "binary")
	install := "npx playwright install --with-deps chromium"
	if !strings.Contains(binary, install) {
		t.Fatalf("binary lacks %q", install)
	}
	run := regexp.MustCompile(`LIGHTHOUSE_BIN=\S+ npm run e2e`).FindStringIndex(binary)
	if run == nil {
		t.Fatal("binary has no `LIGHTHOUSE_BIN=... npm run e2e` step")
	}
	if smoke, inst := strings.Index(binary, "ci/spa-smoke.sh"), strings.Index(binary, install); smoke < 0 || smoke >= inst || inst >= run[0] {
		t.Error("binary does not run the smoke, the playwright install and the e2e in that order")
	}
	setup := stepsWith(binary, "actions/setup-node")
	npmCI := stepsWith(binary, "run: npm ci")
	if len(setup) != 1 || len(npmCI) != 1 {
		t.Fatalf("want one setup-node and one npm ci step, got %d and %d", len(setup), len(npmCI))
	}
	for _, step := range append(setup, npmCI...) {
		if regexp.MustCompile(`(?m)^\s*(- )?if:`).MatchString(step) {
			t.Errorf("step can be skipped:\n%s", step)
		}
	}
	if node, npm := strings.Index(binary, "actions/setup-node"), strings.Index(binary, "run: npm ci"); node >= npm || npm >= run[0] {
		t.Error("binary does not run setup-node, npm ci and the e2e in that order")
	}
}

// A production change that fails this test: git stops tracking ci/spa-smoke.sh as executable.
func TestCISmokeScriptExecutable(t *testing.T) {
	assertTrackedExecutable(t, "ci/spa-smoke.sh")
}

// assertTrackedExecutable fails when git does not track rel with mode 100755.
func assertTrackedExecutable(t *testing.T, rel string) {
	t.Helper()
	cmd := exec.Command("git", "ls-files", "-s", rel)
	cmd.Dir = repoRoot(t)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("COULD NOT CHECK: git ls-files -s %s: %v", rel, err)
	}
	if !strings.HasPrefix(string(out), "100755") {
		t.Errorf("git does not track %s as executable: %q", rel, out)
	}
}

// A drift between the pin in the binary and the gitleaks CI installs would make the pre-push scan and the CI scan
// disagree about what a secret is.
func TestGitleaksPinMatchesCI(t *testing.T) {
	ci := read(t, ".github", "workflows", "ci.yml")
	all := regexp.MustCompile(`(?s)- name: install gitleaks\n.*?\n\s+VERSION: (\S+)`).FindAllStringSubmatch(ci, -1)
	if len(all) == 0 {
		t.Fatal("no `install gitleaks` step with a VERSION in ci.yml")
	}
	for _, m := range all {
		if m[1] != secretscan.GitleaksVersion {
			t.Errorf("ci.yml installs gitleaks %s, secretscan.GitleaksVersion pins %s", m[1], secretscan.GitleaksVersion)
		}
	}
}

// A production change that fails this test: windows-measure.yml gets another job than hooks, tests-platform and
// tests-e2e, or one of them turns into a measurement again (continue-on-error, a pull_request skip, -race), or
// tests-platform stops calling ci/platform-tests.sh or tests-e2e stops running the e2e tests with uv.
func TestWindowsGate(t *testing.T) {
	all := jobs(stripComments(read(t, ".github", "workflows", "windows-measure.yml")))
	names := make([]string, 0, len(all))
	for name := range all {
		names = append(names, name)
	}
	slices.Sort(names)
	if want := []string{"hooks", "tests-e2e", "tests-platform"}; !slices.Equal(names, want) {
		t.Fatalf("windows-measure.yml jobs = %q, want %q", names, want)
	}
	for name, body := range all {
		assertNotContains(t, "job "+name, body, "continue-on-error", "if: github.event_name != 'pull_request'", "-race")
	}
	assertContains(t, "job tests-platform", all["tests-platform"], "run: ci/platform-tests.sh", "shell: bash")
	assertContains(t, "job tests-e2e", all["tests-e2e"], "go test -shuffle=on -tags e2e ./e2e/", "astral-sh/setup-uv@")
}

// pathsUnder returns the entries of `paths:` under one trigger of an `on:` block.
func pathsUnder(t *testing.T, block, trigger string) []string {
	t.Helper()
	_, rest, found := strings.Cut(block, "\n  "+trigger+":\n")
	if !found {
		t.Fatalf("on: block has no %s trigger", trigger)
	}
	var out []string
	for _, line := range strings.Split(rest, "\n") {
		if !strings.HasPrefix(line, "    ") {
			break // the next trigger ends this one
		}
		if p, ok := strings.CutPrefix(line, "      - "); ok {
			out = append(out, p)
		}
	}
	return out
}

// A production change that fails this test: a platform path (code, pack, e2e, go.mod) or the gate's own scripts
// and workflow drop out of the pull_request or push paths of windows-measure.yml, so a change that can break
// Windows merges without the gate, or a script the gate no longer uses keeps triggering it.
func TestWindowsGateTriggers(t *testing.T) {
	block := onBlock(t, stripComments(read(t, ".github", "workflows", "windows-measure.yml")))
	for _, trigger := range []string{"pull_request", "push"} {
		got := pathsUnder(t, block, trigger)
		for _, want := range []string{"cmd/**", "internal/**", "pack/**", "e2e/**", "go.mod", "go.sum", "ci/platform-tests.sh", "ci/windows-measure.sh", ".github/workflows/windows-measure.yml"} {
			if !slices.Contains(got, want) {
				t.Errorf("windows-measure.yml %s paths = %q, missing %q", trigger, got, want)
			}
		}
		for _, gone := range []string{"ci/go-shard.sh", "ci/measure-outcome.sh"} {
			if slices.Contains(got, gone) {
				t.Errorf("windows-measure.yml %s paths still name %q", trigger, gone)
			}
		}
	}
}

func assertNotContains(t *testing.T, what, text string, needles ...string) {
	t.Helper()
	for _, n := range needles {
		if strings.Contains(text, n) {
			t.Errorf("%s contains %q", what, n)
		}
	}
}

// gitleaksTestPackages are the ./internal/<pkg>/ dirs that hold a *gitleaks_test.go file.
func gitleaksTestPackages(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(repoRoot(t), "internal", "*", "*gitleaks*_test.go"))
	if err != nil || len(files) == 0 {
		t.Fatalf("COULD NOT CHECK: no gitleaks test files (%v)", err)
	}
	var pkgs []string
	for _, f := range files {
		pkg := "./internal/" + filepath.Base(filepath.Dir(f)) + "/"
		if !slices.Contains(pkgs, pkg) {
			pkgs = append(pkgs, pkg)
		}
	}
	return pkgs
}

// A production change that fails this test: a package with a real-gitleaks test that the go test
// step of the secret-scan job does not run, so the test skips in every CI job (no other job has gitleaks).
func TestCISecretScanJobRunsEveryGitleaksTestPackage(t *testing.T) {
	steps := stepsOf(ciJob(t, "secret-scan"))
	at := stepIndex(steps, "- run: go test -race -shuffle=on ./internal/checkpointscan/...")
	if at < 0 {
		t.Fatal("secret-scan: no go test step")
	}
	run := strings.SplitN(steps[at], "\n", 2)[0]
	for _, pkg := range gitleaksTestPackages(t) {
		if !strings.Contains(run+" ", pkg+" ") && !strings.Contains(run, pkg+"...") {
			t.Errorf("secret-scan go test step %q does not run %s", strings.TrimSpace(run), pkg)
		}
	}
}
