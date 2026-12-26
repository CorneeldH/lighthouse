package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/overview"
	"github.com/CorneeldH/lighthouse/internal/priorities"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/server"
	"github.com/CorneeldH/lighthouse/internal/store"
)

// Classification: cli-output and io (SQLite, forge). These tests fail when `lighthouse
// priorities` prints another JSON shape, a null list, exits with another code than 0, 1 or 2,
// leaves the next step out of an error, or takes the single-server lock of serve.

const (
	prioJSONFlag = "--json"
	prioSlug     = "o/r"
	prioRunsKey  = `"runs":[]`
	prioTitle    = "Milestone one & <two>"
	prioNeedsRun = "lighthouse priorities"
)

// prioritiesFake is a forge with one milestone, or with the error planningErr.
type prioritiesFake struct {
	forge.Forge
	planningErr error
}

func (f *prioritiesFake) Kind() string { return "github" }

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
		Repos: func(io.Writer) (serveForge, error) {
			if src == nil {
				return serveForge{}, nil
			}
			return serveForge{sources: []overview.RepoSource{{Slug: prioSlug, Src: src}}, slugs: []string{prioSlug}}, nil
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
	if len(got) != 4 || repos == nil || runs == nil || got["waiting"] == nil || got["sources"] == nil {
		t.Fatalf("keys = %v, want exactly repos, runs, waiting and sources", got)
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

const (
	rankCmd       = "set-rank"
	rankRepoFlag  = "--repo"
	rankArgOK     = "3:1:2"
	rankDescOne   = "Priority: 1"
	rankDescTwo   = "Priority: 2"
	rankStale     = "Priority: 5"
	rankHostToml  = "host.toml"
	rankNothingWr = "nothing written"
)

// rankFake keeps milestone descriptions; it counts the reads and edits, and fails on demand.
type rankFake struct {
	forge.Forge
	desc    map[int]string
	readErr error
	editErr error // fails the second edit
	edits   int
	reads   int
}

func (f *rankFake) MilestoneByNumber(_ context.Context, n int) (forge.Milestone, error) {
	f.reads++
	if f.readErr != nil {
		return forge.Milestone{}, f.readErr
	}
	d, ok := f.desc[n]
	if !ok {
		return forge.Milestone{}, errors.New("not found")
	}
	return forge.Milestone{Number: n, Description: d}, nil
}

func (f *rankFake) EditMilestone(_ context.Context, n int, _, d, _ *string) (forge.Milestone, error) {
	f.edits++
	if f.editErr != nil && f.edits == 2 {
		return forge.Milestone{}, f.editErr
	}
	f.desc[n] = *d
	return forge.Milestone{Number: n, Description: *d}, nil
}

func TestParseRankChange(t *testing.T) {
	one := 1
	tests := []struct {
		arg  string
		want priorities.RankChange
		ok   bool
	}{
		{"3:1:2", priorities.RankChange{Number: 3, From: &one, To: 2}, true},
		{"3:none:1", priorities.RankChange{Number: 3, To: 1}, true},
		{"3:1", priorities.RankChange{}, false},
		{"x:1:2", priorities.RankChange{}, false},
		{"3:1:0", priorities.RankChange{}, false},
		{"3:0:1", priorities.RankChange{}, false},
		{"0:1:2", priorities.RankChange{}, false},
		{"3:1:1000001", priorities.RankChange{}, false},
		{"3:1:2:4", priorities.RankChange{}, false},
	}
	for _, tt := range tests {
		got, err := parseRankChange(tt.arg)
		if (err == nil) != tt.ok {
			t.Errorf("%q: err = %v, want ok=%v", tt.arg, err, tt.ok)
			continue
		}
		if tt.ok && (got.Number != tt.want.Number || got.To != tt.want.To || (got.From == nil) != (tt.want.From == nil) ||
			(got.From != nil && *got.From != *tt.want.From)) {
			t.Errorf("%q = %+v, want %+v", tt.arg, got, tt.want)
		}
	}
}

func TestSetRankWritesAndPrintsJSON(t *testing.T) {
	f := &rankFake{desc: map[int]string{3: rankDescOne}}
	out, errOut, code := runPriorities(prioritiesTestEnv(t, f), rankCmd, rankRepoFlag, prioSlug, rankArgOK, prioJSONFlag)
	if code != 0 || out != "{\"written\":[3]}\n" {
		t.Fatalf("exit %d, out %q, stderr %q", code, out, errOut)
	}
	if f.desc[3] != rankDescTwo || f.edits != 1 {
		t.Errorf("desc = %q after %d edits, want %q after 1", f.desc[3], f.edits, rankDescTwo)
	}
}

func TestSetRankTextOutput(t *testing.T) {
	f := &rankFake{desc: map[int]string{3: rankDescOne, 4: "no rank"}}
	out, _, code := runPriorities(prioritiesTestEnv(t, f), rankCmd, rankRepoFlag, prioSlug, rankArgOK, "4:none:1")
	if code != 0 || out != "written: 3 4\n" {
		t.Errorf("exit %d, out %q, want exit 0 and %q", code, out, "written: 3 4\n")
	}
}

func TestSetRankMatchesEndpointErrors(t *testing.T) {
	tests := []struct {
		name      string
		fake      *rankFake
		repo      string
		args      []string
		wantParts []string // all must be in stderr
		wantEdits int
	}{
		{"unknown repo", &rankFake{desc: map[int]string{3: rankDescOne}}, "x/y", []string{rankArgOK},
			[]string{`unknown repo "x/y"`, rankHostToml, prioNeedsRun}, 0},
		{"stale from", &rankFake{desc: map[int]string{3: rankStale}}, prioSlug, []string{rankArgOK},
			[]string{"rank changed on the forge for milestones [3]", rankNothingWr, prioNeedsRun}, 0},
		{"unknown milestone", &rankFake{desc: map[int]string{3: rankDescOne}}, prioSlug, []string{rankArgOK, "9:1:2"},
			[]string{"read milestone 9", rankNothingWr, prioNeedsRun}, 0},
		{"stale second milestone", &rankFake{desc: map[int]string{3: rankDescOne, 4: rankStale}}, prioSlug, []string{rankArgOK, "4:1:2"},
			[]string{"rank changed on the forge for milestones [4]", rankNothingWr, prioNeedsRun}, 0},
		{"write error not configured", &rankFake{desc: map[int]string{3: rankDescOne, 4: rankDescTwo}, editErr: forge.ErrNotConfigured}, prioSlug,
			[]string{rankArgOK, "4:2:1"}, []string{"written=[3]", prioNeedsRun}, 2},
		{"forge read error", &rankFake{desc: map[int]string{3: rankDescOne}, readErr: errors.New("down")}, prioSlug, []string{rankArgOK},
			[]string{"read milestone 3", "down", rankNothingWr, prioNeedsRun}, 0},
		{"write error halfway", &rankFake{desc: map[int]string{3: rankDescOne, 4: rankDescTwo}, editErr: errors.New("boom")}, prioSlug,
			[]string{rankArgOK, "4:2:1"}, []string{"written=[3]", "boom", prioNeedsRun}, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := append([]string{rankCmd, rankRepoFlag, tt.repo}, tt.args...)
			_, errOut, code := runPriorities(prioritiesTestEnv(t, tt.fake), args...)
			if code != 1 {
				t.Errorf("exit %d, want 1, stderr %q", code, errOut)
			}
			for _, p := range tt.wantParts {
				if !strings.Contains(errOut, p) {
					t.Errorf("stderr %q lacks %q", errOut, p)
				}
			}
			if tt.fake.edits != tt.wantEdits {
				t.Errorf("edits = %d, want %d", tt.fake.edits, tt.wantEdits)
			}
		})
	}
}

func TestSetRankAcceptsMaxChanges(t *testing.T) {
	args := []string{rankCmd, rankRepoFlag, prioSlug}
	desc := map[int]string{}
	for n := 1; n <= maxRankChanges; n++ {
		args = append(args, fmt.Sprintf("%d:none:1", n))
		desc[n] = "no rank"
	}
	f := &rankFake{desc: desc}
	if _, errOut, code := runPriorities(prioritiesTestEnv(t, f), args...); code != 0 {
		t.Errorf("exit %d, want 0, stderr %q", code, errOut)
	}
	if f.edits != maxRankChanges {
		t.Errorf("edits = %d, want %d", f.edits, maxRankChanges)
	}
}

func TestSetRankNoReposNamesHostToml(t *testing.T) {
	_, errOut, code := runPriorities(prioritiesTestEnv(t, nil), rankCmd, rankRepoFlag, prioSlug, rankArgOK)
	if code != 1 || !strings.Contains(errOut, rankHostToml) {
		t.Errorf("exit %d, stderr %q; want exit 1 naming %s", code, errOut, rankHostToml)
	}
}

func TestSetRankUsageErrors(t *testing.T) {
	many := []string{rankCmd, rankRepoFlag, prioSlug}
	for n := 1; n <= 201; n++ {
		many = append(many, fmt.Sprintf("%d:none:1", n))
	}
	tests := map[string][]string{
		"no repo":          {rankCmd, rankArgOK},
		"no argument":      {rankCmd, rankRepoFlag, prioSlug},
		"duplicate number": {rankCmd, rankRepoFlag, prioSlug, rankArgOK, "3:2:1"},
		"invalid argument": {rankCmd, rankRepoFlag, prioSlug, "x:1:2"},
		"too many":         many,
		"unknown flag":     {rankCmd, "--nope", rankRepoFlag, prioSlug, rankArgOK},
	}
	for name, args := range tests {
		t.Run(name, func(t *testing.T) {
			f := &rankFake{desc: map[int]string{3: rankDescOne}}
			_, errOut, code := runPriorities(prioritiesTestEnv(t, f), args...)
			if code != 2 {
				t.Errorf("exit %d, want 2, stderr %q", code, errOut)
			}
			if f.reads != 0 || f.edits != 0 {
				t.Errorf("forge calls: %d reads, %d edits, want none", f.reads, f.edits)
			}
		})
	}
}

// wantSource is a source a --json test expects: a ready one has a built_at in the read.
type wantSource struct{ slug, state, reason string }

// requireSources fails unless out has exactly want as its sources, in that order, each ready one
// with a built_at from before to after and each failed one without.
func requireSources(t *testing.T, out string, before, after time.Time, want ...wantSource) {
	t.Helper()
	var body struct {
		Sources []priorities.SourceStatus `json:"sources"`
	}
	if err := json.Unmarshal([]byte(out), &body); err != nil {
		t.Fatalf("output %q is no JSON: %v", out, err)
	}
	if len(body.Sources) != len(want) {
		t.Fatalf("sources = %+v, want %d", body.Sources, len(want))
	}
	for i, w := range want {
		checkSource(t, body.Sources[i], w, before, after)
	}
}

// checkSource fails unless g is w, with a built_at from before to after only when it is ready.
func checkSource(t *testing.T, g priorities.SourceStatus, w wantSource, before, after time.Time) {
	t.Helper()
	if g.Slug != w.slug || g.State != w.state || g.Refreshing || !strings.Contains(g.Error, w.reason) || (w.reason == "") != (g.Error == "") {
		t.Errorf("source = %+v, want %s %s with reason %q", g, w.slug, w.state, w.reason)
	}
	ready := w.state == priorities.StateReady
	if ready != (g.BuiltAt != nil) || ready && (g.BuiltAt.Before(before) || g.BuiltAt.After(after)) {
		t.Errorf("source %s built_at = %v, want the read time (%v..%v) only when ready", g.Slug, g.BuiltAt, before, after)
	}
}

func TestPrioritiesJSONHasSources(t *testing.T) {
	env := prioritiesTestEnv(t, &prioritiesFake{})
	repos := env.Repos
	const gone, reason = "o/gone", "no token in GONE_TOKEN"
	env.Repos = func(errOut io.Writer) (serveForge, error) {
		served, err := repos(errOut)
		served.unopenable = []server.Unopenable{{Slug: gone, Reason: reason, Pos: 0}}
		return served, err
	}
	before := time.Now()
	out, errOut, code := runPriorities(env, prioJSONFlag)
	after := time.Now()
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	requireSources(t, out, before, after,
		wantSource{gone, priorities.StateFailed, reason}, wantSource{prioSlug, priorities.StateReady, ""})
}
