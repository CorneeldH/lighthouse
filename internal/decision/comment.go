package decision

import (
	"strings"

	"github.com/CorneeldH/lighthouse/internal/protocol"
)

// RenderComment renders the 🤖 Decision comment of d: the header fields in a fixed order (question
// and taken after request, only when set; the object on one line, as a job name may hold a line break), the reason as prose and the findings in a details block (left out when empty). It carries no
// session footer, since no session wrote it.
func RenderComment(d Decision, reason, findings, language string) string {
	lines := []string{
		protocol.Robot + " " + protocol.Heading("kind_decision", language),
		"point: " + d.Point,
		"object: " + oneLine(d.Object),
		"answer: " + d.Answer,
		"decider: " + string(d.Decider),
		"by: " + d.By,
		"request: " + d.Request,
	}
	lines = appendSet(lines, "question: ", d.Question)
	lines = appendSet(lines, "taken: ", d.Option)
	text := strings.Join(lines, "\n")
	if r := strings.TrimSpace(reason); r != "" {
		text += "\n\n" + r
	}
	if f := strings.TrimSpace(findings); f != "" {
		text += "\n\n<details>\n<summary>" + protocol.Heading("reflect_findings", language) +
			"</summary>\n\n" + f + "\n\n</details>"
	}
	return text
}

// appendSet appends the header line prefix+value when value is set; a value is one line.
func appendSet(lines []string, prefix, value string) []string {
	if value == "" {
		return lines
	}
	return append(lines, prefix+oneLine(value))
}

// oneLine is s with each run of whitespace as one space, so it stays one header line.
func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// ParseComment reads the record of a 🤖 Decision header; ok is false for another kind or a
// header without point, object or answer.
func ParseComment(h protocol.Header) (Decision, bool) {
	if h.Kind != protocol.KindDecision {
		return Decision{}, false
	}
	d := Decision{
		Point:    h.Fields["point"],
		Object:   h.Fields["object"],
		Answer:   h.Fields["answer"],
		Decider:  DeciderKind(h.Fields["decider"]),
		By:       h.Fields["by"],
		Request:  h.Fields["request"],
		Question: h.Fields["question"],
		Option:   h.Fields["taken"],
	}
	if d.Point == "" || d.Object == "" || d.Answer == "" {
		return Decision{}, false
	}
	return d, true
}

// QuestionLine is the line of a Question that names a decision point: the question label in
// bold, then the question of the point. It is empty for an unknown point.
func QuestionLine(point, language string) string {
	p, ok := Lookup(point)
	if !ok {
		return ""
	}
	return "**" + protocol.Heading("question_label", language) + ":** " + protocol.Heading(p.Question, language)
}
