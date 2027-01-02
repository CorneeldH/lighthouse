package cli

import (
	"context"
	"encoding/json"
	"strings"

	tri "github.com/CorneeldH/lighthouse/internal/triage"

	"github.com/CorneeldH/lighthouse/internal/questionstat"
)

// kindSchema is the JSON schema of the classification: one of the three kinds.
const kindSchema = `{"type":"object","properties":{"kind":{"enum":["technical","interaction","model"]}},"required":["kind"],"additionalProperties":false}`

// judgeRunner is one judgment in an empty directory; judgeInEmptyDir is the real one.
type judgeRunner func(ctx context.Context, prefix, prompt string, cfg judgeConfig, spec judgeSpec) ([]byte, error)

// claudeClassifier is the questionstat.Classifier that asks claude, with no tools, in an empty
// temporary directory, with the versioned prompt of questionstat.
type claudeClassifier struct {
	cfg  judgeConfig
	spec judgeSpec
	run  judgeRunner
}

// newClaudeClassifier builds the classifier. env is the base environment of the process (nil is
// os.Environ); run nil is judgeInEmptyDir.
func newClaudeClassifier(cfg judgeConfig, env func() []string, run judgeRunner) *claudeClassifier {
	if run == nil {
		run = judgeInEmptyDir
	}
	return &claudeClassifier{cfg: cfg, run: run,
		spec: judgeSpec{Model: tri.Model, Tools: "", Schema: kindSchema, Env: env}}
}

// Classify never fails: an error or a value that is no kind is KindUnknown.
func (c *claudeClassifier) Classify(ctx context.Context, it questionstat.Item) (questionstat.Kind, error) {
	out, err := c.run(ctx, "lighthouse-questionkind-", questionstat.PromptOf(it), c.cfg, c.spec)
	if err != nil {
		return questionstat.KindUnknown, nil
	}
	return decodeKind(out), nil
}

// decodeKind reads the envelope of claude's JSON output strictly; anything else is KindUnknown.
func decodeKind(out []byte) questionstat.Kind {
	var env struct {
		IsError          bool `json:"is_error"`
		StructuredOutput *struct {
			Kind string `json:"kind"`
		} `json:"structured_output"`
	}
	if json.Unmarshal(out, &env) != nil || env.IsError || env.StructuredOutput == nil {
		return questionstat.KindUnknown
	}
	switch k := questionstat.Kind(strings.TrimSpace(env.StructuredOutput.Kind)); k {
	case questionstat.KindTechnical, questionstat.KindInteraction, questionstat.KindModel:
		return k
	}
	return questionstat.KindUnknown
}
