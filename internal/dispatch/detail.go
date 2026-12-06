package dispatch

import (
	"strings"
	"unicode/utf8"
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
