package cli

import (
	"bytes"
	"strings"
	"testing"
)

// runDirectionJSON runs `lighthouse direction <args>` and returns the exit code and both streams.
func runDirectionJSON(t *testing.T, args ...string) (code int, out, errOut string) {
	t.Helper()
	var o, e bytes.Buffer
	root := NewRoot(strings.NewReader(""), &o, &e)
	root.SetArgs(append([]string{"direction"}, args...))
	code = execute(root, &e)
	return code, o.String(), e.String()
}

// directionGolden runs setup and the command inside a subtest, so the cwd of the temp repo is
// gone when the output is compared: compareGolden reads testdata/golden relative to the package.
func directionGolden(t *testing.T, name, golden string, wantCode int, wantStderr bool, setup func(*testing.T), args ...string) {
	t.Helper()
	var out string
	t.Run(name, func(t *testing.T) {
		setup(t)
		code, o, errOut := runDirectionJSON(t, args...)
		if code != wantCode || strings.Contains(errOut, refsCouldNot) != wantStderr || (!wantStderr && errOut != "") {
			t.Fatalf(refsGot, code, o, errOut)
		}
		out = o
	})
	if !t.Failed() {
		compareGolden(t, golden, out)
	}
}

func directionBrokenAreaRepo(t *testing.T) {
	t.Helper()
	directionRepo(t, map[string]string{"lighthouse.toml": directionLabelsTOML,
		"labels.md": "| Label | Kleur | Betekenis |\n|---|---|---|\n| `2-area:core` | `4C1D95` | core |\n",
		"s.md":      directionStrategy, "t.md": directionTenets,
		"areas/core.md": strings.Replace(directionArea, "## Crux", "## Kern", 1)})
}

func directionCleanRepo(t *testing.T) {
	t.Helper()
	directionRepo(t, map[string]string{"lighthouse.toml": directionTOML, "s.md": directionStrategy,
		"t.md": directionTenets, "areas/.keep": ""})
}

// Red when `direction check --json` changes its bytes, its exit code, or prints text on stdout.
func TestDirectionCheckJSON_Golden(t *testing.T) {
	directionGolden(t, "findings", "direction_check.json", 1, false, directionBrokenAreaRepo, "check", "--json")
	directionGolden(t, "clean", "direction_check_clean.json", 0, false, directionCleanRepo, "check", "--json")
	directionGolden(t, "could not check", "direction_check_could_not_check.json", exitCouldNotCheck, true,
		func(t *testing.T) { directionRepo(t, map[string]string{"lighthouse.toml": "[paths\n"}) }, "check", "--json")
}

// Red when `direction refs --json` changes its bytes, puts skipped in findings, or breaks an exit.
func TestDirectionRefsJSON_Golden(t *testing.T) {
	directionGolden(t, "findings", "direction_refs.json", 1, false,
		func(t *testing.T) { refsRepo(t, "x\n\nzie dispatcher N9\n") }, "refs", "--json", refsSpecFile)
	directionGolden(t, "clean", "direction_refs_clean.json", 0, false,
		func(t *testing.T) { refsRepo(t, "zie dispatcher N1\n") }, "refs", "--json", refsSpecFile)
	directionGolden(t, "skipped is details", "direction_refs_skipped.json", 0, false,
		func(t *testing.T) {
			directionRepo(t, map[string]string{refsTOMLName: refsNLProj, refsSpecFile: "dispatcher N9\n"})
		}, "refs", "--json", refsSpecFile)
	directionGolden(t, "could not check", "direction_refs_could_not_check.json", exitCouldNotCheck, true,
		func(t *testing.T) {
			directionRepo(t, map[string]string{refsTOMLName: "[paths\n", refsSpecFile: "x\n"})
		}, "refs", "--json", refsSpecFile)
}

// Red when `--json` changes the exit code of `direction check` or `direction refs`.
func TestDirectionCheckJSONExitCodesUnchanged(t *testing.T) {
	cases := []struct {
		name  string
		setup func(*testing.T)
		args  []string
		want  int
	}{
		{"check findings", directionBrokenAreaRepo, []string{"check"}, 1},
		{"check clean", directionCleanRepo, []string{"check"}, 0},
		{"check could not check", func(t *testing.T) {
			directionRepo(t, map[string]string{"lighthouse.toml": "[paths\n"})
		}, []string{"check"}, exitCouldNotCheck},
		{"refs findings", func(t *testing.T) { refsRepo(t, "dispatcher N9\n") }, []string{"refs", refsSpecFile}, 1},
		{"refs clean", func(t *testing.T) { refsRepo(t, "dispatcher N1\n") }, []string{"refs", refsSpecFile}, 0},
		{"refs could not check", func(t *testing.T) { refsRepo(t, "x\n") }, []string{"refs", "nope.md"}, exitCouldNotCheck},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tc.setup(t)
			plain, _, _ := runDirectionJSON(t, tc.args...)
			withJSON, _, _ := runDirectionJSON(t, append([]string{tc.args[0], "--json"}, tc.args[1:]...)...)
			if plain != tc.want || withJSON != tc.want {
				t.Errorf("exit without --json %d, with %d, want %d", plain, withJSON, tc.want)
			}
		})
	}
}
