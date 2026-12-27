package sensitiverefs

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/BurntSushi/toml"
)

// This file applies the pattern config and the name list to free text (a title, a body, a
// comment) in Go. It evaluates the same regexes gitleaks uses (RE2 in both); that is
// deliberately no second gitleaks run per write. Only the subset of the gitleaks config that
// Check also reads is understood: rule id and regex, and the regexes of allowlists. A config
// that uses more makes NewTextChecker fail instead of silently refusing more than a push does.

// Field is one named piece of text to check: "title", "body", "comment", ...
type Field struct{ Name, Text string }

// TextFinding is a hit on one line of a field. It carries the field, the 1-based line and the
// kind (a rule id or the kind of a name), never the text.
type TextFinding struct {
	Field string
	Line  int
	Kind  string
}

// String is "field:line: kind", never the text.
func (f TextFinding) String() string { return fmt.Sprintf("%s:%d: %s", f.Field, f.Line, f.Kind) }

type textRule struct {
	id        string
	re        *regexp.Regexp
	allowlist []*regexp.Regexp
}

// TextChecker holds the compiled rules and names.
type TextChecker struct {
	rules []textRule
	names []matcher
}

type allowlistCfg struct {
	Regexes     []string `toml:"regexes"`
	Stopwords   []string `toml:"stopwords"`
	RegexTarget string   `toml:"regexTarget"`
	Paths       []string `toml:"paths"`
	Condition   string   `toml:"condition"`
	TargetRules []string `toml:"targetRules"`
}

// unread reports a key of an allowlist that Check does not read.
func (a allowlistCfg) unread() bool {
	return len(a.Stopwords) > 0 || a.RegexTarget != "" || len(a.Paths) > 0 || a.Condition != "" || len(a.TargetRules) > 0
}

type ruleCfg struct {
	ID          string         `toml:"id"`
	Regex       string         `toml:"regex"`
	Keywords    []string       `toml:"keywords"`
	SecretGroup int            `toml:"secretGroup"`
	Path        string         `toml:"path"`
	Entropy     float64        `toml:"entropy"`
	Allowlist   *allowlistCfg  `toml:"allowlist"`
	Allowlists  []allowlistCfg `toml:"allowlists"`
}

type textConfig struct {
	Allowlist  *allowlistCfg  `toml:"allowlist"`
	Allowlists []allowlistCfg `toml:"allowlists"`
	Rules      []ruleCfg      `toml:"rules"`
}

// NewTextChecker loads cfg (refusing what Check refuses: a missing config, an invalid rule
// regex, a .gitleaksignore entry for a rule) and compiles names. No error holds a regex, a
// name or a value; a rule is named by its id.
func NewTextChecker(root, cfg string, names []Name) (*TextChecker, error) {
	if _, err := checkConfig(root, cfg); err != nil {
		return nil, err
	}
	var c textConfig
	if _, err := toml.DecodeFile(cfg, &c); err != nil {
		return nil, fmt.Errorf("pattern config %s is not valid TOML", filepath.Base(cfg))
	}
	global, err := compileAllowlists("the global allowlist", c.Allowlist, c.Allowlists)
	if err != nil {
		return nil, err
	}
	tc := &TextChecker{}
	for _, r := range c.Rules {
		tr, ok, err := compileRule(r, global)
		if err != nil {
			return nil, err
		}
		if ok {
			tc.rules = append(tc.rules, tr)
		}
	}
	tc.names, err = compileNames(names)
	if err != nil {
		return nil, err
	}
	return tc, nil
}

// unread reports a key of a rule that Check does not read and that makes gitleaks stricter or
// narrower than the plain regex.
func (r ruleCfg) unread() bool {
	return len(r.Keywords) > 0 || r.SecretGroup != 0 || r.Path != "" || r.Entropy != 0
}

// compileRule compiles one rule with the global allowlist regexes; ok is false for a rule
// without a regex (a path-only rule), which the text check skips.
func compileRule(r ruleCfg, global []*regexp.Regexp) (textRule, bool, error) {
	if r.Regex == "" {
		return textRule{}, false, nil
	}
	if r.unread() {
		return textRule{}, false, fmt.Errorf("pattern config: rule %q uses keywords, secretGroup, path or entropy, which sensitive-refs does not read", r.ID)
	}
	re, err := regexp.Compile(r.Regex)
	if err != nil {
		return textRule{}, false, fmt.Errorf("pattern config: the regex of rule %q does not compile in Go", r.ID)
	}
	own, err := compileAllowlists(fmt.Sprintf("rule %q", r.ID), r.Allowlist, r.Allowlists)
	if err != nil {
		return textRule{}, false, err
	}
	return textRule{id: r.ID, re: re, allowlist: append(append([]*regexp.Regexp{}, global...), own...)}, true, nil
}

// compileAllowlists compiles the regexes of a legacy single allowlist and of the allowlists of
// one owner (a rule or the config); owner names it in an error.
func compileAllowlists(owner string, single *allowlistCfg, list []allowlistCfg) ([]*regexp.Regexp, error) {
	all := list
	if single != nil {
		all = append([]allowlistCfg{*single}, list...)
	}
	var out []*regexp.Regexp
	for _, a := range all {
		if a.unread() {
			return nil, fmt.Errorf("pattern config: an allowlist of %s uses a key that sensitive-refs does not read", owner)
		}
		for _, s := range a.Regexes {
			re, err := regexp.Compile(s)
			if err != nil {
				return nil, fmt.Errorf("pattern config: an allowlist regex of %s does not compile in Go", owner)
			}
			out = append(out, re)
		}
	}
	return out, nil
}

// Check scans each line of each field. skip, when not nil, drops a line for the patterns (not
// for the names). A pattern hit whose value an allowlist regex matches does not count.
func (c *TextChecker) Check(fields []Field, skip func(field string, line string) bool) []TextFinding {
	var out []TextFinding
	for _, f := range fields {
		for i, line := range strings.Split(f.Text, "\n") {
			line = strings.TrimSuffix(line, "\r")
			for _, kind := range c.kinds(f.Name, line, skip) {
				out = append(out, TextFinding{Field: f.Name, Line: i + 1, Kind: kind})
			}
		}
	}
	return out
}

// kinds lists the rule ids and name kinds that hit line; skip drops the patterns only.
func (c *TextChecker) kinds(field, line string, skip func(field string, line string) bool) []string {
	var out []string
	if skip == nil || !skip(field, line) {
		for _, r := range c.rules {
			if r.hits(line) {
				out = append(out, r.id)
			}
		}
	}
	for _, n := range c.names {
		if n.re.MatchString(line) {
			out = append(out, n.kind)
		}
	}
	return out
}

// hits reports a match of the rule on line that no allowlist regex matches.
func (r textRule) hits(line string) bool {
	for _, m := range r.re.FindAllString(line, -1) {
		if !r.allowed(m) {
			return true
		}
	}
	return false
}

func (r textRule) allowed(value string) bool {
	for _, a := range r.allowlist {
		if a.MatchString(value) {
			return true
		}
	}
	return false
}
