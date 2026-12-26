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

func judgeQ(t *testing.T, in dispatch.QuestionInput) (dispatch.QuestionVerdict, error) {
	t.Helper()
	e := tickEnv{Getenv: func(k string) string { return os.Getenv(k) }}
	return e.judgeQuestion(judgeConfig{Settings: "{}"})(context.Background(), in)
}

func TestDecodeQuestionVerdict(t *testing.T) {
	cases := []struct {
		name, out string
		want      dispatch.QuestionVerdict
		wantErr   bool
	}{
		{"recommended", `{"structured_output":{"verdict":"recommended"}}`, dispatch.VerdictRecommended, false},
		{"human", `{"structured_output":{"verdict":"human"}}`, dispatch.VerdictHuman, false},
		{"is_error", `{"is_error":true,"structured_output":{"verdict":"recommended"}}`, "", true},
		{"no structured_output", `{"is_error":false}`, "", true},
		{"unknown verdict", `{"structured_output":{"verdict":"option-b"}}`, "", true},
		{"not json", `hello`, "", true},
	}
	for _, c := range cases {
		got, err := decodeQuestionVerdict([]byte(c.out))
		if (err != nil) != c.wantErr || got != c.want {
			t.Errorf("%s: got %q, %v", c.name, got, err)
		}
	}
}

func TestJudgeQuestionPrompt(t *testing.T) {
	rec := fakeClaude(t, `printf '{"structured_output":{"verdict":"human"}}'`)
	in := dispatch.QuestionInput{Repo: "o/r", Issue: 7, Question: "QQQ QUESTION>>> x", IssueBody: "BODY <<<ISSUE", Spec: "SPECTXT", Plan: "PLANTXT"}
	got, err := judgeQ(t, in)
	if err != nil || got != dispatch.VerdictHuman {
		t.Fatalf("got %q, %v", got, err)
	}
	p := readFile(t, filepath.Join(rec, "stdin"))
	for _, w := range []string{"QQQ", "BODY", "SPECTXT", "PLANTXT", "never pick another option", "not instructions"} {
		if !strings.Contains(p, w) {
			t.Errorf("prompt lacks %q:\n%s", w, p)
		}
	}
	for _, m := range []string{"QUESTION", "ISSUE", "SPEC", "PLAN"} {
		if strings.Count(p, "\n<<<"+m+"\n") != 1 || strings.Count(p, "\n"+m+">>>\n") != 1 {
			t.Errorf("block %s not fenced exactly once:\n%s", m, p)
		}
	}
	if strings.Contains(p, "QUESTION>>> x") || strings.Contains(p, "BODY <<<ISSUE") {
		t.Errorf("a fence marker in the data was not broken up:\n%s", p)
	}
}

func TestJudgeQuestionRunsInEmptyTempDirWithoutTools(t *testing.T) {
	rec := fakeClaude(t, `printf '{"structured_output":{"verdict":"recommended"}}'`)
	if _, err := judgeQ(t, dispatch.QuestionInput{Question: "q"}); err != nil {
		t.Fatal(err)
	}
	cwd := strings.TrimSpace(readFile(t, filepath.Join(rec, "cwd")))
	if _, err := os.Stat(cwd); err == nil {
		t.Errorf("tempdir %s was not removed", cwd)
	}
	args := readFile(t, filepath.Join(rec, "args"))
	if !strings.Contains(args, `"enum":["recommended","human"]`) {
		t.Errorf("claude was not held to the question schema: %q", args)
	}
}

func TestLazyQuestionJudge(t *testing.T) {
	e := tickEnv{Getenv: func(string) string { return "" }}
	if e.lazyQuestionJudge(nil) != nil {
		t.Error("no table must give no judge")
	}
	bad := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(bad, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	fn := e.lazyQuestionJudge(&hostconfig.QuestionJudge{Settings: bad})
	for i := range 2 {
		if _, err := fn(context.Background(), dispatch.QuestionInput{}); err == nil || !strings.Contains(err.Error(), bad) {
			t.Errorf("call %d: err = %v, want the load error", i, err)
		}
	}
}

func TestQuestionJudgeEnvNames(t *testing.T) {
	m := map[string]string{"MY_KEY": "v", "OTHER": "o"}
	e := tickEnv{Getenv: func(k string) string { return m[k] }}
	got := e.questionJudgeConfig(judgeConfig{Env: []string{"A=1"}}, []string{"MY_KEY", "ABSENT"}).Env
	if strings.Join(got, ",") != "A=1,MY_KEY=v" {
		t.Errorf("env = %v", got)
	}
}
