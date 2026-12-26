package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/dispatch"
	"github.com/CorneeldH/lighthouse/internal/store"
	"github.com/CorneeldH/lighthouse/internal/workplace"
)

const testWorkspaceURL = "http://127.0.0.1:8091"

func testRunsEnv(t *testing.T) runsEnv {
	t.Helper()
	path := filepath.Join(t.TempDir(), "lighthouse.db")
	return runsEnv{
		DBPath: func() (string, error) { return path, nil },
		Host: func(string, io.Writer) ([]string, string, string, error) {
			return nil, testWorkspaceURL, "21:00-08:00", nil
		},
	}
}

func runRuns(t *testing.T, env runsEnv, args ...string) (string, string, int) {
	t.Helper()
	var out, errOut bytes.Buffer
	root := &cobra.Command{Use: "lighthouse", SilenceUsage: true, SilenceErrors: true}
	root.AddCommand(newRunsCommand(env), newCleanupCommand(env))
	root.SetOut(&out)
	root.SetErr(&errOut)
	root.SetArgs(args)
	code := execute(root, &errOut)
	return out.String(), errOut.String(), code
}

func TestRunsJSONEmpty(t *testing.T) {
	out, _, code := runRuns(t, testRunsEnv(t), "runs", "--json")
	want := `{"runs":[],"deferred":[],"waiting":[],"workspace_url":"http://127.0.0.1:8091","night":"21:00-08:00"}` + "\n"
	if code != 0 || out != want {
		t.Fatalf("code %d, stdout %q, want %q", code, out, want)
	}
}

func TestCleanupJSONEmpty(t *testing.T) {
	out, _, code := runRuns(t, testRunsEnv(t), "cleanup", "--json")
	if code != 0 || out != `{"cleanup":[]}`+"\n" {
		t.Fatalf("code %d, stdout %q", code, out)
	}
}

func TestRunsHumanEmpty(t *testing.T) {
	env := testRunsEnv(t)
	for cmd, want := range map[string]string{"runs": "no runs\n", "cleanup": "no leftover workspaces\n"} {
		if out, _, code := runRuns(t, env, cmd); code != 0 || out != want {
			t.Fatalf("%s: code %d, stdout %q, want %q", cmd, code, out, want)
		}
	}
}

func TestRunsHumanListsRun(t *testing.T) {
	env := testRunsEnv(t)
	env.Host = func(string, io.Writer) ([]string, string, string, error) {
		return []string{"o/r"}, "", "", nil
	}
	path, _ := env.DBPath()
	st, err := store.OpenShared(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	view := dispatch.RunView{Repo: "o/r", Issue: 7, Title: "Fix it", State: "open", Phase: "build"}
	if err := dispatch.SaveRunView(context.Background(), st.DB, "o/r", []dispatch.RunView{view}, time.Now()); err != nil {
		t.Fatal(err)
	}
	_ = st.Close()
	out, _, code := runRuns(t, env, "runs")
	if code != 0 || out != "o/r#7 open build Fix it\n" {
		t.Fatalf("code %d, stdout %q", code, out)
	}
}

func TestRunsDBErrorExits1(t *testing.T) {
	env := testRunsEnv(t)
	env.DBPath = func() (string, error) { return "", errors.New("no data dir") }
	_, errOut, code := runRuns(t, env, "runs")
	if code != 1 || !strings.Contains(errOut, "no data dir") {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
}

func TestRunsHostErrorExits1(t *testing.T) {
	env := testRunsEnv(t)
	env.Host = func(string, io.Writer) ([]string, string, string, error) {
		return nil, "", "", errors.New("host.toml broken")
	}
	_, errOut, code := runRuns(t, env, "runs")
	if code != 1 || !strings.Contains(errOut, "host.toml broken") {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
}

func TestRunsExtraArgExits2(t *testing.T) {
	if _, _, code := runRuns(t, testRunsEnv(t), "runs", "extra"); code != 2 {
		t.Fatalf("code %d, want 2", code)
	}
}

func TestCleanupUnknownFlagExits2(t *testing.T) {
	if _, _, code := runRuns(t, testRunsEnv(t), "cleanup", "--nope"); code != 2 {
		t.Fatalf("code %d, want 2", code)
	}
}

func TestRunsSkipLinesGoToStderr(t *testing.T) {
	env := testRunsEnv(t)
	env.Host = func(_ string, errOut io.Writer) ([]string, string, string, error) {
		_, _ = io.WriteString(errOut, "lighthouse: skip x: no token\n")
		return nil, "", "", nil
	}
	out, errOut, code := runRuns(t, env, "runs", "--json")
	if code != 0 || !strings.HasPrefix(out, "{") || strings.Contains(out, "skip") || !strings.Contains(errOut, "skip x") {
		t.Fatalf("code %d, stdout %q, stderr %q", code, out, errOut)
	}
}

// seedParity fills a database with an open and a parked run of o/r, a deferred issue
// start, a deferred scheduled start and a leftover workspace.
func seedParity(t *testing.T, db string) {
	t.Helper()
	ctx := context.Background()
	st, err := store.OpenShared(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	at := time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC)
	views := []dispatch.RunView{
		{Issue: 7, Title: "open one", State: "open", Phase: "build", Stand: "working"},
		{Issue: 8, Title: "parked one", State: "parked", Phase: "plan"},
	}
	defers := []dispatch.Action{{Issue: 9, Reason: "budget"}, {Schedule: "nightly", Reason: "night"}}
	left := workplace.Leftover{Repo: "o/r", Issue: 7, WorkspaceID: "w1", Path: "/tmp/w1", Reason: "dirty"}
	for _, err := range []error{
		dispatch.SaveRunView(ctx, st.DB, "o/r", views, at),
		dispatch.SaveDeferred(ctx, st.DB, "o/r", defers, map[int]string{9: "nine"}, at),
		dispatch.SaveWaiting(ctx, st.DB, "o/r", []dispatch.WaitingView{{Issue: 5, Title: "five", On: "issue", Numbers: []int{401, 402}}}, at),
		workplace.RecordLeftover(ctx, st.DB, left, at),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
}

// parityRound runs both commands with --json on db next to a serve on the same db and
// compares each output with its endpoint body.
func parityRound(t *testing.T, db string, seeded bool) {
	t.Helper()
	addr, stop := startServeCommand(t, "--db", db)
	defer func() { _ = stop() }()
	env := runsEnv{DBPath: func() (string, error) { return db, nil }, Host: hostMeta}
	for _, c := range []struct{ cmd, path string }{{"runs", "/api/runs"}, {"cleanup", "/api/cleanup"}} {
		code, body := getBody(t, addr, c.path)
		if code != 200 {
			t.Fatalf("%s = %d %s", c.path, code, body)
		}
		if seeded {
			requireSeeded(t, c.cmd, body)
		}
		out, errOut, rc := runRuns(t, env, c.cmd, "--json")
		if rc != 0 || strings.TrimSpace(out) != strings.TrimSpace(body) {
			t.Errorf("%s: code %d, stderr %q\ncli      %s\nendpoint %s", c.cmd, rc, errOut, out, body)
		}
	}
}

// requireSeeded fails when body of the runs or cleanup endpoint holds nothing, so the pair is not two empty lists.
func requireSeeded(t *testing.T, cmd, body string) {
	t.Helper()
	var doc struct {
		Runs     []json.RawMessage `json:"runs"`
		Deferred []json.RawMessage `json:"deferred"`
		Waiting  []json.RawMessage `json:"waiting"`
		Cleanup  []json.RawMessage `json:"cleanup"`
	}
	if err := json.Unmarshal([]byte(body), &doc); err != nil {
		t.Fatal(err)
	}
	if cmd == "runs" && (len(doc.Runs) < 1 || len(doc.Deferred) < 1 || len(doc.Waiting) < 1) || cmd == "cleanup" && len(doc.Cleanup) < 1 {
		t.Fatalf("%s endpoint body %s is empty, the seed did not arrive", cmd, body)
	}
}

func TestRunsAndCleanupMatchEndpoint(t *testing.T) {
	t.Setenv("LIGHTHOUSE_HOST_TOML", hostToml(t, repoDir(t, completeRepo)))
	t.Setenv("LIGHTHOUSE_FORGE_REPO", "")
	db := filepath.Join(t.TempDir(), "l.db")
	seedParity(t, db)
	t.Run("seeded", func(t *testing.T) { parityRound(t, db, true) })
	t.Run("empty", func(t *testing.T) { parityRound(t, filepath.Join(t.TempDir(), "e.db"), false) })
}

func TestRunsRepoDefaultsFromForgeRepoEnv(t *testing.T) {
	noHostToml(t)
	t.Setenv("LIGHTHOUSE_FORGE_REPO", "o/r")
	db := filepath.Join(t.TempDir(), "l.db")
	seedParity(t, db)
	addr, stop := startServeCommand(t, "--db", db)
	defer func() { _ = stop() }()
	_, body := getBody(t, addr, "/api/runs")
	env := runsEnv{DBPath: func() (string, error) { return db, nil }, Host: hostMeta}
	out, _, rc := runRuns(t, env, "runs", "--json")
	if rc != 0 || strings.TrimSpace(out) != strings.TrimSpace(body) || !strings.Contains(body, `"repo":"o/r"`) {
		t.Fatalf("code %d\ncli      %s\nendpoint %s", rc, out, body)
	}
}

func TestRunsHumanDeferredAndSchedule(t *testing.T) {
	env := testRunsEnv(t)
	env.Host = func(string, io.Writer) ([]string, string, string, error) { return []string{"o/r"}, "", "", nil }
	path, _ := env.DBPath()
	seedParity(t, path)
	out, _, code := runRuns(t, env, "runs")
	want := "o/r#7 open build open one\no/r#8 parked plan parked one\ndeferred o/r#nightly night\ndeferred o/r#9 budget\nWaiting on issue\no/r#5 five waits on 401, 402\n"
	if code != 0 || out != want {
		t.Fatalf("code %d, stdout %q, want %q", code, out, want)
	}
}

func TestCleanupHumanListsLeftover(t *testing.T) {
	env := testRunsEnv(t)
	path, _ := env.DBPath()
	seedParity(t, path)
	out, _, code := runRuns(t, env, "cleanup")
	if code != 0 || out != "o/r w1 /tmp/w1: dirty\n" {
		t.Fatalf("code %d, stdout %q", code, out)
	}
}

func TestCleanupHumanNamesRecovery(t *testing.T) {
	doc := workplace.CleanupDoc{Cleanup: []workplace.Leftover{{
		Repo: "o/r", WorkspaceID: "w1", Path: "/tmp/w1",
		Reason: "unfinished merge", Recovery: "git -C /tmp/w1 merge --abort",
	}}}
	var out strings.Builder
	if err := writeCleanup(&out, doc); err != nil {
		t.Fatal(err)
	}
	want := "o/r w1 /tmp/w1: unfinished merge; recover: git -C /tmp/w1 merge --abort\n"
	if out.String() != want {
		t.Fatalf("stdout %q, want %q", out.String(), want)
	}
}

func TestRunsBrokenHostTomlNamesNextStep(t *testing.T) {
	bad := filepath.Join(t.TempDir(), "host.toml")
	if err := os.WriteFile(bad, []byte("[dispatch\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LIGHTHOUSE_HOST_TOML", bad)
	env := testRunsEnv(t)
	env.Host = hostMeta
	_, errOut, code := runRuns(t, env, "runs")
	if code != 1 || !strings.Contains(errOut, "fix or remove "+bad) {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
}

func TestWriteRunsWaitingSection(t *testing.T) {
	doc := dispatch.NewRunsDoc(nil, nil, []dispatch.WaitingView{
		{Repo: "o/r", Issue: 5, Title: "five", On: "issue", Numbers: []int{401, 402}},
	}, "", "")
	var buf bytes.Buffer
	if err := writeRuns(&buf, doc); err != nil {
		t.Fatal(err)
	}
	want := "Waiting on issue\no/r#5 five waits on 401, 402\n"
	if buf.String() != want {
		t.Errorf("writeRuns = %q, want %q", buf.String(), want)
	}
}
