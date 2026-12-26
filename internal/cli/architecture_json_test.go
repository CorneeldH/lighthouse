package cli

import (
	"strings"
	"testing"
)

const (
	archJSONFlag   = "--json"
	archBrokenArea = "---\narea: [x\n---\n# X\n"
	archOffTOML    = "[project]\nlanguage = \"en\"\n"
)

// runArchitectureJSON runs `lighthouse architecture check [--json]` in the temp repo.
func runArchitectureJSON(t *testing.T, args ...string) (code int, out, errOut string) {
	t.Helper()
	return runArchitectureArgs(t, append([]string{archCheck}, args...)...)
}

func architectureGolden(t *testing.T, name, golden string, wantCode int, toml, area string, generate bool) {
	t.Helper()
	var out string
	t.Run(name, func(t *testing.T) {
		architectureRepo(t, toml, area)
		if generate {
			if code, o, e := runArchitecture(t, archGenerate); code != 0 {
				t.Fatalf("generate: "+outFmt, code, o, e)
			}
		}
		code, o, errOut := runArchitectureJSON(t, archJSONFlag)
		if code != wantCode || strings.Contains(o, "COULD NOT CHECK") ||
			(wantCode == exitCouldNotCheck && !strings.Contains(errOut, "COULD NOT CHECK")) {
			t.Fatalf(outFmt, code, o, errOut)
		}
		out = o
	})
	if !t.Failed() {
		compareGolden(t, golden, out)
	}
}

// Red when `architecture check --json` changes its bytes, its exit code, or prints text on stdout.
func TestArchitectureCheckJSON_Golden(t *testing.T) {
	architectureGolden(t, dirFindings, "architecture_check.json", 1, architectureTOML, architectureArea, false)
	architectureGolden(t, dirClean, "architecture_check_clean.json", 0, architectureTOML, architectureArea, true)
	architectureGolden(t, dirCouldNot, "architecture_check_could_not_check.json", exitCouldNotCheck, architectureTOML, archBrokenArea, false)
	architectureGolden(t, "off", "architecture_check_off.json", 0, archOffTOML, architectureArea, false)
}

// Red when `--json` changes the exit code of `architecture check`.
func TestArchitectureCheckJSONExitCodesUnchanged(t *testing.T) {
	cases := []struct {
		name, toml, area string
		generate         bool
		want             int
	}{
		{dirFindings, architectureTOML, architectureArea, false, 1},
		{dirClean, architectureTOML, architectureArea, true, 0},
		{dirCouldNot, architectureTOML, archBrokenArea, false, exitCouldNotCheck},
		{"off", archOffTOML, architectureArea, false, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			architectureRepo(t, tc.toml, tc.area)
			if tc.generate {
				runArchitecture(t, archGenerate)
			}
			plain, _, _ := runArchitectureJSON(t)
			withJSON, _, _ := runArchitectureJSON(t, archJSONFlag)
			if plain != tc.want || withJSON != tc.want {
				t.Errorf("exit without --json %d, with %d, want %d", plain, withJSON, tc.want)
			}
		})
	}
}
