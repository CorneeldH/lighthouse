package reflect

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
)

// skipPatterns are lines that are no user prompt: system text, tool results, command expansions.
// Derived from should_include_message in scripts/lib/reflect_utils.py of
// BayramAnnakov/claude-reflect (MIT, (c) Bayram Annakov), commit
// 69056446e7d4fc877078cb2eb2dbac2d5e1c8845, via scripts/reflect_skills_run.py in personal_ai_agent.
var skipPatterns = regexp.MustCompile(`^<|^\[|^\{|tool_result|tool_use_id|<command-|<task-notification>|<system-reminder>|` +
	`This session is being continued|^Analysis:|^\*\*`)

// extractPrompts returns the user prompts of the session file, filtered and cut to maxPrompt
// runes. A line that cannot be read, is not valid JSON or is larger than maxLine bytes is
// skipped, never fatal: a session is read while it is written, and a cut line must not cost the
// prompts before it.
func extractPrompts(path string, maxPrompt, maxLine int) []string {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer func() { _ = f.Close() }()
	var out []string
	r := bufio.NewReader(f)
	for {
		line, rerr := r.ReadBytes('\n')
		if len(line) <= maxLine && len(bytes.TrimSpace(line)) > 0 {
			for _, text := range userTexts(line) {
				if strings.TrimSpace(text) == "" || skipPatterns.MatchString(text) {
					continue
				}
				if rs := []rune(text); len(rs) > maxPrompt {
					text = string(rs[:maxPrompt])
				}
				out = append(out, text)
			}
		}
		if rerr != nil {
			if !errors.Is(rerr, io.EOF) {
				return out // what is read stays
			}
			return out
		}
	}
}

// userTexts are the text blocks of one line when it is a user line that is not meta.
func userTexts(line []byte) []string {
	var e struct {
		Type    string `json:"type"`
		IsMeta  bool   `json:"isMeta"`
		Message struct {
			Content json.RawMessage `json:"content"`
		} `json:"message"`
	}
	if json.Unmarshal(line, &e) != nil || e.Type != "user" || e.IsMeta {
		return nil
	}
	var s string
	if json.Unmarshal(e.Message.Content, &s) == nil {
		return []string{s}
	}
	var blocks []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(e.Message.Content, &blocks) != nil {
		return nil
	}
	var out []string
	for _, b := range blocks {
		if b.Type == "text" {
			out = append(out, b.Text)
		}
	}
	return out
}

// corpusSession is the prompts of one session, with its date (of its last write) and short id.
type corpusSession struct {
	Date    string
	ID      string
	Prompts []string
}

func (s corpusSession) render() string {
	var b strings.Builder
	fmt.Fprintf(&b, "### %s · sessie %s\n", s.Date, s.ID)
	for _, p := range s.Prompts {
		fmt.Fprintf(&b, "- %s\n", oneLine(p))
	}
	b.WriteString("\n")
	return b.String()
}

func oneLine(s string) string { return strings.ReplaceAll(strings.ReplaceAll(s, "\r", " "), "\n", " ") }

const (
	repeatedTitle    = "### Herhaalde prompts\n"
	repeatedMinCount = 2
	dateLayout       = time.DateOnly
)

// corpusInput is what buildCorpus renders: the sessions newest first, the findings in budget
// order and the counters the skill needs to judge them.
type corpusInput struct {
	Inter, Ctrl      []corpusSession
	Findings         []Finding
	Dropped, Skipped int
	MinTrajectories  int
	From, To         time.Time
	OpenIssue        *corpusIssue
	LastClosedIssue  *corpusIssue
}

// corpusIssue is a live reflect issue as the corpus shows it: its number and its body, with the
// ticks and the `→ #<nr>` lines of its lessons. The corpus has null for one that does not exist.
type corpusIssue struct {
	Number int    `json:"number"`
	Body   string `json:"body"`
}

// corpusFile is the JSON of the corpus file; prompts holds the Markdown of each session kind.
type corpusFile struct {
	Prompts         map[string]string `json:"prompts"`
	Findings        []Finding         `json:"findings"`
	Dropped         int               `json:"findings_dropped"`
	Skipped         int               `json:"findings_skipped"`
	MinTrajectories int               `json:"min_trajectories"`
	Window          map[string]string `json:"window"`
	OpenIssue       *corpusIssue      `json:"open_issue"`
	LastClosedIssue *corpusIssue      `json:"last_closed_issue"`
}

// size is the bytes of the body; 0 for an issue that does not exist.
func (c *corpusIssue) size() int {
	if c == nil {
		return 0
	}
	return len(c.Body)
}

// buildCorpus renders the corpus JSON: the prompts of two kinds, interactive and controller, each
// session under its kind, and the findings. In controller a prompt that occurs more than once (the
// fixed commands the controller repeats) is listed once with its count, so the repetition does
// not take the budget of the rest. The budget maxBytes of the prompts is split half and half;
// what one kind does not use goes to the other. Inside a kind the newest sessions fill first; a
// session that no longer fits is skipped, a smaller and older one may still fit. A kind is
// written oldest first. The bodies of the live reflect issues are never cut: they come out of the
// budget of the prompts.
func buildCorpus(in corpusInput, maxBytes int) ([]byte, error) {
	interactive, controller := renderPrompts(in.Inter, in.Ctrl, maxBytes-in.OpenIssue.size()-in.LastClosedIssue.size())
	findings := in.Findings
	if findings == nil {
		findings = []Finding{}
	}
	return json.MarshalIndent(corpusFile{
		Prompts:         map[string]string{"interactive": interactive, "controller": controller},
		Findings:        findings,
		Dropped:         in.Dropped,
		Skipped:         in.Skipped,
		MinTrajectories: in.MinTrajectories,
		Window:          map[string]string{"from": in.From.Format(dateLayout), "to": in.To.Format(dateLayout)},
		OpenIssue:       in.OpenIssue,
		LastClosedIssue: in.LastClosedIssue,
	}, "", "  ")
}

func renderPrompts(inter, ctrl []corpusSession, maxBytes int) (interactive, controller string) {
	repeated, ctrl := mergeRepeated(ctrl)
	budget := max(maxBytes, 0)
	iAll, cAll := size(inter), size(ctrl)+len(repeated)
	half := budget / 2
	bI, bC := half, budget-half
	switch {
	case iAll <= half:
		bI, bC = iAll, budget-iAll
	case cAll <= half:
		bC, bI = cAll, budget-cAll
	}
	rest := bC
	if repeated != "" && len(repeated) <= rest {
		rest -= len(repeated)
	} else {
		repeated = ""
	}
	return fill(inter, bI), repeated + fill(ctrl, rest)
}

func size(ss []corpusSession) int {
	n := 0
	for _, s := range ss {
		n += len(s.render())
	}
	return n
}

// fill takes sessions newest first into budget bytes and returns them oldest first.
func fill(ss []corpusSession, budget int) string {
	var picked []string
	for _, s := range ss {
		r := s.render()
		if len(r) > budget {
			continue
		}
		budget -= len(r)
		picked = append(picked, r)
	}
	slices.Reverse(picked)
	return strings.Join(picked, "")
}

// mergeRepeated takes the prompts that occur at least twice over all of ss out of their sessions
// and returns them as one block of `- <prompt> ×<n>` lines, most frequent first; sessions left
// with no prompt drop out.
func mergeRepeated(ss []corpusSession) (block string, rest []corpusSession) {
	count := map[string]int{}
	for _, s := range ss {
		for _, p := range s.Prompts {
			count[oneLine(p)]++
		}
	}
	var rep []string
	for p, n := range count {
		if n >= repeatedMinCount {
			rep = append(rep, p)
		}
	}
	for _, s := range ss {
		var keep []string
		for _, p := range s.Prompts {
			if count[oneLine(p)] < repeatedMinCount {
				keep = append(keep, p)
			}
		}
		if len(keep) > 0 {
			s.Prompts = keep
			rest = append(rest, s)
		}
	}
	if len(rep) == 0 {
		return "", rest
	}
	sort.Slice(rep, func(i, j int) bool {
		if count[rep[i]] != count[rep[j]] {
			return count[rep[i]] > count[rep[j]]
		}
		return rep[i] < rep[j]
	})
	var b strings.Builder
	b.WriteString(repeatedTitle)
	for _, p := range rep {
		fmt.Fprintf(&b, "- %s ×%d\n", p, count[p])
	}
	b.WriteString("\n")
	return b.String(), rest
}
