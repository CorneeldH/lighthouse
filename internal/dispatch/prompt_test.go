package dispatch

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/runs"
)

func TestFixPRPromptFirstRun(t *testing.T) {
	t.Parallel()
	h := func(key string) string { return protocol.Heading(key, "nl") }
	got := fixPRPrompt("/lighthouse-fix-pr 612", 598, "nl",
		"reason_merge_failed: Required status check \"test\" is failing", nil)
	want := "/lighthouse-fix-pr 612\n" + h("prompt_cause") + ": " + h("reason_merge_failed") +
		" — Required status check \"test\" is failing\n(issue #598, controller-run)"
	if got != want {
		t.Errorf("prompt = %q, want %q", got, want)
	}
}

func TestFixPRPromptEarlierRuns(t *testing.T) {
	t.Parallel()
	h := func(key string) string { return protocol.Heading(key, "nl") }
	earlier := []earlierRun{
		{N: 1, Cause: "reason_pr_red", Outcome: string(runs.Handoff), Reason: "fixpr:612:abc"},
		{N: 2, Cause: "reason_merge_failed: boem", Outcome: string(runs.Returned), Reason: "PR rood"},
	}
	got := fixPRPrompt("/lighthouse-fix-pr 612", 598, "nl", "reason_pr_red", earlier)
	for _, want := range []string{
		h("prompt_earlier_runs") + " #612:\n",
		"- run 1: " + h("reason_pr_red") + " → " + h("outcome_handoff") + "\n",
		"- run 2: " + h("reason_merge_failed") + " — boem → " + h("outcome_returned") + ": PR rood\n",
		"\n(issue #598, controller-run)",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("prompt lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "fixpr:612") {
		t.Errorf("prompt shows a trigger key:\n%s", got)
	}
}

func TestCauseTextUnknownKey(t *testing.T) {
	t.Parallel()
	want := protocol.Heading("prompt_cause_unreadable", "nl")
	for _, cause := range []string{"reason_bestaat_niet", "", "reason_bestaat_niet: x"} {
		if got := causeText(cause, "nl"); got != want {
			t.Errorf("causeText(%q) = %q, want %q", cause, got, want)
		}
	}
}

func TestFixPRPromptFlattensAndCapsArgument(t *testing.T) {
	t.Parallel()
	merr := "regel een\n" + strings.Repeat("x", 190) + "\n" + strings.Repeat("y", 200)
	got := fixPRPrompt("/lighthouse-fix-pr 612", 598, "nl", causeOf("reason_merge_failed", merr), nil)
	lines := strings.Split(got, "\n")
	if len(lines) != 3 {
		t.Fatalf("prompt has %d lines, want 3:\n%s", len(lines), got)
	}
	_, arg, _ := strings.Cut(lines[1], causeSep)
	if n := utf8.RuneCountInString(arg); n > detailFieldRunes+1 || !strings.HasSuffix(arg, "…") {
		t.Errorf("argument has %d runes, want a cut at %d: %q", n, detailFieldRunes, arg)
	}
	if len(got) >= protocol.PromptLimit {
		t.Errorf("prompt is %d bytes, over the limit", len(got))
	}
}

func TestDecideFixPRPromptAfterStartIssueRun(t *testing.T) {
	t.Parallel()
	in := loadInput(t, "settle-green-pr-done")
	red(&in)
	start := fixStart(t, Decide(in))
	if strings.Contains(start.Prompt, protocol.Heading("prompt_earlier_runs", "nl")) {
		t.Errorf("first fix-pr prompt lists earlier runs:\n%s", start.Prompt)
	}
	if want := fixPRPrompt("/lighthouse-fix-pr 12", 7, "nl", "reason_pr_red", nil); start.Prompt != want {
		t.Errorf("prompt = %q, want %q", start.Prompt, want)
	}
	if start.Cause != "reason_pr_red" {
		t.Errorf("Cause = %q, want reason_pr_red", start.Cause)
	}
}

func TestDecideFixPRPromptCountsClosingRun(t *testing.T) {
	t.Parallel()
	in := loadInput(t, "settle-green-pr-done")
	conflict(&in)
	row5(&in).Command = "/lighthouse-fix-pr 12"
	row5(&in).Prompt = "/lighthouse-fix-pr 12 (issue #7, controller-run)"
	closed := fixRows("fixpr:12:old")[0]
	closed.Cause = "reason_pr_red"
	addRows(&in, closed)
	start := fixStart(t, Decide(in))
	h := func(key string) string { return protocol.Heading(key, "nl") }
	for _, want := range []string{
		"- run 1: " + h("reason_pr_red") + " → " + h("outcome_handoff") + "\n",
		"- run 2: " + h("prompt_cause_unreadable") + " → " + h("outcome_handoff") + "\n",
	} {
		if !strings.Contains(start.Prompt, want) {
			t.Errorf("prompt lacks %q:\n%s", want, start.Prompt)
		}
	}
	if strings.Contains(start.Prompt, "run 3") {
		t.Errorf("the new run is listed as earlier:\n%s", start.Prompt)
	}
}

func TestDecideSecondAttemptKeepsCause(t *testing.T) {
	t.Parallel()
	row := runs.Row{ID: 9, Issue: 7, Mode: "start", Trigger: triggerFixPR, TriggerKey: "fixpr:12:abc",
		Command: "/lighthouse-fix-pr 12", Prompt: "p", Branch: "b", Outcome: runs.StartFailed,
		Cause: "reason_pr_conflict"}
	p := issueCtx{}.secondAttempt(row)
	if p.Cause != "reason_pr_conflict" || p.Attempt != 2 {
		t.Errorf("second attempt = %+v, want the cause kept", p.Action)
	}
}

func fixStart(t *testing.T, got []Action) Action {
	t.Helper()
	for _, a := range got {
		if a.Kind == KindStart && a.Trigger == triggerFixPR {
			return a
		}
	}
	t.Fatalf("no fix-pr start in %+v", summary(got))
	return Action{}
}
