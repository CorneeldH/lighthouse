package dispatch

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	roborevreview "github.com/CorneeldH/lighthouse/internal/roborev"
)

var (
	// reviewHeading is the heading of a roborev comment, same pattern as the heading regex in internal/roborev/classify.go; keep the two in step.
	reviewHeading = regexp.MustCompile("(?m)^## roborev: (.+?) \\(`([^`]+)`\\)\\s*$")
	// processedMarker is the marker a processed review leaves behind.
	processedMarker = regexp.MustCompile(`<!-- roborev-verwerkt: ([^ >]*) -->`)
	hexSHA          = regexp.MustCompile(`^[0-9a-f]{7,}$`)
)

// MergeCandidate reports whether pr is open, not a draft, mergeable and green: a PR the tick may
// merge, so the one whose widening of [decisions] it measures.
func MergeCandidate(pr forge.PR) bool {
	return pr.State == "OPEN" && !pr.Draft && pr.Mergeable == "MERGEABLE" && pr.Checks == "SUCCESS"
}

// sameSHA reports whether a and b are hex SHAs of at least 7 characters and one is a prefix of
// the other.
func sameSHA(a, b string) bool {
	if !hexSHA.MatchString(a) || !hexSHA.MatchString(b) {
		return false
	}
	return strings.HasPrefix(a, b) || strings.HasPrefix(b, a)
}

// isRoborevBot reports whether login is the account that posts roborev reviews.
func isRoborevBot(login string) bool {
	return login == "github-actions[bot]" || login == "github-actions"
}

// roborevState reads the comments of a PR: "" without a review that asks for fixes,
// forge.RoborevProcessed when a trusted author left a marker for the review's SHA, else
// forge.RoborevOpen. Only the last review comment counts. The role of an author is asked only
// for a comment with a marker that matches the review.
func roborevState(ctx context.Context, comments []protocol.Comment, trust *Trust) (string, error) {
	var review *protocol.Comment
	for i := range comments {
		if isRoborevBot(comments[i].Author) && strings.Contains(comments[i].Body, "roborev-pr-comment") {
			review = &comments[i]
		}
	}
	if review == nil {
		return "", nil
	}
	m := reviewHeading.FindStringSubmatch(review.Body)
	if m == nil || (m[1] != "Review Complete" && m[1] != "Combined Review") ||
		!strings.Contains(review.Body, "Changes require fixes") {
		return "", nil
	}
	sha := m[2]
	for _, cm := range comments {
		for _, mk := range processedMarker.FindAllStringSubmatch(cm.Body, -1) {
			if !sameSHA(mk[1], sha) {
				continue
			}
			ok, err := trust.Trusted(ctx, cm.Author)
			if err != nil {
				return "", err
			}
			if ok {
				return forge.RoborevProcessed, nil
			}
			break
		}
	}
	return forge.RoborevOpen, nil
}

// roborevRounds reads the review rounds of the roborev bot from comments, oldest first: every
// bot comment with roborev-pr-comment that roborev.Classify parses to done is one round, and a
// review of the same SHA is the same round (the first one stays). A comment that Classify does
// not recognise as a review makes readable false; the rounds that did parse stay in the result.
func roborevRounds(comments []protocol.Comment) (rounds []forge.RoborevRound, readable bool) {
	readable = true
	for _, cm := range comments {
		if !isRoborevBot(cm.Author) || !strings.Contains(cm.Body, "roborev-pr-comment") {
			continue
		}
		c := roborevreview.Classify(cm.Body)
		if c.Verdict != "done" {
			readable = false
			continue
		}
		if slices.ContainsFunc(rounds, func(r forge.RoborevRound) bool { return r.SHA == c.Sha || sameSHA(r.SHA, c.Sha) }) {
			continue
		}
		round := forge.RoborevRound{SHA: c.Sha}
		for _, f := range c.Findings {
			rf := forge.RoborevFinding{Severity: f.Severity, Text: f.Text}
			if f.Path != nil {
				rf.Path = *f.Path
			}
			round.Findings = append(round.Findings, rf)
		}
		rounds = append(rounds, round)
	}
	return rounds, readable
}

// repeatedFindings is the text of the files that had a finding in more than one round: one line
// per file, "<path> (<n> rounds): <severity> — <text>", with the first finding of the last round
// that had one in that file, files in order of first appearance. A finding without a path never
// counts. The lines are joined by newlines and capped at detailRoborevRunes; files that do not
// fit end in "… and <k> more". unreadable is true for a round that has no SHA.
func repeatedFindings(rounds []forge.RoborevRound, language string) (lines string, unreadable bool) {
	type seen struct {
		path    string
		rounds  int
		finding forge.RoborevFinding
	}
	var files []*seen
	for _, r := range rounds {
		if r.SHA == "" {
			unreadable = true
		}
		inRound := map[string]bool{}
		for _, f := range r.Findings {
			if f.Path == "" || inRound[f.Path] {
				continue
			}
			inRound[f.Path] = true
			i := slices.IndexFunc(files, func(s *seen) bool { return s.path == f.Path })
			if i < 0 {
				files = append(files, &seen{path: f.Path})
				i = len(files) - 1
			}
			files[i].rounds++
			files[i].finding = f
		}
	}
	var out []string
	for _, s := range files {
		if s.rounds > 1 {
			out = append(out, oneLine(fmt.Sprintf("%s (%d %s): %s — %s", s.path, s.rounds,
				protocol.Heading("detail_roborev_rounds", language), s.finding.Severity, s.finding.Text), detailFieldRunes))
		}
	}
	more := func(k int) string {
		return "… " + fmt.Sprintf(protocol.Heading("detail_roborev_more", language), k)
	}
	kept, size := 0, 0
	for i, l := range out {
		n := utf8.RuneCountInString(l)
		if i > 0 {
			n++ // the newline
		}
		reserve := 0
		if i < len(out)-1 {
			reserve = 1 + utf8.RuneCountInString(more(len(out)-i-1))
		}
		if size+n+reserve > detailRoborevRunes {
			break
		}
		size += n
		kept++
	}
	if kept == 0 && len(out) > 0 {
		kept = 1 // the field cap of oneLine keeps a single line within detailRoborevRunes
	}
	lines = strings.Join(out[:kept], "\n")
	if kept < len(out) {
		lines += "\n" + more(len(out)-kept)
	}
	return lines, unreadable
}
