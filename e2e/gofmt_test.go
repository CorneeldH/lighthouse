//go:build e2e

package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/bashwrites"
	"github.com/CorneeldH/lighthouse/internal/stubbin"
)

const (
	hookDirPrefix = `"$CLAUDE_PROJECT_DIR"/.claude/hooks/lighthouse/`
	unchecked     = "gofmt-check: COULD NOT CHECK — "
	parseError    = "x.go:2:8: expected ')', found 'EOF'"
	gofmtStub     = `#!/bin/bash
echo "$@" > "$STUB_LOG"
if [ "${STUB_RC:-0}" -eq 2 ]; then
  echo "` + parseError + `" >&2
fi
exit ${STUB_RC:-0}
`
)

var gofmtTools = []string{"bash", "jq", "cat"}

func TestGoHooksRegistered(t *testing.T) {
	bin := buildLighthouse(t)
	repo := packRepo(t, bin, map[string]string{"go.mod": "module x\n\ngo 1.22\n"}, "Packages: core, go (found go.mod)\n")
	for _, tc := range []struct {
		event, matcher, script string
		timeout                int
	}{
		{"PostToolUse", "Edit|Write", "gofmt-check.sh", 15},
		{"Stop", "", "go-lint-gate.sh", 120},
		{"Stop", "", "go-imports-gate.sh", 120},
		{"Stop", "", "go-complexity-gate.sh", 120},
	} {
		command, timeout := registeredHook(t, repo, tc.event, tc.matcher, tc.script)
		if !strings.HasPrefix(command, hookDirPrefix) {
			t.Errorf("%s: command %q does not start with %q", tc.script, command, hookDirPrefix)
		}
		if timeout != tc.timeout {
			t.Errorf("%s: timeout %d, want %d", tc.script, timeout, tc.timeout)
		}
	}
}

// gofmtFixture is the repository and the registered hook command every TestGofmtCheck subtest shares.
type gofmtFixture struct {
	bin, repo, command string
}

// edit writes a file in the repo and returns its path and the payload of an edit to it.
func (f gofmtFixture) edit(t *testing.T, name, text string) (string, map[string]any) {
	t.Helper()
	writeFile(t, f.repo, name, text)
	path := filepath.Join(f.repo, name)
	return path, map[string]any{"tool_input": map[string]string{"file_path": path}}
}

// stubbed is an environment whose `gofmt` is a stub that logs its arguments to STUB_LOG.
func (f gofmtFixture) stubbed(t *testing.T, rc string) (env []string, log string) {
	t.Helper()
	dir := toolDir(t, f.bin, gofmtTools, "", map[string]string{"gofmt": gofmtStub})
	log = filepath.Join(t.TempDir(), "stub.log")
	return []string{"PATH=" + stubbin.PathValue(t, dir), "STUB_LOG=" + log, "STUB_RC=" + rc}, log
}

// without is an environment whose PATH holds the real tooling minus one tool.
func (f gofmtFixture) without(t *testing.T, tool string) []string {
	t.Helper()
	return []string{"PATH=" + toolDir(t, f.bin, append([]string{"gofmt"}, gofmtTools...), tool, nil)}
}

func (f gofmtFixture) run(t *testing.T, payload any, env []string) (int, string, string) {
	t.Helper()
	return runPackHook(t, f.bin, f.repo, f.command, payload, env)
}

func gofmtFormatsAGoFile(t *testing.T, f gofmtFixture) {
	path, payload := f.edit(t, "a.go", "package m\n")
	env, log := f.stubbed(t, "0")
	code, stdout, stderr := f.run(t, payload, env)
	if code != 0 {
		t.Fatalf("rc %d\n%s%s", code, stdout, stderr)
	}
	got, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(got)) != "-w "+path {
		t.Fatalf("gofmt called with %q, want %q", got, "-w "+path)
	}
}

func gofmtBlocksAFileThatDoesNotParse(t *testing.T, f gofmtFixture) {
	path, payload := f.edit(t, "a.go", "package m\n")
	env, _ := f.stubbed(t, "2")
	code, stdout, stderr := f.run(t, payload, env)
	if code != 2 {
		t.Fatalf("rc %d\n%s", code, stdout)
	}
	if want := "[gofmt-check/parse-error] gofmt-check: " + path + " does not parse — fix the syntax."; firstLine(stderr) != want {
		t.Fatalf("first line %q, want %q", firstLine(stderr), want)
	}
	if !strings.Contains(stderr, parseError) {
		t.Fatalf("no parse error in:\n%s", stderr)
	}
}

func gofmtOtherExtensionPasses(t *testing.T, f gofmtFixture) {
	_, payload := f.edit(t, "a.py", "package m\n")
	env, log := f.stubbed(t, "0")
	code, _, stderr := f.run(t, payload, env)
	if code != 0 {
		t.Fatalf("rc %d\n%s", code, stderr)
	}
	if _, err := os.Stat(log); err == nil {
		t.Fatal("gofmt was called for a .py file")
	}
}

func gofmtMissingFilePasses(t *testing.T, f gofmtFixture) {
	env, log := f.stubbed(t, "0")
	payload := map[string]any{"tool_input": map[string]string{"file_path": filepath.Join(f.repo, "gone.go")}}
	if code, _, stderr := f.run(t, payload, env); code != 0 {
		t.Fatalf("rc %d\n%s", code, stderr)
	}
	if _, err := os.Stat(log); err == nil {
		t.Fatal("gofmt was called for a file that does not exist")
	}
}

func gofmtNoPathPasses(t *testing.T, f gofmtFixture) {
	env, _ := f.stubbed(t, "0")
	if code, _, stderr := f.run(t, map[string]any{"tool_input": map[string]string{}}, env); code != 0 {
		t.Fatalf("rc %d\n%s", code, stderr)
	}
}

func gofmtClassifyReadsParseErrorAsFinding(t *testing.T, f gofmtFixture) {
	needTool(t, "gofmt")
	_, payload := f.edit(t, "x.go", "package m\n\nfunc F( {\n")
	code, stdout, stderr := f.run(t, payload, nil)
	if code != 2 {
		t.Fatalf("rc %d\n%s", code, stdout)
	}
	if !strings.HasPrefix(stderr, "[gofmt-check/parse-error] gofmt-check: ") {
		t.Fatalf("stderr: %s", stderr)
	}
	if got := bashwrites.Classify(code, []byte(stderr)); got != "finding" {
		t.Fatalf("classify: %q, want finding", got)
	}
}

func gofmtWithoutGofmtCouldNotCheck(t *testing.T, f gofmtFixture) {
	_, payload := f.edit(t, "a.go", "package m\n")
	code, stdout, stderr := f.run(t, payload, f.without(t, "gofmt"))
	if code != 2 {
		t.Fatalf("rc %d\n%s", code, stdout)
	}
	if !strings.HasPrefix(firstLine(stderr), unchecked) {
		t.Fatalf("stderr: %s", stderr)
	}
	if got := bashwrites.Classify(code, []byte(stderr)); got != "unchecked" {
		t.Fatalf("classify: %q, want unchecked", got)
	}
}

func gofmtWithoutGofmtOtherExtensionPasses(t *testing.T, f gofmtFixture) {
	_, payload := f.edit(t, "a.md", "# hi\n")
	code, _, stderr := f.run(t, payload, f.without(t, "gofmt"))
	if code != 0 || stderr != "" {
		t.Fatalf("rc %d, stderr %q", code, stderr)
	}
}

func gofmtWithoutJqCouldNotCheck(t *testing.T, f gofmtFixture) {
	_, payload := f.edit(t, "a.go", "package m\n")
	code, stdout, stderr := f.run(t, payload, f.without(t, "jq"))
	if code != 2 {
		t.Fatalf("rc %d\n%s", code, stdout)
	}
	if want := unchecked + "jq is missing."; firstLine(stderr) != want {
		t.Fatalf("first line %q, want %q", firstLine(stderr), want)
	}
}

func gofmtBadPayloadCouldNotCheck(t *testing.T, f gofmtFixture, payload string) {
	env, _ := f.stubbed(t, "0")
	code, stdout, stderr := f.run(t, payload, env)
	if code != 2 {
		t.Fatalf("rc %d\n%s", code, stdout)
	}
	if !strings.HasPrefix(firstLine(stderr), unchecked) {
		t.Fatalf("stderr: %s", stderr)
	}
}

func TestGofmtCheck(t *testing.T) {
	skipOnWindows(t, "the pack hooks run through runPackHook's tool dir, which breaks bash -c quoting on Windows (#559)")
	needTool(t, "jq")
	bin := buildLighthouse(t)
	repo := packRepo(t, bin, map[string]string{"go.mod": "module x\n\ngo 1.22\n"}, "Packages: core, go (found go.mod)\n")
	command, _ := registeredHook(t, repo, "PostToolUse", "Edit|Write", "gofmt-check.sh")
	f := gofmtFixture{bin: bin, repo: repo, command: command}

	for _, tc := range []struct {
		name string
		run  func(*testing.T, gofmtFixture)
	}{
		{"formats_a_go_file", gofmtFormatsAGoFile},
		{"blocks_a_file_that_does_not_parse", gofmtBlocksAFileThatDoesNotParse},
		{"other_extension_passes", gofmtOtherExtensionPasses},
		{"missing_file_passes", gofmtMissingFilePasses},
		{"no_path_passes", gofmtNoPathPasses},
		{"classify_reads_the_parse_error_as_a_finding", gofmtClassifyReadsParseErrorAsFinding},
		{"without_gofmt_could_not_check", gofmtWithoutGofmtCouldNotCheck},
		{"without_gofmt_other_extension_passes", gofmtWithoutGofmtOtherExtensionPasses},
		{"without_jq_could_not_check", gofmtWithoutJqCouldNotCheck},
	} {
		t.Run(tc.name, func(t *testing.T) { tc.run(t, f) })
	}

	for name, payload := range map[string]string{"empty_payload_could_not_check": "", "invalid_json_could_not_check": "{"} {
		t.Run(name, func(t *testing.T) { gofmtBadPayloadCouldNotCheck(t, f, payload) })
	}
}
