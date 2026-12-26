package cli

import (
	"os"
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

// archCase is one scenario of `architecture affected|closes`: setup builds the repo, run runs the
// command (with or without --json) and returns the code and both streams.
type archCase struct {
	name, golden string
	wantCode     int
	setup        func(*testing.T)
	run          func(*testing.T, ...string) (int, string, string)
	wantStderr   string
}

func runAffectedArgs(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	return runAffected(t, args...)
}

func runClosesArgs(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	return runCloses(t, closesBody, args...)
}

func affectedTouched(t *testing.T) {
	t.Helper()
	affectedRepo(t, architectureTOML, true)
	if err := os.WriteFile("docs/architecture/x.md", []byte(architectureArea+"\nchanged\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitCLI(t, "commit", "-q", "-am", "doc")
}

var affectedCases = []archCase{
	{"all touched", "architecture_affected_touched.json", 0, affectedTouched, runAffectedArgs, ""},
	{"one untouched", "architecture_affected.json", 1, func(t *testing.T) { affectedRepo(t, architectureTOML, true) }, runAffectedArgs, ""},
	{"empty diff", "architecture_affected_could_not_check.json", exitCouldNotCheck, func(t *testing.T) { affectedRepo(t, architectureTOML, false) }, runAffectedArgs, "COULD NOT CHECK"},
	{"off", "architecture_affected_off.json", 0, func(t *testing.T) { affectedRepo(t, archOffTOML, true) }, runAffectedArgs, "off:"},
}

var closesCases = []archCase{
	{"hit", "architecture_closes.json", 1, closesRepo, runClosesArgs, ""},
	{"clean", "architecture_closes_clean.json", 0, func(t *testing.T) { closesRepo(t) }, func(t *testing.T, a ...string) (int, string, string) {
		return runCloses(t, "Closes #893", a...)
	}, ""},
	{"skipped", "architecture_closes_skipped.json", 0, noGoRepo, runClosesArgs, "skipped"},
	{"could not check", "architecture_closes_could_not_check.json", exitCouldNotCheck, func(t *testing.T) {
		closesRepo(t)
		if err := os.Remove(architectureFactory); err != nil {
			t.Fatal(err)
		}
	}, runClosesArgs, "COULD NOT CHECK"},
	{"off", "architecture_closes_off.json", 0, func(t *testing.T) { architectureRepo(t, archOffTOML, architectureArea) }, runClosesArgs, "off:"},
}

func archCaseGolden(t *testing.T, cases []archCase) {
	t.Helper()
	for _, tc := range cases {
		var out string
		t.Run(tc.name, func(t *testing.T) {
			tc.setup(t)
			code, o, errOut := tc.run(t, archJSONFlag)
			if code != tc.wantCode || !strings.Contains(errOut, tc.wantStderr) || strings.Count(o, "\n") != 1 {
				t.Fatalf(outFmt, code, o, errOut)
			}
			out = o
		})
		if !t.Failed() {
			compareGolden(t, tc.golden, out)
		}
	}
}

func archCaseExit(t *testing.T, cases []archCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tc.setup(t)
			plain, _, _ := tc.run(t)
			withJSON, _, _ := tc.run(t, archJSONFlag)
			if plain != tc.wantCode || withJSON != tc.wantCode {
				t.Errorf("exit without --json %d, with %d, want %d", plain, withJSON, tc.wantCode)
			}
		})
	}
}

// Red when `architecture affected --json` changes its bytes, its exit code, or prints text on stdout.
func TestArchitectureAffectedJSON_Golden(t *testing.T) { archCaseGolden(t, affectedCases) }

// Red when `--json` changes the exit code of `architecture affected`.
func TestArchitectureAffectedJSONExitCodesUnchanged(t *testing.T) { archCaseExit(t, affectedCases) }

// Red when `architecture closes --json` changes its bytes, its exit code, or prints text on stdout.
func TestArchitectureClosesJSON_Golden(t *testing.T) { archCaseGolden(t, closesCases) }

// Red when `--json` changes the exit code of `architecture closes`.
func TestArchitectureClosesJSONExitCodesUnchanged(t *testing.T) { archCaseExit(t, closesCases) }
