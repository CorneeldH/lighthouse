package citestduration_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/scheduled"
	"github.com/CorneeldH/lighthouse/internal/scheduled/citestduration"
)

// Classification: io (the forge, faked in memory). These tests fail if the job opens an issue at
// or below the threshold or for fewer than three runs, opens a second issue for one job, fails on
// a missing job log, misses a job that runs tests under another name, ignores the fallback to pull
// request runs for one job, or touches the checks.

const bot = "lh-bot"

type fakeForge struct {
	forge.Forge
	kind        string
	runs        map[string][]forge.JobRun // by event
	calls       []string
	issues      []forge.Issue
	labels      []string
	created     []forge.NewIssue
	edited      map[int]string
	editedTitle map[int]string
	log         string
	logErr      error
	checkCalls  int
	nextIssue   int
	jobRunsErr  error
	prRunsErr   error
	branchesGot []string
}

func newFake() *fakeForge {
	return &fakeForge{kind: "github", runs: map[string][]forge.JobRun{}, edited: map[int]string{}, editedTitle: map[int]string{}, nextIssue: 100}
}

func (f *fakeForge) Kind() string                          { return f.kind }
func (f *fakeForge) Login(context.Context) (string, error) { return bot, nil }
func (f *fakeForge) JobRuns(_ context.Context, branch, event string, limit int) ([]forge.JobRun, error) {
	f.calls = append(f.calls, event)
	f.branchesGot = append(f.branchesGot, branch)
	if event == "pull_request" && f.prRunsErr != nil {
		return nil, f.prRunsErr
	}
	return f.runs[event], f.jobRunsErr
}
func (f *fakeForge) JobLog(context.Context, int64) (string, error) { return f.log, f.logErr }
func (f *fakeForge) Checks(context.Context, int) ([]forge.Check, error) {
	f.checkCalls++
	return nil, nil
}
func (f *fakeForge) ListIssues(_ context.Context, fl forge.IssueFilter) ([]forge.Issue, error) {
	var out []forge.Issue
	for _, is := range f.issues {
		if is.State == fl.State && slices.Contains(is.Labels, fl.Label) {
			out = append(out, is)
		}
	}
	return out, nil
}
func (f *fakeForge) Labels(context.Context) ([]string, error) { return f.labels, nil }
func (f *fakeForge) CreateLabel(_ context.Context, name, _ string) error {
	f.labels = append(f.labels, name)
	return nil
}
func (f *fakeForge) CreateIssue(_ context.Context, in forge.NewIssue) (forge.Issue, error) {
	f.nextIssue++
	f.created = append(f.created, in)
	is := forge.Issue{Number: f.nextIssue, Title: in.Title, Body: in.Body, Labels: in.Labels, State: "open", Author: bot}
	f.issues = append(f.issues, is)
	return is, nil
}
func (f *fakeForge) EditIssue(_ context.Context, n int, e forge.IssueEdit) (forge.Issue, error) {
	f.edited[n] = *e.Body
	if e.Title != nil {
		f.editedTitle[n] = *e.Title
	}
	for i := range f.issues {
		if f.issues[i].Number == n {
			f.issues[i].Body = *e.Body
		}
	}
	return forge.Issue{Number: n}, nil
}

// addRuns registers n runs of job name, each of d, newest first, under event.
func (f *fakeForge) addRuns(event, name string, n int, d time.Duration) {
	for i := range n {
		f.runs[event] = append(f.runs[event], forge.JobRun{Name: name, Job: int64(900 - i), Duration: d,
			RunURL: "https://example.test/runs/" + string(rune('a'+i))})
	}
}

func job(t *testing.T) scheduled.Direct {
	t.Helper()
	j, ok := scheduled.Lookup(citestduration.Name)
	if !ok {
		t.Fatal("ci-test-duration is not registered")
	}
	d, ok := j.(scheduled.Direct)
	if !ok {
		t.Fatalf("job %T is no scheduled.Direct", j)
	}
	return d
}

func env(t *testing.T, f *fakeForge, language, toml string) scheduled.Env {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "lighthouse.toml"), []byte(toml), 0o644); err != nil {
		t.Fatal(err)
	}
	return scheduled.Env{Repo: repoconfig.Repo{Dir: dir, Slug: "o/r", Language: language, DefaultBranch: "trunk"}, Forge: f, Now: time.Now()}
}

const fourMinutes = "[ci]\ntest_duration_warn_minutes = 4\n"

func TestGateSkipsOnInf(t *testing.T) {
	f := newFake()
	v, err := job(t).Gate(context.Background(), env(t, f, "en", "[ci]\ntest_duration_warn_minutes = \"inf\"\n"))
	if err != nil || v.Skip != "monitoring off (inf)" {
		t.Fatalf("Gate = %+v, %v; want skip monitoring off (inf)", v, err)
	}
}

func TestGateSkipsOnGitLabAndErrorsWithoutForge(t *testing.T) {
	f := newFake()
	f.kind = "gitlab"
	if v, err := job(t).Gate(context.Background(), env(t, f, "en", fourMinutes)); err != nil || v.Skip == "" {
		t.Fatalf("gitlab Gate = %+v, %v; want a skip", v, err)
	}
	e := env(t, f, "en", fourMinutes)
	e.Forge = nil
	if _, err := job(t).Gate(context.Background(), e); err == nil {
		t.Error("Gate without forge: want an error")
	}
}

func TestNoIssueBelowOrAtThreshold(t *testing.T) {
	f := newFake()
	f.addRuns("", "test", 5, 4*time.Minute)
	if err := job(t).Run(context.Background(), nil, env(t, f, "en", fourMinutes)); err != nil {
		t.Fatal(err)
	}
	if len(f.created) != 0 {
		t.Errorf("created %d issues at exactly the threshold, want 0", len(f.created))
	}
}

func TestOpensIssueWithDurationThresholdAndRunLink(t *testing.T) {
	f := newFake()
	f.addRuns("", "test", 5, 6*time.Minute)
	f.log = "2026-01-01T10:00:00.1234567Z ===== slowest 10 durations =====\n" +
		"2026-01-01T10:00:00.1234567Z 3.20s call     tests/test_a.py::test_slow\n"
	if err := job(t).Run(context.Background(), nil, env(t, f, "en", fourMinutes)); err != nil {
		t.Fatal(err)
	}
	if len(f.created) != 1 {
		t.Fatalf("created %d issues, want 1", len(f.created))
	}
	in := f.created[0]
	m, ok := citestduration.ParseMarker(in.Body)
	if !ok || m.Job != "test" {
		t.Errorf("marker = %+v, %v; want job test", m, ok)
	}
	for _, want := range []string{"6.0 minutes", "4.0 minutes", "5 runs", "https://example.test/runs/a", "tests/test_a.py::test_slow", "split"} {
		if !strings.Contains(in.Body, want) {
			t.Errorf("body lacks %q:\n%s", want, in.Body)
		}
	}
	if !slices.Equal(in.Labels, []string{citestduration.Label}) {
		t.Errorf("labels = %v, want [%s]", in.Labels, citestduration.Label)
	}
	if !slices.Contains(f.labels, citestduration.Label) {
		t.Error("label not created")
	}
	if f.branchesGot[0] != "trunk" {
		t.Errorf("branch = %q, want the default branch trunk", f.branchesGot[0])
	}
}

func TestDutchText(t *testing.T) {
	f := newFake()
	f.addRuns("", "test", 3, 6*time.Minute)
	if err := job(t).Run(context.Background(), nil, env(t, f, "nl", fourMinutes)); err != nil {
		t.Fatal(err)
	}
	if len(f.created) != 1 || !strings.Contains(f.created[0].Body, "gesplitst") {
		t.Fatalf("created = %+v, want one Dutch issue", f.created)
	}
}

// assertTitlesCarry fails unless titles holds exactly one title and it contains want.
func assertTitlesCarry(t *testing.T, titles map[int]string, want string) {
	t.Helper()
	if len(titles) != 1 {
		t.Errorf("edited titles = %v, want the title of the one update", titles)
	}
	for _, title := range titles {
		if !strings.Contains(title, want) {
			t.Errorf("updated title %q does not carry the new median %s", title, want)
		}
	}
}

func TestSecondOverrunUpdatesNotCreates(t *testing.T) {
	f := newFake()
	f.addRuns("", "test", 5, 6*time.Minute)
	e := env(t, f, "en", fourMinutes)
	for i := range 2 {
		if err := job(t).Run(context.Background(), nil, e); err != nil {
			t.Fatal(err)
		}
		if i == 0 { // the job got slower: the title carries the median, so it must follow
			f.runs = map[string][]forge.JobRun{}
			f.addRuns("", "test", 5, 8*time.Minute)
		}
	}
	assertTitlesCarry(t, f.editedTitle, "8.0")
	if len(f.created) != 1 || len(f.edited) != 1 {
		t.Fatalf("created %d, edited %d; want 1 and 1", len(f.created), len(f.edited))
	}
	for _, body := range f.edited {
		if _, ok := citestduration.ParseMarker(body); !ok {
			t.Errorf("updated body lost its marker on line 1:\n%s", body)
		}
	}
}

func TestFewerThanThreeRunsNoIssue(t *testing.T) {
	f := newFake()
	f.addRuns("", "test", 2, 30*time.Minute)
	if err := job(t).Run(context.Background(), nil, env(t, f, "en", fourMinutes)); err != nil {
		t.Fatal(err)
	}
	if len(f.created) != 0 {
		t.Errorf("created %d issues for 2 runs, want 0", len(f.created))
	}
}

func TestZeroDurationsDoNotCount(t *testing.T) {
	f := newFake()
	f.addRuns("", "test", 2, 30*time.Minute)
	f.addRuns("", "test", 1, 0)
	if err := job(t).Run(context.Background(), nil, env(t, f, "en", fourMinutes)); err != nil {
		t.Fatal(err)
	}
	if len(f.created) != 0 {
		t.Errorf("created %d issues, want 0: only 2 of 3 runs have a duration", len(f.created))
	}
}

func TestNoSlowTestsInLogIsNotAnError(t *testing.T) {
	for name, tc := range map[string]struct {
		log string
		err error
	}{
		"no block": {log: "plain log\n"},
		"no log":   {err: forge.ErrNoJobLog},
		"wrapped":  {err: errors.Join(errors.New("x"), forge.ErrNoJobLog)},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFake()
			f.addRuns("", "test", 3, 6*time.Minute)
			f.log, f.logErr = tc.log, tc.err
			if err := job(t).Run(context.Background(), nil, env(t, f, "en", fourMinutes)); err != nil {
				t.Fatalf("Run = %v, want nil", err)
			}
			if len(f.created) != 1 || strings.Contains(f.created[0].Body, "Slowest tests") {
				t.Fatalf("created = %+v, want one issue without a test list", f.created)
			}
		})
	}
}

func TestFallbackToPullRequestRunsSaysSo(t *testing.T) {
	f := newFake()
	f.addRuns("pull_request", "test", 3, 6*time.Minute)
	if err := job(t).Run(context.Background(), nil, env(t, f, "en", fourMinutes)); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(f.calls, []string{"", "pull_request"}) {
		t.Errorf("JobRuns events = %q, want default then pull_request", f.calls)
	}
	if len(f.created) != 1 || !strings.Contains(f.created[0].Body, "merged pull requests") {
		t.Fatalf("created = %+v, want one issue that names the PR runs", f.created)
	}
}

// workflow writes a workflow file into the checkout of e.
func workflow(t *testing.T, e scheduled.Env, file, text string) {
	t.Helper()
	dir := filepath.Join(e.Repo.Dir, ".github", "workflows")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, file), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// reported lists the jobs the created issues are about, sorted.
func reported(t *testing.T, f *fakeForge) []string {
	t.Helper()
	var out []string
	for _, in := range f.created {
		m, ok := citestduration.ParseMarker(in.Body)
		if !ok {
			t.Fatalf("issue without a marker:\n%s", in.Body)
		}
		out = append(out, m.Job)
	}
	slices.Sort(out)
	return out
}

func TestDefaultBranchRunsWinOverPullRequestRuns(t *testing.T) {
	f := newFake()
	f.addRuns("", "test", 3, 1*time.Minute)
	f.addRuns("pull_request", "test", 5, 30*time.Minute)
	if err := job(t).Run(context.Background(), nil, env(t, f, "en", fourMinutes)); err != nil {
		t.Fatal(err)
	}
	if len(f.created) != 0 {
		t.Errorf("created %+v, want none: the default branch is fast", f.created)
	}
}

func TestFallbackIsPerJob(t *testing.T) {
	f := newFake()
	f.addRuns("", "e2e-test", 5, 6*time.Minute)
	f.addRuns("", "rare-test", 1, 1*time.Minute)
	f.addRuns("pull_request", "unit-test", 5, 7*time.Minute)
	f.addRuns("pull_request", "rare-test", 3, 8*time.Minute)
	if err := job(t).Run(context.Background(), nil, env(t, f, "en", fourMinutes)); err != nil {
		t.Fatal(err)
	}
	if got := reported(t, f); !slices.Equal(got, []string{"e2e-test", "rare-test", "unit-test"}) {
		t.Fatalf("reported %q, want e2e-test, rare-test and unit-test", got)
	}
	for _, in := range f.created {
		m, _ := citestduration.ParseMarker(in.Body)
		if got, want := strings.Contains(in.Body, "merged pull requests"), m.Job != "e2e-test"; got != want {
			t.Errorf("%s: names the pull request runs = %v, want %v", m.Job, got, want)
		}
	}
}

// addJob registers three slow runs on the default branch of job name in workflow file.
func (f *fakeForge) addJob(file, name string) {
	for range 3 {
		f.runs[""] = append(f.runs[""], forge.JobRun{Workflow: file, Name: name, Job: 1, Duration: 6 * time.Minute})
	}
}

func TestJobThatRunsTestsCountsWhateverItsName(t *testing.T) {
	f := newFake()
	for _, name := range []string{"canary", "Pack (ubuntu, 3.12)", "shard 2 of 4", "ubuntu", "web", "call / browser", "call / docs", "off"} {
		f.addJob("ci.yml", name)
	}
	f.addJob("build.yml", "canary build")
	f.addJob("build.yml", "web")
	e := env(t, f, "en", fourMinutes)
	workflow(t, e, "ci.yml", `on: push
jobs:
  canary:
    steps:
      - uses: actions/checkout@v4
      - name: hidden by a step name
        run: |
          set -e
          go test -tags canary ./internal/install
  pack:
    name: Pack
    strategy: {matrix: {os: [ubuntu], py: ["3.12"]}}
    steps:
      - run: uv sync && uv run pytest -n auto
  sharded:
    name: shard ${{ matrix.n }} of 4
    steps:
      - run: npx vitest --shard
  anyname:
    name: ${{ matrix.os }}
    steps:
      - run: go test ./...
  web:
    steps:
      - run: npm run build
  off:
    steps:
      - run: go build ./...
      - if: ${{ false }}
        run: go test ./...
  call:
    uses: ./.github/workflows/called.yaml
`)
	workflow(t, e, "called.yaml", `on: workflow_call
jobs:
  browser:
    steps:
      - run: npm --prefix web run e2e
  docs:
    steps:
      - run: make html
`)
	workflow(t, e, "build.yml", "jobs:\n  web:\n    steps:\n      - run: npm ci\n")
	if err := job(t).Run(context.Background(), nil, e); err != nil {
		t.Fatal(err)
	}
	want := []string{"Pack (ubuntu, 3.12)", "call / browser", "canary", "shard 2 of 4", "ubuntu"}
	if got := reported(t, f); !slices.Equal(got, want) {
		t.Errorf("reported %q, want %q", got, want)
	}
}

func TestWhichCommandsRunTests(t *testing.T) {
	for script, want := range map[string]bool{
		"go test ./...":                            true,
		"go -C tools test ./...":                   true,
		"CI=1 LH=\"$PWD/a b\" npm run e2e":         true,
		"npm test":                                 true,
		"npm run test:unit -- --run":               true,
		"uv run --with pytest pytest -k install":   true,
		"uv run \\\n  pytest -q":                   true,
		"python -m pytest":                         true,
		"python3 -m unittest discover":             true,
		"npx playwright test":                      true,
		"node --test \"a/*.test.mjs\"":             true,
		"./gradlew --info test":                    true,
		"(cd web && yarn test)":                    true,
		"go build ./... || go test ./...":          true,
		"echo 'go test ./...'":                     false,
		"go build ./... # go test runs elsewhere":  false,
		"# pytest":                                 false,
		"# lint here; go test runs elsewhere":      false,
		"pip install pytest":                       false,
		"npx playwright install --with-deps":       false,
		"npm install @x/test-utils":                false,
		"go install gotest.tools/gotestsum@latest": false,
		"cat test/pytest.log":                      false,
		"make html":                                false,
		"":                                         false,
	} {
		t.Run(script, func(t *testing.T) {
			f := newFake()
			f.addJob("ci.yml", "job")
			e := env(t, f, "en", fourMinutes)
			workflow(t, e, "ci.yml", "jobs:\n  job:\n    steps:\n      - run: |\n          "+strings.ReplaceAll(script, "\n", "\n          ")+"\n")
			if err := job(t).Run(context.Background(), nil, e); err != nil {
				t.Fatal(err)
			}
			if got := len(f.created) == 1; got != want {
				t.Errorf("counts as a test job = %v, want %v", got, want)
			}
		})
	}
}

func TestPullRequestErrorKeepsTheDefaultBranch(t *testing.T) {
	f := newFake()
	f.addRuns("", "test", 5, 6*time.Minute)
	f.prRunsErr = errors.New("boom")
	if err := job(t).Run(context.Background(), nil, env(t, f, "en", fourMinutes)); err == nil || !strings.Contains(err.Error(), "boom") {
		t.Errorf("Run = %v, want the error of the pull request runs", err)
	}
	if len(f.created) != 1 {
		t.Errorf("created %d issues, want the one of the default branch", len(f.created))
	}
}

func TestBrokenWorkflowIsReportedAndTheRestCounts(t *testing.T) {
	f := newFake()
	f.addJob("ci.yml", "canary")
	e := env(t, f, "en", fourMinutes)
	workflow(t, e, "broken.yml", "jobs: [\n")
	workflow(t, e, "ci.yml", "jobs:\n  canary:\n    steps:\n      - run: go test ./...\n")
	err := job(t).Run(context.Background(), nil, e)
	if err == nil || !strings.Contains(err.Error(), "broken.yml") {
		t.Errorf("Run = %v, want an error that names broken.yml", err)
	}
	if got := reported(t, f); !slices.Equal(got, []string{"canary"}) {
		t.Errorf("reported %q, want canary", got)
	}
}

func TestJobNamesAreExact(t *testing.T) {
	f := newFake()
	f.addRuns("", "unit", 3, 6*time.Minute)
	f.addRuns("", "test", 3, 6*time.Minute)
	toml := fourMinutes + "test_job_names = [\"unit\"]\n"
	if err := job(t).Run(context.Background(), nil, env(t, f, "en", toml)); err != nil {
		t.Fatal(err)
	}
	if len(f.created) != 1 {
		t.Fatalf("created %d issues, want 1 (only unit)", len(f.created))
	}
	if m, _ := citestduration.ParseMarker(f.created[0].Body); m.Job != "unit" {
		t.Errorf("job = %q, want unit", m.Job)
	}
}

func TestJobRunsErrorIsReturned(t *testing.T) {
	f := newFake()
	f.jobRunsErr = errors.New("boom")
	if err := job(t).Run(context.Background(), nil, env(t, f, "en", fourMinutes)); err == nil {
		t.Error("Run = nil, want the forge error")
	}
}

func TestRunNeverTouchesChecks(t *testing.T) {
	f := newFake()
	f.addRuns("", "test", 5, 6*time.Minute)
	if err := job(t).Run(context.Background(), nil, env(t, f, "en", fourMinutes)); err != nil {
		t.Fatal(err)
	}
	if f.checkCalls != 0 {
		t.Errorf("Checks called %d times, want 0", f.checkCalls)
	}
}

func TestMarkerRoundTrip(t *testing.T) {
	m := citestduration.Marker{Kind: citestduration.Name, Version: 1, Job: "test <a&b>"}
	got, ok := citestduration.ParseMarker(m.String() + "\n\nbody")
	if !ok || got != m {
		t.Errorf("ParseMarker = %+v, %v; want %+v", got, ok, m)
	}
	for _, bad := range []string{
		"text\n" + m.String(),
		citestduration.Marker{Kind: "other", Job: "x"}.String(),
		citestduration.Marker{Kind: citestduration.Name}.String(),
		"<!-- lighthouse: {nope} -->",
	} {
		if _, ok := citestduration.ParseMarker(bad); ok {
			t.Errorf("ParseMarker(%q) ok, want not ok", bad)
		}
	}
}

func TestParseSlowest(t *testing.T) {
	log := "2026-01-01T10:00:00.1234567Z collected 3 items\n" +
		"2026-01-01T10:00:01.0000000Z ============ slowest 3 durations ============\n" +
		"2026-01-01T10:00:01.0000000Z 12.34s call     tests/test_a.py::test_one\n" +
		"2026-01-01T10:00:01.0000000Z 0.50s setup    tests/test_b.py::test_two[param 1]\n" +
		"2026-01-01T10:00:01.0000000Z 0.10s teardown tests/test_c.py::test_three\n" +
		"2026-01-01T10:00:01.0000000Z (1 durations < 0.005s hidden)\n" +
		"2026-01-01T10:00:02.0000000Z 9.99s call     tests/after.py::test_after_block\n"
	got := citestduration.ParseSlowest(log, 2)
	want := []string{"12.34s call tests/test_a.py::test_one", "0.50s setup tests/test_b.py::test_two[param 1]"}
	if !slices.Equal(got, want) {
		t.Errorf("ParseSlowest(n=2) = %q, want %q", got, want)
	}
	if all := citestduration.ParseSlowest(log, 10); len(all) != 3 {
		t.Errorf("ParseSlowest(n=10) = %q, want 3 lines (block ends at the hidden note)", all)
	}
	if none := citestduration.ParseSlowest("12.34s call a::b\nno block\n", 5); len(none) != 0 {
		t.Errorf("ParseSlowest without a block = %q, want none", none)
	}
}
