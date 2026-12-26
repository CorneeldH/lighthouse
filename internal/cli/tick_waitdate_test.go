package cli

import (
	"bytes"
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/forge/forgetest"
	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/waitdate"
)

// Classification: wiring through a fake GitHub. These tests fail if the tick tail stops running
// the wait-date sweep for each ticked repo, or lets a failed sweep skip the steps after it or
// leave the tick green.

const waitExternal = "blocked_external"

func waitRepo(slug string) repoconfig.Repo {
	return repoconfig.Repo{Slug: slug, Labels: repoconfig.Labels{BlockedExternal: waitExternal, NeedsAction: "needs_action"}}
}

func waitIssue(label string) map[string]any {
	return map[string]any{"number": 7, "title": "t", "state": "open",
		"labels": []any{map[string]any{"name": label}}}
}

func waitSetup(t *testing.T) (*forgetest.Server, tickEnv, repoconfig.Repo, map[string]forge.Forge) {
	t.Helper()
	env, _ := tickFixture(t)
	env.Now = func() time.Time { return time.Date(2027, time.January, 14, 12, 0, 0, 0, time.Local) }
	srv := fakeForge(t, &env)
	srv.Roles = map[string]string{"lh-admin": "admin"}
	srv.Issues = map[int]map[string]any{7: waitIssue(waitExternal)}
	srv.Comments = map[int][]map[string]any{7: {{"id": 1, "body": waitdate.Render(waitdate.Wait{Form: waitdate.FormUntil, Date: "2027-01-13"}),
		"user": map[string]any{"login": "lh-admin"}}}}
	repo := waitRepo("o/r")
	return srv, env, repo, map[string]forge.Forge{repo.Slug: botForge(t, env, repo).Forge}
}

func TestSweepWaitDatesReleases(t *testing.T) {
	srv, env, repo, ticked := waitSetup(t)
	var errOut bytes.Buffer
	if failed := sweepWaitDates(context.Background(), env, []repoconfig.Repo{repo}, ticked, &errOut); failed {
		t.Fatalf("failed: %s", errOut.String())
	}
	if !strings.Contains(errOut.String(), "lighthouse: wait date o/r#7: ") {
		t.Errorf("errOut = %q", errOut.String())
	}
	if n := len(srv.Posts); n < 2 {
		t.Errorf("posts = %d, want a comment and a label removal", n)
	}
}

func TestSweepWaitDatesFailureIsRed(t *testing.T) {
	srv, env, repo, ticked := waitSetup(t)
	srv.Fail = map[string]int{"POST /repos/o/r/issues/7/comments": http.StatusInternalServerError}
	var errOut bytes.Buffer
	if failed := sweepWaitDates(context.Background(), env, []repoconfig.Repo{repo}, ticked, &errOut); !failed {
		t.Error("a failed comment did not make the sweep red")
	}
}

func TestSweepWaitDatesRepoWithoutForgeIsSkipped(t *testing.T) {
	_, env, repo, _ := waitSetup(t)
	var errOut bytes.Buffer
	if failed := sweepWaitDates(context.Background(), env, []repoconfig.Repo{repo}, nil, &errOut); failed || errOut.Len() != 0 {
		t.Errorf("a repo without a forge is the tick's report, not the sweep's: failed %v, %q", failed, errOut.String())
	}
}

func TestRunTickTailRunsWaitSweep(t *testing.T) {
	srv, env, repo, ticked := waitSetup(t)
	_, dbPath := tickFixture(t)
	var errOut bytes.Buffer
	runTickTail(context.Background(), env, openStore(t, dbPath), hostconfig.Dispatch{},
		[]repoconfig.Loaded{{Repo: repo}}, tickGather{ticked: ticked}, &errOut)
	if !strings.Contains(errOut.String(), "wait date o/r#7") || len(srv.Posts) < 2 {
		t.Errorf("the tail did not sweep: posts %d, errOut %q", len(srv.Posts), errOut.String())
	}
}

// A failed sweep turns the tail red and holds nothing back: the next repo is still swept.
func TestRunTickTailFailedWaitSweepIsRedAndGoesOn(t *testing.T) {
	srv, env, repo, ticked := waitSetup(t)
	srv.Fail = map[string]int{"POST /repos/o/r/issues/7/comments": http.StatusInternalServerError}
	second := waitRepo("o/s")
	ticked[second.Slug] = ticked[repo.Slug] // a second repo on the same fake: its issue 7 fails too, but is tried
	_, dbPath := tickFixture(t)
	var errOut bytes.Buffer
	failed := runTickTail(context.Background(), env, openStore(t, dbPath), hostconfig.Dispatch{},
		[]repoconfig.Loaded{{Repo: repo}, {Repo: second}}, tickGather{ticked: ticked}, &errOut)
	if !failed {
		t.Error("the tail is green after a failed wait sweep")
	}
	if !strings.Contains(errOut.String(), "wait date o/r#7") || !strings.Contains(errOut.String(), "wait date o/s") {
		t.Errorf("a repo was not swept: %q", errOut.String())
	}
}
