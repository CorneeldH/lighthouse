package packcontract

import (
	"encoding/json"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// reasoningAsk matches an instruction that asks the reviewer to write out its reasoning in a
// field or section, or to read from its own system prompt. Anthropic's safeguards stop an Opus
// reviewer on such an instruction (`[reasoning_extraction]`), and the paired round 1 then falls
// back to Codex alone. Matched on flattened text, so a line break between the words still counts.
var reasoningAsk = regexp.MustCompile(`(?i)\breason(s|ing)? (here|there|freely)\b|\bsystem prompt\b`)

// reviewTexts are the files of a review skill a reviewer or its operator reads: both prompts,
// both schemas and every SKILL.md variant, keyed by their path under packRoot.
func reviewTexts(t *testing.T, name string) map[string]string {
	t.Helper()
	dir := reviewSkills[name]
	texts := map[string]string{}
	for _, f := range []string{"reviewer-prompt.md", "verifier-prompt.md", "findings.schema.json", "verification.schema.json"} {
		texts[filepath.Join(dir, f)] = readPack(t, filepath.Join(dir, f))
	}
	for variant, body := range variants(t, dir) {
		texts[filepath.Join(dir, variant, "SKILL.md")] = body
	}
	return texts
}

// Classification: fails when a prompt, schema or SKILL.md of review-spec or review-plan asks
// the reviewer again to reason in a field or section, or to take something from its system
// prompt — the instructions behind `[reasoning_extraction]`.
func TestReviewAsksForAReportNotReasoning(t *testing.T) {
	for _, name := range []string{"review-spec", "review-plan"} {
		for path, text := range reviewTexts(t, name) {
			if m := reasoningAsk.FindString(flat(text)); m != "" {
				t.Errorf("%s: asks for reasoning or the system prompt: %q", path, m)
			}
		}
	}
}

// firstProperty is the first key of the "properties" object of a JSON schema, in file order.
func firstProperty(t *testing.T, schema string) string {
	t.Helper()
	var top struct {
		Properties json.RawMessage `json:"properties"`
	}
	if err := json.Unmarshal([]byte(schema), &top); err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(strings.NewReader(string(top.Properties)))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		t.Fatalf("properties is not an object: %v %v", tok, err)
	}
	tok, err := dec.Token()
	if err != nil {
		t.Fatal(err)
	}
	key, _ := tok.(string)
	return key
}

// Classification: fails when `review_markdown` is no longer the first property of one of the
// four schemas (structured output follows schema order, so the report comes before the
// fields), or when a prompt stops asking to write the report first and in full.
func TestReviewReportComesFirst(t *testing.T) {
	for _, name := range []string{"review-spec", "review-plan"} {
		dir := reviewSkills[name]
		for _, f := range []string{"findings.schema.json", "verification.schema.json"} {
			if got := firstProperty(t, readPack(t, filepath.Join(dir, f))); got != "review_markdown" {
				t.Errorf("%s/%s: first property is %q, want review_markdown", dir, f, got)
			}
		}
		for _, f := range []string{"reviewer-prompt.md", "verifier-prompt.md"} {
			prompt := flat(section(t, readPack(t, filepath.Join(dir, f)), "---BEGIN PROMPT---", "---END PROMPT---"))
			wantAll(t, prompt, "Write the report there first and in full, without any structural constraint.")
		}
	}
}
