package dispatch

import (
	"regexp"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/protocol"
)

const templateSession = "33333333-3333-4333-8333-333333333333"

// templateBlock returns the fenced block after the marker line of InvestigateInstructions.
func templateBlock(t *testing.T, text, marker string) string {
	t.Helper()
	_, rest, ok := strings.Cut(text, marker)
	if !ok {
		t.Fatalf("instructions lack marker %q", marker)
	}
	_, rest, _ = strings.Cut(rest, "```text\n")
	block, _, ok := strings.Cut(rest, "\n```")
	if !ok {
		t.Fatalf("no fenced block after %q", marker)
	}
	return block
}

// The agent cannot call RenderInvestigated, so settle reads its comment from the template:
// filled in, it must parse as an Investigated with label, cause and the session of the run.
func TestInvestigateTemplateParses(t *testing.T) {
	t.Parallel()
	for _, language := range []string{"nl", "en"} {
		text := InvestigateInstructions(language)
		block := templateBlock(t, text, "<!-- template: investigated -->")
		filled := strings.NewReplacer("<needs_action|needs_session>", "needs_action", "<cause, one line>", "tests are red",
			"<session>", templateSession).Replace(block)
		h, ok := protocol.ParseHeader(filled)
		if !ok || h.Kind != protocol.KindInvestigated {
			t.Fatalf("%s: header = %+v, ok %v; want an Investigated:\n%s", language, h, ok, filled)
		}
		if h.Fields["label"] != "needs_action" || h.Fields["cause"] != "tests are red" || h.Session != templateSession {
			t.Errorf("%s: fields %v, session %q", language, h.Fields, h.Session)
		}
		if left := regexp.MustCompile(`<[a-z_| ,]+>`).FindString(strings.Split(filled, "\n\n")[0]); left != "" {
			t.Errorf("%s: placeholder %q left in the header", language, left)
		}
		if !strings.Contains(block, protocol.Heading("kind_investigated", language)) {
			t.Errorf("%s: template lacks the heading of the language", language)
		}
	}
}

// The Handoff template keeps the heading of the last Handoff (or the run row) and reads as a Handoff.
func TestInvestigateHandoffTemplateParses(t *testing.T) {
	t.Parallel()
	text := InvestigateInstructions("nl")
	block := templateBlock(t, text, "<!-- template: handoff -->")
	filled := strings.NewReplacer("<nr>", "7", "<worktree>", "/w/issue-7", "<branch>", "issue-7-x", "<anchor>", "#7",
		"<command>", "/lighthouse-start-issue 7").Replace(block)
	h, ok := protocol.ParseHeader(filled)
	if !ok || h.Kind != protocol.KindHandoff {
		t.Fatalf("header = %+v, ok %v:\n%s", h, ok, filled)
	}
	if _, err := protocol.ParseHandoff(h); err != nil {
		t.Errorf("ParseHandoff: %v", err)
	}
}

func TestInvestigateInstructionsSayWhatToReadAndNotDo(t *testing.T) {
	t.Parallel()
	text := InvestigateInstructions("nl")
	for _, want := range []string{".superpowers/sdd/", "git log origin/<branch>..HEAD", "git status", "lighthouse forge issue view",
		"LIGHTHOUSE_CONTROLLER_RUN", "needs_action", "needs_session", "anchor: #<nr>", "Never run the test command"} {
		if !strings.Contains(text, want) {
			t.Errorf("instructions lack %q", want)
		}
	}
}
