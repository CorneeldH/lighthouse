package repopins

import (
	"regexp"
	"strings"
	"testing"
)

const factoryCloseJob = "factory-closes"

// factoryCloseText is factory-close.yml without its comment lines.
func factoryCloseText(t *testing.T) string {
	t.Helper()
	return stripComments(read(t, ".github", "workflows", "factory-close.yml"))
}

// A production change that fails this test: the workflow loses its pull_request trigger or one of
// the types opened, edited, reopened, synchronize (a body edit then no longer re-runs the check).
func TestFactoryCloseWorkflowTriggers(t *testing.T) {
	text := factoryCloseText(t)
	assertContains(t, "factory-close.yml", text, "pull_request:")
	end := strings.Index(text, "jobs:")
	if end < 0 {
		t.Fatal("factory-close.yml has no jobs: key")
	}
	on := text[:end]
	for _, typ := range []string{"opened", "edited", "reopened", "synchronize"} {
		if !regexp.MustCompile(`\b` + typ + `\b`).MatchString(on) {
			t.Errorf("factory-close.yml does not trigger on type %q", typ)
		}
	}
	assertNotContains(t, "factory-close.yml", text, "workflow_run", "needs:")
}

// A production change that fails this test: the job loses its name, the step that runs
// `architecture closes`, or the PR body moves from the environment into the script (an injection).
func TestFactoryCloseWorkflowRunsTheCheck(t *testing.T) {
	job, ok := jobs(factoryCloseText(t))[factoryCloseJob]
	if !ok {
		t.Fatalf("factory-close.yml has no job %q", factoryCloseJob)
	}
	assertContains(t, "job "+factoryCloseJob, job, "PR_BODY: ${{ github.event.pull_request.body }}")
	const call = `printf '%s' "$PR_BODY" | go run ./cmd/lighthouse architecture closes`
	found := false
	for _, block := range runBlocks(job) {
		found = found || strings.Contains(block, call)
		assertNotContains(t, "run script", block, "github.event")
	}
	if !found {
		t.Errorf("job %s has no run step with %s", factoryCloseJob, call)
	}
}

// A production change that fails this test: the checkout takes more than the PR head at depth 1
// with no stored credentials, or the job gains write permissions.
func TestFactoryCloseWorkflowIsLeastPrivilege(t *testing.T) {
	text := factoryCloseText(t)
	assertContains(t, "factory-close.yml", text,
		"permissions:\n  contents: read",
		"ref: ${{ github.event.pull_request.head.sha }}",
		"persist-credentials: false",
		"fetch-depth: 1",
		"go-version-file: go.mod",
		"cancel-in-progress: true")
}
