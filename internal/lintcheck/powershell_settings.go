package lintcheck

import (
	"fmt"
	"path"
	"regexp"
	"strings"
)

const (
	psLinter = "psscriptanalyzer"

	keyExclude    = "excluderules"
	keyInclude    = "includerules"
	keyRules      = "rules"
	keySeverity   = "severity"
	keyCustomPath = "customrulepath"
	keyIncDefault = "includedefaultrules"
	keyEnable     = "enable"

	tokTableOpen = "@{"
	tokListOpen  = "@("
	tokNewline   = "\n"
	tokPsTrue    = "$true"
	tokPsFalse   = "$false"
)

// psdItem is one literal name from a settings file and the line it stands on.
type psdItem struct {
	Name string
	Line int
}

// psdSettingsFile holds the literal values of a PSScriptAnalyzer settings file.
type psdSettingsFile struct {
	Exclude     []psdItem // ExcludeRules
	Include     []psdItem // IncludeRules
	HasInclude  bool      // IncludeRules was present
	IncludeLine int       // line of the first IncludeRules key
	Disabled    []psdItem // rules with Enable = $false under Rules
	Narrowing   []psdItem // Severity, CustomRulePath, IncludeDefaultRules that narrow the floor
}

type psdKind int

const (
	kindWord psdKind = iota
	kindString
	kindPunct
	kindNewline
)

type psdToken struct {
	kind psdKind
	text string
	line int
}

var psdRuleName = regexp.MustCompile(`^[A-Za-z0-9_*?]+$`)

// psdOpeners maps an opening bracket to its closer.
var psdOpeners = map[string]string{tokTableOpen: "}", "{": "}", tokListOpen: ")", "(": ")"}

// lexPsd splits a settings file into tokens; comments are dropped and brackets must balance.
func lexPsd(src string) ([]psdToken, error) {
	l := &psdLexer{src: src, line: 1}
	for l.pos < len(l.src) {
		if err := l.step(); err != nil {
			return nil, err
		}
	}
	if len(l.stack) > 0 {
		return nil, UncheckedError("cannot read settings: unbalanced brackets")
	}
	return l.toks, nil
}

type psdLexer struct {
	src   string
	pos   int
	line  int
	toks  []psdToken
	stack []string
}

func (l *psdLexer) emit(k psdKind, text string) {
	l.toks = append(l.toks, psdToken{k, text, l.line})
}

func (l *psdLexer) step() error {
	rest := l.src[l.pos:]
	c := rest[0]
	switch {
	case c == '\n':
		l.emit(kindNewline, tokNewline)
		l.line++
		l.pos++
	case strings.IndexByte(" \t\r", c) >= 0:
		l.pos++
	case c == '#':
		l.skipTo("\n")
	case strings.HasPrefix(rest, "<#"):
		return l.skipBlockComment()
	case strings.IndexByte("'\"", c) >= 0:
		return l.readString(c)
	default:
		return l.readPunctOrWord(rest)
	}
	return nil
}

// skipTo advances to (not past) the next sep, or to the end.
func (l *psdLexer) skipTo(sep string) {
	i := strings.Index(l.src[l.pos:], sep)
	if i < 0 {
		l.pos = len(l.src)
		return
	}
	l.pos += i
}

func (l *psdLexer) skipBlockComment() error {
	i := strings.Index(l.src[l.pos+2:], "#>")
	if i < 0 {
		return UncheckedError("cannot read settings: unterminated block comment")
	}
	end := l.pos + 2 + i + 2
	l.line += strings.Count(l.src[l.pos:end], "\n")
	l.pos = end
	return nil
}

// readString reads a quoted string; here-strings (@" ... "@) are unsupported.
func (l *psdLexer) readString(q byte) error {
	var sb strings.Builder
	start := l.line
	for i := l.pos + 1; i < len(l.src); i++ {
		c := l.src[i]
		if c == q {
			if q == '\'' && i+1 < len(l.src) && l.src[i+1] == '\'' {
				sb.WriteByte('\'')
				i++
				continue
			}
			l.pos = i + 1
			l.emitString(sb.String(), q, start)
			return nil
		}
		if c == '\n' {
			l.line++
		}
		sb.WriteByte(c)
	}
	return UncheckedError("cannot read settings: unterminated string")
}

// emitString emits a string token; an expandable double-quoted string is not literal.
func (l *psdLexer) emitString(text string, q byte, line int) {
	kind := kindString
	if q == '"' && strings.ContainsAny(text, "$`") {
		kind = kindWord
		text = "$" + text
	}
	l.toks = append(l.toks, psdToken{kind, text, line})
}

func (l *psdLexer) readPunctOrWord(rest string) error {
	for _, p := range []string{tokTableOpen, tokListOpen} {
		if strings.HasPrefix(rest, p) {
			return l.punct(p)
		}
	}
	if strings.ContainsRune("{}(),=;", rune(rest[0])) {
		return l.punct(rest[:1])
	}
	n := 1
	for n < len(rest) && !strings.ContainsRune(" \t\r\n{}(),=;'\"#", rune(rest[n])) {
		n++
	}
	l.emit(kindWord, rest[:n])
	l.pos += n
	return nil
}

func (l *psdLexer) punct(p string) error {
	if closer, ok := psdOpeners[p]; ok {
		l.stack = append(l.stack, closer)
	} else if p == "}" || p == ")" {
		if len(l.stack) == 0 || l.stack[len(l.stack)-1] != p {
			return UncheckedError("cannot read settings: unbalanced brackets")
		}
		l.stack = l.stack[:len(l.stack)-1]
	}
	l.emit(kindPunct, p)
	l.pos += len(p)
	return nil
}

// psdParser walks the tokens of a settings file.
type psdParser struct {
	toks []psdToken
	pos  int
	file psdSettingsFile

	customPath     int  // line of CustomRulePath, 0 when absent
	includeDefTrue bool // IncludeDefaultRules = $true seen
	defaultsOff    int  // line of IncludeDefaultRules = $false, 0 when absent
	severityLine   int
	severityFull   bool // mirrors the floor's severity spread: Error, Warning and Information all listed
}

func (p *psdParser) peek() psdToken {
	if p.pos >= len(p.toks) {
		return psdToken{kind: kindNewline, line: 0}
	}
	return p.toks[p.pos]
}

func (p *psdParser) next() psdToken {
	t := p.peek()
	p.pos++
	return t
}

func (p *psdParser) atPunct(text string) bool {
	t := p.peek()
	return t.kind == kindPunct && t.text == text
}

func (p *psdParser) skipSeparators() {
	for p.peek().kind == kindNewline && p.pos < len(p.toks) || p.atPunct(";") {
		p.pos++
	}
}

func (p *psdParser) skipNewlines() {
	for p.pos < len(p.toks) && p.peek().kind == kindNewline {
		p.pos++
	}
}

func psdErr(key string, line int) error {
	return UncheckedError(fmt.Sprintf("%d: cannot read %s: not a literal", line, key))
}

// parseSettings reads the literal values of a PSScriptAnalyzer settings (.psd1) file. Anything it
// cannot read as a literal is an UncheckedError.
func parseSettings(data []byte) (psdSettingsFile, error) {
	toks, err := lexPsd(string(data))
	if err != nil {
		return psdSettingsFile{}, err
	}
	p := &psdParser{toks: toks}
	p.skipSeparators()
	if !p.atPunct(tokTableOpen) {
		return psdSettingsFile{}, UncheckedError("cannot read settings: not a hashtable")
	}
	p.pos++
	if err := p.parseTable(p.topEntry); err != nil {
		return psdSettingsFile{}, err
	}
	p.finishNarrowing()
	return p.file, nil
}

// parseTable reads entries up to the closing brace and hands each key to handle.
func (p *psdParser) parseTable(handle func(key string, line int) error) error {
	for {
		p.skipSeparators()
		if p.atPunct("}") {
			p.pos++
			return nil
		}
		k := p.next()
		if k.kind != kindWord && k.kind != kindString {
			return psdErr("settings", k.line)
		}
		if !p.atPunct("=") {
			return psdErr(k.text, k.line)
		}
		p.pos++
		p.skipNewlines()
		if err := handle(k.text, k.line); err != nil {
			return err
		}
	}
}

func (p *psdParser) topEntry(key string, line int) error {
	switch strings.ToLower(key) {
	case keyExclude:
		items, err := p.readList(key)
		p.file.Exclude = append(p.file.Exclude, items...)
		return err
	case keyInclude:
		return p.includeEntry(key, line)
	case keyRules:
		return p.rulesEntry(key, line)
	case keySeverity:
		return p.severityEntry(key, line)
	case keyCustomPath:
		_, err := p.readList(key)
		p.customPath = line
		return err
	case keyIncDefault:
		return p.defaultsEntry(key, line)
	}
	p.skipValue()
	return nil
}

func (p *psdParser) includeEntry(key string, line int) error {
	items, err := p.readList(key)
	if !p.file.HasInclude {
		p.file.IncludeLine = line
	}
	p.file.HasInclude = true
	p.file.Include = append(p.file.Include, items...)
	return err
}

func (p *psdParser) severityEntry(key string, line int) error {
	items, err := p.readList(key)
	if err != nil {
		return err
	}
	have := map[string]bool{}
	for _, it := range items {
		have[strings.ToLower(it.Name)] = true
	}
	p.severityLine = line
	p.severityFull = have["error"] && have["warning"] && have["information"]
	return nil
}

func (p *psdParser) defaultsEntry(key string, line int) error {
	switch strings.ToLower(p.next().text) {
	case tokPsTrue:
		p.includeDefTrue = true
	case tokPsFalse:
		p.defaultsOff = line
	default:
		return psdErr(key, line)
	}
	return nil
}

// finishNarrowing turns the keys seen into Narrowing items, in a fixed order.
func (p *psdParser) finishNarrowing() {
	add := func(name string, line int) {
		p.file.Narrowing = append(p.file.Narrowing, psdItem{name, line})
	}
	if p.severityLine > 0 && !p.severityFull {
		add("Severity", p.severityLine)
	}
	if p.customPath > 0 && !p.includeDefTrue {
		add("CustomRulePath", p.customPath)
	}
	if p.defaultsOff > 0 {
		add("IncludeDefaultRules", p.defaultsOff)
	}
}

// readList reads `a, 'b'` or `@(a, 'b')` (commas or newlines inside the parentheses).
func (p *psdParser) readList(key string) ([]psdItem, error) {
	if p.atPunct(tokListOpen) {
		p.pos++
		return p.readParenList(key)
	}
	var items []psdItem
	for {
		it, err := p.readItem(key)
		if err != nil {
			return nil, err
		}
		items = append(items, it)
		if !p.atPunct(",") {
			return items, nil
		}
		p.pos++
		p.skipNewlines()
	}
}

func (p *psdParser) readParenList(key string) ([]psdItem, error) {
	var items []psdItem
	for {
		for p.atPunct(",") || p.peek().kind == kindNewline && p.pos < len(p.toks) {
			p.pos++
		}
		if p.atPunct(")") {
			p.pos++
			return items, nil
		}
		it, err := p.readItem(key)
		if err != nil {
			return nil, err
		}
		items = append(items, it)
	}
}

func (p *psdParser) readItem(key string) (psdItem, error) {
	t := p.next()
	isName := t.kind == kindString || t.kind == kindWord && psdRuleName.MatchString(t.text)
	if !isName {
		return psdItem{}, psdErr(key, t.line)
	}
	if k := strings.ToLower(key); (k == keyExclude || k == keyInclude) && psdBadPattern([]string{t.text}) != "" {
		return psdItem{}, UncheckedError(fmt.Sprintf("%d: cannot read %s: %s is no valid wildcard", t.line, key, t.text))
	}
	return psdItem{t.text, t.line}, nil
}

func (p *psdParser) rulesEntry(key string, line int) error {
	if !p.atPunct(tokTableOpen) {
		return psdErr(key, line)
	}
	p.pos++
	return p.parseTable(p.ruleEntry)
}

// ruleEntry reads `Name = @{ Enable = $false }`; other nested keys are skipped.
func (p *psdParser) ruleEntry(name string, line int) error {
	if !p.atPunct(tokTableOpen) {
		p.skipValue()
		return nil
	}
	p.pos++
	return p.parseTable(func(key string, _ int) error {
		if strings.ToLower(key) != keyEnable {
			p.skipValue()
			return nil
		}
		return p.enableValue(name, line)
	})
}

func (p *psdParser) enableValue(name string, line int) error {
	switch strings.ToLower(p.next().text) {
	case tokPsFalse:
		p.file.Disabled = append(p.file.Disabled, psdItem{name, line})
	case tokPsTrue:
	default:
		return psdErr(name+" Enable", line)
	}
	return nil
}

// skipValue consumes a value up to the next separator at the current nesting level.
func (p *psdParser) skipValue() {
	depth := 0
	for p.pos < len(p.toks) {
		t := p.peek()
		depth += bracketDelta(t)
		if depth < 0 || depth == 0 && isSeparator(t) {
			return
		}
		p.pos++
	}
}

// bracketDelta is +1 for an opening bracket, -1 for a closing one, else 0.
func bracketDelta(t psdToken) int {
	if t.kind != kindPunct {
		return 0
	}
	if _, open := psdOpeners[t.text]; open {
		return 1
	}
	if t.text == "}" || t.text == ")" {
		return -1
	}
	return 0
}

func isSeparator(t psdToken) bool {
	return t.kind == kindNewline || t.kind == kindPunct && t.text == ";"
}

// settingsFindings reports what the settings file does to the floor rules.
func settingsFindings(f psdSettingsFile, rel string, floor []string) []Finding {
	var out []Finding
	add := func(line int, msg string) {
		out = append(out, Finding{File: rel, Line: line, Linter: psLinter, Msg: msg})
	}
	for _, it := range f.Exclude {
		for _, r := range floorHits(it.Name, floor) {
			add(it.Line, "floor rule "+r+" excluded")
		}
	}
	for _, it := range f.Disabled {
		for _, r := range floorHits(it.Name, floor) {
			add(it.Line, "floor rule "+r+" disabled in Rules")
		}
	}
	if f.HasInclude {
		for _, r := range floor {
			if !includedBy(f.Include, r) {
				add(f.IncludeLine, "floor rule "+r+" dropped from IncludeRules")
			}
		}
	}
	for _, it := range f.Narrowing {
		add(it.Line, "settings "+it.Name+" narrows the floor rules")
	}
	return out
}

// floorHits returns the floor rules a name or wildcard pattern covers, case-insensitively.
func floorHits(pattern string, floor []string) []string {
	var hits []string
	for _, r := range floor {
		if psdMatch(pattern, r) {
			hits = append(hits, r)
		}
	}
	return hits
}

func includedBy(items []psdItem, rule string) bool {
	for _, it := range items {
		if psdMatch(it.Name, rule) {
			return true
		}
	}
	return false
}

// psdBadPattern returns the first name that is no valid wildcard pattern, or "".
func psdBadPattern(names []string) string {
	for _, n := range names {
		if _, err := path.Match(strings.ToLower(n), ""); err != nil {
			return n
		}
	}
	return ""
}

func psdMatch(pattern, name string) bool {
	ok, err := path.Match(strings.ToLower(pattern), strings.ToLower(name))
	return err == nil && ok
}
