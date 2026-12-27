package cli

import (
	"context"
	"errors"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/questionstat"
)

func fakeJudgeRun(out string, err error) judgeRunner {
	return func(context.Context, string, string, judgeConfig, judgeSpec) ([]byte, error) {
		return []byte(out), err
	}
}

// Red when the classifier does not decode structured_output.kind, or lets an unknown value or an
// error through as a kind.
func TestClaudeClassifierDecodesKind(t *testing.T) {
	cases := []struct {
		name, out string
		err       error
		want      questionstat.Kind
	}{
		{"technical", `{"structured_output":{"kind":"technical"}}`, nil, questionstat.KindTechnical},
		{"interaction", `{"structured_output":{"kind":"interaction"}}`, nil, questionstat.KindInteraction},
		{"model", `{"structured_output":{"kind":"model"}}`, nil, questionstat.KindModel},
		{"unknown value", `{"structured_output":{"kind":"cooking"}}`, nil, questionstat.KindUnknown},
		{"is_error", `{"is_error":true,"structured_output":{"kind":"model"}}`, nil, questionstat.KindUnknown},
		{"no structured_output", `{}`, nil, questionstat.KindUnknown},
		{"not json", `nope`, nil, questionstat.KindUnknown},
		{"exec error", ``, errors.New("claude: boom"), questionstat.KindUnknown},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			cl := newClaudeClassifier(judgeConfig{Settings: "{}"}, nil, fakeJudgeRun(c.out, c.err))
			got, err := cl.Classify(context.Background(), questionstat.Item{Question: "q", Options: []string{"a"}})
			if err != nil {
				t.Fatalf("Classify err = %v, want nil (errors become unknown)", err)
			}
			if got != c.want {
				t.Errorf("kind = %q, want %q", got, c.want)
			}
		})
	}
}
