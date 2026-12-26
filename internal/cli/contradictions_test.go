package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/contradiction"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/overview"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/server"
	"github.com/CorneeldH/lighthouse/internal/store"
)

// Classification: cli-output and io (forge). These tests fail when `lighthouse contradictions`
// prints other lines than the findings and the unchecked rules, or exits with another code than
// 0 (everything fits, also with only unchecked rules), 1 (a finding) or 2 (broken).

const (
	contrSlug     = "o/r"
	contrIssue    = 1157
	contrRuleLine = "#1157  blocked-without-relation  "
)

// contrFake serves one open issue, with a wait label and no blocker relation when blocked, on a
// board with that issue. kind overrides Kind (default github).
type contrFake struct {
	forge.Forge
	blocked     bool
	kind        string
	planningErr error
}

func (f *contrFake) Kind() string {
	if f.kind != "" {
		return f.kind
	}
	return "github"
}

func (f *contrFake) Planning(context.Context) (forge.Planning, error) {
	if f.planningErr != nil {
		return forge.Planning{}, f.planningErr
	}
	var labels []string
	if f.blocked {
		labels = []string{repoconfig.DefaultLabels().BlockedIssue}
	}
	return forge.Planning{Issues: []forge.PlanIssue{{Number: contrIssue, Labels: labels}}}, nil
}

func (f *contrFake) BoardItems(context.Context) ([]forge.BoardItem, error) {
	return []forge.BoardItem{{Repo: contrSlug, Issue: contrIssue, IssueState: "OPEN", Status: "To do"}}, nil
}

func contrEnv(t *testing.T, f forge.Forge, board bool) overviewEnv {
	t.Helper()
	env := overviewTestEnv(t, "t")
	env.Sources = func(string, string, io.Writer) (serveForge, error) {
		return serveForge{sources: []overview.RepoSource{{Slug: contrSlug, Src: f, Board: board,
			Labels: repoconfig.DefaultLabels()}}}, nil
	}
	return env
}

func runContradictions(t *testing.T, env overviewEnv, args ...string) (string, string, int) {
	t.Helper()
	var out, errOut bytes.Buffer
	root := &cobra.Command{Use: "lighthouse", SilenceUsage: true, SilenceErrors: true}
	root.AddCommand(newContradictionsCommand(env))
	root.SetOut(&out)
	root.SetErr(&errOut)
	noDB := filepath.Join(t.TempDir(), "none.db")
	root.SetArgs(append([]string{"contradictions", "--db", noDB}, args...))
	code := execute(root, &errOut)
	return out.String(), errOut.String(), code
}

func TestContradictionsExitAndText(t *testing.T) {
	cases := []struct {
		name     string
		fake     *contrFake
		board    bool
		wantCode int
		wantOut  []string
		noOut    string
	}{
		{"consistent", &contrFake{}, true, 0, nil, contrRuleLine},
		{"finding", &contrFake{blocked: true}, true, 1, []string{contrRuleLine, "\n       herstel: "}, ""},
		{"only unchecked", &contrFake{kind: "gitlab"}, true, 0, []string{"niet gecontroleerd: blocked-lapsed — gitlab: "}, "herstel"},
		{"no board", &contrFake{blocked: true}, false, 0, []string{"niet gecontroleerd: active-status-with-block — geen board"}, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out, errOut, code := runContradictions(t, contrEnv(t, c.fake, c.board))
			if code != c.wantCode {
				t.Fatalf("exit = %d (stderr %q), want %d", code, errOut, c.wantCode)
			}
			for _, w := range c.wantOut {
				if !strings.Contains(out, w) {
					t.Errorf("stdout %q lacks %q", out, w)
				}
			}
			if c.noOut != "" && strings.Contains(out, c.noOut) {
				t.Errorf("stdout %q holds %q", out, c.noOut)
			}
		})
	}
}

func TestContradictionsJSONEmptyArrays(t *testing.T) {
	out, _, code := runContradictions(t, contrEnv(t, &contrFake{}, true), "--json")
	if code != 0 {
		t.Fatalf("exit = %d", code)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal([]byte(out), &raw); err != nil {
		t.Fatal(err)
	}
	if string(raw["findings"]) != "[]" || string(raw["unchecked"]) != "[]" {
		t.Errorf("body = %s, want findings and unchecked both []", out)
	}
}

func TestContradictionsBrokenExit2(t *testing.T) {
	boom := errors.New("boom")
	cases := []struct {
		name string
		env  overviewEnv
		want string
	}{
		{"forge error", contrEnv(t, &contrFake{planningErr: boom}, true), "boom"},
		{"not configured", overviewTestEnv(t, "t"), "forge not configured"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out, errOut, code := runContradictions(t, c.env)
			if code != 2 || !strings.Contains(errOut, c.want) || out != "" {
				t.Errorf("exit = %d, stdout %q, stderr %q; want 2, no stdout, %q", code, out, errOut, c.want)
			}
		})
	}
}

func TestWriteContradictionsText(t *testing.T) {
	res := contradiction.Result{
		Findings:  []contradiction.Finding{{Rule: "r1", Issue: 5, Repo: contrSlug, Reason: "why", Fix: "do it"}, {Rule: "r2", Issue: 6, Repo: contrSlug, Reason: "why2"}},
		Unchecked: []contradiction.Unchecked{{Repo: contrSlug, Rule: "r3", Reason: "no"}},
	}
	var out bytes.Buffer
	if err := writeContradictions(&out, res, false); err != nil {
		t.Fatal(err)
	}
	want := "#5  r1  why\n       herstel: do it\n#6  r2  why2\nniet gecontroleerd: r3 — no\n"
	if out.String() != want {
		t.Errorf("text = %q, want %q", out.String(), want)
	}
}

func TestContradictionSourcesRuns(t *testing.T) {
	served := serveForge{sources: []overview.RepoSource{{Slug: contrSlug, Src: &contrFake{}, Board: true,
		Labels: repoconfig.DefaultLabels()}}}
	if got := contradictionSources(served, nil)[0]; got.OpenRuns != nil || !got.Board || got.OwnParked == nil {
		t.Errorf("without a db: OpenRuns set = %v, Board = %v, OwnParked nil = %v", got.OpenRuns != nil, got.Board, got.OwnParked == nil)
	}
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "x.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	src := contradictionSources(served, st.DB)[0]
	if src.OpenRuns == nil {
		t.Fatal("with a db OpenRuns is nil")
	}
	if m, err := src.OpenRuns(context.Background()); err != nil || len(m) != 0 {
		t.Errorf("OpenRuns on an empty db = %v, %v", m, err)
	}
}

func TestWriteContradictionsTextTwoRepos(t *testing.T) {
	res := contradiction.Result{
		Findings:  []contradiction.Finding{{Rule: "r1", Issue: 5, Repo: "o/a", Reason: "why", Fix: "do it"}},
		Unchecked: []contradiction.Unchecked{{Repo: "o/b", Rule: "r3", Reason: "no"}},
	}
	var out bytes.Buffer
	if err := writeContradictions(&out, res, false); err != nil {
		t.Fatal(err)
	}
	want := "o/a#5  r1  why\n       herstel: do it\nniet gecontroleerd: o/b: r3 — no\n"
	if out.String() != want {
		t.Errorf("text = %q, want %q", out.String(), want)
	}
}

const (
	goneSlug   = "o/gone"
	goneReason = "lighthouse.toml: bad"
)

// A repo that does not open is one Unchecked "all" in text and --json, next to its stderr line;
// it is no finding, so the exit stays 0.
func TestContradictionsUnopenableIsUnchecked(t *testing.T) {
	env := contrEnv(t, &contrFake{}, true)
	env.Sources = func(string, string, io.Writer) (serveForge, error) {
		return serveForge{sources: []overview.RepoSource{{Slug: contrSlug, Src: &contrFake{}, Board: true,
			Labels: repoconfig.DefaultLabels()}}, unopenable: []server.Unopenable{{Slug: goneSlug, Reason: goneReason}}}, nil
	}
	want := contradiction.Unchecked{Repo: goneSlug, Rule: contradiction.RuleAll, Reason: "lezing mislukt: " + goneReason}
	out, _, code := runContradictions(t, env, "--json")
	var res contradiction.Result
	if err := json.Unmarshal([]byte(out), &res); err != nil || code != 0 {
		t.Fatalf("exit %d, %v: %s", code, err, out)
	}
	if !slices.Contains(res.Unchecked, want) {
		t.Errorf("unchecked = %+v, want %+v in it", res.Unchecked, want)
	}
	text, _, code := runContradictions(t, env)
	if line := "niet gecontroleerd: o/gone: all — lezing mislukt: " + goneReason; code != 0 || !strings.Contains(text, line) {
		t.Errorf("exit %d, text %q; want 0 and %q", code, text, line)
	}
}
