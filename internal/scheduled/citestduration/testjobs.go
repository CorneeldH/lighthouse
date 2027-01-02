package citestduration

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// testCommand matches one shell command that runs tests.
var testCommand = regexp.MustCompile(`(?i)` + strings.Join([]string{
	`\b(go|cargo|dotnet|deno|bun|swift|mix) test\b`,
	`\b(gotestsum|pytest|tox|nox|vitest|jest|mocha|phpunit|rspec|ctest|bats|invoke-pester)\b`,
	`\bcargo nextest\b`,
	`-m unittest\b`,
	`\bnode\b.*\s--test\b`,
	`\b(playwright test|cypress run)\b`,
	`\b(npm|pnpm|yarn|bun|make|just|task|mvnw?|gradlew?)\b.*\b(test|tests|e2e)\b`,
}, "|"))

// installs matches a command that installs a test tool instead of running it.
var installs = regexp.MustCompile(`\s(install|add)(\s|$)`)

// commandEnd splits a line of shell into its commands.
var commandEnd = regexp.MustCompile(`&&|\|\||[;|]`)

// expression is a GitHub expression in a job name, such as ${{ matrix.os }}.
var expression = regexp.MustCompile(`\$\{\{.*?\}\}`)

// runsTests reports whether script, the `run` text of a step, runs a test command.
func runsTests(script string) bool {
	for line := range strings.Lines(script) {
		if strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		for _, cmd := range commandEnd.Split(line, -1) {
			if testCommand.MatchString(cmd) && !installs.MatchString(cmd) {
				return true
			}
		}
	}
	return false
}

// jobName compiles the names GitHub gives the runs of a job called name: an expression can be any
// text, a matrix adds " (values)", and a reusable workflow puts "<caller> / " in front.
func jobName(name string) *regexp.Regexp {
	parts := expression.Split(name, -1)
	for i, p := range parts {
		parts[i] = regexp.QuoteMeta(p)
	}
	return regexp.MustCompile(`^(.* / )?` + strings.Join(parts, ".*") + `( \(.*\))?$`)
}

// workflowFile is the part of a workflow that says which jobs run tests.
type workflowFile struct {
	Jobs map[string]struct {
		Name  string `yaml:"name"`
		Steps []struct {
			Run string `yaml:"run"`
		} `yaml:"steps"`
	} `yaml:"jobs"`
}

// testJobs reads the workflows in the checkout dir and returns the names of the jobs that run a
// test command. A workflow that cannot be read is in err; the other workflows still count.
func testJobs(dir string) ([]*regexp.Regexp, error) {
	root := filepath.Join(dir, ".github", "workflows")
	entries, err := os.ReadDir(root)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("workflows: %w", err)
	}
	var names []*regexp.Regexp
	var errs []error
	for _, e := range entries {
		if ext := filepath.Ext(e.Name()); e.IsDir() || (ext != ".yml" && ext != ".yaml") {
			continue
		}
		found, err := testJobsOf(filepath.Join(root, e.Name()))
		if err != nil {
			errs = append(errs, fmt.Errorf("workflow %s: %w", e.Name(), err))
		}
		names = append(names, found...)
	}
	return names, errors.Join(errs...)
}

func testJobsOf(path string) ([]*regexp.Regexp, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var wf workflowFile
	if err := yaml.Unmarshal(data, &wf); err != nil {
		return nil, err
	}
	var names []*regexp.Regexp
	for id, j := range wf.Jobs {
		for _, step := range j.Steps {
			if runsTests(step.Run) {
				name := j.Name
				if name == "" {
					name = id
				}
				names = append(names, jobName(name))
				break
			}
		}
	}
	return names, nil
}

// selector says whether the CI job called name is a test job.
type selector func(name string) bool

// newSelector selects exactly the configured names; without them every job that runs a test
// command in the workflows of dir, plus every job with "test" in its name, in any case.
func newSelector(dir string, configured []string) (selector, error) {
	if len(configured) > 0 {
		return func(name string) bool { return slices.Contains(configured, name) }, nil
	}
	jobs, err := testJobs(dir)
	return func(name string) bool {
		return strings.Contains(strings.ToLower(name), "test") ||
			slices.ContainsFunc(jobs, func(re *regexp.Regexp) bool { return re.MatchString(name) })
	}, err
}
