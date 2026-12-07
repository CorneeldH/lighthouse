package codelang

import (
	"regexp"
	"strings"
)

var (
	fenceRE          = regexp.MustCompile("^[" + pySpace + "]*(```|~~~)")
	headingRE        = regexp.MustCompile(`^#{1,6}[ \t]`)
	listItemRE       = regexp.MustCompile(`^[` + pySpace + `]*(?:[-*+]|\p{Nd}+[.)])[ \t]+(.*)`)
	tableSeparatorRE = regexp.MustCompile(`^[` + pySpace + `|:\-]+$`)
	frontKeyRE       = regexp.MustCompile(`^([\p{L}\p{N}_-]+):[ \t]*(.*)$`)
	htmlCommentRE    = regexp.MustCompile(`(?s)<!--.*?-->`)
	urlInAnglesRE    = regexp.MustCompile(`<https?://[^>]*>`)
	imageRE          = regexp.MustCompile(`!\[([^\]]*)\]\([^)]*\)`)
	linkRE           = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
	htmlTagRE        = regexp.MustCompile(`</?[A-Za-z][^>]*>`)
	folded           = map[string]bool{"": true, ">": true, "|": true, ">-": true, "|-": true}
)

// proseUnit makes a unit of numbered lines, or none when nothing is left; marked lines do not
// count.
func proseUnit(lines []numbered) (Unit, bool) {
	var kept []numbered
	var texts []string
	for _, l := range lines {
		if !strings.Contains(l.text, marker) {
			kept = append(kept, l)
			texts = append(texts, trimSpace(l.text))
		}
	}
	text := strings.Join(texts, " ")
	text = htmlCommentRE.ReplaceAllString(text, " ")
	text = urlInAnglesRE.ReplaceAllString(text, " ")
	text = imageRE.ReplaceAllString(text, "${1}")
	text = linkRE.ReplaceAllString(text, "${1}")
	text = trimSpace(htmlTagRE.ReplaceAllString(text, " "))
	if len(kept) == 0 || text == "" {
		return Unit{}, false
	}
	return Unit{Line: kept[0].line, Kind: "prose", Text: text, Body: text}, true
}

// frontmatterUnits returns the units of the frontmatter and the index of the first body line.
func frontmatterUnits(lines []string) ([][]numbered, int) {
	if len(lines) == 0 || trimSpace(lines[0]) != "---" {
		return nil, 0
	}
	var units [][]numbered
	for index := 1; index < len(lines); index++ {
		line, number := lines[index], index+1
		if trimSpace(line) == "---" {
			return units, index + 1
		}
		if trimSpace(line) == "" {
			continue
		}
		key := frontKeyRE.FindStringSubmatch(line)
		trimmedLeft := strings.TrimLeftFunc(line, isPySpace)
		switch {
		case (line[0] == ' ' || line[0] == '\t') && len(units) > 0:
			units[len(units)-1] = append(units[len(units)-1], numbered{number, line})
		case key != nil:
			raw := trimSpace(key[2])
			if folded[raw] {
				units = append(units, []numbered{{number, ""}})
			} else {
				units = append(units, []numbered{{number, strings.Trim(raw, "\"'")}})
			}
		case strings.HasPrefix(trimmedLeft, "- "):
			units = append(units, []numbered{{number, strings.Trim(trimSpace(trimmedLeft[2:]), "\"'")}})
		case len(units) > 0:
			units[len(units)-1] = append(units[len(units)-1], numbered{number, line})
		}
	}
	return units, len(lines) // never closed: all of it was frontmatter
}

// markdownScanner is the state of scanMarkdown between lines.
type markdownScanner struct {
	units         [][]numbered
	paragraph     []numbered
	fence         string
	inList        bool
	inCode        bool
	previousBlank bool
}

// scanMarkdown returns the units of the prose of Markdown source. It is a line scanner, not
// a parser. Code (fenced or indented blocks, inline code), link targets, URLs and HTML are not
// language. Frontmatter values, headings, list items, table cells and paragraphs are the units.
func scanMarkdown(source string) []Unit {
	lines := splitLines(source)
	units, start := frontmatterUnits(lines)
	s := &markdownScanner{units: units, previousBlank: true}
	for index := start; index < len(lines); index++ {
		s.line(lines[index], index+1)
	}
	s.flush()
	var found []Unit
	for _, u := range s.units {
		if unit, ok := proseUnit(u); ok {
			found = append(found, unit)
		}
	}
	return found
}

// flush ends the paragraph.
func (s *markdownScanner) flush() {
	if len(s.paragraph) > 0 {
		s.units = append(s.units, s.paragraph)
	}
	s.paragraph = nil
}

// line reads one line of the body.
func (s *markdownScanner) line(line string, number int) {
	blank := trimSpace(line) == ""
	if s.inCodeBlock(line, blank) {
		return
	}
	if opening := fenceRE.FindStringSubmatch(line); opening != nil {
		s.flush()
		s.fence = opening[1]
		return
	}
	if blank {
		s.flush()
		s.previousBlank = true
		return
	}
	if s.previousBlank && !s.inList && (strings.HasPrefix(line, "    ") || line[0] == '\t') {
		s.inCode = true
		return
	}
	s.previousBlank = false
	s.prose(line, number)
}

// inCodeBlock reports whether line belongs to a fenced or an indented code block, and ends
// the block it closes.
func (s *markdownScanner) inCodeBlock(line string, blank bool) bool {
	if s.fence != "" {
		if strings.HasPrefix(trimSpace(line), s.fence) {
			s.fence = ""
		}
		return true
	}
	if s.inCode {
		if blank || line[0] == ' ' || line[0] == '\t' {
			return true
		}
		s.inCode = false
	}
	return false
}

// prose reads a line that is no code and not blank: a heading, a list item, a table row or
// a paragraph line.
func (s *markdownScanner) prose(line string, number int) {
	item := listItemRE.FindStringSubmatch(line)
	switch {
	case headingRE.MatchString(line):
		s.flush()
		s.units = append(s.units, []numbered{{number, strings.TrimLeft(line, "#")}})
		s.inList = false
	case item != nil:
		s.flush()
		s.paragraph = []numbered{{number, item[1]}}
		s.inList = true
	case strings.HasPrefix(strings.TrimLeftFunc(line, isPySpace), "|"):
		s.flush()
		s.tableRow(line, number)
	default:
		if (line[0] != ' ' && line[0] != '\t') || !s.inList {
			s.inList = false
		}
		s.paragraph = append(s.paragraph, numbered{number, line})
	}
}

// tableRow makes a unit of every cell of a table row that is not the separator.
func (s *markdownScanner) tableRow(line string, number int) {
	if tableSeparatorRE.MatchString(line) {
		return
	}
	for _, cell := range strings.Split(strings.Trim(trimSpace(line), "|"), "|") {
		if trimSpace(cell) != "" {
			s.units = append(s.units, []numbered{{number, cell}})
		}
	}
}
