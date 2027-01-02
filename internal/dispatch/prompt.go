package dispatch

import (
	"strconv"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/runs"
)

// causeSep separates the text of a cause key from its argument in a prompt.
const causeSep = " — "

// earlierRun is an earlier fix-pr run on the same PR, as the prompt of the next one lists it.
type earlierRun struct {
	N              int
	Cause, Outcome string
	Reason         string // only of a returned run: the text its Returned gave
}

// causeOf is the stored form of a fix-pr cause: the headings key, or "<key>: <arg>".
func causeOf(reason, arg string) string {
	if arg == "" {
		return reason
	}
	return reason + ": " + arg
}

// causeText is the prompt text of a stored cause in language: the heading text of its key, then
// " — " and the argument cut to one line. An empty, unknown or unreadable cause gives the
// prompt_cause_unreadable text; it never panics.
func causeText(cause, language string) string {
	key, arg, _ := strings.Cut(cause, ": ")
	if key == "" || len(protocol.Variants(key)) == 0 {
		return protocol.Heading("prompt_cause_unreadable", language)
	}
	text := protocol.Heading(key, language)
	if arg = oneLine(arg, detailFieldRunes); arg != "" {
		text += causeSep + arg
	}
	return text
}

// fixPRPrompt is the prompt of a fix-pr start: the command on the first line, the cause, the
// earlier fix-pr runs on the PR when there are any, and the controller-run suffix.
func fixPRPrompt(command string, issue int, language, cause string, earlier []earlierRun) string {
	var b strings.Builder
	b.WriteString(command + "\n")
	b.WriteString(protocol.Heading("prompt_cause", language) + ": " + causeText(cause, language) + "\n")
	if len(earlier) > 0 {
		pr := command[strings.LastIndex(command, " ")+1:]
		b.WriteString(protocol.Heading("prompt_earlier_runs", language) + " #" + pr + ":\n")
		for _, e := range earlier {
			line := "- run " + strconv.Itoa(e.N) + ": " + causeText(e.Cause, language) + " → " +
				protocol.Heading("outcome_"+e.Outcome, language)
			if e.Outcome == string(runs.Returned) && e.Reason != "" {
				line += ": " + oneLine(e.Reason, detailFieldRunes)
			}
			b.WriteString(line + "\n")
		}
	}
	b.WriteString("(issue #" + strconv.Itoa(issue) + ", controller-run)")
	return b.String()
}

// dependabotBoundary is the boundary line of a fix-pr prompt on a dependabot-repair issue
// (spec §5.4): repair only what the bump broke; for more, push nothing, comment on the issue and
// the PR and end with a 🤖 Question. language nl gets Dutch, anything else English.
func dependabotBoundary(language string) string {
	if language == "nl" {
		return "Grens: repareer alleen wat de Dependabot-bump brak of nodig heeft, ook een changelog-fragment (lees de body van het issue). Vraagt het meer, " +
			"push dan niets, zet je bevindingen als comment op het issue en op de PR, en eindig met een 🤖 Vraag."
	}
	return "Boundary: repair only what the Dependabot bump broke or needs, a changelog fragment included (read the issue body). When it takes more, " +
		"push nothing, put your findings as a comment on the issue and on the PR, and end with a 🤖 Question."
}

// earlierFixPRRuns lists the fix-pr runs of issue on pr in history, in id order and with the
// filter of fixPRRuns, at most maxFixPRRuns. An open run is the one that closes as a handoff in
// this tick and starts the next, so it shows as a handoff. A run whose outcome has no heading is
// left out.
func earlierFixPRRuns(history []runs.Row, issue, pr int) []earlierRun {
	command := cmdFixPR + " " + strconv.Itoa(pr)
	var out []earlierRun
	for _, row := range history {
		if row.Issue != issue || row.Command != command || row.Outcome == runs.StartFailed ||
			strings.HasSuffix(row.TriggerKey, orderKeySuffix) {
			continue
		}
		outcome, reason := row.Outcome, row.Reason
		if row.Open {
			outcome = runs.Handoff
		}
		if outcome == runs.Handoff {
			reason = "" // the trigger key of the next start, not text
		}
		if len(protocol.Variants("outcome_"+string(outcome))) == 0 {
			continue
		}
		out = append(out, earlierRun{N: len(out) + 1, Cause: row.Cause, Outcome: string(outcome), Reason: reason})
		if len(out) == maxFixPRRuns {
			break
		}
	}
	return out
}
