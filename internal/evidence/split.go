// Package evidence holds the allowlist of an Evidence
// row (the Command cell of `### Evidence #N`), the runner with its output cap and deadline, and
// `run` over a whole PR body. A PR body is untrusted text: what falls outside the allowlist never
// runs, and nothing runs through a shell.
package evidence

import (
	"strings"
	"unicode"
)

// punctuation are the characters shlex groups into operator tokens (punctuation_chars=True).
const punctuation = "();<>|&"

// shlexWhitespace is shlex's whitespace: not Python's str.isspace.
const shlexWhitespace = " \t\r\n"

// shlexError is a ValueError of shlex; its text is Python's, capital letter included.
type shlexError string

func (e shlexError) Error() string { return string(e) }

// The two errors of shlex.
const (
	errNoClosingQuote = shlexError("No closing quotation")
	errNoEscapedChar  = shlexError("No escaped character")
)

// pyIsSpace is Python's str.isspace for one character.
func pyIsSpace(r rune) bool { return unicode.IsSpace(r) || (r >= 0x1c && r <= 0x1f) }

// pyStrip is Python's str.strip() without arguments.
func pyStrip(s string) string { return strings.TrimFunc(s, pyIsSpace) }

// The lexer states of shlex; a quote or the escape character is a state of its own.
const (
	stateNone   = 0
	stateSpace  = ' '
	stateWord   = 'a'
	statePunct  = 'c'
	stateEscape = '\\'
)

// lexer is shlex.shlex(s, posix=True, punctuation_chars=True) with whitespace_split=True and
// commenters="". The state carries over from one token to the next, as in shlex.
type lexer struct {
	runes []rune
	pos   int
	state rune

	// The token being read; token resets them.
	tok     []rune
	quoted  bool
	escaped rune
}

// next is the next character, or false at the end of the input.
func (l *lexer) next() (rune, bool) {
	if l.pos >= len(l.runes) {
		return 0, false
	}
	l.pos++
	return l.runes[l.pos-1], true
}

func isQuote(r rune) bool { return r == '\'' || r == '"' }

func isPunct(r rune) bool { return strings.ContainsRune(punctuation, r) }

func isShlexSpace(r rune) bool { return strings.ContainsRune(shlexWhitespace, r) }

// token is shlex's read_token: (token, false) at the end of the input. A quoted empty word
// (`”`) is a token; an empty unquoted one is not.
func (l *lexer) token() (string, bool, error) {
	l.quoted = false
	l.escaped = stateSpace
	l.tok = nil
	for {
		c, ok := l.next()
		stop := false
		var err error
		switch l.state {
		case stateNone:
			l.tok = l.tok[:0]
			stop = true
		case stateSpace:
			stop = l.stepSpace(c, ok)
		case '\'', '"':
			err = l.stepQuote(c, ok)
		case stateEscape:
			err = l.stepEscape(c, ok)
		default: // stateWord, statePunct
			stop = l.stepWord(c, ok)
		}
		if err != nil {
			return "", false, err
		}
		if stop {
			break
		}
	}
	if !l.quoted && len(l.tok) == 0 {
		return "", false, nil
	}
	return string(l.tok), true, nil
}

// emit says whether the token read so far is one: not empty, or quoted.
func (l *lexer) emit() bool { return len(l.tok) > 0 || l.quoted }

// stepSpace handles one character in the space state; true ends the token.
func (l *lexer) stepSpace(c rune, ok bool) bool {
	switch {
	case !ok:
		l.state = stateNone
		return true
	case isShlexSpace(c):
		return l.emit()
	case c == '\\':
		l.escaped, l.state = stateWord, stateEscape
	case isPunct(c):
		l.tok, l.state = []rune{c}, statePunct
	case isQuote(c):
		l.state = c
	default:
		l.tok, l.state = []rune{c}, stateWord
	}
	return false
}

// stepQuote handles one character inside a quote.
func (l *lexer) stepQuote(c rune, ok bool) error {
	l.quoted = true
	switch {
	case !ok:
		return errNoClosingQuote
	case c == l.state:
		l.state = stateWord
	case c == '\\' && l.state == '"':
		l.escaped, l.state = l.state, stateEscape
	default:
		l.tok = append(l.tok, c)
	}
	return nil
}

// stepEscape handles the character after an escape character.
func (l *lexer) stepEscape(c rune, ok bool) error {
	if !ok {
		return errNoEscapedChar
	}
	// In posix shells, only the quote itself or the escape character may be escaped
	// within quotes.
	if isQuote(l.escaped) && c != '\\' && c != l.escaped {
		l.tok = append(l.tok, '\\')
	}
	l.tok = append(l.tok, c)
	l.state = l.escaped
	return nil
}

// stepWord handles one character in the word or punctuation state; true ends the token.
func (l *lexer) stepWord(c rune, ok bool) bool {
	switch {
	case !ok:
		l.state = stateNone
		return true
	case isShlexSpace(c):
		l.state = stateSpace
		return l.emit()
	case l.state == statePunct:
		return l.stepPunct(c)
	case isQuote(c):
		l.state = c
	case c == '\\':
		l.escaped, l.state = stateWord, stateEscape
	case !isPunct(c):
		l.tok = append(l.tok, c)
	default:
		l.pos--
		l.state = stateSpace
		return l.emit()
	}
	return false
}

// stepPunct handles one character in the punctuation state; true ends the token.
func (l *lexer) stepPunct(c rune) bool {
	if isPunct(c) {
		l.tok = append(l.tok, c)
		return false
	}
	l.pos-- // read again in the space state
	l.state = stateSpace
	return true
}

// splitPosix is list(shlex) over s, with the settings of lexer.
func splitPosix(s string) ([]string, error) {
	l := &lexer{runes: []rune(s), state: stateSpace}
	var out []string
	for {
		tok, ok, err := l.token()
		if err != nil {
			return nil, err
		}
		if !ok {
			return out, nil
		}
		out = append(out, tok)
	}
}

// onlyPunctuation is a non-empty token of operator characters only.
func onlyPunctuation(tok string) bool {
	return tok != "" && strings.Trim(tok, punctuation) == ""
}

// stripBackticks drops one pair of enclosing backticks after the surrounding whitespace.
func stripBackticks(cell string) string {
	s := pyStrip(cell)
	if len(s) >= 2 && strings.HasPrefix(s, "`") && strings.HasSuffix(s, "`") {
		s = s[1 : len(s)-1]
	}
	return s
}

// SplitCommand is the Command cell as argv, or ("", reason) is not; the reason says why it is
// not a bare argv.
func SplitCommand(cell string) ([]string, string) {
	s := strings.ReplaceAll(stripBackticks(cell), `\|`, "|")
	if strings.Contains(s, "$(") {
		return nil, "`$(` (command substitution) is not allowed"
	}
	if strings.Contains(s, "`") {
		return nil, "a backtick in the command is not allowed"
	}
	argv, err := splitPosix(s)
	if err != nil {
		return nil, "the command cannot be split (" + err.Error() + ")"
	}
	for _, tok := range argv {
		if onlyPunctuation(tok) {
			return nil, "shell operator `" + tok + "` is not allowed"
		}
	}
	if len(argv) == 0 {
		return nil, "empty command"
	}
	return argv, ""
}
