// Package realized judges, without I/O, whether a review finding was processed:
// whether the artefact section it names changed between the reviewed and the
// last version, or whether the decision refers to another issue.
package realized

import (
	"regexp"
	"strconv"
	"strings"
)

// Verdict labels.
const (
	LabelYes           = "yes"
	LabelNo            = "no"
	LabelUnknown       = "unknown"
	LabelNotMeasurable = "not_measurable"
)

// Verdict is the judgement on one finding.
type Verdict struct {
	Label  string
	Reason string
}

var (
	headingRe = regexp.MustCompile(`^(#{1,6})[ \t]+(.*?)[ \t]*#*[ \t]*$`)
	numberRe  = regexp.MustCompile(`^\d+(\.\d+)*\.?[ \t]+`)
	taskRe    = regexp.MustCompile(`(?i)^task\s+\d+`)
	// The boundary keeps colour codes such as #1f2937 and entities out.
	refRe = regexp.MustCompile(`(^|[^\w&])#([1-9][0-9]*)\b`)
)

// Section returns the text of the section whose heading (levels 1-6, outside
// code blocks) contains name, case-insensitive and without heading numbering,
// up to the next heading of equal or higher level. When nothing matches and
// name starts with "Task <n>", the heading that starts with that token wins.
func Section(markdown, name string) (string, bool) {
	want := strings.ToLower(strings.TrimSpace(name))
	if text, ok := findSection(markdown, func(h string) bool { return strings.Contains(h, want) }); ok {
		return text, true
	}
	if tok := taskRe.FindString(want); tok != "" {
		return findSection(markdown, func(h string) bool { return strings.HasPrefix(h, tok) })
	}
	return "", false
}

type heading struct {
	line  int // index into the lines of the document
	level int
	title string // lower case, without numbering
}

// headings lists the headings outside fenced code blocks.
func headings(lines []string) []heading {
	var out []heading
	inFence := false
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
			continue
		}
		if m := headingRe.FindStringSubmatch(strings.TrimRight(line, "\r\n")); m != nil && !inFence {
			out = append(out, heading{i, len(m[1]), strings.ToLower(numberRe.ReplaceAllString(m[2], ""))})
		}
	}
	return out
}

func findSection(markdown string, match func(heading string) bool) (string, bool) {
	lines := strings.SplitAfter(markdown, "\n")
	hs := headings(lines)
	for i, h := range hs {
		if !match(h.title) {
			continue
		}
		end := len(lines)
		for _, next := range hs[i+1:] {
			if next.level <= h.level {
				end = next.line
				break
			}
		}
		return strings.Join(lines[h.line+1:end], ""), true
	}
	return "", false
}

func references(text string, issue int) map[string]bool {
	out := map[string]bool{}
	self := "#" + strconv.Itoa(issue)
	for _, m := range refRe.FindAllStringSubmatch(text, -1) {
		if ref := "#" + m[2]; ref != self {
			out[ref] = true
		}
	}
	return out
}

// Judge decides whether the finding about section was processed. reviewed and
// final are the complete markdown of the reviewed and the last version (empty
// means missing). The issueRef argument is accepted for the caller's
// convenience and not used: only references to issues other than issue count.
func Judge(section, _ string, decisionReason, reviewed, final string, issue int) Verdict {
	if strings.TrimSpace(reviewed) == "" || strings.TrimSpace(final) == "" {
		return Verdict{LabelNotMeasurable, "a version of the artefact is missing"}
	}
	rev, okRev := Section(reviewed, section)
	fin, okFin := Section(final, section)
	if !okRev || !okFin {
		return Verdict{LabelUnknown, "section " + strconv.Quote(section) + " not found in both versions"}
	}
	if strings.TrimSpace(rev) != strings.TrimSpace(fin) {
		return Verdict{LabelYes, "section changed"}
	}
	if len(references(decisionReason, issue)) > 0 {
		return Verdict{LabelYes, "decision refers to another issue"}
	}
	old := references(rev, issue)
	for ref := range references(fin, issue) {
		if !old[ref] {
			return Verdict{LabelYes, "section gained a reference to " + ref}
		}
	}
	return Verdict{LabelNo, "section unchanged and no reference"}
}
