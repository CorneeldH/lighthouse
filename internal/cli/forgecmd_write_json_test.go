package cli

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/protocol"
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

// postedComment is a comment with every field set to a distinguishable value.
func postedComment() protocol.Comment {
	return protocol.Comment{
		ID: 55, Author: "someone", Body: "the body", URL: "https://x/c/55",
		CreatedAt: "2026-05-04T03:02:01Z",
	}
}

func TestCommentJSONGolden(t *testing.T) {
	for _, verb := range []string{verbIssue, "pr"} {
		t.Run(verb, func(t *testing.T) {
			args := []string{verb, "comment", "7", flagBodyF, bodyFile(t, "the body\n"), flagJSON}
			code, out, errOut := runForgeEnv(writeEnv(&writeForge{posted: postedComment()}), args...)
			if code != 0 || errOut != "" {
				t.Fatalf("code %d err %q", code, errOut)
			}
			checkGolden(t, "forge_"+verb+"_comment", out)
		})
	}
}

func TestCommentTextUnchanged(t *testing.T) {
	for _, verb := range []string{verbIssue, "pr"} {
		code, out, errOut := runForgeEnv(writeEnv(&writeForge{posted: postedComment()}), verb, "comment", "7", flagBodyF, bodyFile(t, "x\n"))
		if code != 0 || errOut != "" || out != "https://x/c/55\n" {
			t.Errorf("%s: code %d out %q err %q", verb, code, out, errOut)
		}
	}
}

// With --json a failed post keeps stdout empty and the error on stderr, as without it.
func TestIssueCommentJSONPostFailed(t *testing.T) {
	args := []string{verbIssue, "comment", "121", flagBodyF, bodyFile(t, "hand\n")}
	dir := t.TempDir()
	codeText, outText, errText := runForgeEnv(commentEnv(&writeForge{err: errors.New("rate limit")}, dir), args...)
	codeJSON, outJSON, errJSON := runForgeEnv(commentEnv(&writeForge{err: errors.New("rate limit")}, t.TempDir()), append(args, flagJSON)...)
	if codeJSON != 1 || codeJSON != codeText || outJSON != "" || outText != "" || errJSON != errText || errJSON == "" {
		t.Errorf("json: code %d out %q err %q; text: code %d out %q err %q", codeJSON, outJSON, errJSON, codeText, outText, errText)
	}
}
