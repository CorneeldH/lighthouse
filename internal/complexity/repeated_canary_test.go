//go:build canary

// The canaries of the repeated_strings axis (#796): the real eslint with the embedded rule on a flat
// config and an eslintrc fixture, and the real hooks on a counter that rises. They run `npm ci`
// and need the network, so they run in the `canary` job of CI.
package complexity

import (
	"path/filepath"
	"reflect"
	"regexp"
	"testing"
)

// repeatedCommon is a source that both fixtures parse: every counted position three times, and the
// shapes that must not count. A value that is expected has a name of its own, so a finding says
// which position counted.
const repeatedCommon = `
export function counted(s, row, f, a, b) {
  const x = [s === "cmp", s !== "cmp", "cmp" == s];
  const y = ["in" in row, "in" in a, "in" in b];
  const z = [{ "key": 1 }, { "key": 2 }, { 'key': 3 }];
  const w = [row["mem"], a["mem"], b["mem"]];
  const c = [{ ["ck"]: 1 }, { ["ck"]: 2 }, { ["ck"]: 3 }];
  const t = [s === "tpl", s === 'tpl', s === ` + "`tpl`" + `];
  // eslint-disable-next-line
  const d = [s === "dis", s === "dis", s === "dis"];
  switch (s) {
    case "case": return 1;
    case 'case': return 2;
    case ` + "`case`" + `: return 3;
  }
  return [x, y, z, w, c, t, d];
}

export function notCounted(s, row, f, a) {
  const empty = [s === "", s !== "", "" == s];
  const arg = [f("arg"), f("arg"), f("arg")];
  const ident = [{ name: 1 }, { name: 2 }, { name: 3 }];
  const prop = [row.status, a.status, s.status];
  const spread = [{ ...a }, { ...a }, { ...a }];
  const short = [{ s }, { s }, { s }];
  const assigned = ["asg", "asg", "asg"];
  const twice = [s === "two", s === "two"];
  return [empty, arg, ident, prop, spread, short, assigned, twice];
}
`

// repeatedTypes is TypeScript only: a type literal is no counted position.
const repeatedTypes = `
type A = "tlit";
type B = "tlit" | "other";
type C = { kind: "tlit" };
export type { A, B, C };
`

// repeatedWant is what the rule must report for repeatedCommon: value to occurrences. The computed
// key ["ck"] counts as a key, documented behaviour of the rule.
var repeatedWant = map[string]int{
	`"cmp"`: 3, `"in"`: 3, `"key"`: 3, `"mem"`: 3, `"ck"`: 3, `"tpl"`: 3, `"dis"`: 3, `"case"`: 3,
}

func TestNodeRepeatedRealESLint(t *testing.T) {
	cases := []struct {
		fixture, file, extra string
	}{
		{"flat-ts", "src/repeated.ts", repeatedTypes},
		{"eslintrc-js", "src/repeated.js", ""},
	}
	for _, c := range cases {
		t.Run(c.fixture, func(t *testing.T) {
			assertCounts(t, measureRepeated(t, c.fixture, c.file, repeatedCommon+c.extra), repeatedWant)
		})
	}
}

// measureRepeated runs the real eslint on a copy of the fixture with the source in file, and
// returns the quoted value to occurrences of the repeated_strings findings.
func measureRepeated(t *testing.T, fixture, file, source string) map[string]int {
	t.Helper()
	needTool(t, "node")
	repo := fixtureRepo(t, filepath.Join(repoRoot, "internal/complexity/testdata/node-repeated", fixture), "node")
	writeFile(t, filepath.Join(repo, file), source)
	scores, unchecked, err := MeasureNode(".", Env{Root: repo, CacheDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if len(unchecked) > 0 {
		t.Fatalf("nothing may be unmeasurable: %v", unchecked)
	}
	got := map[string]int{}
	for _, s := range scores {
		if s.Axis == RepeatedStrings {
			got[s.Func] += s.Score
		}
	}
	return got
}

// TestNodeBiomeOnlyRealESLint: a root that lints with Biome and has no eslint of its own is
// measured on all three axes by the measurement set, and its JSX file parses.
func TestNodeBiomeOnlyRealESLint(t *testing.T) {
	needTool(t, "node")
	needTool(t, "npm")
	repo := t.TempDir()
	copyFixture(t, filepath.Join(repoRoot, "internal/complexity/testdata/node-biome-only"), repo)
	scores, unchecked, err := MeasureNode(".", Env{Root: repo, CacheDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if len(unchecked) > 0 {
		t.Fatalf("nothing may be unmeasurable, src/b.jsx included: %v", unchecked)
	}
	over := overLimits(t, scores, "src/a.ts", `"open"`)
	for _, a := range []Axis{Cyclomatic, Cognitive, RepeatedStrings} {
		if !over[a] {
			t.Errorf("no %s finding in %+v", a, scores)
		}
	}
}

// TestNodeMeasureRespectsGitignoreRealESLint: in a git repository the real runner measures what
// git tracks or does not ignore, a new file with glob characters in its name included, and not the
// build output in .gitignore.
func TestNodeMeasureRespectsGitignoreRealESLint(t *testing.T) {
	needTool(t, "node")
	needTool(t, "npm")
	needTool(t, "git")
	repo := t.TempDir()
	thrice := func(v string) string {
		return "export const f = (s) => s === \"" + v + "\" || s === \"" + v + "\" || s === \"" + v + "\";\n"
	}
	writeFile(t, filepath.Join(repo, "package.json"), "{}\n")
	writeFile(t, filepath.Join(repo, ".gitignore"), "out/\n")
	mustRun(t, repo, "git", "init", "-q")
	mustRun(t, repo, "git", "add", "-A")
	writeFile(t, filepath.Join(repo, "src", "[slug].js"), thrice("new"))
	writeFile(t, filepath.Join(repo, "out", "x.js"), thrice("built"))
	scores, unchecked, err := MeasureNode(".", Env{Root: repo, CacheDir: t.TempDir()})
	if err != nil || len(unchecked) > 0 {
		t.Fatalf("err %v, unchecked %v", err, unchecked)
	}
	want := []Score{{Lang: LangNode, File: "src/[slug].js", Line: 1, Func: `"new"`, Axis: RepeatedStrings, Score: 3}}
	if !reflect.DeepEqual(scores, want) {
		t.Errorf("scores = %+v, want %+v", scores, want)
	}
}

// overLimits says per axis whether scores has a finding above its counter threshold; for repeated
// strings only value counts. A score outside file is an error.
func overLimits(t *testing.T, scores []Score, file, value string) map[Axis]bool {
	t.Helper()
	limit := map[Axis]int{Cyclomatic: 10, Cognitive: 15, RepeatedStrings: 2}
	over := map[Axis]bool{}
	for _, s := range scores {
		if s.File != file {
			t.Errorf("score outside %s: %+v", file, s)
		}
		if s.Axis != RepeatedStrings || s.Func == value {
			over[s.Axis] = over[s.Axis] || s.Score > limit[s.Axis]
		}
	}
	return over
}

func assertCounts(t *testing.T, got, want map[string]int) {
	t.Helper()
	for v, n := range want {
		if got[v] != n {
			t.Errorf("value %s: %d occurrences, want %d", v, got[v], n)
		}
	}
	for v, n := range got {
		if _, ok := want[v]; !ok {
			t.Errorf("value %s counted %d times, want it not to count", v, n)
		}
	}
}

var counterRiseRe = regexp.MustCompile(`(?m)^\S+:\d+: counter-rise `)

// repeatedRiseCases are the two hooks: a baseline with repeated_strings = 0 and a file with one
// value three times.
var repeatedRiseCases = []struct {
	hook, touch, source, baseline string
	files                         map[string]string
}{
	{"go", "app.go",
		"package app\n\nfunc F(s string) bool { return s == \"open\" || s == \"open\" || s == \"open\" }\n",
		"[go]\ncyclomatic_over_10 = 0\ncognitive_over_15 = 0\nrepeated_strings = 0\n",
		map[string]string{"go.mod": "module example.test/app\n\ngo 1.22\n"}},
	{"node", "src/app.js",
		"export const f = (s) => s === \"open\" || s === \"open\" || s === \"open\";\n",
		"[node]\ncyclomatic_over_10 = 0\ncognitive_over_15 = 0\nrepeated_strings = 0\n", nil},
}

// TestComplexityCanaryRepeatedStringsRise: the real hook and binary block on a rise of
// repeated_strings, with exactly one counter-rise line.
func TestComplexityCanaryRepeatedStringsRise(t *testing.T) {
	for _, c := range repeatedRiseCases {
		t.Run(c.hook, func(t *testing.T) {
			stdout, stderr, code := runRepeatedRise(t, c.hook, c.touch, c.source, c.baseline, c.files)
			if n := len(counterRiseRe.FindAllString(stderr, -1)); code != 2 || n != 1 {
				t.Errorf("exit %d with %d counter-rise lines, want 2 and 1\nstdout: %s\nstderr: %s", code, n, stdout, stderr)
			}
		})
	}
}

// runRepeatedRise builds the repository of one hook and runs the hook for a turn that wrote touch.
func runRepeatedRise(t *testing.T, hook, touch, source, baseline string, files map[string]string) (stdout, stderr string, code int) {
	t.Helper()
	fixture := t.TempDir()
	if hook == "node" {
		copyFixture(t, filepath.Join(repoRoot, "internal/complexity/testdata/node-repeated/flat-ts"), fixture)
	}
	for name, content := range files {
		writeFile(t, filepath.Join(fixture, name), content)
	}
	writeFile(t, filepath.Join(fixture, touch), source)
	writeFile(t, filepath.Join(fixture, BaselineFile), baseline)
	repo := fixtureRepo(t, fixture, hook)
	return runHook(t, repo, canaryCase{Hook: hook, Touch: touch})
}
