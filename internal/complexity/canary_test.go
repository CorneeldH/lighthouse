//go:build canary

// The canaries of the two complexity gates (#384): the real hook, the real binary and, for Node,
// the real eslint against a small repository per rule ID. The Node canaries run `npm ci` and need
// the network, so they run in the `canary` job of CI, not in go-test.
package complexity

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"
)

var (
	binDir   string // the directory of the built lighthouse
	repoRoot string // this checkout
)

func TestMain(m *testing.M) {
	os.Exit(runMain(m))
}

func runMain(m *testing.M) int {
	var err error
	if repoRoot, err = filepath.Abs("../.."); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if binDir, err = os.MkdirTemp("", "canary-bin-"); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer func() { _ = os.RemoveAll(binDir) }()
	build := exec.Command("go", "build", "-o", filepath.Join(binDir, "lighthouse"), "./cmd/lighthouse")
	build.Dir = repoRoot
	if out, err := build.CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "go build: %v\n%s", err, out)
		return 1
	}
	return m.Run()
}

// canaryCase is the canary.json of a fixture: what the turn touched and what the hook must answer.
type canaryCase struct {
	Hook  string `json:"hook"`
	Touch string `json:"touch"`
	Exit  int    `json:"exit"`
	ID    string `json:"id"`
}

// complexityGates are the two gates and the directory of their fixtures.
var complexityGates = map[string]string{
	"go":   "internal/complexity/testdata/go-complexity-gate",
	"node": "internal/complexity/testdata/node-complexity-gate",
}

var blockingRulesRe = regexp.MustCompile(`(?m)^BLOCKING_RULES="([^"]*)"$`)

func gateScript(hook string) string {
	return filepath.Join(repoRoot, "pack", hook, "hooks", hook+"-complexity-gate.sh")
}

func blockingRules(t *testing.T, hook string) []string {
	t.Helper()
	data, err := os.ReadFile(gateScript(hook))
	if err != nil {
		t.Fatal(err)
	}
	m := blockingRulesRe.FindSubmatch(data)
	if m == nil {
		t.Fatalf("%s-complexity-gate.sh has no BLOCKING_RULES line", hook)
	}
	ids := strings.Split(string(m[1]), ",")
	sort.Strings(ids)
	return ids
}

func fixtureDirs(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(repoRoot, dir))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	return names
}

// TestComplexityCanaryBijection fails on a blocking rule without a fixture, and on a fixture of a
// rule the hook does not block on.
func TestComplexityCanaryBijection(t *testing.T) {
	for hook, dir := range complexityGates {
		got, want := fixtureDirs(t, dir), blockingRules(t, hook)
		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Errorf("%s: fixture dirs %v, BLOCKING_RULES %v: one fixture per ID, no other", hook, got, want)
		}
	}
}

// TestComplexityCanaryPerRule runs each fixture of each blocking rule through the hook: exit 2 and
// a finding line with the ID on stderr.
func TestComplexityCanaryPerRule(t *testing.T) {
	for hook, dir := range complexityGates {
		for _, id := range fixtureDirs(t, dir) {
			t.Run(hook+"/"+id, func(t *testing.T) {
				fixture := filepath.Join(repoRoot, dir, id)
				c := loadCanaryCase(t, fixture)
				if c.Exit != 2 || c.ID != id || c.Hook != hook {
					t.Fatalf("canary.json of %s/%s must say hook %s, exit 2, id %s: %+v", hook, id, hook, id, c)
				}
				runCanary(t, fixture, c)
			})
		}
	}
}

// TestComplexityCanaryNoBaselineHint: a Go repository without complexity-baseline.toml, every
// function within the hard limit. The real hook and binary pass, and the hint to write a baseline
// reaches the user as a systemMessage.
func TestComplexityCanaryNoBaselineHint(t *testing.T) {
	fixture := t.TempDir()
	writeFile(t, filepath.Join(fixture, "go.mod"), "module example.test/app\n\ngo 1.22\n")
	writeFile(t, filepath.Join(fixture, "app.go"), "package app\n\nfunc F() int { return 1 }\n")
	c := canaryCase{Hook: "go", Touch: "app.go", Exit: 0}
	repo := fixtureRepo(t, fixture, c.Hook)
	stdout, stderr, code := runHook(t, repo, c)
	want := `{"systemMessage":"go-complexity-gate: no baseline for go: run lighthouse complexity tighten --init"}` + "\n"
	if code != 0 || stdout != want {
		t.Errorf("exit %d, stdout %q, stderr %q; want 0 and %q", code, stdout, stderr, want)
	}
}

// runCanary copies the fixture to a temp repository and runs the hook for a turn that wrote
// c.Touch. In the repository itself `git ls-files` and Discover would not measure the fixture:
// testdata is skipped.
func runCanary(t *testing.T, fixture string, c canaryCase) {
	t.Helper()
	repo := fixtureRepo(t, fixture, c.Hook)
	stdout, stderr, code := runHook(t, repo, c)
	if code != c.Exit {
		t.Fatalf("exit %d, want %d\nstdout: %s\nstderr: %s", code, c.Exit, stdout, stderr)
	}
	// A finding line, not the ID alone: the hook's own header names every blocking ID.
	finding := regexp.MustCompile(`(?m)^\S+:\d+: ` + regexp.QuoteMeta(c.ID) + ` `)
	if n := len(finding.FindAllString(stderr, -1)); n != 1 {
		t.Errorf("stderr has %d finding lines with the rule ID %s, want exactly 1:\n%s", n, c.ID, stderr)
	}
}

// fixtureRepo is a committed git repository with the fixture in it; a Node fixture gets its
// node_modules from `npm ci`.
func fixtureRepo(t *testing.T, fixture, hook string) string {
	t.Helper()
	needTool(t, "git")
	needTool(t, "jq")
	repo := filepath.Join(t.TempDir(), "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	repo, err := filepath.EvalSymlinks(repo)
	if err != nil {
		t.Fatal(err)
	}
	copyFixture(t, fixture, repo)
	writeFile(t, filepath.Join(repo, ".gitignore"), "node_modules/\n")
	writeFile(t, filepath.Join(repo, "lighthouse.toml"), "[project]\nlanguage = \"en\"\n\n[forge]\nkind = \"github\"\nrepo = \"Acme/widgets\"\n")
	mustRun(t, repo, "git", "init", "-q")
	mustRun(t, repo, "git", "add", "-A")
	mustRun(t, repo, "git", "-c", "user.name=canary", "-c", "user.email=canary@example.test", "commit", "-q", "-m", "fixture")
	if hook == "node" {
		needTool(t, "npm")
		mustRun(t, repo, "npm", "ci", "--ignore-scripts", "--no-audit", "--no-fund")
	}
	return repo
}

func runHook(t *testing.T, repo string, c canaryCase) (stdout, stderr string, code int) {
	t.Helper()
	cmd := exec.Command(gateScript(c.Hook))
	cmd.Dir = repo
	cmd.Stdin = strings.NewReader(stopPayload(t, repo, c.Touch))
	cmd.Env = append(os.Environ(),
		"PATH="+binDir+string(os.PathListSeparator)+os.Getenv("PATH"),
		"CLAUDE_PROJECT_DIR="+repo,
		"LIGHTHOUSE_REPO_ROOT="+repo,
		"XDG_CACHE_HOME="+t.TempDir(), // the usage state: no alarm of this machine
	)
	var out, errOut strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err := cmd.Run()
	if ee, ok := err.(*exec.ExitError); ok {
		return out.String(), errOut.String(), ee.ExitCode()
	}
	if err != nil {
		t.Fatal(err)
	}
	return out.String(), errOut.String(), 0
}

// stopPayload is the Stop payload of a turn whose one Write touched touch. The prompt lies in the
// future: the commit that built the fixture is then before the turn.
func stopPayload(t *testing.T, repo, touch string) string {
	t.Helper()
	prompt := time.Now().Add(time.Hour).UTC()
	entries := []map[string]any{
		{"type": "user", "timestamp": prompt.Format("2006-01-02T15:04:05.000Z"), "cwd": repo,
			"message": map[string]any{"role": "user", "content": "go"}},
		{"type": "assistant", "timestamp": prompt.Add(time.Second).Format("2006-01-02T15:04:05.000Z"), "cwd": repo,
			"message": map[string]any{"role": "assistant", "content": []map[string]any{{
				"type": "tool_use", "id": "toolu_1", "name": "Write",
				"input": map[string]any{"file_path": filepath.Join(repo, touch)},
			}}}},
	}
	var lines strings.Builder
	for _, e := range entries {
		b, err := json.Marshal(e)
		if err != nil {
			t.Fatal(err)
		}
		lines.Write(b)
		lines.WriteByte('\n')
	}
	transcript := filepath.Join(t.TempDir(), "transcript.jsonl")
	writeFile(t, transcript, lines.String())
	payload, err := json.Marshal(map[string]any{
		"session_id": "canary", "transcript_path": transcript, "cwd": repo,
		"hook_event_name": "Stop", "stop_hook_active": false,
	})
	if err != nil {
		t.Fatal(err)
	}
	return string(payload)
}

func loadCanaryCase(t *testing.T, dir string) canaryCase {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "canary.json"))
	if err != nil {
		t.Fatal(err)
	}
	var c canaryCase
	if err := json.Unmarshal(data, &c); err != nil {
		t.Fatalf("%s/canary.json: %v", dir, err)
	}
	return c
}

// needTool fails the test when the tool is missing and CI is set, else skips: a canary that
// skips on CI would read as green.
func needTool(t *testing.T, name string) {
	t.Helper()
	if _, err := exec.LookPath(name); err == nil {
		return
	}
	if os.Getenv("CI") != "" {
		t.Fatalf("%s is not on PATH, and the canary must run on CI", name)
	}
	t.Skipf("%s is not on PATH", name)
}

func mustRun(t *testing.T, dir, name string, args ...string) {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s %s: %v\n%s", name, strings.Join(args, " "), err, out)
	}
}

// copyFixture copies a fixture into dst, canary.json left out.
func copyFixture(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if rel == "canary.json" {
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
