package dispatch

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/workplace"
)

const (
	// detailMaxRunes caps the last text a return shows.
	detailMaxRunes = 300
	// detailLineRunes is the width the last text is wrapped to, at word boundaries.
	detailLineRunes = 100
	// detailFieldRunes caps one field of a prompt or a detail: a merge error, a short text.
	detailFieldRunes = 160
	// detailRoborevRunes caps the roborev text of a detail.
	detailRoborevRunes = 600
	// detailTotalRunes caps a whole detail block.
	detailTotalRunes = 1500
)

// oneLine is s with whitespace collapsed to single spaces, cut at max runes with "…" after it
// when there was more.
func oneLine(s string, max int) string {
	flat := strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(flat) <= max {
		return flat
	}
	return strings.TrimRight(string([]rune(flat)[:max]), " ") + "…"
}

// lastTextDetail is the last text of a run as the code block of a return shows it: whitespace
// collapsed to single spaces, at most detailMaxRunes runes with "…" after it when there was more,
// and wrapped at word boundaries to lines of at most detailLineRunes runes. A longer word gets a
// line of its own.
func lastTextDetail(text string) string {
	words := strings.Fields(text)
	flat := strings.Join(words, " ")
	if utf8.RuneCountInString(flat) > detailMaxRunes {
		flat = strings.TrimRight(string([]rune(flat)[:detailMaxRunes]), " ") + "…"
		words = strings.Fields(flat)
	}
	var lines []string
	var line string
	for _, w := range words {
		switch {
		case line == "":
			line = w
		case utf8.RuneCountInString(line)+1+utf8.RuneCountInString(w) <= detailLineRunes:
			line += " " + w
		default:
			lines = append(lines, line)
			line = w
		}
	}
	if line != "" {
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

// Detail is the structured detail of a Returned: the parts decide measured, each already
// flattened and capped per field. RenderDetail makes the block of it.
type Detail struct {
	LastText   string `json:"last_text,omitempty"`
	LastTool   string `json:"last_tool,omitempty"`
	Permission string `json:"permission,omitempty"`
	Roborev    string `json:"roborev,omitempty"`
	// TextUnreadable: the transcript could not be read, so there is no last text.
	TextUnreadable bool `json:"text_unreadable,omitempty"`
	// Gone: the workspace of the run is gone, so neither transcript nor git can be read.
	Gone bool `json:"gone,omitempty"`
	// RoborevUnreadable: a review comment that Classify does not recognise.
	RoborevUnreadable bool `json:"roborev_unreadable,omitempty"`
}

// RenderDetail renders d as the block of a Returned: one labelled line per part in a fixed order
// (last text, last tool, git status, last commit, permission, roborev), labels from the headings
// in language. Without runReturn (a push row, or a return outside the run outcomes) only the
// roborev line can appear. With it, a nil or unmeasured git, or a Gone workspace, shows
// "not readable" for the git status and the last commit.
//
// The whole block, labels included, is at most detailTotalRunes runes: when it is longer the
// roborev text is shortened first (and dropped when nothing of it fits), then the last text,
// each cut on runes with "…" after it.
func RenderDetail(d Detail, git *workplace.GitStand, runReturn bool, language string) string {
	block := renderDetailUncapped(d, git, runReturn, language)
	for _, field := range []*string{&d.Roborev, &d.LastText} {
		for utf8.RuneCountInString(block) > detailTotalRunes && *field != "" {
			*field = cutRunes(*field, utf8.RuneCountInString(block)-detailTotalRunes)
			block = renderDetailUncapped(d, git, runReturn, language)
		}
	}
	return block
}

// cutRunes is s with at least over runes less, "…" included: cut on runes, trailing whitespace
// dropped, and "" when nothing of s would be left.
func cutRunes(s string, over int) string {
	r := []rune(s)
	n := len(r) - over - 1
	if n <= 0 {
		return ""
	}
	return strings.TrimRight(string(r[:n]), " \n") + "…"
}

// detailRunReturn adds the lines of a Returned's run: what the session did last, the git stand
// and a pending permission.
func detailRunReturn(d Detail, git *workplace.GitStand, add func(key, value string), h func(key string) string) {
	switch {
	case d.Gone || d.TextUnreadable:
		add("detail_last_text", h("detail_unreadable"))
		add("detail_last_tool", h("detail_unreadable"))
	default:
		if d.LastText != "" {
			add("detail_last_text", d.LastText)
		}
		if d.LastTool != "" {
			add("detail_last_tool", d.LastTool)
		}
	}
	if git == nil || !git.Measured || d.Gone {
		add("detail_git_status", h("detail_unreadable"))
		add("detail_last_commit", h("detail_unreadable"))
	} else {
		add("detail_git_status", gitStandText(*git, h))
		if commit := oneLine(git.LastCommit, detailFieldRunes); commit != "" {
			add("detail_last_commit", commit)
		} else {
			add("detail_last_commit", h("detail_unreadable"))
		}
	}
	if d.Permission != "" {
		add("detail_permission", d.Permission)
	}
}

// renderDetailUncapped is the block of RenderDetail before the total cap.
func renderDetailUncapped(d Detail, git *workplace.GitStand, runReturn bool, language string) string {
	h := func(key string) string { return protocol.Heading(key, language) }
	var lines []string
	add := func(key, value string) {
		for i, l := range strings.Split(value, "\n") {
			if i == 0 {
				l = h(key) + ": " + l
			} else {
				l = "  " + l
			}
			lines = append(lines, l)
		}
	}
	if runReturn {
		detailRunReturn(d, git, add, h)
	}
	switch {
	case d.RoborevUnreadable:
		add("detail_roborev", h("detail_roborev_unreadable"))
	case d.Roborev != "":
		add("detail_roborev", d.Roborev)
	}
	return strings.Join(lines, "\n")
}

// gitStandText is the counts of s as "3 modified, 1 new", or the clean word with nothing changed.
func gitStandText(s workplace.GitStand, h func(string) string) string {
	var parts []string
	for _, c := range []struct {
		n   int
		key string
	}{{s.Modified, "detail_git_modified"}, {s.Added, "detail_git_added"},
		{s.Deleted, "detail_git_deleted"}, {s.Untracked, "detail_git_untracked"}} {
		if c.n > 0 {
			parts = append(parts, strconv.Itoa(c.n)+" "+h(c.key))
		}
	}
	if len(parts) == 0 {
		return h("detail_git_clean")
	}
	return strings.Join(parts, ", ")
}
