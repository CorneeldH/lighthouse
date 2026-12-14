package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/overview"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/store"
)

// Classification: cli-output and io (SQLite, forge). These tests fail when `lighthouse
// priorities` prints another JSON shape, a null list, exits with another code than 0, 1 or 2,
// leaves the next step out of an error, or takes the single-server lock of serve.

const (
	prioJSONFlag = "--json"
	prioSlug     = "o/r"
	prioRunsKey  = `"runs":[]`
	prioTitle    = "Milestone one"
	prioNeedsRun = "lighthouse priorities"
)

// prioritiesFake is a forge with one milestone, or with the error planningErr.
type prioritiesFake struct {
	forge.Forge
	planningErr error
}

func (f *prioritiesFake) Planning(context.Context) (forge.Planning, error) {
	if f.planningErr != nil {
		return forge.Planning{}, f.planningErr
	}
	return forge.Planning{Milestones: []forge.MilestoneCount{{Milestone: forge.Milestone{Number: 1, Title: prioTitle}}}}, nil
}

func (f *prioritiesFake) OpenIssues(context.Context) ([]forge.Issue, error) { return nil, nil }

func (f *prioritiesFake) Comments(context.Context, int) ([]protocol.Comment, error) { return nil, nil }

// prioritiesTestEnv serves src (none for nil) with a database in a temp dir.
func prioritiesTestEnv(t *testing.T, src forge.Forge) prioritiesEnv {
	t.Helper()
	path := filepath.Join(t.TempDir(), "lighthouse.db")
	return prioritiesEnv{
		DBPath: func() (string, error) { return path, nil },
		Repos: func(io.Writer) ([]overview.RepoSource, []string, error) {
			if src == nil {
				return nil, nil, nil
			}
			return []overview.RepoSource{{Slug: prioSlug, Src: src}}, []string{prioSlug}, nil
		},
	}
}

// runPriorities runs `lighthouse priorities <args>` and returns stdout, stderr and the exit code.
func runPriorities(env prioritiesEnv, args ...string) (string, string, int) {
	var out, errOut bytes.Buffer
	root := &cobra.Command{Use: "lighthouse", SilenceUsage: true, SilenceErrors: true}
	root.AddCommand(newPrioritiesCommand(env))
	root.SetOut(&out)
	root.SetErr(&errOut)
	root.SetArgs(append([]string{"priorities"}, args...))
	code := execute(root, &errOut)
	return out.String(), errOut.String(), code
}

func TestPrioritiesJSONShape(t *testing.T) {
	out, errOut, code := runPriorities(prioritiesTestEnv(t, &prioritiesFake{}), prioJSONFlag)
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	var got map[string]json.RawMessage
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("output %q is no JSON object: %v", out, err)
	}
	repos, runs := got["repos"], got["runs"]
	if len(got) != 2 || repos == nil || runs == nil {
		t.Fatalf("keys = %v, want exactly repos and runs", got)
	}
	if !strings.Contains(string(repos), prioTitle) {
		t.Errorf("repos = %s, want the milestone %q", repos, prioTitle)
	}
}

func TestPrioritiesEmptyListsAreArrays(t *testing.T) {
	out, _, code := runPriorities(prioritiesTestEnv(t, &prioritiesFake{}), prioJSONFlag)
	if code != 0 || !strings.Contains(out, prioRunsKey) {
		t.Errorf("out = %q, exit %d; want exit 0 and %s", out, code, prioRunsKey)
	}
}

func TestPrioritiesTextExitsZero(t *testing.T) {
	out, _, code := runPriorities(prioritiesTestEnv(t, &prioritiesFake{}))
	if code != 0 || !strings.Contains(out, prioSlug) {
		t.Errorf("out = %q, exit %d; want exit 0 naming %s", out, code, prioSlug)
	}
}

func TestPrioritiesNoRepoIsExit1(t *testing.T) {
	_, errOut, code := runPriorities(prioritiesTestEnv(t, nil), prioJSONFlag)
	if code != 1 || !strings.Contains(errOut, "host.toml") {
		t.Errorf("exit %d, stderr %q; want exit 1 naming host.toml", code, errOut)
	}
}

func TestPrioritiesForgeErrorIsExit1(t *testing.T) {
	env := prioritiesTestEnv(t, &prioritiesFake{planningErr: errors.New("boom")})
	_, errOut, code := runPriorities(env, prioJSONFlag)
	if code != 1 || !strings.Contains(errOut, "boom") || !strings.Contains(errOut, prioNeedsRun) {
		t.Errorf("exit %d, stderr %q; want exit 1 with the cause and the next step", code, errOut)
	}
}

func TestPrioritiesUnknownArgIsUsage(t *testing.T) {
	_, _, code := runPriorities(prioritiesTestEnv(t, &prioritiesFake{}), "bogus")
	if code != 2 {
		t.Errorf("exit %d, want 2", code)
	}
	if _, _, code := runPriorities(prioritiesTestEnv(t, &prioritiesFake{}), "--nope"); code != 2 {
		t.Errorf("unknown flag: exit %d, want 2", code)
	}
}

func TestPrioritiesNeedsNoServe(t *testing.T) {
	env := prioritiesTestEnv(t, &prioritiesFake{})
	path, _ := env.DBPath()
	st, err := store.Open(context.Background(), path) // the lock serve holds
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = st.Close() }()
	if _, errOut, code := runPriorities(env, prioJSONFlag); code != 0 {
		t.Errorf("exit %d beside a held serve lock, stderr %q", code, errOut)
	}
}
