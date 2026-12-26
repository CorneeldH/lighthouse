package complexity

import (
	"embed"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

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

// repeatedStringsRule is the ID of the embedded rule.
const repeatedStringsRule = "lighthouse/repeated-strings"

// MeasureNode measures the functions of the Node project in dir (relative to the root) with the
// eslint of the measurement set that lighthouse brings, not with the linter of the repository: a
// root that lints with Biome, or has nothing installed, is measured all the same. The runner
// (node) measures all three axes in one run. Only a missing node, a failed install of the
// measurement set or a failed run leaves the root unchecked.
func MeasureNode(dir string, env Env) ([]Score, []UncheckedError, error) {
	env = env.withDefaults("")
	projectDir := filepath.Join(env.Root, filepath.FromSlash(dir))
	if reason := nodeNotMeasurable(dir, env); reason != "" {
		return nil, []UncheckedError{{Lang: LangNode, Reason: reason}}, nil
	}
	setDir, err := ensureMeasureSet(env)
	if err != nil {
		return nil, []UncheckedError{{Lang: LangNode, Reason: err.Error()}}, nil
	}
	run, err := runNodeRunner(projectDir, setDir, env)
	if err != nil {
		return nil, nil, err
	}
	return readNodeRun(dir, env.Root, run)
}

// nodeNotMeasurable says why the Node project cannot be run at all, or "" when it can.
func nodeNotMeasurable(dir string, env Env) string {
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
// node in projectDir against the measurement set in setDir and removes the directory again.
func runNodeRunner(projectDir, setDir string, env Env) (eslintRun, error) {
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
	argv := []string{"node", filepath.Join(tmp, "runner.mjs"), "--measure-dir", setDir}
	list, err := nodeFileList(projectDir, tmp, env)
	if err != nil {
		return eslintRun{}, err
	}
	if list != "" {
		argv = append(argv, "--files", list)
	}
	return execRun(env, projectDir, argv)
}

// nodeSkippedDirs are the directories the runner never measures, also when git does not ignore them.
var nodeSkippedDirs = map[string]bool{"node_modules": true, "dist": true, "build": true, "coverage": true, ".next": true}

// nodeSourceExt are the extensions the runner measures.
var nodeSourceExt = map[string]bool{
	".js": true, ".jsx": true, ".mjs": true, ".cjs": true, ".ts": true, ".tsx": true, ".mts": true, ".cts": true,
}

// nodeFileList writes the source files of projectDir that git tracks or does not ignore to a JSON
// file in tmp and returns its path, so build output in .gitignore (out/, .expo/, .turbo/) is not
// measured. Outside a git repository, or when git fails, it returns "": the runner then walks the
// directory itself.
func nodeFileList(projectDir, tmp string, env Env) (string, error) {
	listed, gitErr := gitFiles(projectDir, env)
	if gitErr != nil {
		return "", nil // not a git repository, or git failed: the runner walks the directory
	}
	present, err := existingFiles(projectDir, nodeSources(listed))
	if err != nil {
		return "", err
	}
	data, err := json.Marshal(append([]string{}, withoutGenerated(projectDir, present)...))
	if err != nil {
		return "", err
	}
	listFile := filepath.Join(tmp, "files.json")
	return listFile, os.WriteFile(listFile, data, 0o600)
}

// nodeSources keeps the files with a measured extension outside the skipped directories, sorted
// and without duplicates.
func nodeSources(files []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, f := range files {
		if seen[f] || !nodeSourceExt[path.Ext(f)] || inSkippedDir(f) {
			continue
		}
		seen[f] = true
		out = append(out, f)
	}
	sort.Strings(out)
	return out
}

// generatedMarkers are the header phrases of generated code (orval, protobuf, graphql codegen):
// nobody refactors those by hand, so they are not measured.
var generatedMarkers = []string{"@generated", "Do not edit manually", "DO NOT EDIT"}

// withoutGenerated drops the files whose first 1 KiB carries a generated-code marker. A file that
// cannot be read stays: the runner reports it itself.
func withoutGenerated(projectDir string, files []string) []string {
	out := make([]string, 0, len(files))
	for _, f := range files {
		if !hasGeneratedHeader(filepath.Join(projectDir, filepath.FromSlash(f))) {
			out = append(out, f)
		}
	}
	return out
}

func hasGeneratedHeader(file string) bool {
	h, err := os.Open(file)
	if err != nil {
		return false
	}
	defer func() { _ = h.Close() }()
	buf := make([]byte, 1024)
	n, _ := h.Read(buf)
	for _, m := range generatedMarkers {
		if strings.Contains(string(buf[:n]), m) {
			return true
		}
	}
	return false
}

func inSkippedDir(file string) bool {
	segs := strings.Split(file, "/")
	for _, seg := range segs[:len(segs)-1] {
		if nodeSkippedDirs[seg] {
			return true
		}
	}
	return false
}

func execRun(env Env, dir string, argv []string) (eslintRun, error) {
	stdout, stderr, code, err := env.exec(dir, argv, nil)
	return eslintRun{stdout, stderr, code}, err
}

// readNodeRun turns the outcome of a run into scores. Any exit but 0 and 1 is a failure of the
// whole root; so is output that is not eslint's JSON.
func readNodeRun(dir, root string, run eslintRun) ([]Score, []UncheckedError, error) {
	if run.code != 0 && run.code != 1 {
		return nil, []UncheckedError{{Lang: LangNode, Reason: fmt.Sprintf(
			"eslint failed in %s (exit %d): %s", dir, run.code, firstLine(run.stderr))}}, nil
	}
	scores, unchecked, err := parseESLint(root, run.stdout)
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
