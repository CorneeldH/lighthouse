package archscan

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/scheduled"
)

func init() { scheduled.RegisterAdopter(Name, adopter{}) }

// adopter is the form of the architecture-scan decision issue behind scheduled.Adopter. A line of
// the still-open section names an issue number and a title, no key, so the adopt line ends on a
// hidden `<!-- candidate:<key> -->` that Open reads back; stillOpenRE reads only the number.
type adopter struct{}

var candidateMarkerRE = regexp.MustCompile(`<!-- candidate:(\S+) -->`)

func candidateMarker(key string) string { return "<!-- candidate:" + key + " -->" }

// parse reads body with the headings of env.Dir and returns the result and the variants of the
// still-open heading.
func (adopter) parse(body string, env scheduled.Env) (Result, []string, error) {
	h, err := loadHeadings(env)
	if err != nil {
		return Result{}, nil, err
	}
	res, err := parseResult([]byte(body), h)
	if err != nil {
		return Result{}, nil, fmt.Errorf("decision issue body: %w", err)
	}
	names, err := h.Variants("scan_still_open")
	if err != nil {
		return Result{}, nil, err
	}
	return res, names, nil
}

// stillOpenSpan is the heading line of the still-open section and the line after its last line;
// ok is false when the body has no such section.
func stillOpenSpan(lines, names []string) (start, end int, ok bool) {
	section := map[string][]string{"scan_still_open": names}
	for i, l := range lines {
		t := strings.TrimSuffix(l, "\r")
		switch {
		case !ok && sectionOf(t, section) != "":
			start, ok = i, true
		case ok && (strings.HasPrefix(t, sectionLevel) || strings.HasPrefix(t, "# ")):
			return start, i, true
		}
	}
	return start, len(lines), ok
}

// adoptedKeys is the keys with a marker in the still-open section of body.
func adoptedKeys(lines, names []string) map[string]bool {
	out := map[string]bool{}
	start, end, ok := stillOpenSpan(lines, names)
	if !ok {
		return out
	}
	for _, l := range lines[start:end] {
		for _, m := range candidateMarkerRE.FindAllStringSubmatch(l, -1) {
			out[m[1]] = true
		}
	}
	return out
}

func (res Result) candidate(key string) (Candidate, bool) {
	i := slices.IndexFunc(res.Candidates, func(c Candidate) bool { return c.Key == key })
	if i < 0 {
		return Candidate{}, false
	}
	return res.Candidates[i], true
}

// Open lists the candidates that are not rejected and have no marked line under still open.
func (a adopter) Open(body string, env scheduled.Env) ([]scheduled.AdoptCandidate, error) {
	res, names, err := a.parse(body, env)
	if err != nil {
		return nil, err
	}
	taken := adoptedKeys(strings.Split(body, "\n"), names)
	var out []scheduled.AdoptCandidate
	for _, c := range res.Candidates {
		if !c.Rejected && !taken[c.Key] {
			out = append(out, scheduled.AdoptCandidate{Key: c.Key, Name: c.Name, Text: c.Raw})
		}
	}
	return out, nil
}

// MarkAdopted adds `- #<issue> — <name> <marker>` to the still-open section and leaves the
// candidate block as it is; a candidate with a marked line already gives the body back.
func (a adopter) MarkAdopted(body, key string, issue int, env scheduled.Env) (string, error) {
	res, names, err := a.parse(body, env)
	if err != nil {
		return "", err
	}
	c, ok := res.candidate(key)
	if !ok {
		return "", fmt.Errorf("no candidate with key %q", key)
	}
	lines := strings.Split(body, "\n")
	if adoptedKeys(lines, names)[key] {
		return body, nil
	}
	start, end, found := stillOpenSpan(lines, names)
	if !found {
		return "", errors.New("decision issue body has no still-open section")
	}
	at := start + 1
	for i := start + 1; i < end; i++ {
		if strings.TrimSpace(lines[i]) != "" {
			at = i + 1
		}
	}
	line := fmt.Sprintf("- #%d — %s %s", issue, c.Name, candidateMarker(key))
	return strings.Join(slices.Insert(lines, at, line), "\n"), nil
}

// MarkRejected ticks the checkbox of the candidate; a ticked box stays ticked.
func (a adopter) MarkRejected(body, key string, env scheduled.Env) (string, error) {
	res, _, err := a.parse(body, env)
	if err != nil {
		return "", err
	}
	if _, ok := res.candidate(key); !ok {
		return "", fmt.Errorf("no candidate with key %q", key)
	}
	return res.WithCheckboxes(map[string]bool{key: true}), nil
}

// carryAdopted is merged with the candidate marker of every adopted line of the still-open section
// of live put back on the line of the same issue number in the still-open section of merged. A new
// scan rewrites the body and keeps an open issue under still open, but not the hidden marker; without
// it the candidate would be open for adopt again. An issue the scan no longer lists (closed) loses
// its marker, and an unreadable still-open heading leaves merged as it is: the executor of adopt
// then finds the issue by its own marker and does not adopt it twice.
func carryAdopted(live, merged string, h headings) string {
	names, err := h.Variants("scan_still_open")
	if err != nil {
		return merged
	}
	marks := adoptedLines(strings.Split(live, "\n"), names)
	lines := strings.Split(merged, "\n")
	start, end, ok := stillOpenSpan(lines, names)
	if !ok || len(marks) == 0 {
		return merged
	}
	for i := start + 1; i < end; i++ {
		m := stillOpenRE.FindStringSubmatch(lines[i])
		if m == nil || candidateMarkerRE.MatchString(lines[i]) || marks[m[1]] == "" {
			continue
		}
		lines[i] = strings.TrimRight(lines[i], " \t\r") + " " + marks[m[1]]
	}
	return strings.Join(lines, "\n")
}

// adoptedLines maps the issue number of every still-open line of lines that carries a candidate
// marker to that marker.
func adoptedLines(lines, names []string) map[string]string {
	out := map[string]string{}
	start, end, ok := stillOpenSpan(lines, names)
	if !ok {
		return out
	}
	for _, l := range lines[start+1 : end] {
		if m, k := stillOpenRE.FindStringSubmatch(l), candidateMarkerRE.FindString(l); m != nil && k != "" {
			out[m[1]] = k
		}
	}
	return out
}
