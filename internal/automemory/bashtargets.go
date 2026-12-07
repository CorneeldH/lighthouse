package automemory

import (
	"path"
	"regexp"
	"strings"
)

type tokenKind int

const (
	tokWord tokenKind = iota
	tokSep
	tokRedirect
)

type token struct {
	kind tokenKind
	text string
}

var assignRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`)

// tokenizer is the state of one tokenize call: a method per character class
// advances i over the rune that class consumes.
type tokenizer struct {
	rs     []rune
	i      int
	toks   []token
	buf    strings.Builder
	have   bool // buf holds a word, possibly empty because of quotes
	quoted bool // part of the current word was quoted
}

// tokenize splits a shell command into words, separators and redirect
// operators. Quotes are removed; their content stays one word.
func tokenize(s string) []token {
	t := &tokenizer{rs: []rune(s)}
	for ; t.i < len(t.rs); t.i++ {
		t.step(t.rs[t.i])
	}
	t.flush()
	return t.toks
}

// step handles the rune c at t.i according to its class.
func (t *tokenizer) step(c rune) {
	switch c {
	case '\'', '"':
		t.quote(c)
	case ' ', '\t', '\r':
		t.flush()
	case '\n', ';', '|':
		t.separator(c)
	case '&':
		t.ampersand()
	case '>':
		t.redirect()
	default:
		t.have = true
		t.buf.WriteRune(c)
	}
}

// next reports whether the rune after t.i is r.
func (t *tokenizer) next(r rune) bool {
	return t.i+1 < len(t.rs) && t.rs[t.i+1] == r
}

func (t *tokenizer) flush() {
	if t.have {
		t.toks = append(t.toks, token{tokWord, t.buf.String()})
	}
	t.buf.Reset()
	t.have, t.quoted = false, false
}

// quote copies a quoted run into the current word; t.i ends on the closing
// quote, or past the end when it is missing.
func (t *tokenizer) quote(q rune) {
	t.have, t.quoted = true, true
	j := t.i + 1
	for j < len(t.rs) && t.rs[j] != q {
		t.buf.WriteRune(t.rs[j])
		j++
	}
	t.i = j
}

// separator ends the word with a newline, semicolon or pipe; "||" is one
// separator.
func (t *tokenizer) separator(c rune) {
	t.flush()
	if c == '|' && t.next('|') {
		t.i++
	}
	t.toks = append(t.toks, token{tokSep, string(c)})
}

// ampersand reads "&>" and "&>>" at the start of a word as redirects, and
// any other "&" or "&&" as a separator.
func (t *tokenizer) ampersand() {
	if !t.have && t.next('>') {
		op := "&>"
		t.i++
		if t.next('>') {
			op = "&>>"
			t.i++
		}
		t.toks = append(t.toks, token{tokRedirect, op})
		return
	}
	t.flush()
	if t.next('&') {
		t.i++
	}
	t.toks = append(t.toks, token{tokSep, "&"})
}

// redirect reads ">", ">>", "2>" and "2>>"; a "&" right after the operator
// starts the next word as a descriptor.
func (t *tokenizer) redirect() {
	op := ">"
	if t.have && !t.quoted && t.buf.String() == "2" {
		op = "2>"
		t.buf.Reset()
		t.have = false
	} else {
		t.flush()
	}
	if t.next('>') {
		op += ">"
		t.i++
	}
	t.toks = append(t.toks, token{tokRedirect, op})
	// "&1" after an operator is a descriptor, not a background marker.
	if t.next('&') {
		t.i++
		t.buf.WriteRune('&')
		t.have = true
	}
}

// WriteTargets returns the words of command that it writes to: redirect
// targets and the file arguments of tee, cp, mv, ln, install, rm, touch,
// mkdir and sed -i. The words have their quotes removed and are not
// normalized (no ~ or $HOME expansion).
func WriteTargets(command string) []string {
	var targets []string
	var args []string // words of the current segment, redirects removed
	redirect := false
	endSegment := func() {
		targets = append(targets, commandTargets(args)...)
		args = nil
		redirect = false
	}
	for _, t := range tokenize(command) {
		switch t.kind {
		case tokSep:
			endSegment()
		case tokRedirect:
			redirect = true
		case tokWord:
			if redirect {
				redirect = false
				if t.text != "/dev/null" && !strings.HasPrefix(t.text, "&") {
					targets = append(targets, t.text)
				}
				continue
			}
			args = append(args, t.text)
		}
	}
	endSegment()
	return targets
}

// commandTargets returns the file targets of one segment's words.
func commandTargets(words []string) []string {
	i := 0
	for i < len(words) {
		w := words[i]
		if assignRe.MatchString(w) || w == "sudo" || w == "command" {
			i++
			continue
		}
		break
	}
	if i >= len(words) {
		return nil
	}
	name := path.Base(words[i])
	rest := words[i+1:]
	switch name {
	case "tee", "rm", "touch", "mkdir":
		return nonOptions(rest)
	case "mv":
		// mv deletes its sources, so every argument is a write target.
		return nonOptions(rest)
	case "cp", "ln", "install":
		files := nonOptions(rest)
		if len(files) == 0 {
			return nil
		}
		return files[len(files)-1:]
	case "sed":
		inPlace := false
		for _, a := range rest {
			if strings.HasPrefix(a, "-i") {
				inPlace = true
			}
		}
		if !inPlace {
			return nil
		}
		files := nonOptions(rest)
		if len(files) < 2 {
			return nil
		}
		return files[1:]
	}
	return nil
}

func nonOptions(words []string) []string {
	var out []string
	for _, w := range words {
		if !strings.HasPrefix(w, "-") {
			out = append(out, w)
		}
	}
	return out
}
