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
)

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
