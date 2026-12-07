package agentaudit

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// interpreters are programs a hook command runs its script with; a word naming one is
// never the script itself, even when /bin/bash exists.
var interpreters = map[string]bool{
	"sh": true, "bash": true, "zsh": true, "dash": true, "ksh": true, "env": true,
	"node": true, "deno": true, "bun": true, "python": true, "python3": true, "uv": true,
	"perl": true, "ruby": true,
}

// shells are the interpreters whose -c code is a command line; the code of any other
// interpreter (python -c, node -e) is opaque.
var shells = map[string]bool{"sh": true, "bash": true, "zsh": true, "dash": true, "ksh": true}

// assignment is a variable assignment before a command, such as FOO=1 in `FOO=1 ./x.sh`.
var assignment = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`)

var unquote = strings.NewReplacer(`"`, "", `'`, "")

// words splits a command line on whitespace outside quotes and drops the quotes, so
// `"$CLAUDE_PROJECT_DIR"/x.sh` stays one word. An unbalanced quote runs to the end. A run
// of ;, | and & outside quotes ends the word before it and is a word of its own, so
// `x.sh;` and `a&&./b.sh` split as the shell splits them. A redirection (`>`, `2>&1`,
// `&>>file`, `<in`) starts a word of its own, with its target glued to it when the
// command glues it: its & is no separator.
func words(command string) []string {
	var sp splitter
	runes := []rune(command)
	for i, r := range runes {
		prev, next := rune(0), rune(0)
		if i > 0 {
			prev = runes[i-1]
		}
		if i+1 < len(runes) {
			next = runes[i+1]
		}
		sp.step(r, prev, next)
	}
	sp.flush()
	return sp.out
}

// splitter is the state of words: the words so far, the word being built and what it holds.
type splitter struct {
	out     []string
	cur     strings.Builder
	quote   rune // the open quote, 0 outside quotes
	started bool
	inOp    bool // cur holds a run of ;, | and &
	inRedir bool // cur holds a redirection
}

func (s *splitter) flush() {
	if s.started {
		s.out = append(s.out, s.cur.String())
	}
	s.cur.Reset()
	s.started = false
	s.inOp = false
	s.inRedir = false
}

func (s *splitter) write(r rune) {
	s.cur.WriteRune(r)
	s.started = true
}

// step reads rune r, with its neighbours prev and next (0 at the ends).
func (s *splitter) step(r, prev, next rune) {
	switch {
	case s.quote != 0:
		s.inQuote(r)
	case r == '"' || r == '\'':
		s.openQuote(r)
	case r == ' ' || r == '\t' || r == '\n' || r == '\r':
		s.flush()
	case r == '>' || r == '<':
		s.redirect(r)
	case r == '&' && s.inRedir && (prev == '>' || prev == '<'):
		s.write(r) // >&2, 2>&1
	case r == '&' && next == '>':
		s.flush()
		s.write(r) // &>file, &>>file
		s.inRedir = true
	case r == ';' || r == '|' || r == '&':
		s.operator(r)
	default:
		if s.inOp {
			s.flush()
		}
		s.write(r)
	}
}

// inQuote reads r inside a quote: it closes the quote or is part of the word.
func (s *splitter) inQuote(r rune) {
	if r == s.quote {
		s.quote = 0
		return
	}
	s.cur.WriteRune(r)
}

func (s *splitter) openQuote(r rune) {
	if s.inOp {
		s.flush()
	}
	s.quote = r
	s.started = true
}

func (s *splitter) redirect(r rune) {
	if s.inOp || (!s.inRedir && !allDigits(s.cur.String())) {
		s.flush()
	}
	s.write(r)
	s.inRedir = true
}

func (s *splitter) operator(r rune) {
	if !s.inOp {
		s.flush()
	}
	s.write(r)
	s.inOp = true
}

// allDigits reports whether s is a file descriptor number, such as the 2 of 2>.
func allDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// redirect matches a redirection word; bareRedirect one whose target is the next word.
var (
	redirect     = regexp.MustCompile(`^(\d+|&)?[<>]`)
	bareRedirect = regexp.MustCompile(`^(\d+|&)?[<>]+&?$`)
)

// looksLikeScript reports whether a path reads as a script: it has an extension or lies
// under a .claude directory. A bare binary such as /usr/bin/jq does not.
func looksLikeScript(path string) bool {
	slashed := filepath.ToSlash(path)
	return filepath.Ext(slashed) != "" ||
		strings.HasPrefix(slashed, ".claude/") || strings.Contains(slashed, "/.claude/")
}

// within reports whether path lies under dir.
func within(path, dir string) bool {
	if dir == "" {
		return false
	}
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// codeFlag reports whether an interpreter flag takes the code to run as its next word:
// -c alone, or short flags combined with it, such as -lc, -ec or -euc.
func codeFlag(word string) bool {
	letters, ok := strings.CutPrefix(word, "-")
	if !ok || letters == "" || !strings.Contains(letters, "c") {
		return false
	}
	for _, r := range letters {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') {
			return false
		}
	}
	return true
}

// knownVars matches $CLAUDE_PROJECT_DIR and $HOME, braced or followed by a character
// that cannot continue a variable name, so $HOMEBREW_PREFIX stays a variable of its own.
var knownVars = regexp.MustCompile(`\$\{(CLAUDE_PROJECT_DIR|HOME)\}|\$(CLAUDE_PROJECT_DIR|HOME)\b`)

// expand replaces $CLAUDE_PROJECT_DIR by root and $HOME by home (when known) in word;
// every other $VAR stays as it is.
func expand(word, root, home string) string {
	return knownVars.ReplaceAllStringFunc(word, func(v string) string {
		if strings.Contains(v, "CLAUDE_PROJECT_DIR") {
			return root
		}
		if home == "" {
			return v
		}
		return home
	})
}

// evalFlag reports whether a flag of a non-shell interpreter takes code as its next
// word: a short flag with c, e or p (python -c, node -e, node -p, perl -e), or --eval
// and --print.
func evalFlag(word string) bool {
	if word == "--eval" || word == "--print" {
		return true
	}
	letters, ok := strings.CutPrefix(word, "-")
	if !ok || letters == "" || !strings.ContainsAny(letters, "cep") {
		return false
	}
	for _, r := range letters {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') {
			return false
		}
	}
	return true
}

// How the word after an interpreter flag is read: shellCode is a command line of its
// own, opaqueCode is code in another language and never a path.
const (
	noCode = iota
	shellCode
	opaqueCode
)

// flagCode is how the word after an interpreter flag is read.
func flagCode(word string, shell bool) int {
	switch {
	case shell && codeFlag(word):
		return shellCode
	case !shell && evalFlag(word):
		return opaqueCode
	default:
		return noCode
	}
}

// candidate reports whether word can be a script path: it holds a "/", is no flag, URL
// or unexpanded $VAR, and has no = or ( before its first "/" (FOO=a/b, f(a/b)).
func candidate(word string) bool {
	head, _, hasSlash := strings.Cut(word, "/")
	return hasSlash && !strings.HasPrefix(word, "-") && !strings.Contains(word, "$") &&
		!strings.Contains(word, "://") && !strings.ContainsAny(head, "=(")
}

// separators end one simple command and start the next.
var separators = map[string]bool{"&&": true, "||": true, ";": true, "|": true, "&": true, "|&": true, ";;": true}

// scriptPath is the script a hook command runs, "" for an inline command. Words are
// read with quotes dropped, $CLAUDE_PROJECT_DIR replaced by root, $HOME and ~ by home,
// and a relative path against root (or the directory of a `cd` in command position).
// A word still holding an unexpanded $VAR is skipped. A word counts only when it
// contains a "/", is no flag or URL, and either names an existing regular file that
// looks like a script or lies under root or home, or does not exist, looks like a
// script and stands in command position (first word, after a separator or `cd <dir> &&`,
// or right after an interpreter): that one is returned for missing-script, so an
// argument such as `> /tmp/out.log` never counts. An existing file wins over a missing one.
// The code after a shell's -c is a command line of its own: it is read the same way,
// from the directory of a `cd` before it, and never taken as a path itself. The code
// after -c or -e of another interpreter (python, node, perl) is skipped. An assignment
// before a command (FOO=1) keeps the script position.
func scriptPath(command, root, home string) string {
	found, missing := scan(command, root, root, home)
	if found != "" {
		return found
	}
	return missing
}

// scan is scriptPath on command with relative paths against base: the first existing
// script, and else the first missing one in command position.
func scan(command, base, root, home string) (found, missing string) {
	sc := scanner{base: base, root: root, home: home, cmdPos: true}
	for _, raw := range words(command) {
		if done := sc.step(raw); done {
			return sc.found, ""
		}
	}
	return "", sc.missing
}

// scanner is the state of scan, over the words of one command line.
type scanner struct {
	base, root, home string
	cd               bool
	code             int  // how the previous word, the -c or -e of an interpreter, makes this one read
	shell            bool // the last interpreter is a shell
	target           bool // the previous word was a redirection without its target
	cmdPos           bool
	found, missing   string
}

// step reads one word; done is true once an existing script is found in sc.found.
func (sc *scanner) step(raw string) (done bool) {
	if sc.code != noCode {
		return sc.codeWord(raw)
	}
	if sc.target {
		sc.target = false
		return false
	}
	if separators[raw] {
		sc.cmdPos = true
		sc.shell = false
		return false
	}
	if redirect.MatchString(raw) {
		// A redirection and its target are never the script, and keep the position.
		sc.target = bareRedirect.MatchString(raw)
		return false
	}
	word := expand(raw, sc.root, sc.home)
	if sc.cd {
		sc.chdir(word)
		return false
	}
	return sc.commandWord(word)
}

// codeWord reads the word after an interpreter's -c or -e: opaque code is skipped, shell
// code is a command line of its own.
func (sc *scanner) codeWord(raw string) (done bool) {
	code := sc.code
	sc.code = noCode
	sc.cmdPos = false
	if code == opaqueCode {
		return false
	}
	f, m := scan(raw, sc.base, sc.root, sc.home)
	if f != "" {
		sc.found = f
		return true
	}
	if sc.missing == "" {
		sc.missing = m
	}
	return false
}

// chdir reads the directory word after a `cd`.
func (sc *scanner) chdir(word string) {
	sc.cd = false
	if filepath.IsAbs(word) {
		sc.base = word
	} else {
		sc.base = filepath.Join(sc.base, word)
	}
}

// commandWord reads an expanded word that is no code, target, separator or cd directory.
func (sc *scanner) commandWord(word string) (done bool) {
	isCmd := sc.cmdPos
	if strings.HasPrefix(word, "-") && sc.cmdPos {
		sc.code = flagCode(word, sc.shell)
		return false // a flag of an interpreter keeps the script position
	}
	if sc.cmdPos && assignment.MatchString(word) {
		return false // FOO=1 before a command keeps the script position
	}
	sc.cmdPos = false
	if isCmd && word == "cd" {
		sc.cd = true
		return false
	}
	if name := filepath.Base(word); interpreters[name] {
		sc.cmdPos = true
		sc.shell = shells[name]
		return false
	}
	if !candidate(word) {
		return false
	}
	path, ok := sc.resolve(word)
	if !ok {
		return false
	}
	return sc.classify(path, isCmd)
}

// resolve makes a candidate word an absolute, clean path; ok is false for ~/ without a home.
func (sc *scanner) resolve(word string) (path string, ok bool) {
	switch {
	case strings.HasPrefix(word, "~/"):
		if sc.home == "" {
			return "", false
		}
		return filepath.Join(sc.home, word[2:]), true
	case !filepath.IsAbs(word):
		return filepath.Join(sc.base, word), true
	default:
		// Clean as Join does: `$CLAUDE_PROJECT_DIR/.claude/…` on Windows mixes `\` and `/`,
		// and the same script must compare equal to itself (#559).
		return filepath.Clean(word), true
	}
}

// classify records path as the found script, or as the first missing one in command position.
func (sc *scanner) classify(path string, isCmd bool) (done bool) {
	info, err := os.Stat(path)
	switch {
	case err == nil && info.Mode().IsRegular():
		if looksLikeScript(path) || within(path, sc.root) || within(path, sc.home) {
			sc.found = path
			return true
		}
	case err != nil && isCmd && sc.missing == "" && looksLikeScript(path):
		sc.missing = path
	}
	return false
}
