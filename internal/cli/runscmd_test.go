package cli

import (
	"bytes"
	"context"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/dispatch"
	"github.com/CorneeldH/lighthouse/internal/store"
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
	want := `{"runs":[],"deferred":[],"workspace_url":"http://127.0.0.1:8091","night":"21:00-08:00"}` + "\n"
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
