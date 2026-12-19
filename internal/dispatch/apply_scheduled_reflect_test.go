package dispatch

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/forge/forgetest"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/runs"
	"github.com/CorneeldH/lighthouse/internal/scheduled"
	reflectjob "github.com/CorneeldH/lighthouse/internal/scheduled/reflect"
	"github.com/CorneeldH/lighthouse/internal/workplace"
)

// Classification: io, as apply_scheduled_finish_test.go, with the real reflect job and the fake
// GitHub of forgetest in place of scheduledtest.Job. The regression surface is focus 6 of #723: a
// reflect round with nothing to decide and no open reflect issue posts nothing, commits nothing,
// and ends through endScheduled as done ("nothing changed") with the window the gate recorded
// still in its verdict, the only place the next window reads its start from.
func TestApplyScheduledFinishEmptyReflectRoundKeepsItsWindow(t *testing.T) {
	r := newFinishRig(t)
	srv, until := reflectRound(t, r)
	r.write(t, reflectResult, "# Reflect\n\n## Skill-kandidaten\n\n## Lessen\n") // lighthouse: allow-language

	res, err := Apply(context.Background(), r.env, []Action{r.action(KindScheduledFinish)})
	if err != nil || len(res.Failed) != 0 {
		t.Fatalf("Apply = %+v, %v", res, err)
	}
	row := r.row(t)
	if row.Open || row.Outcome != runs.Done || row.Reason != "nothing changed" {
		t.Fatalf("row = open %v, %s (%q); want done, nothing changed", row.Open, row.Outcome, row.Reason)
	}
	got, err := scheduled.DecodeRecord(row.Verdict)
	if err != nil || got.Verdict.Window == nil || got.Verdict.Window.Until != until {
		t.Errorf("verdict after the close = %+v, %v; want the window until %s kept", got.Verdict, err, until)
	}
	r.nothingPublished(t, srv)
}

const reflectResult = "reflect-result.md"

// nothingPublished fails when the round posted, pushed, or left its result in the workplace.
func (r *finishRig) nothingPublished(t *testing.T, srv *forgetest.Server) {
	t.Helper()
	if len(srv.Posts) != 0 || len(srv.Issues) != 0 || r.remote.pushes != 0 {
		t.Errorf("writes %v, %d issues, %d pushes; want none", srv.Posts, len(srv.Issues), r.remote.pushes)
	}
	if _, err := os.Lstat(filepath.Join(r.work, reflectResult)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("result after the round: %v, want removed", err)
	}
}

// reflectRound turns the rig's run into a reflect round: the headings committed at its start, a
// verdict with run id and window as the gate records them, and the real reflect job on a fake
// GitHub without reflect issues. It returns the forge and the until of the window.
func reflectRound(t *testing.T, r *finishRig) (*forgetest.Server, string) {
	t.Helper()
	ctx := context.Background()
	headings, err := os.ReadFile(filepath.Join("..", "..", "pack", "core", "headings.toml"))
	if err != nil {
		t.Fatal(err)
	}
	r.write(t, ".lighthouse/headings.toml", string(headings))
	rigGit(t, r.work, "add", "-A")
	rigGit(t, r.work, "commit", "-q", "-m", "headings")
	sha, state, err := scheduled.StartState(ctx, workplace.ExecRunner(), r.work)
	if err != nil {
		t.Fatal(err)
	}
	until := applyNow.Add(-time.Hour).UTC().Format(time.RFC3339)
	v := scheduled.Verdict{RunID: "reflect-20261031T0800", Window: &scheduled.Window{
		NewFrom: "2026-10-17T08:00:00Z", LookbackFrom: "2026-08-02T08:00:00Z", Until: until}}
	rec := scheduled.Record{Verdict: v, MaxRuntime: time.Hour, GitState: state}
	if err := errors.Join(runs.SetStartSHA(ctx, r.db, r.runID, sha), runs.SetVerdict(ctx, r.db, r.runID, rec.Encode())); err != nil {
		t.Fatal(err)
	}
	sched := repoconfig.Schedule{Name: "codebase-map", Job: reflectjob.Name}
	job, err := scheduled.Bind(reflectjob.New(), sched)
	if err != nil {
		t.Fatal(err)
	}
	srv := forgetest.New(t)
	srv.Login = "lighthouse-bot"
	srv.Issues = map[int]map[string]any{}
	client := forge.New(applyRepo, "secret-token")
	client.BaseURL = srv.URL()
	r.env.ScheduledJob = func(string, string) (scheduled.Job, scheduled.Env, error) {
		history, err := runs.History(ctx, r.db, applyRepo)
		return job, scheduled.Env{Repo: repoconfig.Repo{Slug: applyRepo, DefaultBranch: "main", Language: "nl",
			Labels: repoconfig.Labels{NeedsSession: "needs-session"}}, Schedule: sched, Now: applyNow,
			Run: workplace.ExecRunner(), Forge: client, History: history}, err
	}
	return srv, until
}
