// Package realized judges whether a review finding was processed: whether the
// artefact section it names changed between the reviewed and the last version,
// or whether the decision refers to another issue. Judge and Section are pure;
// Measure reads the database, the record files and the issue comments, and
// writes the scores.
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
	taskRe    = regexp.MustCompile(`(?i)^(task|taak)\s+\d+`)
	// The boundary keeps colour codes such as #1f2937 and entities out.
	refRe = regexp.MustCompile(`(^|[^\w&])#([1-9][0-9]*)\b`)
)

// Section returns the text of the section whose heading (levels 1-6, outside
// code blocks) contains name, case-insensitive and without heading numbering,
// up to the next heading of equal or higher level. When nothing matches and
// name starts with "Task <n>" or "Taak <n>", the heading that starts with that token wins.
func Section(markdown, name string) (string, bool) {
	want := strings.ToLower(strings.TrimSpace(name))
	if want == "" {
		return "", false
	}
	markdown = strings.ReplaceAll(markdown, "\r\n", "\n")
	if text, ok := findSection(markdown, func(h string) bool { return containsToken(h, want) }); ok {
		return text, true
	}
	if tok := taskRe.FindString(want); tok != "" {
		return findSection(markdown, func(h string) bool {
			return strings.HasPrefix(h, tok) && endsAtToken(h, len(tok))
		})
	}
	return "", false
}

// endsAtToken reports that s does not continue with a digit at index end, so
// "task 2" does not match "task 20".
func endsAtToken(s string, end int) bool {
	return end >= len(s) || s[end] < '0' || s[end] > '9'
}

// containsToken is strings.Contains where a name ending in a digit must not be
// followed by another digit.
func containsToken(h, want string) bool {
	last := want[len(want)-1]
	for from := 0; ; {
		i := strings.Index(h[from:], want)
		if i < 0 {
			return false
		}
		end := from + i + len(want)
		if last < '0' || last > '9' || endsAtToken(h, end) {
			return true
		}
		from += i + 1
	}
}

type heading struct {
	line  int // index into the lines of the document
	level int
	title string // lower case, without numbering
}

// headings lists the headings outside fenced code blocks.
func headings(lines []string) []heading {
	var out []heading
	var open fence
	for i, line := range lines {
		if open.char != 0 {
			if open.closedBy(line) {
				open = fence{}
			}
			continue
		}
		if f := openingFence(line); f.char != 0 {
			open = f
			continue
		}
		if m := headingRe.FindStringSubmatch(strings.TrimRight(line, "\n")); m != nil {
			out = append(out, heading{i, len(m[1]), strings.ToLower(numberRe.ReplaceAllString(m[2], ""))})
		}
	}
	return out
}

// fence is an opening code fence: its character and run length.
type fence struct {
	char byte
	n    int
}

// fenceRun returns the fence character and run length of a line indented by
// fewer than four spaces, and the rest of the line after the run.
func fenceRun(line string) (fence, string) {
	t := strings.TrimRight(line, "\n")
	indent := len(t) - len(strings.TrimLeft(t, " "))
	t = t[indent:]
	if indent >= 4 || t == "" || (t[0] != '`' && t[0] != '~') {
		return fence{}, ""
	}
	n := len(t) - len(strings.TrimLeft(t, t[:1]))
	if n < 3 {
		return fence{}, ""
	}
	return fence{t[0], n}, t[n:]
}

func openingFence(line string) fence {
	f, _ := fenceRun(line)
	return f
}

// closedBy reports that line closes the fence: same character, at least as
// long, and no info string.
func (f fence) closedBy(line string) bool {
	c, rest := fenceRun(line)
	return c.char == f.char && c.n >= f.n && strings.TrimSpace(rest) == ""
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
		if len(references(decisionReason, issue)) > 0 {
			return Verdict{LabelYes, "decision refers to another issue"}
		}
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
