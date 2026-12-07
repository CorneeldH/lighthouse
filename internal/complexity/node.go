package complexity

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

const sonarjsPlugin = "eslint-plugin-sonarjs"

var (
	cyclomaticMessage = regexp.MustCompile(`has a complexity of (\d+)`)
	cognitiveMessage  = regexp.MustCompile(`from (\d+) to the`)
	functionName      = regexp.MustCompile(`Function '([^']+)'`)
	// exactVersionPattern is a full version without a range: 10.13.0, 1.0.0-rc.1, 1.2.3+build.5.
	exactVersionPattern = regexp.MustCompile(`^\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?$`)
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
	stdout, stderr, code, err := env.Exec(projectDir, argv, nil)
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
		return nil, []UncheckedError{{Lang: LangNode, Reason: fmt.Sprintf(
			"cannot read the eslint output in %s: %v; %s", dir, err, firstLine(stderr))}}, nil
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
	return ok && exactVersionPattern.MatchString(v)
}

type eslintFile struct {
	FilePath string `json:"filePath"`
	Messages []struct {
		RuleID  string `json:"ruleId"`
		Fatal   bool   `json:"fatal"`
		Message string `json:"message"`
		Line    int    `json:"line"`
	} `json:"messages"`
}

// ParseESLint reads eslint's JSON output for the project in dir. root is absolute; the absolute
// filePath of eslint becomes relative to it, slash-separated. A cognitive message carries no
// function name: it takes the name of the cyclomatic message on the same line of the same file,
// else <anonymous>@<line>.
func ParseESLint(root, dir string, data []byte) ([]Score, error) {
	scores, _, err := parseESLint(root, data)
	return scores, err
}

// parseESLint also returns an UncheckedError for each message eslint reports as fatal or without
// a rule (a file it cannot parse): that file is not measured, and must not read as green.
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
		rel = filepath.ToSlash(rel)
		for _, m := range f.Messages {
			if m.Fatal || m.RuleID == "" {
				unchecked = append(unchecked, UncheckedError{Lang: LangNode, Reason: fmt.Sprintf(
					"%s:%d: eslint could not check this file: %s", rel, m.Line, m.Message)})
			}
		}
		names := map[int]string{}
		for _, m := range f.Messages {
			if m.RuleID != "complexity" {
				continue
			}
			n, ok := number(cyclomaticMessage, m.Message)
			if !ok {
				continue
			}
			name := fmt.Sprintf("<anonymous>@%d", m.Line)
			if g := functionName.FindStringSubmatch(m.Message); g != nil {
				name = g[1]
				names[m.Line] = name
			}
			scores = append(scores, Score{Lang: LangNode, File: rel, Line: m.Line, Func: name, Axis: Cyclomatic, Score: n})
		}
		for _, m := range f.Messages {
			if m.RuleID != "sonarjs/cognitive-complexity" {
				continue
			}
			n, ok := number(cognitiveMessage, m.Message)
			if !ok {
				continue
			}
			name, named := names[m.Line]
			if !named {
				name = fmt.Sprintf("<anonymous>@%d", m.Line)
			}
			scores = append(scores, Score{Lang: LangNode, File: rel, Line: m.Line, Func: name, Axis: Cognitive, Score: n})
		}
	}
	return scores, unchecked, nil
}

func number(re *regexp.Regexp, s string) (int, bool) {
	g := re.FindStringSubmatch(s)
	if g == nil {
		return 0, false
	}
	n, err := strconv.Atoi(g[1])
	return n, err == nil
}
