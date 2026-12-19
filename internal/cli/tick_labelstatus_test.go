package cli

import (
	"bytes"
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/dispatch"
	"github.com/CorneeldH/lighthouse/internal/forge/forgetest"
)

// labelModeRepo is a lighthouse.toml of o/r in label mode: no [forge.board].
const labelModeRepo = `[forge]
repo = "o/r"
status = "labels"

[controller]

[usage_guard]
controller = true
`

// handClosed is a fake GitHub with issue 3 of o/r closed by hand, without a run, that still
// carries the controller status label; the issue was updated an hour ago, inside the closed
// window of BoardItems (which reads the wall clock).
func handClosed(t *testing.T, env *tickEnv) *forgetest.Server {
	t.Helper()
	srv := fakeForge(t, env)
	updated := time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)
	srv.Issues = map[int]map[string]any{3: forgetest.RESTIssue(3, "closed", updated, "bug", "controller")}
	env.Now = func() time.Time { return t0 }
	return srv
}

// issueLabels are the label names the server holds on issue n.
func issueLabels(srv *forgetest.Server, n int) []string {
	var out []string
	for _, l := range srv.Issues[n]["labels"].([]any) {
		out = append(out, l.(map[string]any)["name"].(string))
	}
	return out
}

// Classification: io (tick against a fake forge). Fails when one tick does not remove the status
// label of an issue closed by hand in label mode, or fails the tick for it, or starts anything.
func TestTickCleansStatusOfHandClosedIssue(t *testing.T) {
	env, db := tickFixture(t, repoDir(t, labelModeRepo))
	srv := handClosed(t, &env)
	var errOut bytes.Buffer
	if err := tick(context.Background(), env, db, &errOut); err != nil {
		t.Fatalf("tick = %v\n%s", err, errOut.String())
	}
	if want := "lighthouse: gathered o/r: 0 items (first)\n"; errOut.String() != want {
		t.Errorf("errOut = %q; want %q", errOut.String(), want)
	}
	if got := issueLabels(srv, 3); !reflect.DeepEqual(got, []string{"bug"}) {
		t.Errorf("labels of issue 3 = %q; want [bug]", got)
	}
	if got, want := writes(srv), []string{"/repos/o/r/issues/3/labels"}; !reflect.DeepEqual(got, want) {
		t.Errorf("writes = %q; want %q", got, want)
	}
	if s := tickState(t, openStore(t, db), "o/r"); s.Fingerprint == "" {
		t.Errorf("tick state = %+v; want a fingerprint after the cleanup", s)
	}
}

// Classification: io (tick against a fake forge). Fails when a failed cleanup fails the tick,
// or saves the fingerprint, so the next tick would not be due and the label would stay.
func TestTickFailedStatusCleanupPlansAgain(t *testing.T) {
	env, db := tickFixture(t, repoDir(t, labelModeRepo))
	srv := handClosed(t, &env)
	srv.Fail = map[string]int{"PUT /repos/o/r/issues/3/labels": 500}
	var errOut bytes.Buffer
	if err := tick(context.Background(), env, db, &errOut); err != nil {
		t.Fatalf("tick = %v; want no error for a failed cleanup\n%s", err, errOut.String())
	}
	if !strings.Contains(errOut.String(), "lighthouse: o/r#3: status label not removed: board: ") {
		t.Errorf("errOut = %q; want the failed cleanup logged", errOut.String())
	}
	conn := openStore(t, db)
	if s := tickState(t, conn, "o/r"); !reflect.DeepEqual(s, dispatch.TickState{}) {
		t.Errorf("tick state = %+v after a failed cleanup; want none", s)
	}

	srv.Fail = nil
	env.Now = func() time.Time { return t0.Add(time.Minute) }
	errOut.Reset()
	if err := tick(context.Background(), env, db, &errOut); err != nil {
		t.Fatalf("second tick = %v\n%s", err, errOut.String())
	}
	if want := "lighthouse: gathered o/r: 0 items (first)\n"; errOut.String() != want {
		t.Errorf("second tick: errOut = %q; want %q", errOut.String(), want)
	}
	if got := issueLabels(srv, 3); !reflect.DeepEqual(got, []string{"bug"}) {
		t.Errorf("labels of issue 3 = %q; want [bug] after the second tick", got)
	}
}

// Classification: io (Review Focus: a reopened issue with a stale 3-controller). Fails when an
// issue the tick cleaned on close comes back in Controller after a reopen: the tick would start
// it (the fixture's workplace fails the test on any start).
func TestTickReopenedIssueAfterCleanupIsNotController(t *testing.T) {
	env, db := tickFixture(t, repoDir(t, labelModeRepo))
	srv := handClosed(t, &env)
	var errOut bytes.Buffer
	if err := tick(context.Background(), env, db, &errOut); err != nil {
		t.Fatalf("tick = %v\n%s", err, errOut.String())
	}
	srv.Issues[3]["state"] = "open"
	srv.Issues[3]["updated_at"] = time.Now().UTC().Format(time.RFC3339)
	env.Now = func() time.Time { return t0.Add(time.Minute) }
	errOut.Reset()
	if err := tick(context.Background(), env, db, &errOut); err != nil {
		t.Fatalf("tick after the reopen = %v\n%s", err, errOut.String())
	}
	if strings.Contains(errOut.String(), "gathered o/r: 1 items") {
		t.Errorf("errOut = %q; want the reopened issue out of the controller", errOut.String())
	}
	if got := writes(srv); len(got) != 1 {
		t.Errorf("writes = %q; want only the cleanup of the first tick", got)
	}
}

// Classification: io (end-to-end tick against a fake forge in label mode). Fails when a repo
// without [forge.board] and with status = "labels" is not served, or when an open issue with the
// controller status label does not start a run.
func TestTickLabelStatusPicksUpController(t *testing.T) {
	env, db := tickFixture(t, repoDir(t, labelModeRepo))
	srv, w := startable(t, &env)
	updated := t0.Add(-time.Hour).UTC().Format(time.RFC3339)
	srv.Issues = map[int]map[string]any{7: forgetest.RESTIssue(7, "open", updated, "controller")}
	srv.BoardNodes = nil
	var errOut bytes.Buffer
	if err := tick(context.Background(), env, db, &errOut); err != nil {
		t.Fatalf("tick = %v\n%s", err, errOut.String())
	}
	if want := "lighthouse: gathered o/r: 1 items (first)\n"; errOut.String() != want {
		t.Errorf("errOut = %q; want %q", errOut.String(), want)
	}
	rows := history(t, openStore(t, db), "o/r")
	if len(rows) != 1 || !rows[0].Open || rows[0].Issue != 7 || rows[0].TriggerKey != "start:7" {
		t.Fatalf("runs = %+v; want one open start:7", rows)
	}
	if len(w.spawned()) != 1 {
		t.Errorf("spawned = %d; want one carrier", len(w.spawned()))
	}
}

// Classification: io (tick against a fake forge). Fails when a repo with both status = "labels"
// and a [forge.board] table is served, or when the skip reason does not name both keys.
func TestTickLabelStatusWithBoardTableIsConfigError(t *testing.T) {
	both := labelModeRepo + "\n[forge.board]\nproject_number = 3\n"
	path := repoDir(t, both)
	env, db := tickFixture(t, path)
	fakeForge(t, &env)
	var errOut bytes.Buffer
	err := tick(context.Background(), env, db, &errOut)
	if !errors.Is(err, errSilent) {
		t.Fatalf("err = %v; want errSilent", err)
	}
	out := errOut.String()
	if !strings.Contains(out, "lighthouse: skip "+path+":") || !strings.Contains(out, "forge.status") || !strings.Contains(out, "forge.board") {
		t.Errorf("errOut = %q; want a skip of the repo naming forge.status and forge.board", out)
	}
	if strings.Contains(out, "gathered o/r") {
		t.Errorf("errOut = %q; want the repo not served", out)
	}
}
