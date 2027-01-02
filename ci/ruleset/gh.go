package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// ghClient calls the GitHub API; the real one runs `gh api`, a test supplies a fake.
type ghClient interface {
	// Do sends body (nil: none) and returns the reply of GitHub.
	Do(method, path string, body []byte) ([]byte, error)
}

type ghCLI struct{}

func (ghCLI) Do(method, path string, body []byte) ([]byte, error) {
	args := []string{"api", "-X", method, path}
	if body != nil {
		args = append(args, "--input", "-")
	}
	cmd := exec.Command("gh", args...)
	if body != nil {
		cmd.Stdin = bytes.NewReader(body)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		// gh prints the reply of GitHub, with the reason of a refusal, on stdout.
		return nil, fmt.Errorf("gh api %s %s: %w: %s %s", method, path, err,
			strings.TrimSpace(stderr.String()), strings.TrimSpace(string(out)))
	}
	return out, nil
}

var errTwoRulesets = errors.New("two rulesets")

// findRuleset looks up the ruleset of repo called name. More than one is errTwoRulesets: which of
// them counts is for a person to say.
func findRuleset(gh ghClient, repo, name string) (id int64, found bool, err error) {
	out, err := gh.Do("GET", "repos/"+repo+"/rulesets?includes_parents=false&per_page=100", nil)
	if err != nil {
		return 0, false, err
	}
	var list []struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
	}
	if err := json.Unmarshal(out, &list); err != nil {
		return 0, false, fmt.Errorf("the list of rulesets is not readable: %w", err)
	}
	if list == nil {
		return 0, false, errors.New("the list of rulesets is not readable: null")
	}
	for _, r := range list {
		if r.Name != name {
			continue
		}
		if found {
			return 0, false, fmt.Errorf("%w (or more) of %s are called %q: remove the extra ones", errTwoRulesets, repo, name)
		}
		id, found = r.ID, true
	}
	return id, found, nil
}

// readRuleset returns the ruleset with this id as GitHub holds it.
func readRuleset(gh ghClient, repo string, id int64) (map[string]any, error) {
	out, err := gh.Do("GET", fmt.Sprintf("repos/%s/rulesets/%d", repo, id), nil)
	if err != nil {
		return nil, err
	}
	var r map[string]any
	if err := json.Unmarshal(out, &r); err != nil {
		return nil, fmt.Errorf("ruleset %d is not readable: %w", id, err)
	}
	if r == nil {
		return nil, fmt.Errorf("ruleset %d is not readable: null", id)
	}
	return r, nil
}
