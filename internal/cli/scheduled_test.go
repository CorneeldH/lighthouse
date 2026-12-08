package cli

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/runs"
	"github.com/CorneeldH/lighthouse/internal/store"
)

// Classification: cli-output and io (SQLite). These tests fail when `lighthouse scheduled`
// words a failure or the empty list differently, scopes to the wrong repos, marks through the
// wrong failure or writes on an invalid --through, exits with the wrong code, or takes the
// single-server lock of serve.

// scheduledFixture writes failed scheduled runs to a fresh database: o/a reflect failed in the
// slots of 15 and 16 November, o/b map-refresh in the slot of 14 November.
func scheduledFixture(t *testing.T) string {
	t.Helper()
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "lighthouse.db")
	st, err := store.OpenShared(ctx, path)
	if err != nil {
		t.Fatalf("OpenShared: %v", err)
	}
	defer func() { _ = st.Close() }()
	for _, f := range []struct{ repo, schedule, slot, reason string }{
		{"o/b", "map-refresh", "20261114T0300", "boom"},
		{"o/a", "reflect", "20261115T0300", "exit 1"},
		{"o/a", "reflect", "20261116T0300", "session timed out"},
	} {
		day, err := time.Parse("20060102T1504", f.slot)
		if err != nil {
			t.Fatal(err)
		}
		r, err := runs.Take(ctx, st.DB, runs.Claim{
			Repo: f.repo, Schedule: f.schedule, SessionID: runs.NewSessionID(), Mode: "start",
			Trigger: "scheduled", TriggerKey: "scheduled:" + f.schedule + ":" + f.slot, Now: day,
		})
		if err != nil {
			t.Fatalf("Take %s %s: %v", f.repo, f.slot, err)
		}
		if err := runs.Release(ctx, st.DB, r.ID, runs.Failed, f.reason, day.Add(10*time.Minute)); err != nil {
			t.Fatalf("Release %s %s: %v", f.repo, f.slot, err)
		}
	}
	return path
}

// scheduledTestEnv points at the database at path, outside a repo, at 17 November 09:00 UTC.
func scheduledTestEnv(path string) scheduledEnv {
	return scheduledEnv{
		DBPath:   func() (string, error) { return path, nil },
		Now:      func() time.Time { return time.Date(2026, 11, 17, 9, 0, 0, 0, time.UTC) },
		RepoSlug: func() (string, error) { return "", errors.New("not in a repo") },
	}
}

// scheduledRoot is a lighthouse root with only the scheduled command, so the command path is
// the one a user sees.
func scheduledRoot(env scheduledEnv) *cobra.Command {
	root := &cobra.Command{Use: "lighthouse", SilenceUsage: true, SilenceErrors: true}
	root.AddCommand(newScheduledCommand(env))
	return root
}

// runScheduled runs `lighthouse scheduled <args>` and returns stdout, stderr and the exit code.
func runScheduled(t *testing.T, env scheduledEnv, args ...string) (string, string, int) {
	t.Helper()
	var out, errOut bytes.Buffer
	root := scheduledRoot(env)
	root.SetOut(&out)
	root.SetErr(&errOut)
	root.SetArgs(append([]string{"scheduled"}, args...))
	code := execute(root, &errOut)
	return out.String(), errOut.String(), code
}

// seenRows returns the rows of scheduled_seen as "repo schedule through at".
func seenRows(t *testing.T, path string) []string {
	t.Helper()
	st, err := store.OpenShared(context.Background(), path)
	if err != nil {
		t.Fatalf("OpenShared: %v", err)
	}
	defer func() { _ = st.Close() }()
	rows, err := st.DB.Query(`SELECT repo, schedule, seen_through, seen_at FROM scheduled_seen ORDER BY repo, schedule`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	out := []string{}
	for rows.Next() {
		var repo, schedule, through, at string
		if err := rows.Scan(&repo, &schedule, &through, &at); err != nil {
			t.Fatal(err)
		}
		out = append(out, repo+" "+schedule+" "+through+" "+at)
	}
	return out
}

const (
	failureLineA = "o/a reflect: 2 failed since start; last slot 20261116T0300: session timed out; through 2026-11-16T03:10:00Z\n"
	failureLineB = "o/b map-refresh: 1 failed since start; last slot 20261114T0300: boom; through 2026-11-14T03:10:00Z\n"
)

func TestScheduledFailuresText(t *testing.T) {
	path := scheduledFixture(t)
	env := scheduledTestEnv(path)
	out, errOut, code := runScheduled(t, env, "failures")
	if code != 0 || out != failureLineA+failureLineB {
		t.Fatalf("failures = %d, %q (stderr %q); want 0, %q", code, out, errOut, failureLineA+failureLineB)
	}

	if _, errOut, code := runScheduled(t, env, "seen", "reflect", "--repo", "o/a", "--through", "2026-11-15T03:10:00Z"); code != 0 {
		t.Fatalf("seen --through: exit %d, stderr %q", code, errOut)
	}
	out, _, code = runScheduled(t, env, "failures", "--repo", "o/a")
	want := "o/a reflect: 1 failed since 2026-11-17T09:00:00Z; last slot 20261116T0300: session timed out; through 2026-11-16T03:10:00Z\n"
	if code != 0 || out != want {
		t.Errorf("failures after a mark = %d, %q; want 0, %q", code, out, want)
	}

	out, _, code = runScheduled(t, env, "failures", "--repo", "o/none")
	if code != 0 || out != "no unseen failed scheduled runs\n" {
		t.Errorf("empty failures = %d, %q; want 0, the empty line", code, out)
	}
}

func TestScheduledOpensWhileServeLockHeld(t *testing.T) {
	path := scheduledFixture(t)
	st, err := store.Open(context.Background(), path)
	if err != nil {
		t.Fatalf("Open (the serve lock): %v", err)
	}
	defer func() { _ = st.Close() }()
	env := scheduledTestEnv(path)
	if out, errOut, code := runScheduled(t, env, "failures"); code != 0 || out != failureLineA+failureLineB {
		t.Errorf("failures under the serve lock = %d, %q (stderr %q)", code, out, errOut)
	}
	if _, errOut, code := runScheduled(t, env, "seen", "map-refresh", "--repo", "o/b"); code != 0 {
		t.Errorf("seen under the serve lock = %d (stderr %q)", code, errOut)
	}
}

func TestScheduledFailuresJSON(t *testing.T) {
	path := scheduledFixture(t)
	env := scheduledTestEnv(path)
	out, _, code := runScheduled(t, env, "failures", "--repo", "o/b", "--json")
	want := `[{"repo":"o/b","schedule":"map-refresh","slot":"20261114T0300","reason":"boom",` +
		`"ended_at":"2026-11-14T03:10:00Z","run_id":1,"count":1,"seen_at":""}]` + "\n"
	if code != 0 || out != want {
		t.Errorf("failures --json = %d, %q; want 0, %q", code, out, want)
	}
	out, _, code = runScheduled(t, env, "failures", "--repo", "o/none", "--json")
	if code != 0 || out != "[]\n" {
		t.Errorf("empty failures --json = %d, %q; want 0, %q", code, out, "[]\n")
	}
}

func TestScheduledFailuresRepoScope(t *testing.T) {
	path := scheduledFixture(t)
	inRepo := scheduledTestEnv(path)
	inRepo.RepoSlug = func() (string, error) { return "o/b", nil }
	tests := []struct {
		name string
		env  scheduledEnv
		args []string
		want string
	}{
		{"in a repo", inRepo, []string{"failures"}, failureLineB},
		{"outside a repo", scheduledTestEnv(path), []string{"failures"}, failureLineA + failureLineB},
		{"--repo wins", inRepo, []string{"failures", "--repo", "o/a"}, failureLineA},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, errOut, code := runScheduled(t, tt.env, tt.args...)
			if code != 0 || out != tt.want {
				t.Errorf("= %d, %q (stderr %q); want 0, %q", code, out, errOut, tt.want)
			}
		})
	}
}

func TestScheduledSeenDefaultThrough(t *testing.T) {
	path := scheduledFixture(t)
	env := scheduledTestEnv(path)
	env.RepoSlug = func() (string, error) { return "o/a", nil }
	out, errOut, code := runScheduled(t, env, "seen", "reflect")
	if want := "marked through 20261116T0300 (2026-11-16T03:10:00Z)\n"; code != 0 || out != want {
		t.Fatalf("seen = %d, %q (stderr %q); want 0, %q", code, out, errOut, want)
	}
	if got, want := seenRows(t, path), []string{"o/a reflect 2026-11-16T03:10:00Z 2026-11-17T09:00:00Z"}; !slices.Equal(got, want) {
		t.Errorf("scheduled_seen = %q, want %q", got, want)
	}
	if out, _, _ := runScheduled(t, env, "failures"); out != "no unseen failed scheduled runs\n" {
		t.Errorf("failures after seen = %q, want the empty line", out)
	}
}

func TestScheduledSeenThroughPrintsSlot(t *testing.T) {
	path := scheduledFixture(t)
	env := scheduledTestEnv(path)
	out, errOut, code := runScheduled(t, env, "seen", "reflect", "--repo", "o/a", "--through", "2026-11-15T03:10:00Z")
	if want := "marked through 20261115T0300 (2026-11-15T03:10:00Z)\n"; code != 0 || out != want {
		t.Errorf("seen --through = %d, %q (stderr %q); want 0, %q", code, out, errOut, want)
	}
}

func TestScheduledSeenNothing(t *testing.T) {
	path := scheduledFixture(t)
	env := scheduledTestEnv(path)
	out, errOut, code := runScheduled(t, env, "seen", "map-refresh", "--repo", "o/a")
	if want := "lighthouse scheduled seen: o/a map-refresh has no unseen failed scheduled run; nothing marked\n"; code != 0 || out != "" || errOut != want {
		t.Errorf("seen without a failure = %d, stdout %q, stderr %q; want 0, empty, %q", code, out, errOut, want)
	}
	if got := seenRows(t, path); len(got) != 0 {
		t.Errorf("scheduled_seen = %q, want empty", got)
	}
}

func TestScheduledSeenInvalidThrough(t *testing.T) {
	for _, through := range []string{"yesterday", "2026-11-16T03:00:00Z"} {
		t.Run(through, func(t *testing.T) {
			path := scheduledFixture(t)
			env := scheduledTestEnv(path)
			cmd := scheduledRoot(env)
			cmd.SetOut(&bytes.Buffer{})
			cmd.SetErr(&bytes.Buffer{})
			cmd.SetArgs([]string{"scheduled", "seen", "reflect", "--repo", "o/a", "--through", through})
			err := cmd.Execute()
			var ee *exitError
			if !errors.As(err, &ee) || ee.code != 1 {
				t.Errorf("error = %v, want an exitError with code 1", err)
			}
			if got := seenRows(t, path); len(got) != 0 {
				t.Errorf("scheduled_seen = %q, want empty", got)
			}
		})
	}
}

func TestScheduledSeenNeedsRepo(t *testing.T) {
	path := scheduledFixture(t)
	_, errOut, code := runScheduled(t, scheduledTestEnv(path), "seen", "reflect")
	if want := "lighthouse: lighthouse scheduled seen: outside a repo --repo is required\n"; code != 2 || errOut != want {
		t.Errorf("seen outside a repo = %d, %q; want 2, %q", code, errOut, want)
	}
}
