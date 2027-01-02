package lintcheck

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// The CI step of PowerShell is read by its own small lexer: the bash parser of Calls knows no
// PowerShell. It is an allowlist. A call counts only as (a) `Invoke-ScriptAnalyzer … -EnableExit`
// or (b) psscriptanalyzer-repo.ps1 with -Rules naming every floor rule, each as the last top-level
// statement of a `shell: pwsh` step or of a `pwsh -Command` string in a bash step, or (b) through
// `pwsh -File`. Whether the exit status of -EnableExit survives a later statement is not
// established, so a call that is not the last statement is Unrecognised. Every other call that
// names the linter is Unrecognised with the reason.

const (
	psInvoke     = "invoke-scriptanalyzer"
	psRepoScript = "psscriptanalyzer-repo.ps1"
	psShell      = "pwsh"
	psModule     = "psscriptanalyzer"
	psNoExit     = "Invoke-ScriptAnalyzer does not fail on a finding: add -EnableExit"
	psHint       = "; CI counts only Invoke-ScriptAnalyzer … -EnableExit as the last statement of a pwsh step, or psscriptanalyzer-repo.ps1"
	psNotLast    = "step not recognised: call is not the last statement of the script"
	psNotDirect  = "step not recognised: the linter is named but not called directly"
	psNotPlaced  = "step not recognised: script not placeable"
	psRedefined  = "step not recognised: another statement names the linter and can redefine or configure the call"
	psNotLiteral = " value not literal"
	psFlagPrefix = "CI flag "

	psOpNewline = "\n"
	psOpSemi    = ";"
	psOpComma   = ","
	psOpPipe    = "|"
	psOpAmp     = "&"
	psOpOpen    = "{"
	psOpClose   = "}"

	psModeCommand = "command"
	psModeFile    = "file"
)

// psTok is one token of a PowerShell script.
type psTok struct {
	text    string  // the word after quote removal, the operator, or the source text of a group
	op      bool    // | || && & ; , { } or a newline
	quoted  bool    // the word starts with a quote
	literal bool    // no variable, expandable string or subexpression
	group   bool    // a (…), @(…) or $(…) group
	items   []psTok // the tokens inside a group
}

type psLexer struct {
	src     string
	i       int
	toks    []psTok
	buf     strings.Builder
	inWord  bool
	quoted  bool
	dynamic bool
	braces  int
}

// lexPs splits a PowerShell script into tokens: comments go, a backtick before a newline
// continues the line, quotes are removed, a group is one token, a redirection is dropped. A
// here-string, an unbalanced quote, parenthesis or brace is errUnplaceable.
func lexPs(src string) ([]psTok, error) {
	lx := &psLexer{src: strings.ReplaceAll(src, "\r\n", "\n")}
	for lx.i < len(lx.src) {
		if err := lx.step(); err != nil {
			return nil, err
		}
	}
	lx.endWord()
	if lx.braces != 0 {
		return nil, errUnplaceable
	}
	return lx.toks, nil
}

func (lx *psLexer) peek(n int) byte {
	if lx.i+n < len(lx.src) {
		return lx.src[lx.i+n]
	}
	return 0
}

func (lx *psLexer) endWord() {
	if lx.inWord {
		lx.toks = append(lx.toks, psTok{text: lx.buf.String(), quoted: lx.quoted, literal: !lx.dynamic})
	}
	lx.buf.Reset()
	lx.inWord, lx.quoted, lx.dynamic = false, false, false
}

func (lx *psLexer) op(o string) {
	lx.endWord()
	lx.toks = append(lx.toks, psTok{text: o, op: true})
}

func (lx *psLexer) startWord(quoted bool) {
	if !lx.inWord {
		lx.inWord, lx.quoted = true, quoted
	}
}

func (lx *psLexer) char(c byte) {
	lx.startWord(false)
	lx.buf.WriteByte(c)
	lx.i++
}

// step lexes the construct at lx.i: blanks, separators, escapes and comments here, the rest in
// structure.
func (lx *psLexer) step() error {
	c := lx.src[lx.i]
	switch {
	case c == ' ' || c == '\t' || c == '\r':
		lx.endWord()
		lx.i++
	case strings.IndexByte("\n;,", c) >= 0:
		lx.op(string(c))
		lx.i++
	case c == '`':
		lx.escape()
	case !lx.inWord && (c == '#' || c == '<' && lx.peek(1) == '#'):
		return lx.comment(c)
	default:
		return lx.structure(c)
	}
	return nil
}

// structure lexes quotes, sigils, groups, braces, pipes and redirections.
func (lx *psLexer) structure(c byte) error {
	switch c {
	case '\'', '"':
		return lx.quotedString(c)
	case '@', '$':
		return lx.sigil(c)
	case '(':
		return lx.group(lx.i)
	case ')':
		return errUnplaceable
	case '{', '}':
		return lx.brace(c)
	case '|', '&':
		lx.pipeOrAmp(c)
	case '>':
		lx.redirect()
	default:
		lx.char(c)
	}
	return nil
}

// escape is the backtick: before a newline it continues the line, before another character it
// makes that character literal.
func (lx *psLexer) escape() {
	if lx.peek(1) == '\n' {
		lx.endWord()
		lx.i += 2
		return
	}
	lx.startWord(false)
	if c := lx.peek(1); c != 0 {
		lx.buf.WriteByte(c)
	}
	lx.i += 2
}

// comment skips a # comment to the end of the line, or a <# … #> block comment.
func (lx *psLexer) comment(c byte) error {
	if c == '#' {
		for lx.i < len(lx.src) && lx.src[lx.i] != '\n' {
			lx.i++
		}
		return nil
	}
	end := strings.Index(lx.src[lx.i+2:], "#>")
	if end < 0 {
		return errUnplaceable
	}
	lx.i += 2 + end + 2
	return nil
}

// quotedString reads a quoted string into the word; a doubled quote is one quote.
func (lx *psLexer) quotedString(q byte) error {
	lx.startWord(true)
	for j := lx.i + 1; j < len(lx.src); j++ {
		c := lx.src[j]
		if c == q {
			if j+1 < len(lx.src) && lx.src[j+1] == q {
				lx.buf.WriteByte(q)
				j++
				continue
			}
			lx.i = j + 1
			return nil
		}
		if q == '"' {
			j += lx.expandable(j)
			continue
		}
		lx.buf.WriteByte(c)
	}
	return errUnplaceable
}

// expandable reads the character at j of a double-quoted string and returns how many more it
// took: a backtick escapes the next one, a $ makes the word dynamic.
func (lx *psLexer) expandable(j int) int {
	c := lx.src[j]
	if c == '`' && j+1 < len(lx.src) {
		lx.buf.WriteByte(lx.src[j+1])
		return 1
	}
	if c == '$' {
		lx.dynamic = true
	}
	lx.buf.WriteByte(c)
	return 0
}

// sigil lexes @ and $: @( and $( open a group, @{ a hashtable, @' and @" a here-string (not
// placeable); any other $ or @ makes the word dynamic (a variable, a splat).
func (lx *psLexer) sigil(c byte) error {
	next := lx.peek(1)
	switch {
	case next == '(':
		return lx.group(lx.i)
	case c == '@' && next == '{':
		lx.i++
		return lx.brace('{')
	case c == '@' && (next == '\'' || next == '"'):
		return errUnplaceable
	}
	lx.startWord(false)
	lx.dynamic = true
	lx.char(c)
	return nil
}

// group reads a (…), @(…) or $(…) group that starts at start into one token; its items are its
// lexed contents. Only an @(…) of literal words is literal.
func (lx *psLexer) group(start int) error {
	open := start + strings.IndexByte(lx.src[start:], '(')
	end, err := psGroupEnd(lx.src, open)
	if err != nil {
		return err
	}
	inner, err := lexPs(lx.src[open+1 : end])
	if err != nil {
		return err
	}
	lx.endWord()
	lit := lx.src[start] == '@' && allLiteral(inner)
	lx.toks = append(lx.toks, psTok{text: lx.src[start : end+1], group: true, literal: lit, items: inner})
	lx.i = end + 1
	return nil
}

func allLiteral(toks []psTok) bool {
	for _, t := range toks {
		if !t.op && (!t.literal || t.group) || t.op && t.text != psOpComma && t.text != psOpNewline {
			return false
		}
	}
	return true
}

// psGroupEnd returns the index of the parenthesis that closes the one at open.
func psGroupEnd(src string, open int) (int, error) {
	depth := 0
	for j := open; j < len(src); j++ {
		switch src[j] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return j, nil
			}
		case '\'', '"':
			end := psQuoteEnd(src, j)
			if end < 0 {
				return 0, errUnplaceable
			}
			j = end
		case '`':
			j++
		}
	}
	return 0, errUnplaceable
}

// psQuoteEnd returns the index of the quote that closes the string opening at j, or -1.
func psQuoteEnd(src string, j int) int {
	q := src[j]
	for k := j + 1; k < len(src); k++ {
		switch {
		case src[k] == '`' && q == '"':
			k++
		case src[k] == q && k+1 < len(src) && src[k+1] == q:
			k++
		case src[k] == q:
			return k
		}
	}
	return -1
}

func (lx *psLexer) brace(c byte) error {
	if c == '{' {
		lx.braces++
	} else if lx.braces--; lx.braces < 0 {
		return errUnplaceable
	}
	lx.op(string(c))
	lx.i++
	return nil
}

// pipeOrAmp lexes || before |, && before &.
func (lx *psLexer) pipeOrAmp(c byte) {
	if lx.peek(1) == c {
		lx.op(string([]byte{c, c}))
		lx.i += 2
		return
	}
	lx.op(string(c))
	lx.i++
}

// redirect drops a redirection (>, >>, 2>, *>, 2>&1) and its target.
func (lx *psLexer) redirect() {
	if s := lx.buf.String(); lx.inWord && !lx.quoted && (s == "*" || isDigits(s)) {
		lx.buf.Reset()
		lx.inWord, lx.dynamic = false, false
	}
	lx.endWord()
	for lx.peek(0) == '>' {
		lx.i++
	}
	if lx.peek(0) == '&' && isDigits(string(lx.peek(1))) {
		lx.i += 2
		return
	}
	lx.skipTarget()
}

func (lx *psLexer) skipTarget() {
	for lx.peek(0) == ' ' || lx.peek(0) == '\t' {
		lx.i++
	}
	for lx.i < len(lx.src) && strings.IndexByte(" \t\n;|&)}", lx.src[lx.i]) < 0 {
		lx.i++
	}
}

// psStmt is one statement: its commands, split at |, && and ||.
type psStmt struct {
	cmds       [][]psTok
	piped      bool
	chained    bool
	background bool
	block      bool // a { } block or a hashtable opens inside the statement
	nested     bool // the statement sits inside a { } block
}

type psBuilder struct {
	out   []psStmt
	cur   psStmt
	cmd   []psTok
	depth int
	cont  bool // the last token continues the statement on the next line
}

// psStatements splits tokens into statements in order. A { } block ends the statement it opens
// in; the statements inside it are nested.
func psStatements(toks []psTok) []psStmt {
	b := &psBuilder{}
	for _, t := range toks {
		b.add(t)
	}
	b.end()
	return b.out
}

func (b *psBuilder) add(t psTok) {
	switch {
	case !t.op || t.text == psOpComma:
		b.cmd = append(b.cmd, t)
		b.cont = t.op // a comma continues the list on the next line
	case t.text == psOpNewline:
		if !b.cont {
			b.end()
		}
	case t.text == psOpSemi:
		b.end()
	case t.text == psOpAmp:
		b.amp()
	case t.text == psOpOpen:
		b.openBlock()
	case t.text == psOpClose:
		b.end()
		b.depth--
	default: // | && ||
		b.join(t.text)
	}
}

// join ends a command of a pipeline or a chain; the statement continues on the next line.
func (b *psBuilder) join(op string) {
	b.cur.piped = b.cur.piped || op == psOpPipe
	b.cur.chained = b.cur.chained || op != psOpPipe
	b.endCmd()
	b.cont = true
}

// amp is the call operator at the start of a command, else a background job.
func (b *psBuilder) amp() {
	if len(b.cmd) == 0 {
		return
	}
	b.cur.background = true
	b.end()
}

// openBlock ends the statement the block opens in, kept even when empty so that a trailing
// block is never mistaken for nothing.
func (b *psBuilder) openBlock() {
	b.cur.block = true
	b.endCmd()
	b.flush(true)
	b.depth++
}

func (b *psBuilder) endCmd() {
	if len(b.cmd) > 0 {
		b.cur.cmds = append(b.cur.cmds, b.cmd)
	}
	b.cmd = nil
}

func (b *psBuilder) end() {
	b.endCmd()
	b.flush(false)
}

func (b *psBuilder) flush(keepEmpty bool) {
	if len(b.cur.cmds) > 0 || keepEmpty {
		b.cur.nested = b.depth > 0
		b.out = append(b.out, b.cur)
	}
	b.cur = psStmt{}
	b.cont = false
}

// psFound is one call before the step decides its verdict.
type psFound struct {
	args   []psTok // the command word and its arguments
	reason string  // non-empty: why the call cannot count, whatever its arguments
	dir    string
	pos    *position // the bash command of the call; nil in a pwsh step
}

func psMentions(text string) bool {
	t := strings.ToLower(text)
	return strings.Contains(t, psInvoke) || strings.Contains(t, psRepoScript)
}

func psIsRepoScript(w string) bool {
	return strings.ToLower(path.Base(strings.ReplaceAll(w, `\`, "/"))) == psRepoScript
}

// psOutput are the commands that only print their arguments.
var psOutput = map[string]bool{"write-host": true, "write-output": true, "echo": true, "write-verbose": true,
	"write-information": true, "write-warning": true, "write-debug": true}

// psScriptCalls finds the calls in a PowerShell script, each with the reason its place gives. A
// script the lexer cannot read that names the linter is one unplaceable call.
func psScriptCalls(src string) []psFound {
	toks, err := lexPs(src)
	if err != nil {
		if psMentions(src) {
			return []psFound{{reason: psNotPlaced}}
		}
		return nil
	}
	return psStmtsCalls(psStatements(toks))
}

// psPlace is what the script around a statement tells about the statement's place.
type psPlace struct {
	last, trap, exitBefore bool
}

// psStmtsCalls finds the calls in the statements of one script. When a statement other than a
// call names the linter (a function or alias of that name, $PSDefaultParameterValues), no call
// in the script counts: it can redefine or configure the call.
func psStmtsCalls(stmts []psStmt) []psFound {
	last, trap, exitAt := psLastTop(stmts), psHasTrap(stmts), psFirstExit(stmts)
	var out []psFound
	named := false
	for i, st := range stmts {
		f, ok := psStmtCall(st)
		if !ok {
			continue
		}
		named = named || f.reason == psNotDirect
		if f.reason == "" {
			f.reason = psPlaceGate(st, psPlace{last: i == last, trap: trap, exitBefore: exitAt >= 0 && exitAt < i})
		}
		out = append(out, f)
	}
	if named {
		psTaint(out)
	}
	return out
}

func psTaint(found []psFound) {
	for i := range found {
		if found[i].reason == "" {
			found[i].reason = psRedefined
		}
	}
}

// psExitWords end the script wherever they run; psLoopWords end it at the top level.
var (
	psExitWords = map[string]bool{"exit": true, "return": true}
	psLoopWords = map[string]bool{"break": true, "continue": true}
)

// psFirstExit returns the index of the first statement that can end the script early, or -1.
func psFirstExit(stmts []psStmt) int {
	for i, st := range stmts {
		if len(st.cmds) == 0 {
			continue
		}
		w := strings.ToLower(st.cmds[0][0].text)
		if psExitWords[w] || !st.nested && psLoopWords[w] {
			return i
		}
	}
	return -1
}

// psStmtCall finds the call in one statement: a command whose word is Invoke-ScriptAnalyzer or
// psscriptanalyzer-repo.ps1. Output (Write-Host, echo, a string) is no call; the linter named
// anywhere else is a call the check cannot place.
func psStmtCall(st psStmt) (psFound, bool) {
	if len(st.cmds) == 0 || st.cmds[0][0].quoted || psOutput[strings.ToLower(st.cmds[0][0].text)] {
		return psFound{}, false
	}
	for _, cmd := range st.cmds {
		if psIsCallWord(cmd[0]) {
			return psFound{args: cmd}, true
		}
		if text := strings.Join(psTexts(cmd), " "); psMentions(text) || psConfigures(text) {
			return psFound{reason: psNotDirect}, true
		}
	}
	return psFound{}, false
}

// psConfigures reports $PSDefaultParameterValues, which can give every later call arguments
// the check does not see ('*:ExcludeRule', 'Invoke-ScriptAnalyzer:Severity').
func psConfigures(text string) bool {
	return strings.Contains(strings.ToLower(text), "psdefaultparametervalues")
}

func psIsCallWord(w psTok) bool {
	return !w.group && w.literal && (strings.EqualFold(w.text, psInvoke) || psIsRepoScript(w.text))
}

// psPlaceGate returns why a call at this statement cannot carry its exit status to the step, or "".
func psPlaceGate(st psStmt, at psPlace) string {
	switch {
	case at.trap:
		return "step not recognised: trap can change the exit status"
	case st.nested:
		return "step not recognised: call inside a { } block"
	case st.piped:
		return "step not recognised: call in a pipeline"
	case st.chained:
		return "step not recognised: call in a && or || chain"
	case st.background:
		return "step not recognised: call runs in the background"
	case st.block:
		return "step not recognised: { } block in the call"
	case at.exitBefore:
		return "step not recognised: exit or return before the call can skip it"
	case !at.last:
		return psNotLast
	}
	return ""
}

func psLastTop(stmts []psStmt) int {
	for i := len(stmts) - 1; i >= 0; i-- {
		if !stmts[i].nested {
			return i
		}
	}
	return -1
}

func psHasTrap(stmts []psStmt) bool {
	for _, st := range stmts {
		if len(st.cmds) > 0 && strings.EqualFold(st.cmds[0][0].text, "trap") {
			return true
		}
	}
	return false
}

// psCalls returns every call of PSScriptAnalyzer in steps with its verdict, as Call values with
// Linter psLinter, so that wiredCall, callFinding and ciVersionFinding apply unchanged. Args hold
// the command word and its arguments. settings[i] is the -Settings path of calls[i], relative to
// the repo root, when it has one. A step that never runs has no calls.
func psCalls(steps []Step, floor []string) (calls []Call, settings map[int]string) {
	settings = map[int]string{}
	for _, s := range steps {
		if s.IfFalse || s.Run == "" {
			continue
		}
		for _, f := range psStepCalls(s) {
			c, set := psJudge(s, f, floor)
			if set != "" {
				settings[len(calls)] = set
			}
			calls = append(calls, c)
		}
	}
	return calls, settings
}

func psStepCalls(s Step) []psFound {
	sh := strings.TrimSpace(s.Shell)
	lower := strings.ToLower(sh)
	switch {
	case sh == psShell:
		return psPwshStep(s, stepGate(s))
	case strings.HasPrefix(lower, psShell) || strings.HasPrefix(lower, "powershell"):
		return psPwshStep(s, "step not recognised: shell "+sh+" is not pwsh")
	}
	return psBashStep(s)
}

// psPwshStep finds the calls of a PowerShell step; gate, when set, is why none of them counts.
func psPwshStep(s Step, gate string) []psFound {
	out := psScriptCalls(s.Run)
	for i := range out {
		out[i].dir = workDir(s)
		if gate != "" {
			out[i].reason = gate
		}
	}
	return out
}

// psBashStep finds the pwsh calls of a bash step; their place in the script is judged as for
// any linter (positionGate).
func psBashStep(s Step) []psFound {
	sc, err := parseScript(s.Run)
	if err != nil {
		if psMentions(s.Run) {
			return []psFound{{reason: psNotPlaced, dir: workDir(s)}}
		}
		return nil
	}
	gate := stepGate(s)
	if gate == "" {
		gate = runGate(s)
	}
	name, _, _ := effectiveShell(s)
	start := shellState{errexit: true, pipefail: startsWithPipefail(name), dir: workDir(s)}
	var out []psFound
	sc.walk(start, func(v visit) {
		why := gate
		if why == "" {
			why = sc.positionGate(v.pos, v.state, true)
		}
		for _, f := range psBashCommand(v.words) {
			at := v.pos
			f.pos, f.dir = &at, v.state.dir
			if why != "" {
				f.reason = why
			}
			out = append(out, f)
		}
	})
	return out
}

// psBashCommand finds the calls in one bash command: pwsh -Command or -File, or the repo script
// itself (its shebang is pwsh). echo and printf only print; any other command that names the
// linter is a call the check cannot place.
func psBashCommand(words []string) []psFound {
	if isEcho(words) {
		return nil
	}
	argv := stripWrappers(words)
	if len(argv) == 0 {
		return nil
	}
	name := strings.ToLower(binName(argv[0]))
	switch {
	case name == psShell || name == psShell+".exe":
		return psPwshArgs(argv[1:])
	case name == psRepoScript:
		return []psFound{{args: psWordToks(argv)}}
	case psMentions(strings.Join(words, " ")):
		return []psFound{{reason: "step not recognised: call through " + binName(argv[0])}}
	}
	return nil
}

// psPwshValueFlags are the pwsh options that take the next word as their value.
var psPwshValueFlags = map[string]bool{"-executionpolicy": true, "-ep": true, "-ex": true, "-inputformat": true,
	"-if": true, "-outputformat": true, "-of": true, "-workingdirectory": true, "-wd": true,
	"-configurationname": true, "-settingsfile": true, "-windowstyle": true, "-custompipename": true}

// psPwshMode reads the options of pwsh: -Command runs the rest as one script, -File (or the first
// plain word) runs a script file with the rest as its arguments.
func psPwshMode(args []string) (mode string, rest []string) {
	for i := 0; i < len(args); i++ {
		a := strings.ToLower(args[i])
		switch {
		case a == "-c" || a == "-command":
			return psModeCommand, args[i+1:]
		case a == "-f" || a == "-file":
			return psModeFile, args[i+1:]
		case psPwshValueFlags[a]:
			i++
		case !strings.HasPrefix(a, "-"):
			return psModeFile, args[i:]
		}
	}
	return "", nil
}

func psPwshArgs(args []string) []psFound {
	mode, rest := psPwshMode(args)
	switch {
	case mode == psModeCommand:
		return psScriptCalls(strings.Join(rest, " "))
	case mode == psModeFile && len(rest) > 0 && psIsRepoScript(rest[0]):
		return []psFound{{args: psWordToks(rest)}}
	case psMentions(strings.Join(args, " ")):
		return []psFound{{reason: "step not recognised: pwsh call the check does not read"}}
	}
	return nil
}

// psWordToks turns bash words (pwsh -File passes each as one string) into tokens.
func psWordToks(words []string) []psTok {
	out := make([]psTok, len(words))
	for i, w := range words {
		out[i] = psTok{text: w, literal: !strings.ContainsAny(w, "$`")}
	}
	return out
}

func psTexts(toks []psTok) []string {
	out := make([]string, len(toks))
	for i, t := range toks {
		out[i] = t.text
	}
	return out
}

// psJudge gives a found call its verdict and returns its -Settings path relative to the root.
func psJudge(s Step, f psFound, floor []string) (Call, string) {
	c := Call{Step: s, Linter: psLinter, Args: psTexts(f.args), Dir: f.dir, pos: f.pos,
		Verdict: Unrecognised, Reason: f.reason}
	var settings string
	if len(f.args) > 0 {
		v, why, set := psJudgeArgs(f.args, floor)
		if set != "" {
			settings = joinDir(f.dir, strings.ReplaceAll(set, `\`, "/"))
		}
		if f.reason == "" {
			c.Verdict, c.Reason = v, why
		}
	}
	if c.Verdict == Unrecognised && !strings.Contains(c.Reason, "-EnableExit") {
		c.Reason += psHint
	}
	return c, settings
}

func psJudgeArgs(cmd []psTok, floor []string) (Verdict, string, string) {
	if psIsRepoScript(cmd[0].text) {
		v, why := psJudgeRepo(cmd[1:], floor)
		return v, why, ""
	}
	return psJudgeInvoke(cmd[1:], floor)
}

// psInvokeParams are the parameters of Invoke-ScriptAnalyzer 1.23.0; true marks a switch.
var psInvokeParams = map[string]bool{
	"path": false, "customrulepath": false, "recursecustomrulepath": true, "includedefaultrules": true,
	"excluderule": false, "includerule": false, "severity": false, "recurse": true, "suppressedonly": true,
	"fix": true, "enableexit": true, "reportsummary": true, "settings": false, "savedscdependency": true,
	"includesuppressed": true, "scriptdefinition": false,
}

// psRepoParams are the parameters of psscriptanalyzer-repo.ps1.
var psRepoParams = map[string]bool{"path": false, "rules": false, "version": false}

// psCommonParams are the common parameters of every cmdlet and advanced script.
var psCommonParams = map[string]bool{"verbose": true, "debug": true, "erroraction": false, "warningaction": false,
	"informationaction": false, "errorvariable": false, "warningvariable": false, "informationvariable": false,
	"outvariable": false, "outbuffer": false, "pipelinevariable": false, "progressaction": false}

var psParamAliases = map[string]string{"ea": "erroraction", "wa": "warningaction", "ia": "informationaction",
	"ev": "errorvariable", "wv": "warningvariable", "iv": "informationvariable", "ov": "outvariable",
	"ob": "outbuffer", "pv": "pipelinevariable", "vb": "verbose", "db": "debug"}

// psArg is one parameter of a call: its full lower-case name, as written, and its value elements.
type psArg struct {
	name   string
	raw    string
	values []psTok
}

var psParamName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*$`)

// psParamTok reports whether t names a parameter, with the name and an inline :value.
func psParamTok(t psTok) (name string, inline *psTok, ok bool) {
	if t.op || t.quoted || t.group || len(t.text) < 2 || t.text[0] != '-' {
		return "", nil, false
	}
	name, value, hasValue := strings.Cut(t.text[1:], ":")
	if !psParamName.MatchString(name) {
		return "", nil, false
	}
	if hasValue && value != "" {
		inline = &psTok{text: value, literal: !strings.Contains(value, "$")}
	}
	return name, inline, true
}

// psResolve returns the full name of a parameter: exact, an alias, or the one parameter the name
// is a prefix of, as PowerShell binds it. ok is false for an unknown or ambiguous name.
func psResolve(name string, params map[string]bool) (string, bool) {
	n := strings.ToLower(name)
	if a, ok := psParamAliases[n]; ok {
		n = a
	}
	if _, ok := params[n]; ok {
		return n, true
	}
	if _, ok := psCommonParams[n]; ok {
		return n, true
	}
	hits := append(psPrefixHits(n, params), psPrefixHits(n, psCommonParams)...)
	if len(hits) != 1 {
		return "", false
	}
	return hits[0], true
}

func psPrefixHits(n string, params map[string]bool) []string {
	var hits []string
	for p := range params {
		if strings.HasPrefix(p, n) {
			hits = append(hits, p)
		}
	}
	return hits
}

func psIsSwitch(name string, params map[string]bool) bool {
	return params[name] || psCommonParams[name]
}

// psArgs parses the arguments of a call into parameters; a positional value is skipped. An
// unknown or ambiguous parameter is the reason the call is not recognised.
func psArgs(toks []psTok, params map[string]bool) ([]psArg, string) {
	if why := psSplat(toks); why != "" {
		return nil, why
	}
	var out []psArg
	for i := 0; i < len(toks); i++ {
		raw, inline, isParam := psParamTok(toks[i])
		if !isParam {
			continue
		}
		name, ok := psResolve(raw, params)
		if !ok {
			return nil, "step not recognised: parameter -" + raw + " not recognised"
		}
		a := psArg{name: name, raw: "-" + raw}
		if inline != nil || !psIsSwitch(name, params) {
			a.values, i = psValues(toks, i+1, inline)
		}
		out = append(out, a)
	}
	return out, ""
}

// psSplat returns why a splatted argument (@name) hides what the call is given, or "".
func psSplat(toks []psTok) string {
	for _, t := range toks {
		if !t.op && !t.quoted && !t.group && strings.HasPrefix(t.text, "@") {
			return "step not recognised: splatted arguments (" + t.text + ") not placeable"
		}
	}
	return ""
}

// psValues reads a parameter value from toks[j]: one element, or a comma list of them, after an
// inline first element when there is one. It returns the elements and the last index it read.
func psValues(toks []psTok, j int, first *psTok) ([]psTok, int) {
	var vals []psTok
	if first != nil {
		vals = append(vals, *first)
	} else if j < len(toks) && !toks[j].op {
		if _, _, isParam := psParamTok(toks[j]); isParam {
			return nil, j - 1
		}
		vals = append(vals, toks[j])
		j++
	} else {
		return nil, j - 1
	}
	for j+1 < len(toks) && toks[j].op && toks[j].text == psOpComma && !toks[j+1].op {
		vals = append(vals, toks[j+1])
		j += 2
	}
	return vals, j - 1
}

// psItems returns the literal names of a value: words, and the words of an @(…) group.
func psItems(vals []psTok) ([]string, bool) {
	var out []string
	for _, v := range vals {
		if !v.literal {
			return nil, false
		}
		if !v.group {
			out = append(out, v.text)
			continue
		}
		for _, it := range v.items {
			if !it.op {
				out = append(out, it.text)
			}
		}
	}
	return out, len(out) > 0
}

// psJudgeInvoke judges the arguments of Invoke-ScriptAnalyzer: Unrecognised for an argument that
// hides findings or the failure, or without -EnableExit; Narrowed for one that drops a floor
// rule. settings is the -Settings path as written.
func psJudgeInvoke(toks []psTok, floor []string) (v Verdict, why, settings string) {
	args, why := psArgs(toks, psInvokeParams)
	if why != "" {
		return Unrecognised, why, ""
	}
	settings, why = psSettingsArg(args)
	if why == "" {
		why = psHidden(args)
	}
	if why != "" {
		return Unrecognised, why, settings
	}
	if !psEnableExit(args) {
		return Unrecognised, psNoExit, settings
	}
	v, why = psNarrows(args, floor)
	return v, why, settings
}

func psSettingsArg(args []psArg) (string, string) {
	for _, a := range args {
		if a.name != "settings" {
			continue
		}
		items, ok := psItems(a.values)
		if !ok || len(items) != 1 || a.values[0].group {
			return "", "step not recognised: -Settings" + psNotLiteral
		}
		return items[0], ""
	}
	return "", ""
}

// psHidden returns why an argument hides findings or the failure from the exit status, or "".
func psHidden(args []psArg) string {
	for _, a := range args {
		switch a.name {
		case "fix":
			return "step not recognised: -Fix rewrites findings away"
		case "suppressedonly":
			return "step not recognised: -SuppressedOnly reports only suppressed findings"
		case "erroraction":
			items, ok := psItems(a.values)
			if !ok || len(items) != 1 || !strings.EqualFold(items[0], "stop") && !strings.EqualFold(items[0], "continue") {
				return "step not recognised: -ErrorAction other than Stop or Continue can hide the failure"
			}
		}
	}
	return ""
}

func psEnableExit(args []psArg) bool {
	for _, a := range args {
		if a.name == "enableexit" && psSwitchOn(a) {
			return true
		}
	}
	return false
}

// psSwitchOn reports a switch that is on: bare, or -Name:$true.
func psSwitchOn(a psArg) bool {
	return len(a.values) == 0 || strings.EqualFold(a.values[0].text, "$true")
}

// psNarrows returns Narrowed with the reason when -ExcludeRule, -IncludeRule, -Severity or
// -CustomRulePath drops a floor rule; a value it cannot read is Unrecognised.
func psNarrows(args []psArg, floor []string) (Verdict, string) {
	custom, defaults := false, false
	for _, a := range args {
		if v, why := psNarrowArg(a, floor); v != Valid {
			return v, why
		}
		custom = custom || a.name == "customrulepath"
		defaults = defaults || a.name == "includedefaultrules" && psSwitchOn(a)
	}
	if custom && !defaults {
		return Narrowed, "CI flag -CustomRulePath without -IncludeDefaultRules drops the floor rules"
	}
	return Valid, ""
}

func psNarrowArg(a psArg, floor []string) (Verdict, string) {
	var check func(raw string, items, floor []string) string
	switch a.name {
	case "excluderule":
		check = psExcludeNarrows
	case "includerule":
		check = psIncludeNarrows
	case "severity":
		check = psSeverityNarrows
	default:
		return Valid, ""
	}
	items, ok := psItems(a.values)
	if !ok {
		return Unrecognised, "step not recognised: " + a.raw + psNotLiteral
	}
	if bad := psdBadPattern(items); bad != "" {
		return Unrecognised, "step not recognised: " + a.raw + " " + bad + " is no valid wildcard"
	}
	if why := check(a.raw, items, floor); why != "" {
		return Narrowed, why
	}
	return Valid, ""
}

func psExcludeNarrows(raw string, items, floor []string) string {
	for _, it := range items {
		if hits := floorHits(it, floor); len(hits) > 0 {
			return psFlagPrefix + raw + " turns off floor rule " + hits[0]
		}
	}
	return ""
}

func psIncludeNarrows(raw string, items, floor []string) string {
	for _, r := range floor {
		covered := false
		for _, it := range items {
			covered = covered || psdMatch(it, r)
		}
		if !covered {
			return psFlagPrefix + raw + " drops floor rule " + r
		}
	}
	return ""
}

// psSeverityNarrows: the severity of a floor rule is not known, so -Severity keeps the floor only
// when it lists Error, Warning and Information.
func psSeverityNarrows(raw string, items, _ []string) string {
	have := map[string]bool{}
	for _, it := range items {
		have[strings.ToLower(it)] = true
	}
	if have["error"] && have["warning"] && have["information"] {
		return ""
	}
	return psFlagPrefix + raw + " " + strings.Join(items, ",") + " can drop floor rules"
}

// psJudgeRepo judges the arguments of psscriptanalyzer-repo.ps1: -Rules must name every floor rule.
func psJudgeRepo(toks []psTok, floor []string) (Verdict, string) {
	args, why := psArgs(toks, psRepoParams)
	if why != "" {
		return Unrecognised, why
	}
	for _, a := range args {
		if a.name == "rules" {
			return psRulesArg(a, floor)
		}
	}
	return Unrecognised, "step not recognised: psscriptanalyzer-repo.ps1 without -Rules"
}

// psRulesArg: the script splits one string on commas and keeps a finding only when its rule is in
// that list (-contains: no wildcard, no trimming), so a floor rule counts only by its own name. An
// array (A,B unquoted in PowerShell) becomes one string joined by spaces, which names no rule.
func psRulesArg(a psArg, floor []string) (Verdict, string) {
	if len(a.values) != 1 || !a.values[0].literal || a.values[0].group {
		return Unrecognised, "step not recognised: -Rules is not one literal comma-separated string"
	}
	have := map[string]bool{}
	for _, r := range strings.Split(a.values[0].text, psOpComma) {
		have[strings.ToLower(r)] = true
	}
	for _, r := range floor {
		if !have[strings.ToLower(r)] {
			return Narrowed, psFlagPrefix + "-Rules drops floor rule " + r
		}
	}
	return Valid, ""
}

var (
	psPinRead = regexp.MustCompile(`(?i)^\$?\(\s*(?:cat|get-content|gc|head)\b[^)]*\.psscriptanalyzer-version[^)]*\)$`)
	psVarRef  = regexp.MustCompile(`(?i)^\$\{?(?:env:)?([A-Za-z_][A-Za-z0-9_]*)\}?$`)
)

// psCIVersion finds the PSScriptAnalyzer version a valid call runs, in the shape ciVersionFinding
// takes: -Version of psscriptanalyzer-repo.ps1, else the nearest Install-Module or Import-Module
// PSScriptAnalyzer in the job up to the call (its -RequiredVersion; none is found=false).
// fromPinFile when CI reads the pin file; a variable is read from the step's env. The pin itself
// is not needed to find the version.
func psCIVersion(steps []Step, c Call, _ string) (string, Step, bool) {
	if len(c.Args) > 0 && psIsRepoScript(c.Args[0]) {
		v, ok := psRepoVersion(c)
		return v, c.Step, ok
	}
	for i := len(steps) - 1; i >= 0; i-- {
		s := steps[i]
		if !psSameJobUpTo(s, c) {
			continue
		}
		if raw, ok := psStepVersion(s, c); ok {
			v, resolved := psResolveVersion(raw, s)
			return v, s, resolved
		}
	}
	return "", c.Step, false
}

func psSameJobUpTo(s Step, c Call) bool {
	return !s.IfFalse && s.Run != "" && s.File == c.Step.File && s.Job == c.Step.Job && s.Index <= c.Step.Index
}

func psRepoVersion(c Call) (string, bool) {
	args, why := psArgs(psWordToks(c.Args[1:]), psRepoParams)
	if why != "" {
		return "", false
	}
	for _, a := range args {
		if a.name == "version" && len(a.values) > 0 {
			return psResolveVersion(a.values[0].text, c.Step)
		}
	}
	return "", false
}

func psResolveVersion(v string, s Step) (string, bool) {
	v = strings.TrimSpace(v)
	switch {
	case psPinRead.MatchString(v):
		return fromPinFile, true
	case psVarRef.MatchString(v):
		val := strings.TrimSpace(s.Env[psVarRef.FindStringSubmatch(v)[1]])
		return val, val != ""
	case v == "" || strings.ContainsAny(v, "$()"):
		return "", false
	}
	return v, true
}

// psStepVersion returns the -RequiredVersion of the last install or import of PSScriptAnalyzer in
// a step, up to the call; ok is false when the step has none.
func psStepVersion(s Step, c Call) (raw string, ok bool) {
	for _, st := range psVersionStmts(s, c) {
		if v, hit := psInstallVersion(st); hit {
			raw, ok = v, true
		}
	}
	return raw, ok
}

// psVersionStmts returns the top-level PowerShell statements of a step that run before the call:
// a pwsh step entirely (a valid call is its last statement), in a bash step the pwsh -Command
// scripts up to the call.
func psVersionStmts(s Step, c Call) []psStmt {
	if strings.TrimSpace(s.Shell) == psShell {
		return psTopStmts(s.Run)
	}
	sc, err := parseScript(s.Run)
	if err != nil {
		return nil
	}
	var out []psStmt
	sc.walk(shellState{dir: workDir(s)}, func(v visit) {
		argv := stripWrappers(v.words)
		if len(argv) == 0 || binName(argv[0]) != psShell || !upToCall(c, s, v.pos) {
			return
		}
		if mode, rest := psPwshMode(argv[1:]); mode == psModeCommand {
			out = append(out, psTopStmts(strings.Join(rest, " "))...)
		}
	})
	return out
}

func psTopStmts(src string) []psStmt {
	toks, err := lexPs(src)
	if err != nil {
		return nil
	}
	var out []psStmt
	for _, st := range psStatements(toks) {
		if !st.nested && len(st.cmds) > 0 {
			out = append(out, st)
		}
	}
	return out
}

// psInstallVersion reads `Install-Module` or `Import-Module` of PSScriptAnalyzer: hit is true for
// one, raw is its -RequiredVersion ("" without one).
func psInstallVersion(st psStmt) (raw string, hit bool) {
	cmd := st.cmds[0]
	name := strings.ToLower(cmd[0].text)
	if name != "install-module" && name != "import-module" || !psNamesModule(cmd) {
		return "", false
	}
	for i, t := range cmd {
		p, inline, ok := psParamTok(t)
		if !ok || !strings.EqualFold(p, "RequiredVersion") {
			continue
		}
		if inline != nil {
			return inline.text, true
		}
		if i+1 < len(cmd) {
			return cmd[i+1].text, true
		}
	}
	return "", true
}

func psNamesModule(cmd []psTok) bool {
	for _, t := range cmd[1:] {
		if !t.op && strings.EqualFold(t.text, psModule) {
			return true
		}
	}
	return false
}

// PowershellChecker checks PSScriptAnalyzer: the pin in .psscriptanalyzer-version, the settings
// files that turn a floor rule off (the one at the root and every -Settings a CI call names), and a
// CI step that runs Invoke-ScriptAnalyzer -EnableExit on the pinned version.
type PowershellChecker struct{}

const (
	psHookSh       = "powershell-lint-check.sh"
	psPinFile      = ".psscriptanalyzer-version"
	psSettingsFile = "PSScriptAnalyzerSettings.psd1"
)

// Check implements Checker. dir is always "." for PowerShell.
func (PowershellChecker) Check(_ string, env Env) ([]Finding, []string, error) {
	floor, err := Floor(env.Root, psHookSh)
	if err != nil {
		return nil, nil, err
	}
	pin, err := psReadPin(env.Root)
	if err != nil {
		return nil, nil, err
	}
	steps, err := Steps(env.Root, env.ForgeKind)
	if err != nil {
		return nil, nil, err
	}
	calls, settings := psCalls(steps, floor)

	var findings []Finding
	if pin == "" {
		findings = append(findings, Finding{File: psPinFile, Linter: psLinter, Msg: "pin missing"})
	}
	sf, err := psSettingsChecks(env.Root, settings, floor)
	if err != nil {
		return nil, nil, err
	}
	findings = append(findings, sf...)
	findings = append(findings, psCIFindings(steps, calls, pin, env.ForgeKind)...)

	if len(findings) > 0 {
		return findings, nil, nil
	}
	return nil, []string{psLinter}, nil
}

// psReadPin reads the pin as the hook does: the first line of the pin file, without blanks; ""
// when the file is missing or that line is empty.
func psReadPin(root string) (string, error) {
	data, err := os.ReadFile(filepath.Join(root, psPinFile))
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", UncheckedError(fmt.Sprintf("cannot read %s: %v", psPinFile, err))
	}
	first, _, _ := strings.Cut(string(data), "\n")
	return strings.Join(strings.Fields(first), ""), nil
}

// psCIFindings is the finding of the CI step: none when one call is Valid on the pinned version.
func psCIFindings(steps []Step, calls []Call, pin, forgeKind string) []Finding {
	c, ok := wiredCall(calls, psLinter)
	if !ok {
		return []Finding{callFinding(c, forgeKind)}
	}
	if f, ok := ciVersionFinding(calls, pin, psLinter, func(c Call) (string, Step, bool) {
		return psCIVersion(steps, c, pin)
	}); !ok {
		return []Finding{f}
	}
	return nil
}

// psSettingsPaths lists the settings files to read: the one at the root when it exists, then the
// -Settings of the calls in call order; the files a CI call names must exist (psSettingsChecks).
func psSettingsPaths(root string, settings map[int]string) (paths []string) {
	if _, err := os.Stat(filepath.Join(root, psSettingsFile)); err == nil {
		paths = append(paths, psSettingsFile)
	}
	idx := make([]int, 0, len(settings))
	for i := range settings {
		idx = append(idx, i)
	}
	sort.Ints(idx)
	seen := map[string]bool{psSettingsFile: len(paths) > 0}
	for _, i := range idx {
		p := path.Clean(settings[i])
		if !seen[p] {
			seen[p] = true
			paths = append(paths, p)
		}
	}
	return paths
}

// psSettingsChecks reads every settings file and reports what it does to the floor rules. A file
// a CI call names that cannot be read (missing, a preset name such as PSGallery, not a path in the
// repo) or a file the check cannot parse is an UncheckedError that names the file.
func psSettingsChecks(root string, settings map[int]string, floor []string) ([]Finding, error) {
	paths := psSettingsPaths(root, settings)
	var out []Finding
	for _, rel := range paths {
		if path.IsAbs(rel) || rel == ".." || strings.HasPrefix(rel, "../") {
			return nil, UncheckedError(rel + ": settings file named in CI lies outside the repo, not read")
		}
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			return nil, psUnreadable(rel, err)
		}
		parsed, err := parseSettings(data)
		if err != nil {
			return nil, UncheckedError(fmt.Sprintf("%s: %v", rel, err))
		}
		out = append(out, settingsFindings(parsed, rel, floor)...)
	}
	return out, nil
}

func psUnreadable(rel string, err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return UncheckedError(rel + ": settings file named in CI does not exist (a preset name or a path outside the repo is not read)")
	}
	return UncheckedError(fmt.Sprintf("cannot read %s: %v", rel, err))
}
