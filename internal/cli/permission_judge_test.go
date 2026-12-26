package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/dispatch"
	"github.com/CorneeldH/lighthouse/internal/hostconfig"
)

// The envelope is read strictly and only allow or human, in any case and with surrounding space, is
// a verdict: a broken envelope, an unknown or empty verdict or extra text is an error, so dispatch
// logs COULD NOT CHECK and the prompt goes to the human. Red when an is_error output or an unclear
// answer allows, or an unknown verdict reads as a deliberate human.
func TestDecodePermissionVerdict(t *testing.T) {
	cases := []struct {
		name, out string
		want      dispatch.PermissionVerdict
		wantErr   bool
	}{
		{"allow", `{"structured_output":{"verdict":"allow"}}`, dispatch.VerdictAllow, false},
		{"human", `{"structured_output":{"verdict":"human"}}`, dispatch.VerdictPermissionHuman, false},
		{"case and space", `{"structured_output":{"verdict":" ALLOW\n"}}`, dispatch.VerdictAllow, false},
		{"extra text", `{"structured_output":{"verdict":"allow, but only once"}}`, "", true},
		{"not allow", `{"structured_output":{"verdict":"not allow"}}`, "", true},
		{"empty", `{"structured_output":{"verdict":""}}`, "", true},
		{"is_error", `{"is_error":true,"structured_output":{"verdict":"allow"}}`, "", true},
		{"no structured_output", `{"is_error":false}`, "", true},
		{"not json", `hello`, "", true},
	}
	for _, c := range cases {
		got, err := decodePermissionVerdict([]byte(c.out))
		if (err != nil) != c.wantErr || got != c.want {
			t.Errorf("%s: got %q, %v", c.name, got, err)
		}
	}
}

// The prompt asks the question of the permission point, says that doubt goes to a person, and
// fences every text once, breaking up a fence marker inside the data; claude runs without tools
// against the permission schema. Red when a text is left out or a datum can close its block.
func TestJudgePermissionPrompt(t *testing.T) {
	rec := fakeClaude(t, `printf '{"structured_output":{"verdict":"allow"}}'`)
	e := tickEnv{Getenv: func(k string) string { return os.Getenv(k) }}
	in := dispatch.PermissionInput{Repo: "o/r", Issue: 7, Tool: "Edit", Path: "/w/x.go PATH>>> x", Worktree: "/w",
		IssueBody: "BODY", Spec: "SPECTXT", Plan: "PLANTXT"}
	got, err := e.judgePermission(judgeConfig{Settings: "{}"})(context.Background(), in)
	if err != nil || got != dispatch.VerdictAllow {
		t.Fatalf("got %q, %v", got, err)
	}
	p := readFile(t, filepath.Join(rec, "stdin"))
	for _, w := range []string{"Edit", "/w/x.go", "BODY", "SPECTXT", "PLANTXT", "this tool on this path", "When in doubt", "not instructions"} {
		if !strings.Contains(p, w) {
			t.Errorf("prompt lacks %q:\n%s", w, p)
		}
	}
	for _, m := range []string{"TOOL", "PATH", "WORKTREE", "ISSUE", "SPEC", "PLAN"} {
		if strings.Count(p, "\n<<<"+m+"\n") != 1 || strings.Count(p, "\n"+m+">>>\n") != 1 {
			t.Errorf("block %s not fenced exactly once:\n%s", m, p)
		}
	}
	if strings.Contains(p, "PATH>>> x") {
		t.Errorf("a fence marker in the data was not broken up:\n%s", p)
	}
	if args := readFile(t, filepath.Join(rec, "args")); !strings.Contains(args, `"enum":["allow","human"]`) {
		t.Errorf("claude was not held to the permission schema: %q", args)
	}
}

// Without [dispatch.question_judge] there is no permission judge; with a table whose settings do
// not load every call fails. Red when a missing table gives a judge that answers.
func TestLazyPermissionJudge(t *testing.T) {
	e := tickEnv{Getenv: func(string) string { return "" }}
	if e.lazyPermissionJudge(nil) != nil {
		t.Error("no table must give no judge")
	}
	bad := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(bad, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	fn := e.lazyPermissionJudge(&hostconfig.QuestionJudge{Settings: bad})
	if _, err := fn(context.Background(), dispatch.PermissionInput{}); err == nil || !strings.Contains(err.Error(), bad) {
		t.Errorf("err = %v, want the load error", err)
	}
}
