package review

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/stubbin"
	"github.com/CorneeldH/lighthouse/internal/testpath"
	"github.com/CorneeldH/lighthouse/internal/usage"
)

// fakeCodex is a `codex` that records its argv and answers `exec` with a clean result.
const fakeCodex = `printf '%s\n' "$@" > "$CAPTURE"
out=""
while [ "$#" -gt 0 ]; do
  if [ "$1" = "-o" ]; then out="$2"; fi
  shift
done
echo '{"review_markdown":"x","status":"Clean","findings":[{"severity":"MAJOR"}]}' > "$out"
`

type round struct {
	opts    Options
	capture string
	stdout  bytes.Buffer
	stderr  bytes.Buffer
}

// newRound sets a repo with a document, a fake codex on the PATH and a clean HOME.
func newRound(t *testing.T) *round {
	t.Helper()
	tmp := t.TempDir()
	repo := filepath.Join(tmp, "repo")
	bin := filepath.Join(tmp, "bin")
	home := filepath.Join(tmp, "home")
	for _, d := range []string{filepath.Join(repo, "docs"), bin, filepath.Join(home, ".codex")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write := func(path, body string, mode os.FileMode) {
		if err := os.WriteFile(path, []byte(body), mode); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(repo, "docs", "doc.md"), "# doc\n", 0o644)
	write(filepath.Join(home, ".codex", "auth.json"), "{}", 0o600)
	stubbin.RequirePOSIX(t, "fakeCodex records argv with printf and shifts positional parameters")
	stubbin.MakeScript(t, bin, "codex", fakeCodex)
	skill := filepath.Join(repo, ".claude", "skills", "lighthouse-review-spec")
	if err := os.MkdirAll(skill, 0o755); err != nil {
		t.Fatal(err)
	}
	write(filepath.Join(skill, "reviewer-prompt.md"), "---BEGIN PROMPT---\nSpec: {{DOC_PATH}} round {{ROUND}}\n---END PROMPT---\n", 0o644)
	write(filepath.Join(skill, "findings.schema.json"), "{}", 0o644)

	r := &round{capture: filepath.Join(tmp, "capture.txt")}
	stubbin.Prepend(t, bin)
	testpath.SetHome(t, home)
	t.Setenv("CODEX_HOME", "")
	t.Setenv("CODEX_SPECREVIEW_HOME", filepath.Join(tmp, "ch"))
	t.Setenv("LIGHTHOUSE_REPO_ROOT", repo)
	t.Setenv("LIGHTHOUSE_CODEX_BUDGET_CMD", "")
	t.Setenv("CAPTURE", r.capture)
	r.opts = Options{
		Kind: "spec", Doc: docsDir + "doc.md", Round: "1", Out: filepath.Join(tmp, "out", "round-1.json"),
		Stdout: &r.stdout, Stderr: &r.stderr,
	}
	return r
}

func (r *round) run() int { return RunRound(context.Background(), r.opts) }

func readJSON(t *testing.T, path string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(readFile(t, path), &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestBudgetPanicIsNotMeasurable(t *testing.T) {
	r := newRound(t)
	r.opts.ReadBudget = func(context.Context) (usage.BudgetOutcome, int, string) { panic("boem") }
	if code := r.run(); code != 0 {
		t.Fatalf("exit %d, stderr: %s", code, r.stderr.String())
	}
	if _, err := os.Stat(r.capture); err != nil {
		t.Error("codex exec was not called after a panicking budget check")
	}
	data := readFile(t, r.opts.Out+".budget.json")
	want := `{"decision": "not_measurable", "reason": "budget check failed: exit 1", "window": null, "reset_at": null, ` +
		`"session_pct": null, "week_pct": null, "source": null, "lower_bound": null, "thresholds": null, "reset_credits": null}` + "\n"
	if string(data) != want {
		t.Errorf("budget.json = %q, want %q", data, want)
	}
}

func TestBudgetFallbackStopsBeforeCodex(t *testing.T) {
	r := newRound(t)
	r.opts.ReadBudget = func(context.Context) (usage.BudgetOutcome, int, string) {
		return usage.BudgetOutcome{Decision: "fallback", Reason: "5h 92% ≥ 90%"}, 6, ""
	}
	if code := r.run(); code != ExitBudgetEmpty {
		t.Fatalf("exit %d, want 6", code)
	}
	if got := r.stderr.String(); got != "CODEX_BUDGET: fallback — 5h 92% ≥ 90%\n" {
		t.Errorf("stderr = %q", got)
	}
	if _, err := os.Stat(r.capture); err == nil {
		t.Error("codex exec was called")
	}
	if readJSON(t, r.opts.Out+".budget.json")["decision"] != "fallback" {
		t.Error("budget.json lacks decision fallback")
	}
}

func TestRoundRunsCodexAndSummarises(t *testing.T) {
	r := newRound(t)
	r.opts.Level = "max"
	r.opts.ReadBudget = func(context.Context) (usage.BudgetOutcome, int, string) {
		return usage.BudgetOutcome{Decision: "codex", Reason: "ok"}, 0, ""
	}
	if code := r.run(); code != 0 {
		t.Fatalf("exit %d, stderr: %s", code, r.stderr.String())
	}
	argv := strings.Split(strings.TrimSuffix(string(readFile(t, r.capture)), "\n"), "\n")
	repo := os.Getenv("LIGHTHOUSE_REPO_ROOT")
	want := []string{
		"exec", "--sandbox", "read-only", "-c", "model_reasoning_effort=max", "--cd", repo,
		"--output-schema", filepath.Join(repo, ".claude/skills/lighthouse-review-spec/findings.schema.json"),
		"-o", r.opts.Out, "--json", "Spec: " + docsDir + "doc.md round 1",
	}
	if strings.Join(argv, "\x00") != strings.Join(want, "\x00") {
		t.Errorf("argv = %q, want %q", argv, want)
	}
	wantLine := "ok | reviewer: gpt-6.3-astra | status: Clean | 1 findings (0B/1M/0m) | raw: " + r.opts.Out + "\n"
	if got := r.stdout.String(); got != wantLine {
		t.Errorf("stdout = %q, want %q", got, wantLine)
	}
	if got := string(readFile(t, filepath.Join(os.Getenv("CODEX_SPECREVIEW_HOME"), "config.toml"))); got != defaultConfigToml {
		t.Errorf("config.toml = %q", got)
	}
}

func TestMissingDocumentIsAUsageErrorAfterTheCodexCheck(t *testing.T) {
	r := newRound(t)
	r.opts.Doc = docsDir + "missing.md"
	if code := r.run(); code != ExitUsage {
		t.Fatalf("exit %d, want 2", code)
	}
	if !strings.Contains(r.stderr.String(), "document not found under the repo root") {
		t.Errorf("stderr = %q", r.stderr.String())
	}
	t.Setenv("PATH", t.TempDir())
	r.stderr.Reset()
	if code := r.run(); code != ExitNoCodex {
		t.Fatalf("exit %d, want 3", code)
	}
	if got := r.stderr.String(); got != "CODEX_MISSING: no codex in PATH\n" {
		t.Errorf("stderr = %q", got)
	}
}

func TestTail(t *testing.T) {
	var lines []string
	for i := 1; i <= 20; i++ {
		lines = append(lines, string(rune('a'+i-1)))
	}
	text := strings.Join(lines, "\n") + "\n"
	got := string(tail([]byte(text), 15))
	if want := strings.Join(lines[5:], "\n") + "\n"; got != want {
		t.Errorf("tail = %q, want %q", got, want)
	}
	if got := string(tail([]byte("a\nb"), 15)); got != "a\nb" {
		t.Errorf("short tail = %q", got)
	}
}

func TestRoundFailureExits(t *testing.T) {
	budgetOK := func(context.Context) (usage.BudgetOutcome, int, string) {
		return usage.BudgetOutcome{Decision: "codex", Reason: "ok"}, 0, ""
	}
	cases := []struct {
		name   string
		setup  func(t *testing.T, r *round)
		code   int
		stderr string
	}{
		{"not logged in", func(t *testing.T, _ *round) {
			if err := os.Remove(filepath.Join(os.Getenv("HOME"), ".codex", "auth.json")); err != nil {
				t.Fatal(err)
			}
		}, ExitNoLogin, "CODEX_UNAUTHENTICATED: ~/.codex/auth.json missing\n"},
		{"codex fails", func(t *testing.T, _ *round) {
			bin := t.TempDir()
			stubbin.Make(t, bin, "codex", stubbin.Spec{Stderr: "boom\n", Exit: 7})
			stubbin.Prepend(t, bin)
		}, ExitRunFailed, "boom\n"},
		{"incomplete result", func(t *testing.T, _ *round) {
			stubbin.RequirePOSIX(t, "the stub finds the -o argument by shifting positional parameters")
			bin := t.TempDir()
			stubbin.MakeScript(t, bin, "codex", "while [ \"$1\" != -o ]; do shift; done\necho '{\"status\":\"x\"}' > \"$2\"\n")
			stubbin.Prepend(t, bin)
		}, ExitFailed, "incomplete result, missing ['findings', 'review_markdown']\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newRound(t)
			r.opts.ReadBudget = budgetOK
			c.setup(t, r)
			if code := r.run(); code != c.code {
				t.Fatalf("exit %d, want %d; stderr: %s", code, c.code, r.stderr.String())
			}
			if !strings.Contains(r.stderr.String(), c.stderr) {
				t.Errorf("stderr = %q, want it to contain %q", r.stderr.String(), c.stderr)
			}
		})
	}
}

// codexHomeRound is a round whose login lives in CODEX_HOME, not in $HOME/.codex.
func codexHomeRound(t *testing.T, withAuth bool) (*round, string) {
	t.Helper()
	r := newRound(t)
	r.opts.ReadBudget = func(context.Context) (usage.BudgetOutcome, int, string) {
		return usage.BudgetOutcome{Decision: "codex", Reason: "ok"}, 0, ""
	}
	if err := os.RemoveAll(filepath.Join(os.Getenv("HOME"), ".codex")); err != nil {
		t.Fatal(err)
	}
	runHome := filepath.Join(t.TempDir(), "run-home")
	if err := os.MkdirAll(runHome, 0o755); err != nil {
		t.Fatal(err)
	}
	if withAuth {
		if err := os.WriteFile(filepath.Join(runHome, "auth.json"), []byte("run-token"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("CODEX_HOME", runHome)
	return r, runHome
}

func TestRunCopiesAuthFromCodexHome(t *testing.T) {
	r, _ := codexHomeRound(t, true)
	if code := r.run(); code != 0 {
		t.Fatalf("exit %d, stderr: %s", code, r.stderr.String())
	}
	got := string(readFile(t, filepath.Join(os.Getenv("CODEX_SPECREVIEW_HOME"), "auth.json")))
	if got != "run-token" {
		t.Errorf("clean home auth.json = %q, want run-token", got)
	}
}

func TestRunCodexHomeWithoutAuth(t *testing.T) {
	r, runHome := codexHomeRound(t, false)
	if code := r.run(); code != ExitNoLogin {
		t.Fatalf("exit %d, want %d; stderr: %s", code, ExitNoLogin, r.stderr.String())
	}
	want := "CODEX_UNAUTHENTICATED: " + filepath.Join(runHome, "auth.json") + " missing"
	if !strings.Contains(r.stderr.String(), want) {
		t.Errorf("stderr = %q, want it to contain %q", r.stderr.String(), want)
	}
}

func TestRunCodexHomeIsCleanHome(t *testing.T) {
	r, runHome := codexHomeRound(t, true)
	t.Setenv("CODEX_SPECREVIEW_HOME", runHome)
	if code := r.run(); code != 0 {
		t.Fatalf("exit %d, stderr: %s", code, r.stderr.String())
	}
	if got := string(readFile(t, filepath.Join(runHome, "auth.json"))); got != "run-token" {
		t.Errorf("auth.json = %q, want run-token (unchanged)", got)
	}
}

// mkdir makes dir and its parents for a test.
func mkdirFor(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
}

// Every step of a round that stops it, with its exit code and its whole stderr, in the order the
// round checks them.
func TestRoundStepFailures(t *testing.T) {
	budgetOK := func(context.Context) (usage.BudgetOutcome, int, string) {
		return usage.BudgetOutcome{Decision: "codex", Reason: "ok"}, 0, ""
	}
	cases := []struct {
		name string
		// setup changes the round and returns the stderr it then wants; with a trailing * its
		// prefix.
		setup func(t *testing.T, r *round) string
		code  int
	}{
		{"no repo root", func(t *testing.T, _ *round) string {
			t.Setenv("LIGHTHOUSE_REPO_ROOT", "")
			t.Setenv("GIT_DIR", "")
			if err := os.Unsetenv("GIT_DIR"); err != nil {
				t.Fatal(err)
			}
			t.Setenv("GIT_CEILING_DIRECTORIES", os.TempDir())
			t.Chdir(t.TempDir())
			// The rest of the line is git's own wording.
			return "repository root not found: fatal: not a git repository*"
		}, ExitUsage},
		{"usage before prompt", func(_ *testing.T, r *round) string {
			r.opts.Out, r.opts.Prompt = "", "/nonexistent/prompt.md"
			return "usage: lighthouse review-run [--kind spec|plan] [--verify] [--skill-dir DIR] " +
				"[--prompt F] [--schema F] [--context PATH]... <DOC> <ROUND> <OUT> [PRIOR] [LEVEL]\n"
		}, ExitUsage},
		{"prompt not found, before the schema", func(_ *testing.T, r *round) string {
			r.opts.Prompt, r.opts.Schema = "/nonexistent/prompt.md", "/nonexistent/schema.json"
			return "prompt template not found: /nonexistent/prompt.md\n"
		}, ExitUsage},
		{"schema not found, before codex", func(t *testing.T, r *round) string {
			r.opts.Schema = "/nonexistent/schema.json"
			t.Setenv("PATH", t.TempDir())
			return "schema not found: /nonexistent/schema.json\n"
		}, ExitUsage},
		{"absolute context not found", func(_ *testing.T, r *round) string {
			r.opts.Contexts = []string{"", "/nonexistent/context.md"}
			return "context path not found: /nonexistent/context.md\n"
		}, ExitUsage},
		{"clean home not creatable", func(t *testing.T, _ *round) string {
			file := filepath.Join(t.TempDir(), "file")
			writeFile(t, file, "x")
			t.Setenv("CODEX_SPECREVIEW_HOME", filepath.Join(file, "ch"))
			return "mkdir " + file + ": not a directory\n"
		}, ExitFailed},
		{"no HOME and no CODEX_HOME", func(t *testing.T, _ *round) string {
			t.Setenv("HOME", "")
			return "CODEX_UNAUTHENTICATED: ~/.codex/auth.json missing\n"
		}, ExitNoLogin},
		{"auth not copyable", func(t *testing.T, _ *round) string {
			dst := filepath.Join(os.Getenv("CODEX_SPECREVIEW_HOME"), "auth.json")
			mkdirFor(t, dst)
			return "open " + dst + ": is a directory\n"
		}, ExitFailed},
		{"config not writable", func(t *testing.T, _ *round) string {
			ch := os.Getenv("CODEX_SPECREVIEW_HOME")
			mkdirFor(t, ch)
			cfg := filepath.Join(ch, "config.toml")
			if err := os.Symlink(filepath.Join(t.TempDir(), "gone", "config.toml"), cfg); err != nil {
				t.Fatal(err)
			}
			return "open " + cfg + ": no such file or directory\n"
		}, ExitFailed},
		{"out dir not creatable", func(t *testing.T, r *round) string {
			file := filepath.Join(t.TempDir(), "file")
			writeFile(t, file, "x")
			r.opts.Out = filepath.Join(file, "round-1.json")
			return "mkdir " + file + ": not a directory\n"
		}, ExitFailed},
		{"budget file not writable", func(t *testing.T, r *round) string {
			mkdirFor(t, r.opts.Out+".budget.json")
			return "open " + r.opts.Out + ".budget.json: is a directory\n"
		}, ExitFailed},
		{"prompt without marker", func(t *testing.T, r *round) string {
			prompt := filepath.Join(t.TempDir(), "prompt.md")
			writeFile(t, prompt, "no marker\n")
			r.opts.Prompt = prompt
			return "the prompt template has no ---BEGIN PROMPT--- marker\n"
		}, ExitFailed},
		{"events file not creatable", func(t *testing.T, r *round) string {
			mkdirFor(t, r.opts.Out+".events")
			return "open " + r.opts.Out + ".events: is a directory\n"
		}, ExitFailed},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newRound(t)
			r.opts.ReadBudget = budgetOK
			want := c.setup(t, r)
			if code := r.run(); code != c.code {
				t.Fatalf("exit %d, want %d; stderr: %s", code, c.code, r.stderr.String())
			}
			got := r.stderr.String()
			if prefix, ok := strings.CutSuffix(want, "*"); ok {
				if !strings.HasPrefix(got, prefix) {
					t.Errorf("stderr = %q, want prefix %q", got, prefix)
				}
			} else if got != want {
				t.Errorf("stderr = %q, want %q", got, want)
			}
			if _, err := os.Stat(r.capture); err == nil {
				t.Error("codex exec was called")
			}
		})
	}
}

// An unreadable prompt template fails the round after the budget check.
func TestRoundUnreadablePrompt(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads a file of mode 0")
	}
	r := newRound(t)
	r.opts.ReadBudget = func(context.Context) (usage.BudgetOutcome, int, string) {
		return usage.BudgetOutcome{Decision: "codex", Reason: "ok"}, 0, ""
	}
	prompt := filepath.Join(t.TempDir(), "prompt.md")
	writeFile(t, prompt, "x")
	if err := os.Chmod(prompt, 0); err != nil {
		t.Fatal(err)
	}
	r.opts.Prompt = prompt
	if code := r.run(); code != ExitFailed {
		t.Fatalf("exit %d, want %d; stderr: %s", code, ExitFailed, r.stderr.String())
	}
	if got, want := r.stderr.String(), "open "+prompt+": permission denied\n"; got != want {
		t.Errorf("stderr = %q, want %q", got, want)
	}
	if _, err := os.Stat(r.opts.Out + ".budget.json"); err != nil {
		t.Errorf("no budget.json: the budget check did not run first: %v", err)
	}
}

// An empty context path is skipped; without CODEX_SPECREVIEW_HOME the clean home is
// ~/.codex-specreview.
func TestRoundEmptyContextAndDefaultCleanHome(t *testing.T) {
	r := newRound(t)
	r.opts.ReadBudget = func(context.Context) (usage.BudgetOutcome, int, string) {
		return usage.BudgetOutcome{Decision: "codex", Reason: "ok"}, 0, ""
	}
	r.opts.Contexts = []string{""}
	t.Setenv("CODEX_SPECREVIEW_HOME", "")
	if code := r.run(); code != ExitOK {
		t.Fatalf("exit %d, stderr: %s", code, r.stderr.String())
	}
	if got := string(readFile(t, os.Getenv("HOME"), ".codex-specreview", "config.toml")); got != defaultConfigToml {
		t.Errorf("config.toml in ~/.codex-specreview = %q, want the default", got)
	}
}

// fakeCodexEnv is a fakeCodex that also records the OTEL_RESOURCE_ATTRIBUTES it got.
const fakeCodexEnv = `printf '%s\n' "${OTEL_RESOURCE_ATTRIBUTES-<unset>}" > "$CAPTURE.env"
` + fakeCodex

func codexArgv(t *testing.T, r *round) []string {
	t.Helper()
	return strings.Split(strings.TrimSuffix(string(readFile(t, r.capture)), "\n"), "\n")
}

func TestRunCodexWithOTelPassesFlags(t *testing.T) {
	r := newRound(t)
	stubbin.MakeScript(t, filepath.Dir(r.capture)+"/bin", "codex", fakeCodexEnv)
	t.Setenv("OTEL_RESOURCE_ATTRIBUTES", "team=x")
	r.opts.OTel = &OTelSetup{Endpoint: "http://127.0.0.1:4318", ChainPart: "review", ReviewID: "rid", Repo: "o/r", Issue: 824}
	if code := r.run(); code != 0 {
		t.Fatalf("exit %d, stderr: %s", code, r.stderr.String())
	}
	argv := codexArgv(t, r)
	want := r.opts.OTel.Args()
	if got := argv[3 : 3+len(want)]; strings.Join(got, "\x00") != strings.Join(want, "\x00") {
		t.Errorf("otel args = %q, want %q", got, want)
	}
	if argv[3+len(want)] != "--cd" {
		t.Errorf("args after the otel flags = %q, want --cd first", argv[3+len(want):])
	}
	wantEnv := r.opts.OTel.Env([]string{"OTEL_RESOURCE_ATTRIBUTES=team=x"})[0][len("OTEL_RESOURCE_ATTRIBUTES="):]
	if got := strings.TrimSuffix(string(readFile(t, r.capture+".env")), "\n"); got != wantEnv {
		t.Errorf("OTEL_RESOURCE_ATTRIBUTES = %q, want %q", got, wantEnv)
	}
}

func TestRunCodexWithoutOTelUnchanged(t *testing.T) {
	r := newRound(t)
	stubbin.MakeScript(t, filepath.Dir(r.capture)+"/bin", "codex", fakeCodexEnv)
	t.Setenv("OTEL_RESOURCE_ATTRIBUTES", "team=x")
	if code := r.run(); code != 0 {
		t.Fatalf("exit %d, stderr: %s", code, r.stderr.String())
	}
	argv := codexArgv(t, r)
	repo := os.Getenv("LIGHTHOUSE_REPO_ROOT")
	if strings.Join(argv[:3], " ") != "exec --sandbox read-only" || argv[3] != "--cd" || argv[4] != repo {
		t.Errorf("argv = %q", argv)
	}
	if got := strings.TrimSuffix(string(readFile(t, r.capture+".env")), "\n"); got != "team=x" {
		t.Errorf("OTEL_RESOURCE_ATTRIBUTES = %q, want the user's own value", got)
	}
}

func TestRunCodexLeavesUserConfigAlone(t *testing.T) {
	r := newRound(t)
	r.opts.OTel = &OTelSetup{Endpoint: "http://127.0.0.1:4318", ChainPart: "review", ReviewID: "rid"}
	user := filepath.Join(os.Getenv("HOME"), ".codex", "config.toml")
	clean := filepath.Join(os.Getenv("CODEX_SPECREVIEW_HOME"), "config.toml")
	if err := os.WriteFile(user, []byte("model = \"mine\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(clean), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(clean, []byte(defaultConfigToml), 0o644); err != nil {
		t.Fatal(err)
	}
	if code := r.run(); code != 0 {
		t.Fatalf("exit %d, stderr: %s", code, r.stderr.String())
	}
	if got := string(readFile(t, user)); got != "model = \"mine\"\n" {
		t.Errorf("user config.toml changed: %q", got)
	}
	if got := string(readFile(t, clean)); got != defaultConfigToml {
		t.Errorf("clean config.toml changed: %q", got)
	}
}
