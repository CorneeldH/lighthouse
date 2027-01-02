// Command ruleset keeps the GitHub ruleset of `main` equal to the file in this repository.
//
// `go run ./ci/ruleset check` prints one line per difference between .github/rulesets/main.json
// (`--file` names another file) and the ruleset of the same name on GitHub. ruleset-check.yml runs
// it weekly. GitHub shows the bypass list only to who may edit the ruleset, so a run without admin
// rights says that it did not compare that list. What the ruleset does and does not stop is in
// the section "The ruleset of main" of releasing.md.
//
// `go run ./ci/ruleset apply` makes the ruleset on GitHub, or changes the one of that name, writes
// only on a difference, and then reads it back. It is for a person with an admin token: without a
// view of the bypass list it writes nothing, and no workflow runs it.
//
// It reads GitHub through `gh`, the repository from GITHUB_REPOSITORY (default
// CorneeldH/lighthouse), and the file from the working directory, which is the repository root.
// Exit 0 is equal, 1 is a deviation (also a missing ruleset, or two of the same name) or a refused
// write, 2 is COULD NOT CHECK (gh failed, or an answer or the file is not readable) or a usage
// error. `go run` turns any nonzero exit into 1 and prints `exit status N` on stderr.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
)

const usageText = "usage: ruleset check|apply [--file .github/rulesets/main.json]"

func main() {
	os.Exit(run(os.Args[1:], os.Getenv, ghCLI{}, os.Stdout, os.Stderr))
}

func say(w io.Writer, a ...any) { _, _ = fmt.Fprintln(w, a...) }

// target is the ruleset file and where it belongs.
type target struct {
	gh   ghClient
	repo string
	name string
	want map[string]any
}

func run(args []string, env func(string) string, gh ghClient, stdout, stderr io.Writer) int {
	commands := map[string]func(target, io.Writer) (int, error){"check": check, "apply": apply}
	if len(args) == 0 || commands[args[0]] == nil {
		say(stderr, usageText)
		return 2
	}
	fs := flag.NewFlagSet("ruleset "+args[0], flag.ContinueOnError)
	fs.SetOutput(stderr)
	file := fs.String("file", ".github/rulesets/main.json", "the ruleset file")
	if err := fs.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() > 0 {
		say(stderr, usageText)
		return 2
	}
	repo := env("GITHUB_REPOSITORY")
	if repo == "" {
		repo = "CorneeldH/lighthouse"
	}
	want, err := readFile(*file)
	if err != nil {
		say(stderr, "COULD NOT CHECK:", err)
		return 2
	}
	code, err := commands[args[0]](target{gh: gh, repo: repo, name: want["name"].(string), want: want}, stdout)
	if errors.Is(err, errTwoRulesets) {
		say(stderr, err)
		return 1
	}
	if err != nil {
		say(stderr, "COULD NOT CHECK:", err)
		return 2
	}
	return code
}

// readFile reads the ruleset file; a file without a name is refused, as nothing can be looked up.
func readFile(path string) (map[string]any, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var v map[string]any
	if err := json.Unmarshal(data, &v); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if name, ok := v["name"].(string); !ok || name == "" {
		return nil, fmt.Errorf("%s: the ruleset has no name", path)
	}
	return v, nil
}

func check(t target, stdout io.Writer) (int, error) {
	id, found, err := findRuleset(t.gh, t.repo, t.name)
	if err != nil {
		return 0, err
	}
	if !found {
		say(stdout, fmt.Sprintf("ruleset %q is missing on %s", t.name, t.repo))
		return 1, nil
	}
	got, err := readRuleset(t.gh, t.repo, id)
	if err != nil {
		return 0, err
	}
	return report(t, got, stdout), nil
}

func apply(t target, stdout io.Writer) (int, error) {
	id, found, err := findRuleset(t.gh, t.repo, t.name)
	if err != nil {
		return 0, err
	}
	method, path, done := "POST", "repos/"+t.repo+"/rulesets", "created"
	if found {
		got, err := readRuleset(t.gh, t.repo, id)
		if err != nil {
			return 0, err
		}
		if !bypassVisible(got) {
			say(stdout, "apply needs an admin token: GitHub does not show the bypass list, so nothing is written")
			return 1, nil
		}
		if len(diff(t.want, got)) == 0 {
			return report(t, got, stdout), nil
		}
		method, path, done = "PUT", fmt.Sprintf("%s/%d", path, id), "updated"
	}
	body, err := json.Marshal(t.want)
	if err != nil {
		return 0, err
	}
	if _, err := t.gh.Do(method, path, body); err != nil {
		say(stdout, "GitHub refused the ruleset:", err)
		return 1, nil
	}
	say(stdout, fmt.Sprintf("ruleset %q on %s %s", t.name, t.repo, done))
	return check(t, stdout)
}

func bypassVisible(got map[string]any) bool {
	_, ok := got["bypass_actors"]
	return ok
}

// report prints how got differs from the file and returns the exit code of that verdict.
func report(t target, got map[string]any, stdout io.Writer) int {
	if !bypassVisible(got) {
		say(stdout, "bypass list not checked: GitHub shows it only to an admin")
	}
	lines := diff(t.want, got)
	for _, l := range lines {
		say(stdout, l)
	}
	if len(lines) > 0 {
		return 1
	}
	say(stdout, fmt.Sprintf("ruleset %q on %s matches the file", t.name, t.repo))
	return 0
}
