package maps

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/packs"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

func sourceIDs(srcs []Source) []string {
	var ids []string
	for _, s := range srcs {
		ids = append(ids, s.ID)
	}
	return ids
}

func runShNamesOf(t *testing.T, path string) []string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	names, err := packs.RunShNames(data)
	if err != nil {
		t.Fatal(err)
	}
	return names
}

func TestRunShNames(t *testing.T) {
	core := runShNamesOf(t, "../../pack/core/hooks/hooks.json")
	for _, want := range []string{"main-commit-gate", "commit-test-gate"} {
		if n := strings.Count(strings.Join(core, " ")+" ", want+" "); n != 1 {
			t.Errorf("%s appears %d times in %v, want 1", want, n, core)
		}
	}
	if !slices.Contains(runShNamesOf(t, "../../pack/go/hooks/hooks.json"), "gofmt-check") {
		t.Error("non-core names lack gofmt-check")
	}
	bad := []byte(`{"hooks":{"Stop":[{"hooks":[{"command":"rm -rf"}]}]}}`)
	if _, err := packs.RunShNames(bad); err == nil {
		t.Error("a command outside the plugin hooks dir is not an error")
	}
}

func TestSourcesGlob(t *testing.T) {
	root := fixtureRepo(t, map[string]string{
		"pack/core/skills/alpha/SKILL.md": "x",
		"pack/go/skills/beta/SKILL.md":    "x",
		"pack/go/skills/gamma/SKILL.md":   "x",
	})
	c := repoconfig.Cover{
		Kind: "skill", Each: "pack/*/skills/*", ID: "skill:{name}",
		Except: []string{"pack/go/skills/gamma"},
	}
	got, err := Sources(root, c)
	if err != nil {
		t.Fatal(err)
	}
	want := []Source{
		{ID: "skill:alpha", Kind: "skill", Path: "pack/core/skills/alpha"},
		{ID: "skill:beta", Kind: "skill", Path: "pack/go/skills/beta"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestSourcesLevels(t *testing.T) {
	root := fixtureRepo(t, map[string]string{
		"pack/core/levels.toml": "base = [\"run.sh\"]\non = [\"main-commit-gate\", \"skill:start-issue\"]\n" +
			"[standard.components]\nworktree-check = \"log\"\n\"skill:write-pr\" = \"on\"\n",
	})
	c := repoconfig.Cover{Kind: "component", Each: "pack/*/levels.toml", Registry: "levels-components", ID: "{name}"}
	got, err := Sources(root, c)
	if err != nil {
		t.Fatal(err)
	}
	want := []Source{
		{ID: "main-commit-gate", Kind: "component"},
		{ID: "run.sh", Kind: "component"},
		{ID: "skill:start-issue", Kind: "skill"},
		{ID: "skill:write-pr", Kind: "skill"},
		{ID: "worktree-check", Kind: "component"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	c.Except = []string{"run.sh"}
	got, _ = Sources(root, c)
	if slices.Contains(sourceIDs(got), "run.sh") {
		t.Error("except by name did not drop run.sh")
	}
}

func TestSourcesHooksJSON(t *testing.T) {
	root := fixtureRepo(t, map[string]string{
		"pack/core/hooks/hooks.json": `{"hooks":{"Stop":[{"hooks":[{"command":"${CLAUDE_PLUGIN_ROOT}/hooks/run.sh a-gate"}]}]}}`,
		"pack/go/hooks/hooks.json":   `{"hooks":{"Stop":[{"hooks":[{"command":"${CLAUDE_PLUGIN_ROOT}/hooks/b-check.sh"}]}]}}`,
	})
	c := repoconfig.Cover{Kind: "hook", Each: "pack/*/hooks/hooks.json", Registry: "hooks-json", ID: "{name}"}
	got, err := Sources(root, c)
	if err != nil {
		t.Fatal(err)
	}
	want := []Source{
		{ID: "a-gate", Kind: "hook", Path: "pack/core/hooks/hooks.json"},
		{ID: "b-check", Kind: "hook", Path: "pack/go/hooks/hooks.json"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestSourcesJobs(t *testing.T) {
	c := repoconfig.Cover{Kind: "job", Registry: "scheduled-jobs", ID: "job:{name}"}
	got, err := Sources(t.TempDir(), c)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(sourceIDs(got), "job:map-refresh") {
		t.Errorf("ids = %v, want job:map-refresh", sourceIDs(got))
	}
	if _, err := Sources(t.TempDir(), repoconfig.Cover{Registry: "nope", ID: "{name}"}); err == nil || !strings.Contains(err.Error(), "nope") {
		t.Errorf("unknown registry error = %v", err)
	}
}
