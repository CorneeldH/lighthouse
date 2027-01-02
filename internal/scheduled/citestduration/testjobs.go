package citestduration

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/CorneeldH/lighthouse/internal/forge"
)

// testCommand matches a shell command that runs tests, from its first word: what comes before the
// test tool is a variable, a shell word or a tool that runs the rest (`uv run`, `npx`). So a test
// command in the arguments of `echo` or `pip install` is no match.
var testCommand = regexp.MustCompile(`^[\s({!]*` +
	`(?:(?:\w+=(?:"[^"]*"|'[^']*'|\S*)|if|then|do|time|exec|env|sudo|xvfb-run|timeout\s+\S+|` +
	`(?:uv|poetry|pipenv|pdm|hatch)\s+run|uvx|npx|bunx|pnpm\s+exec|yarn|bundle\s+exec|(?:python3?|coverage\s+run)\s+-m)` +
	`(?:\s+-\S+)*\s+(?:pytest\s+)??)*` +
	`(?:\S*/)?(?:` + strings.Join([]string{
	`go(?:\s+-C\s+\S+)?\s+test`,
	`(?:cargo|dotnet|deno|swift|mix)\s+test`,
	`cargo\s+nextest`,
	`gotestsum|pytest|unittest|tox|nox|vitest|jest|mocha|phpunit|rspec|ctest|bats|Invoke-Pester`,
	`node\s.*--test`,
	`playwright\s+test|cypress\s+run`,
	`(?:npm|pnpm|yarn|bun)(?:\s+-\S+(?:\s+[^-\s]\S*)??)*(?:\s+run(?:-script)?)?\s+(?:[\w.-]+:)*(?:test|e2e)`,
	`(?:make|just|task|mvnw?|gradlew?)\s(?:.*\s)?:?(?:[\w.-]+:)*(?:test|tests|e2e)`,
}, "|") + `)(?:[\s:)]|$)`)

var (
	// commandEnd splits a line of shell into its commands.
	commandEnd = regexp.MustCompile(`&&|\|\||[;|]`)
	// comment is a shell comment to the end of the line.
	comment = regexp.MustCompile(`(^|\s)#.*`)
	// expression is a GitHub expression in a job name, such as ${{ matrix.os }}.
	expression = regexp.MustCompile(`\$\{\{.*?\}\}`)
)

// runsTests reports whether script, the `run` text of a step, runs a test command.
func runsTests(script string) bool {
	script = strings.ReplaceAll(script, "\\\n", " ")
	for line := range strings.Lines(script) {
		if slices.ContainsFunc(commandEnd.Split(comment.ReplaceAllString(line, ""), -1), testCommand.MatchString) {
			return true
		}
	}
	return false
}

// off reports an `if` that is literally false.
func off(cond string) bool {
	cond = strings.TrimSpace(cond)
	cond = strings.TrimSuffix(strings.TrimPrefix(cond, "${{"), "}}")
	return strings.TrimSpace(cond) == "false"
}

// workflowJob is the part of a job in a workflow file that says what it runs.
type workflowJob struct {
	Name  string `yaml:"name"`
	If    string `yaml:"if"`
	Uses  string `yaml:"uses"`
	Steps []struct {
		If  string `yaml:"if"`
		Run string `yaml:"run"`
	} `yaml:"steps"`
}

func (j workflowJob) runsTests() bool {
	if off(j.If) {
		return false
	}
	for _, s := range j.Steps {
		if !off(s.If) && runsTests(s.Run) {
			return true
		}
	}
	return false
}

// match finds j in the name GitHub gave a run: an expression can be any text and a matrix adds
// " (values)". For a job that calls a workflow, rest is the name of the job in there. literal is how
// much of the name is fixed text, so that `${{ matrix.os }}` loses from a job that is named outright.
func (j workflowJob) match(run string) (rest string, literal int, ok bool) {
	parts := expression.Split(j.Name, -1)
	for i, p := range parts {
		literal += len(p)
		parts[i] = regexp.QuoteMeta(p)
	}
	tail := `$`
	if j.Uses != "" {
		tail = ` / (.+)$`
	}
	m := regexp.MustCompile(`^` + strings.Join(parts, ".*?") + `(?: \(.*?\))?` + tail).FindStringSubmatch(run)
	if m == nil {
		return "", 0, false
	}
	if j.Uses != "" {
		rest = m[1]
	}
	return rest, literal, true
}

// workflows holds the jobs of every workflow in a checkout, by file name.
type workflows map[string][]workflowJob

// runsTests reports whether the job that GitHub calls name in a run of workflow file runs tests.
func (w workflows) runsTests(file, name string) bool {
	var found workflowJob
	var rest string
	best := -1
	for _, j := range w[file] {
		if r, literal, ok := j.match(name); ok && literal > best {
			found, rest, best = j, r, literal
		}
	}
	if best < 0 {
		return false
	}
	if found.Uses != "" { // rest is shorter than name, so this ends
		return strings.HasPrefix(found.Uses, "./") && w.runsTests(path.Base(found.Uses), rest)
	}
	return found.runsTests()
}

// readWorkflows reads the workflows in the checkout dir. A file that cannot be read is in err; the
// other files still count.
func readWorkflows(dir string) (workflows, error) {
	root := filepath.Join(dir, ".github", "workflows")
	entries, err := os.ReadDir(root)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("workflows: %w", err)
	}
	all := workflows{}
	var errs []error
	for _, e := range entries {
		if ext := filepath.Ext(e.Name()); e.IsDir() || (ext != ".yml" && ext != ".yaml") {
			continue
		}
		jobs, err := readJobs(filepath.Join(root, e.Name()))
		if err != nil {
			errs = append(errs, fmt.Errorf("workflow %s: %w", e.Name(), err))
		}
		all[e.Name()] = jobs
	}
	return all, errors.Join(errs...)
}

func readJobs(file string) ([]workflowJob, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	var wf struct {
		Jobs map[string]workflowJob `yaml:"jobs"`
	}
	if err := yaml.Unmarshal(data, &wf); err != nil {
		return nil, err
	}
	var jobs []workflowJob
	for id, j := range wf.Jobs {
		if j.Name == "" {
			j.Name = id
		}
		jobs = append(jobs, j)
	}
	return jobs, nil
}

// selector says whether a job run is one of a test job.
type selector func(forge.JobRun) bool

// newSelector selects exactly the configured names; without them every job that runs a test
// command in the workflows of dir, plus every job with "test" in its name, in any case.
func newSelector(dir string, configured []string) (selector, error) {
	if len(configured) > 0 {
		return func(r forge.JobRun) bool { return slices.Contains(configured, r.Name) }, nil
	}
	all, err := readWorkflows(dir)
	return func(r forge.JobRun) bool {
		return strings.Contains(strings.ToLower(r.Name), "test") || all.runsTests(r.Workflow, r.Name)
	}, err
}
