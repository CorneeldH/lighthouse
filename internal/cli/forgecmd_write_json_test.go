package cli

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/forge"
)

const (
	flagBodyF   = "--body-file"
	verbIssue   = "issue"
	goldenDir   = "testdata/golden"
	goldenIssue = 7
)

// fullIssue is an issue with every field set to a distinguishable value.
func fullIssue() forge.Issue {
	at := time.Date(2026, 5, 4, 3, 2, 1, 0, time.UTC)
	return forge.Issue{
		Number: goldenIssue, Title: "the title", Body: "the body", State: "open", Labels: []string{"bug", "ready"},
		Milestone: &forge.Milestone{Number: 3, Title: "M3", Description: "third"},
		URL:       "https://x/issues/7", CreatedAt: at, Author: "someone",
	}
}

// issueWriteCases are the five issue write commands; text is their stdout without --json.
func issueWriteCases(t *testing.T) []struct {
	golden, text string
	args         []string
} {
	body := bodyFile(t, "the body\n")
	return []struct {
		golden, text string
		args         []string
	}{
		{"forge_issue_create", "7\nhttps://x/issues/7\n", []string{verbIssue, "create", "--title", "T", flagBodyF, body}},
		{"forge_issue_edit", "", []string{verbIssue, "edit", "7", "--title", "T"}},
		{"forge_issue_close", "", []string{verbIssue, "close", "7"}},
		{"forge_issue_reopen", "", []string{verbIssue, "reopen", "7"}},
		{"forge_issue_block", "", []string{verbIssue, "block", "7", "--by", "3"}},
	}
}

// checkGolden compares got with the golden file, which -update rewrites first.
func checkGolden(t *testing.T, name, got string) {
	t.Helper()
	golden := filepath.Join(goldenDir, name+".json")
	if *update {
		if err := os.MkdirAll(goldenDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatalf("%v (run with -update)", err)
	}
	if got != string(want) {
		t.Errorf("output differs from %s:\n%s", golden, got)
	}
}

func TestIssueWriteJSONGolden(t *testing.T) {
	for _, c := range issueWriteCases(t) {
		t.Run(c.golden, func(t *testing.T) {
			code, out, errOut := runForgeEnv(writeEnv(&writeForge{issue: fullIssue()}), append(c.args, flagJSON)...)
			if code != 0 || errOut != "" {
				t.Fatalf("code %d err %q", code, errOut)
			}
			checkGolden(t, c.golden, out)
		})
	}
}

func TestIssueWriteTextUnchanged(t *testing.T) {
	for _, c := range issueWriteCases(t) {
		t.Run(c.golden, func(t *testing.T) {
			code, out, errOut := runForgeEnv(writeEnv(&writeForge{issue: fullIssue()}), c.args...)
			if code != 0 || errOut != "" || out != c.text {
				t.Errorf("code %d out %q err %q, want out %q", code, out, errOut, c.text)
			}
		})
	}
}
