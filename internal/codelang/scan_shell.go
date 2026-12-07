package codelang

import (
	"regexp"
	"strings"
)

const pyNotSpaceClass = `[^` + pySpace + `]`

var (
	heredocRE         = regexp.MustCompile(`^<<(-?)[ \t]*(?:'([^']*)'|"([^"]*)"|(` + ident + `))`)
	shellFunctionRE   = regexp.MustCompile(`(?m)^[ \t]*function[ \t]+(` + ident + `)`)
	shellParensRE     = regexp.MustCompile(`(?m)^[ \t]*(` + ident + `)[ \t]*\([ \t]*\)`)
	shellAssignRE     = regexp.MustCompile(`(?m)(?:^|[;&|(])[ \t]*(` + ident + `)\+?=`)
	shellDeclareRE    = regexp.MustCompile(`(?m)^[ \t]*(?:local|export|readonly|declare|typeset)`)
	shellDeclaredRE   = regexp.MustCompile(`^[ \t]+(?:(-` + pyNotSpaceClass + `+)|(` + ident + `))(?:=` + pyNotSpaceClass + `*)?`)
	shellDeclaredName = 2
)

// heredocState is a heredoc whose body is being read, or waiting for its line. A delimiter
// that is empty (<<”) never closes, like the None the Python original compares with.
type heredocState struct {
	delimiter string
	never     bool
	dashed    bool
}

// shellScanner is the state of scanShellText between lines: the open quote, the heredoc
// whose body is being read, and the heredocs that wait for their line.
type shellScanner struct {
	codeLines   []string
	blocks      [][]numbered
	lastComment int
	quote       rune
	heredoc     *heredocState
	pending     []heredocState
}

// scanShellText returns the code lines with strings, comments and heredoc bodies blanked, and
// the comment blocks.
func scanShellText(source string) ([]string, [][]numbered) {
	s := &shellScanner{lastComment: -1}
	for n, rawLine := range splitLines(source) {
		number := n + 1
		if s.heredoc != nil {
			s.heredocLine(rawLine)
			continue
		}
		s.codeLine(rawLine, number)
	}
	return s.codeLines, s.blocks
}

// heredocLine reads one line of a heredoc body: it is blanked, and its delimiter ends the
// heredoc and starts the next one that waits.
func (s *shellScanner) heredocLine(rawLine string) {
	body := strings.TrimSuffix(rawLine, "\r")
	if s.heredoc.dashed {
		body = strings.TrimLeft(body, "\t")
	}
	if !s.heredoc.never && body == s.heredoc.delimiter {
		s.heredoc = nil
		if len(s.pending) > 0 {
			s.nextHeredoc()
		}
	}
	s.codeLines = append(s.codeLines, "")
}

// nextHeredoc makes the first waiting heredoc the one whose body is read.
func (s *shellScanner) nextHeredoc() {
	next := s.pending[0]
	s.pending = s.pending[1:]
	s.heredoc = &next
}

// codeLine reads one line of code; a heredoc opened on it starts on the next line, unless a
// quote is still open.
func (s *shellScanner) codeLine(rawLine string, number int) {
	line := []rune(rawLine)
	var out []rune
	for i := 0; i < len(line); i++ {
		out, i = s.codeRune(line, i, rawLine, number, out)
	}
	s.codeLines = append(s.codeLines, string(out))
	if len(s.pending) > 0 && s.quote == 0 {
		s.nextHeredoc()
	}
}

// codeRune reads the rune at index i of line and returns out with what it keeps, and the
// index of the last rune it consumed.
func (s *shellScanner) codeRune(line []rune, i int, rawLine string, number int, out []rune) ([]rune, int) {
	char := line[i]
	switch {
	case s.quote != 0:
		if char == '\\' && s.quote == '"' {
			i++
		} else if char == s.quote {
			s.quote = 0
			out = append(out, char)
		}
	case char == '\\':
		i++
	case char == '\'' || char == '"':
		s.quote = char
		out = append(out, char)
	case char == '#' && (i == 0 || strings.ContainsRune(" \t;&|(", line[i-1])):
		if number != 1 || !strings.HasPrefix(rawLine, "#!") {
			s.comment(number, trimSpace(string(line[i+1:])))
		}
		i = len(line)
	case char == '<' && i+1 < len(line) && line[i+1] == '<' && !strings.Contains(string(line[:i]), "(("):
		i += s.heredocStart(string(line[i:]))
		out = append(out, char)
	default:
		out = append(out, char)
	}
	return out, i
}

// comment adds a comment to the block of the line before, or starts a block.
func (s *shellScanner) comment(number int, text string) {
	if s.lastComment == number-1 && len(s.blocks) > 0 {
		s.blocks[len(s.blocks)-1] = append(s.blocks[len(s.blocks)-1], numbered{number, text})
	} else {
		s.blocks = append(s.blocks, []numbered{{number, text}})
	}
	s.lastComment = number
}

// heredocStart queues the heredoc that rest, from its "<<", opens, and returns the number of
// runes after the first "<" that it consumed; 0 when rest opens no heredoc.
func (s *shellScanner) heredocStart(rest string) int {
	match := heredocRE.FindStringSubmatch(rest)
	if match == nil || strings.HasPrefix(rest, "<<<") {
		return 0
	}
	state := heredocState{dashed: match[1] != ""}
	switch {
	case match[2] != "":
		state.delimiter = match[2]
	case match[3] != "":
		state.delimiter = match[3]
	case match[4] != "":
		state.delimiter = match[4]
	default:
		state.never = true
	}
	s.pending = append(s.pending, state)
	return len([]rune(match[0])) - 1
}

// scanShell returns the units of comments and names in shell source. It is a heuristic
// reader, not a parser: it skips quoted strings and heredoc bodies and looks for function
// names and assigned variables.
func scanShell(source string) []Unit {
	codeLines, blocks := scanShellText(source)
	code := strings.Join(codeLines, "\n")
	var names []numbered
	for _, re := range []*regexp.Regexp{shellFunctionRE, shellParensRE, shellAssignRE} {
		for _, m := range re.FindAllStringSubmatchIndex(code, -1) {
			names = append(names, numbered{lineOf(code, m[2]), code[m[2]:m[3]]})
		}
	}
	for _, d := range shellDeclareRE.FindAllStringIndex(code, -1) {
		position := d[1]
		// The \b after the keyword needs no check: shellDeclaredRE starts with a blank, which no
		// word rune is.
		for {
			m := shellDeclaredRE.FindStringSubmatchIndex(code[position:])
			if m == nil {
				break
			}
			if m[2*shellDeclaredName] >= 0 {
				// A name counts only when a blank, "=", a newline or the end follows it.
				if r, ok := runeAt(code, position+m[2*shellDeclaredName+1]); ok && !strings.ContainsRune(" \t=\n", r) {
					break
				}
				names = append(names, numbered{
					lineOf(code, position+m[2*shellDeclaredName]),
					code[position+m[2*shellDeclaredName] : position+m[2*shellDeclaredName+1]],
				})
			}
			position += m[1]
		}
	}
	return append(commentUnits(blocks), nameUnits(names, source)...)
}
