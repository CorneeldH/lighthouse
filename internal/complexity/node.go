package complexity

import (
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
	// functionName reads the name from eslint's kind-and-name prefix: Function 'f', Method 'm',
	// Async function 'f', Generator function 'g', Static method 'm', Getter 'x', and so on. A
	// private member has no quotes: Private method #step, Private getter #x.
	functionName = regexp.MustCompile(`(?i)\b(?:function|method|getter|setter) (?:'([^']+)'|(#[^\s]+))`)
)

// MeasureNode measures the functions of the Node project in dir (relative to the root) with eslint.
// Without node_modules or eslint nothing is measurable; without an exactly pinned
// eslint-plugin-sonarjs only the cognitive axis is not.
func MeasureNode(dir string, env Env) ([]Score, []UncheckedError, error) {
	env = env.withDefaults("")
	projectDir := filepath.Join(env.Root, filepath.FromSlash(dir))
	if _, err := os.Stat(filepath.Join(projectDir, "node_modules", "eslint")); err != nil {
		return nil, []UncheckedError{{Lang: LangNode, Reason: fmt.Sprintf(
			"eslint is not installed in %s; run npm ci there", dir)}}, nil
	}
	if _, err := env.LookPath("npx"); err != nil {
		return nil, []UncheckedError{{Lang: LangNode, Reason: fmt.Sprintf(
			"npx is not on PATH, needed for the Node root %s; install Node.js", dir)}}, nil
	}
	argv := []string{"npx", "--no-install", "eslint", "--no-inline-config"}
	var unchecked []UncheckedError
	if sonarjsPinned(projectDir) {
		argv = append(argv, "--plugin", "sonarjs")
	} else {
		unchecked = append(unchecked, UncheckedError{Lang: LangNode, Axis: Cognitive, Reason: fmt.Sprintf(
			"%s is not pinned to an exact version in %s/package.json", sonarjsPlugin, dir)})
	}
	argv = append(argv, "--rule", "complexity: [error, 10]")
	if len(unchecked) == 0 {
		argv = append(argv, "--rule", "sonarjs/cognitive-complexity: [error, 15]")
	}
	argv = append(argv, "--format", "json", ".")
	stdout, stderr, code, err := env.exec(projectDir, argv, nil)
	if err != nil {
		return nil, nil, err
	}
	if code != 0 && code != 1 {
		return nil, []UncheckedError{{Lang: LangNode, Reason: fmt.Sprintf(
			"eslint failed in %s (exit %d): %s", dir, code, firstLine(stderr))}}, nil
	}
	scores, fatal, err := parseESLint(env.Root, stdout)
	unchecked = append(unchecked, fatal...)
	if err != nil {
		unchecked = append(unchecked, UncheckedError{Lang: LangNode, Reason: fmt.Sprintf(
			"cannot read the eslint output in %s: %v; %s", dir, err, firstLine(stderr))})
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
	var cyclomatic, cognitive []Score
	var unchecked []UncheckedError
	names := map[int]string{}
	for _, m := range f.Messages {
		if m.Fatal {
			unchecked = append(unchecked, UncheckedError{Lang: LangNode, Reason: fmt.Sprintf(
				"%s:%d: eslint could not check this file: %s", rel, m.Line, m.Message)})
		}
		axis, n, name, ok := m.measure()
		if !ok {
			continue
		}
		// A cognitive-only report stays <anonymous>@<line> on purpose: eslint-plugin-sonarjs gives no
		// function name, and <file>:<line> is already in every finding.
		sc := Score{Lang: LangNode, File: rel, Line: m.Line, Func: anonymous(m.Line), Axis: axis, Score: n}
		if axis == Cognitive {
			cognitive = append(cognitive, sc)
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
	return append(cyclomatic, cognitive...), unchecked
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
	}
	return "", 0, "", false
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
