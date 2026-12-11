package complexity

import (
	"embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/lintcheck"
)

const sonarjsPlugin = "eslint-plugin-sonarjs"

var (
	cyclomaticMessage = regexp.MustCompile(`has a complexity of (\d+)`)
	cognitiveMessage  = regexp.MustCompile(`from (\d+) to the`)
	// repeatedMessage is the message of the lighthouse/repeated-strings rule: a JSON-quoted
	// value, and the number of its occurrences.
	repeatedMessage = regexp.MustCompile(`^("(?:[^"\\]|\\.)*") occurs (\d+) times$`)
	// functionName reads the name from eslint's kind-and-name prefix: Function 'f', Method 'm',
	// Async function 'f', Generator function 'g', Static method 'm', Getter 'x', and so on. A
	// private member has no quotes: Private method #step, Private getter #x.
	functionName = regexp.MustCompile(`(?i)\b(?:function|method|getter|setter) (?:'([^']+)'|(#[^\s]+))`)
)

// The runner and the rule are embedded; MeasureNode writes them to a temporary directory for
// the run, so one eslint run measures complexity and repeated strings.
//
//go:embed eslint/runner.mjs eslint/repeated-strings.mjs
var runnerFiles embed.FS

// runnerTooOld is the exit code of the runner for an eslint that is too old: its stderr line
// is the reason, and the measurement falls back to the eslint CLI.
const runnerTooOld = 3

// repeatedStringsRule is the ID of the embedded rule.
const repeatedStringsRule = "lighthouse/repeated-strings"

// MeasureNode measures the functions of the Node project in dir (relative to the root) with eslint.
// Without node_modules or eslint nothing is measurable; without an exactly pinned
// eslint-plugin-sonarjs only the cognitive axis is not. The runner (node) measures all three
// axes in one run; an eslint too old for it falls back to the eslint CLI, which cannot measure
// repeated strings.
func MeasureNode(dir string, env Env) ([]Score, []UncheckedError, error) {
	env = env.withDefaults("")
	projectDir := filepath.Join(env.Root, filepath.FromSlash(dir))
	if reason := nodeNotMeasurable(dir, projectDir, env); reason != "" {
		return nil, []UncheckedError{{Lang: LangNode, Reason: reason}}, nil
	}
	cognitive := sonarjsPinned(projectDir)
	var unchecked []UncheckedError
	if !cognitive {
		unchecked = append(unchecked, UncheckedError{Lang: LangNode, Axis: Cognitive, Reason: fmt.Sprintf(
			"%s is not pinned to an exact version in %s/package.json", sonarjsPlugin, dir)})
	}
	run, err := runNodeRunner(projectDir, cognitive, env)
	if err != nil {
		return nil, nil, err
	}
	if run.code == runnerTooOld {
		return measureNodeFallback(dir, projectDir, cognitive, tooOldReason(run.stderr), env, unchecked)
	}
	return readNodeRun(dir, env.Root, run, unchecked)
}

// tooOldReason is the first stderr line of a runner that found its eslint too old, or a default
// when it said nothing.
func tooOldReason(stderr []byte) string {
	if line := firstLine(stderr); line != "" {
		return line
	}
	return "eslint is too old for the lighthouse runner"
}

// measureNodeFallback measures with the eslint CLI when the runner says the eslint of the root is
// too old (reason is its line): complexity is measured, repeated strings is not.
func measureNodeFallback(dir, projectDir string, cognitive bool, reason string, env Env, unchecked []UncheckedError) ([]Score, []UncheckedError, error) {
	if _, err := env.LookPath("npx"); err != nil {
		return nil, []UncheckedError{{Lang: LangNode, Reason: fmt.Sprintf(
			"npx is not on PATH, needed for the Node root %s; install Node.js", dir)}}, nil
	}
	run, err := runESLintCLI(projectDir, cognitive, env)
	if err != nil {
		return nil, nil, err
	}
	unchecked = append(unchecked, UncheckedError{Lang: LangNode, Axis: RepeatedStrings, Reason: reason})
	return readNodeRun(dir, env.Root, run, unchecked)
}

// nodeNotMeasurable says why the Node project cannot be run at all, or "" when it can. The
// fallback needs npx, but only when it runs: measureNodeFallback checks that itself.
func nodeNotMeasurable(dir, projectDir string, env Env) string {
	if _, err := os.Stat(filepath.Join(projectDir, "node_modules", "eslint")); err != nil {
		return fmt.Sprintf("eslint is not installed in %s; run npm ci there", dir)
	}
	if _, err := env.LookPath("node"); err != nil {
		return fmt.Sprintf("node is not on PATH, needed for the Node root %s; install Node.js", dir)
	}
	return ""
}

// eslintRun is the outcome of one external eslint run.
type eslintRun struct {
	stdout, stderr []byte
	code           int
}

// runNodeRunner writes the runner and the rule to a temporary directory, runs the runner with
// node in projectDir and removes the directory again.
func runNodeRunner(projectDir string, cognitive bool, env Env) (eslintRun, error) {
	tmp, err := os.MkdirTemp("", "lighthouse-eslint-")
	if err != nil {
		return eslintRun{}, err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	for _, name := range []string{"runner.mjs", "repeated-strings.mjs"} {
		data, err := runnerFiles.ReadFile("eslint/" + name)
		if err != nil {
			return eslintRun{}, err
		}
		if err := os.WriteFile(filepath.Join(tmp, name), data, 0o600); err != nil {
			return eslintRun{}, err
		}
	}
	argv := []string{"node", filepath.Join(tmp, "runner.mjs")}
	if cognitive {
		argv = append(argv, "--cognitive")
	}
	return execRun(env, projectDir, argv)
}

// runESLintCLI runs the eslint CLI through npx: complexity and, with cognitive, the cognitive
// complexity of sonarjs.
func runESLintCLI(projectDir string, cognitive bool, env Env) (eslintRun, error) {
	argv := []string{"npx", "--no-install", "eslint", "--no-inline-config"}
	if cognitive {
		argv = append(argv, "--plugin", "sonarjs")
	}
	argv = append(argv, "--rule", "complexity: [error, 10]")
	if cognitive {
		argv = append(argv, "--rule", "sonarjs/cognitive-complexity: [error, 15]")
	}
	argv = append(argv, "--format", "json", ".")
	return execRun(env, projectDir, argv)
}

func execRun(env Env, dir string, argv []string) (eslintRun, error) {
	stdout, stderr, code, err := env.exec(dir, argv, nil)
	return eslintRun{stdout, stderr, code}, err
}

// readNodeRun turns the outcome of a run into scores. Any exit but 0 and 1 is a failure of the
// whole root; so is output that is not eslint's JSON.
func readNodeRun(dir, root string, run eslintRun, unchecked []UncheckedError) ([]Score, []UncheckedError, error) {
	if run.code != 0 && run.code != 1 {
		return nil, []UncheckedError{{Lang: LangNode, Reason: fmt.Sprintf(
			"eslint failed in %s (exit %d): %s", dir, run.code, firstLine(run.stderr))}}, nil
	}
	scores, fatal, err := parseESLint(root, run.stdout)
	unchecked = append(unchecked, fatal...)
	if err != nil {
		unchecked = append(unchecked, UncheckedError{Lang: LangNode, Reason: fmt.Sprintf(
			"cannot read the eslint output in %s: %v; %s", dir, err, firstLine(run.stderr))})
		return nil, unchecked, nil
	}
	return scores, unchecked, nil
}

func firstLine(b []byte) string {
	line, _, _ := strings.Cut(strings.TrimSpace(string(b)), "\n")
	return strings.TrimSpace(line)
}

func sonarjsPinned(projectDir string) bool {
	data, err := os.ReadFile(filepath.Join(projectDir, "package.json"))
	if err != nil {
		return false
	}
	var pkg struct {
		Dependencies    map[string]string `json:"dependencies"`
		DevDependencies map[string]string `json:"devDependencies"`
	}
	if json.Unmarshal(data, &pkg) != nil {
		return false
	}
	v, ok := pkg.DevDependencies[sonarjsPlugin]
	if !ok {
		v, ok = pkg.Dependencies[sonarjsPlugin]
	}
	return ok && lintcheck.ExactVersion(v)
}

type eslintFile struct {
	FilePath string          `json:"filePath"`
	Messages []eslintMessage `json:"messages"`
}

type eslintMessage struct {
	RuleID  string `json:"ruleId"`
	Fatal   bool   `json:"fatal"`
	Message string `json:"message"`
	Line    int    `json:"line"`
}

// ParseESLint reads eslint's JSON output. root is absolute; the absolute
// filePath of eslint becomes relative to it, slash-separated. A cognitive message carries no
// function name: it takes the name of the cyclomatic message on the same line of the same file,
// else <anonymous>@<line>.
func ParseESLint(root string, data []byte) ([]Score, error) {
	scores, _, err := parseESLint(root, data)
	return scores, err
}

// parseESLint also returns an UncheckedError for each fatal message of eslint (a file it cannot
// parse): that file is not measured, and must not read as green.
func parseESLint(root string, data []byte) ([]Score, []UncheckedError, error) {
	var files []eslintFile
	if err := json.Unmarshal(data, &files); err != nil {
		return nil, nil, err
	}
	var scores []Score
	var unchecked []UncheckedError
	for _, f := range files {
		rel, err := filepath.Rel(root, f.FilePath)
		if err != nil {
			return nil, nil, err
		}
		s, u := f.scores(filepath.ToSlash(rel))
		scores = append(scores, s...)
		unchecked = append(unchecked, u...)
	}
	return scores, unchecked, nil
}

// scores reads the scores of one file of eslint's output, rel its slash-separated path relative to
// the root, and an UncheckedError for each fatal message. The cyclomatic scores come first; a
// cognitive score takes the function name of the cyclomatic message on its line, else
// <anonymous>@<line>, as does a cyclomatic message without a name.
func (f eslintFile) scores(rel string) ([]Score, []UncheckedError) {
	var cyclomatic, cognitive, repeated []Score
	var unchecked []UncheckedError
	names := map[int]string{}
	for _, m := range f.Messages {
		if m.Fatal {
			unchecked = append(unchecked, UncheckedError{Lang: LangNode, Reason: fmt.Sprintf(
				"%s:%d: eslint could not check this file: %s", rel, m.Line, m.Message)})
		}
		axis, n, name, ok := m.measure()
		if !ok {
			unchecked = append(unchecked, m.unreadable(rel)...)
			continue
		}
		// A cognitive-only report stays <anonymous>@<line> on purpose: eslint-plugin-sonarjs gives no
		// function name, and <file>:<line> is already in every finding.
		sc := Score{Lang: LangNode, File: rel, Line: m.Line, Func: anonymous(m.Line), Axis: axis, Score: n}
		if axis == Cognitive {
			cognitive = append(cognitive, sc)
			continue
		}
		if axis == RepeatedStrings {
			sc.Func = name
			repeated = append(repeated, sc)
			continue
		}
		if name != "" {
			sc.Func = name
			names[m.Line] = name
		}
		cyclomatic = append(cyclomatic, sc)
	}
	for i, sc := range cognitive {
		if name, named := names[sc.Line]; named {
			cognitive[i].Func = name
		}
	}
	return append(append(cyclomatic, cognitive...), repeated...), unchecked
}

// measure reads the axis and score of a complexity message, and the function name that only a
// cyclomatic message carries; ok is false for a message of another rule or without a score.
func (m eslintMessage) measure() (axis Axis, score int, name string, ok bool) {
	switch m.RuleID {
	case "complexity":
		if g := functionName.FindStringSubmatch(m.Message); g != nil {
			name = g[1] + g[2]
		}
		score, ok = number(cyclomaticMessage, m.Message)
		return Cyclomatic, score, name, ok
	case "sonarjs/cognitive-complexity":
		score, ok = number(cognitiveMessage, m.Message)
		return Cognitive, score, "", ok
	case repeatedStringsRule:
		g := repeatedMessage.FindStringSubmatch(m.Message)
		if g == nil {
			return RepeatedStrings, 0, "", false
		}
		score, _ = strconv.Atoi(g[2])
		return RepeatedStrings, score, g[1], true
	}
	return "", 0, "", false
}

// unreadable is the UncheckedError of a message of the repeated-strings rule that does not follow
// the pattern: that axis of the file is then not measured, which must not read as a zero. A
// message of another rule without a score is nothing.
func (m eslintMessage) unreadable(rel string) []UncheckedError {
	if m.RuleID != repeatedStringsRule {
		return nil
	}
	return []UncheckedError{{Lang: LangNode, Axis: RepeatedStrings, Reason: fmt.Sprintf(
		"%s:%d: cannot read the message of %s: %q", rel, m.Line, repeatedStringsRule, m.Message)}}
}

func anonymous(line int) string {
	return fmt.Sprintf("<anonymous>@%d", line)
}

func number(re *regexp.Regexp, s string) (int, bool) {
	g := re.FindStringSubmatch(s)
	if g == nil {
		return 0, false
	}
	n, err := strconv.Atoi(g[1])
	return n, err == nil
}
