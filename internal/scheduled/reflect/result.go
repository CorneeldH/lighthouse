package reflect

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	lhconfig "github.com/CorneeldH/lighthouse/internal/config"
)

// headings is the table the fixed headings and field labels of the result come from. It is
// loaded from the headings file of the target repository, never from the process cwd.
type headings = *lhconfig.HeadingsTable

// The heading keys of the result file and the decision issue.
const (
	keyCandidates  = "reflect_candidates"
	keyLessons     = "reflect_lessons"
	keyDestination = "reflect_destination"
	keyFor         = "reflect_for"
	keyPlace       = "reflect_place"
	keyFindings    = "reflect_findings"
	keyProposal    = "reflect_proposal"
	keyAgain       = "reflect_again_because"
	keyGone        = "reflect_finding_gone"
)

var (
	sectionKeys = []string{keyCandidates, keyLessons}
	fieldKeys   = []string{keyDestination, keyFor, keyPlace, keyFindings, keyProposal}
	// destinations are the four a lesson may go to, cheapest first.
	destinations = []string{"test/lint", "hook", "instructie", "area-doc"} // lighthouse: allow-language
	// audiences are who a lesson is for: the builder (mostly adopted findings) or the reviewer
	// (mostly rejected ones).
	audiences = []string{"bouwer", "reviewer"} // lighthouse: allow-language
)

const (
	checkboxLabel   = "Afgewezen" // lighthouse: allow-language
	checkboxOpen    = "- [ ] " + checkboxLabel
	checkboxChecked = "- [x] " + checkboxLabel
	blockLevel      = "### "
	sectionLevel    = "## "
)

var (
	// blockRE reads `### <name> (`<key>`)`.
	blockRE = regexp.MustCompile("^### (.+?) \\(`([^`]+)`\\)\\s*$")
	// issueRE reads the `→ #<nr>` line a human sets on a lesson that became an issue.
	issueRE = regexp.MustCompile(`^\s*(?:[-*]\s+)?→ #(\d+)\b`)
)

// Candidate is one `###` block of the skill candidates.
type Candidate struct {
	Name, Key string
	Rejected  bool
}

// Lesson is one `###` block of the lessons. Issue is the number of its `→ #<nr>`, 0 without one;
// Again is set when the block gives new evidence for a lesson decided before; Note is what Check
// adds, never what the agent wrote.
type Lesson struct {
	Name, Key, Destination, For, Place, Proposal string
	IDs                                          []string
	Rejected                                     bool
	Issue                                        int
	Again                                        bool
	Note                                         string
	// Raw is the block as written, heading to the line before the next heading.
	Raw string
	// carried is set by Check on a lesson of the open issue: its ids are those of the issue.
	carried bool
}

// decided reports whether a human took a decision on the lesson: a tick or an issue.
func (l Lesson) decided() bool { return l.Rejected || l.Issue != 0 }

// Result is a parsed result file, or the content of a reflect issue; Body is the text as written.
type Result struct {
	Candidates []Candidate
	Lessons    []Lesson
	Body       string
	labels     labels
}

func (r Result) lesson(key string) (Lesson, bool) {
	i := slices.IndexFunc(r.Lessons, func(l Lesson) bool { return l.Key == key })
	if i < 0 {
		return Lesson{}, false
	}
	return r.Lessons[i], true
}

// labels are the variants of every heading and field label, by key.
type labels map[string][]string

func loadLabels(h headings) (labels, error) {
	out := labels{}
	for _, k := range slices.Concat(sectionKeys, fieldKeys, []string{keyAgain}) {
		v, err := h.Variants(k)
		if err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, nil
}

// section names the section a `## ` line opens, or "".
func (lb labels) section(line string) string {
	text, ok := strings.CutPrefix(line, sectionLevel)
	if !ok {
		return ""
	}
	for _, k := range sectionKeys {
		if slices.ContainsFunc(lb[k], func(v string) bool { return strings.EqualFold(strings.TrimSpace(text), v) }) {
			return k
		}
	}
	return ""
}

// field reads a `<label>: <value>` line, bold and bullet allowed; ok is false for any other line.
func (lb labels) field(line string) (key, value string, ok bool) {
	t := strings.TrimSpace(strings.ReplaceAll(line, "**", ""))
	t = strings.TrimPrefix(strings.TrimPrefix(t, "- "), "* ")
	for _, k := range fieldKeys {
		for _, v := range lb[k] {
			if len(t) > len(v) && strings.EqualFold(t[:len(v)], v) && t[len(v)] == ':' {
				return k, strings.TrimSpace(t[len(v)+1:]), true
			}
		}
	}
	return "", "", false
}

// again reports whether line gives new evidence for a lesson decided before: the phrase with a
// reason after it.
func (lb labels) again(line string) bool {
	lower := strings.ToLower(line)
	return slices.ContainsFunc(lb[keyAgain], func(v string) bool {
		_, reason, ok := strings.Cut(lower, strings.ToLower(v))
		return ok && strings.Trim(reason, " \t.…:") != ""
	})
}

// block is the `###` block being read.
type block struct {
	section, name, key string
	line, boxes        int
	rejected, again    bool
	issue              int
	fields             map[string][]string
	raw                []string
}

// resultParser is the state of one pass over the lines of a result.
type resultParser struct {
	labels  labels
	res     Result
	seen    map[string]bool
	keys    map[string]bool
	errs    []error
	section string
	cur     *block
}

func (p *resultParser) fail(format string, args ...any) {
	p.errs = append(p.errs, fmt.Errorf(format, args...))
}

func (p *resultParser) line(n int, line string) {
	if s := p.labels.section(line); s != "" {
		p.flush()
		p.section, p.seen[s] = s, true
		return
	}
	if strings.HasPrefix(line, sectionLevel) || strings.HasPrefix(line, "# ") {
		p.flush()
		p.section = ""
		return
	}
	if p.section == "" {
		return
	}
	if strings.HasPrefix(line, blockLevel) {
		p.open(n, line)
		return
	}
	if p.cur != nil {
		p.cur.raw = append(p.cur.raw, line)
		p.blockLine(line)
	}
}

// open closes the block being read and starts the one the heading line names.
func (p *resultParser) open(n int, line string) {
	p.flush()
	m := blockRE.FindStringSubmatch(line)
	if m == nil {
		p.fail("line %d: heading needs a name and a key", n+1)
		return
	}
	if id := p.section + "/" + m[2]; p.keys[id] {
		p.fail("line %d: duplicate key %s", n+1, m[2])
	} else {
		p.keys[id] = true
	}
	p.cur = &block{section: p.section, name: m[1], key: m[2], line: n + 1, fields: map[string][]string{}, raw: []string{line}}
}

func (p *resultParser) blockLine(line string) {
	b := p.cur
	switch {
	case strings.HasPrefix(line, checkboxOpen):
		b.boxes++
	case strings.HasPrefix(line, checkboxChecked):
		b.boxes++
		b.rejected = true
	}
	if m := issueRE.FindStringSubmatch(line); m != nil {
		b.issue, _ = strconv.Atoi(m[1])
	}
	b.again = b.again || p.labels.again(line)
	if k, v, ok := p.labels.field(line); ok {
		b.fields[k] = append(b.fields[k], v)
	}
}

// flush closes the block being read, if any, and keeps it in the result.
func (p *resultParser) flush() {
	b := p.cur
	if b == nil {
		return
	}
	p.cur = nil
	if b.boxes != 1 {
		p.fail("line %d: %s has %d checkbox lines %q, want exactly one", b.line, b.key, b.boxes, checkboxOpen)
	}
	if b.section == keyCandidates {
		p.res.Candidates = append(p.res.Candidates, Candidate{Name: b.name, Key: b.key, Rejected: b.rejected})
		return
	}
	l, err := lessonOf(b)
	l.Raw = strings.TrimRight(strings.Join(b.raw, "\n"), "\n")
	if err != nil {
		p.fail("line %d: lesson %s: %w", b.line, b.key, err)
	}
	p.res.Lessons = append(p.res.Lessons, l)
}

// lessonOf is the lesson of a block, with what is wrong with its destination and audience.
func lessonOf(b *block) (Lesson, error) {
	l := Lesson{Name: b.name, Key: b.key, Rejected: b.rejected, Issue: b.issue, Again: b.again,
		For: strings.Trim(first(b.fields[keyFor]), " `."), Place: first(b.fields[keyPlace]),
		Proposal: first(b.fields[keyProposal]), IDs: splitIDs(b.fields[keyFindings])}
	dest, errDest := destination(b.fields[keyDestination])
	l.Destination = dest
	return l, errors.Join(errDest, audience(l.For))
}

// audience reports what is wrong with the audience of a lesson, nil when it is one of audiences.
func audience(v string) error {
	switch {
	case v == "":
		return fmt.Errorf("no audience, want one of %s", strings.Join(audiences, ", "))
	case !slices.Contains(audiences, v):
		return fmt.Errorf("audience %q is not one of %s", v, strings.Join(audiences, ", "))
	}
	return nil
}

func first(vs []string) string {
	if len(vs) == 0 {
		return ""
	}
	return vs[0]
}

// splitIDs reads the ids of the findings lines, split on commas, blanks and backticks.
func splitIDs(vs []string) []string {
	var ids []string
	for _, v := range vs {
		ids = append(ids, strings.FieldsFunc(v, func(r rune) bool { return strings.ContainsRune(", ;`", r) })...)
	}
	return ids
}

// destination is the one destination of the destination lines of a lesson.
func destination(vs []string) (string, error) {
	var found []string
	for _, v := range vs {
		tokens := strings.FieldsFunc(v, func(r rune) bool { return strings.ContainsRune(", ;`+&.", r) })
		if len(tokens) == 0 {
			continue
		}
		valid := slices.DeleteFunc(slices.Clone(tokens), func(t string) bool { return !slices.Contains(destinations, t) })
		if len(valid) == 0 || (len(valid) == 1 && len(tokens) > 1) {
			return "", fmt.Errorf("destination %q is not one of %s", v, strings.Join(destinations, ", "))
		}
		found = append(found, valid...)
	}
	switch len(found) {
	case 0:
		return "", errors.New("no destination")
	case 1:
		return found[0], nil
	}
	return "", fmt.Errorf("%d destinations (%s), want exactly one", len(found), strings.Join(found, ", "))
}

// parseBody reads body without judging it: errs holds what is wrong with it as a result file.
func parseBody(body string, lb labels) (Result, []error) {
	p := &resultParser{labels: lb, res: Result{Body: body, labels: lb}, seen: map[string]bool{}, keys: map[string]bool{}}
	for n, line := range strings.Split(body, "\n") {
		p.line(n, strings.TrimSuffix(line, "\r"))
	}
	p.flush()
	for _, k := range sectionKeys {
		if !p.seen[k] {
			p.fail("missing heading %s (%s)", k, lb[k][0])
		}
	}
	return p.res, p.errs
}

// parseResult reads a result file: both sections, and per block one checkbox; per lesson exactly
// one valid destination.
func parseResult(b []byte, h headings) (Result, error) {
	body := string(b)
	if strings.TrimSpace(body) == "" {
		return Result{}, errors.New("result file is empty")
	}
	lb, err := loadLabels(h)
	if err != nil {
		return Result{}, err
	}
	res, errs := parseBody(body, lb)
	if len(errs) > 0 {
		return Result{}, errors.Join(errs...)
	}
	return res, nil
}

// rewrite walks the blocks of body and lets fn decide, per line of a block, the new text.
func (r Result) rewrite(fn func(section, key, line string) string) string {
	lines := strings.Split(r.Body, "\n")
	section, key := "", ""
	for i, l := range lines {
		t := strings.TrimSuffix(l, "\r")
		if s := r.labels.section(t); s != "" || strings.HasPrefix(t, sectionLevel) || strings.HasPrefix(t, "# ") {
			section, key = s, ""
			continue
		}
		if strings.HasPrefix(t, blockLevel) {
			key = ""
			if m := blockRE.FindStringSubmatch(t); m != nil && section != "" {
				key = m[2]
			}
			continue
		}
		if key != "" {
			lines[i] = fn(section, key, l)
		}
	}
	return strings.Join(lines, "\n")
}

// WithCheckboxes renders the body with a ticked checkbox for every candidate key in candidates
// and every lesson key in lessons; a box that is ticked in the body stays ticked.
func (r Result) WithCheckboxes(candidates, lessons map[string]bool) string {
	return r.rewrite(func(section, key, line string) string {
		live := lessons
		if section == keyCandidates {
			live = candidates
		}
		if live[key] && strings.HasPrefix(line, checkboxOpen) {
			return checkboxChecked + strings.TrimPrefix(line, checkboxOpen)
		}
		return line
	})
}

// withNotes is the body with, per lesson, the ids Check settled on its findings line (those of
// the open issue for a carried lesson) and its note on its own line after it.
func (r Result) withNotes() string {
	byKey := map[string]Lesson{}
	for _, l := range r.Lessons {
		byKey[l.Key] = l
	}
	return r.rewrite(func(section, key, line string) string {
		k, _, ok := r.labels.field(line)
		if !ok || section != keyLessons || k != keyFindings {
			return line
		}
		l := byKey[key]
		if l.carried {
			label, _, _ := strings.Cut(line, ":")
			line = strings.ReplaceAll(label, "**", "") + ": " + strings.Join(l.IDs, ", ")
		}
		if l.Note != "" {
			line += "\n" + l.Note
		}
		return line
	})
}

// rejected is the keys ticked in each section of r.
func (r Result) rejected() (candidates, lessons map[string]bool) {
	candidates, lessons = map[string]bool{}, map[string]bool{}
	for _, c := range r.Candidates {
		candidates[c.Key] = c.Rejected
	}
	for _, l := range r.Lessons {
		lessons[l.Key] = l.Rejected
	}
	return candidates, lessons
}
