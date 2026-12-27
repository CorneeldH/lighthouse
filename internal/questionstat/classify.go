package questionstat

import (
	"context"
	_ "embed"
	"strings"
)

// PromptVersion names the version of classify_prompt.md. A change of the prompt raises it, so
// stored classifications of an older prompt are not mixed with new ones.
const PromptVersion = "v1"

// Prompt is the classification prompt with the placeholders {{QUESTION}} and {{OPTIONS}}.
//
//go:embed classify_prompt.md
var Prompt string

// Classifier places one Item in a Kind. The real one (a judge call) lives in internal/cli, which
// imports this package.
type Classifier interface {
	Classify(ctx context.Context, it Item) (Kind, error)
}

// PromptOf is Prompt filled in for it.
func PromptOf(it Item) string {
	var opts strings.Builder
	for _, o := range it.Options {
		opts.WriteString("- " + o + "\n")
	}
	return strings.NewReplacer("{{QUESTION}}", it.Question, "{{OPTIONS}}", strings.TrimRight(opts.String(), "\n")).Replace(Prompt)
}
