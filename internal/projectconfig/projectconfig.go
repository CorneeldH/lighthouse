// Package projectconfig fills in lighthouse.toml without rewriting it (spec, init punt 2).
//
// Missing tables and keys are added as text: a missing table at the end, a missing key
// after the last key line of its table. Comments, order and any unknown table stay
// exactly as they are. A key whose table is not a plain `[name]` section (inline, dotted
// or only implied by a subtable) is not placed but reported, to be added by hand.
package projectconfig

import (
	"bytes"
	"errors"
	"fmt"
	"path"
	"regexp"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"
)

// KV is one key with its value as a TOML literal, such as `"en"`.
type KV struct {
	Key   string
	Value string
}

// Table is a table with the keys it should have.
type Table struct {
	Name string
	Keys []KV
}

// header matches a table or array-of-tables header line.
var header = regexp.MustCompile(`^\s*\[\[?\s*[A-Za-z0-9_."' -]+\s*\]\]?\s*(#.*)?$`)

// AppendMissing adds to existing what want has and existing lacks. added lists the
// keys it inserted, manual the missing keys it could not place safely.
func AppendMissing(existing []byte, want []Table) (out []byte, added []string, manual []string, err error) {
	var parsed map[string]any
	md, err := toml.Decode(string(existing), &parsed)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("lighthouse.toml: not valid TOML: %w", err)
	}
	text := string(existing)
	var tail strings.Builder
	for _, t := range want {
		missing := missingKeys(md, t)
		if len(missing) == 0 {
			continue
		}
		if !md.IsDefined(strings.Split(t.Name, ".")...) {
			added = append(added, writeNewTable(&tail, t.Name, missing)...)
			continue
		}
		var ok bool
		text, ok = insertInSection(text, t.Name, missing)
		if ok {
			added = append(added, qualified(t.Name, missing)...)
		} else {
			manual = append(manual, qualified(t.Name, missing)...)
		}
	}
	text = withTail(text, tail.String())
	var check map[string]any
	if _, err := toml.Decode(text, &check); err != nil {
		return nil, nil, nil, fmt.Errorf("lighthouse.toml: adding %s would break the file: %w", strings.Join(added, ", "), err)
	}
	if text == string(existing) {
		return existing, added, manual, nil
	}
	return []byte(text), added, manual, nil
}

// missingKeys is the keys of t that md does not define, in order.
func missingKeys(md toml.MetaData, t Table) []KV {
	path := strings.Split(t.Name, ".")
	var missing []KV
	for _, kv := range t.Keys {
		if !md.IsDefined(append(append([]string{}, path...), kv.Key)...) {
			missing = append(missing, kv)
		}
	}
	return missing
}

// writeNewTable writes the table name with keys to tail and returns the keys it wrote as
// table.key names.
func writeNewTable(tail *strings.Builder, name string, keys []KV) []string {
	tail.WriteString("[" + name + "]\n")
	for _, kv := range keys {
		tail.WriteString(kv.Key + " = " + kv.Value + "\n")
	}
	tail.WriteString("\n")
	return qualified(name, keys)
}

// qualified is the keys as table.key names.
func qualified(name string, keys []KV) []string {
	names := make([]string, len(keys))
	for i, kv := range keys {
		names[i] = name + "." + kv.Key
	}
	return names
}

// withTail puts the new tables after text, a blank line between; without new tables it is text.
func withTail(text, tail string) string {
	if tail == "" {
		return text
	}
	if text != "" {
		if !strings.HasSuffix(text, "\n") {
			text += "\n"
		}
		text += "\n"
	}
	return text + strings.TrimSuffix(tail, "\n")
}

// insertInSection puts keys after the last key line of the `[name]` section. It reports
// false when the file has no such header line.
func insertInSection(text, name string, keys []KV) (string, bool) {
	own := regexp.MustCompile(`^\s*\[\s*` + regexp.QuoteMeta(name) + `\s*\]\s*(#.*)?$`)
	lines := strings.SplitAfter(text, "\n")
	start := -1
	for i, l := range lines {
		if own.MatchString(strings.TrimRight(l, "\r\n")) {
			start = i
			break
		}
	}
	if start < 0 {
		return text, false
	}
	end := len(lines)
	for i := start + 1; i < len(lines); i++ {
		if header.MatchString(strings.TrimRight(lines[i], "\r\n")) {
			end = i
			break
		}
	}
	last := start
	for i := start + 1; i < end; i++ {
		trimmed := strings.TrimSpace(lines[i])
		if trimmed != "" && !strings.HasPrefix(trimmed, "#") {
			last = i
		}
	}
	var ins bytes.Buffer
	if !strings.HasSuffix(lines[last], "\n") {
		ins.WriteString("\n")
	}
	for _, kv := range keys {
		ins.WriteString(kv.Key + " = " + kv.Value + "\n")
	}
	out := strings.Join(lines[:last+1], "") + ins.String() + strings.Join(lines[last+1:], "")
	return out, true
}

// Forge is the forge a remote points at. Host is empty for github.com and gitlab.com;
// it is the hostname (no port) of a self-hosted GitLab otherwise.
type Forge struct{ Kind, Repo, Host string }

var (
	repoPart = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
	hostName = regexp.MustCompile(`^[A-Za-z0-9.-]+$`)
	// remoteForms split a remote URL into host and path: https (optional port), scp and
	// ssh:// (optional port). The host is compared afterwards, never put in a pattern.
	remoteForms = []*regexp.Regexp{
		regexp.MustCompile(`^https?://([^/@:]+)(?::\d+)?/(.+?)(?:\.git)?/?$`),
		regexp.MustCompile(`^git@([^/:]+):(.+?)(?:\.git)?$`),
		regexp.MustCompile(`^ssh://git@([^/:]+)(?::\d+)?/(.+?)(?:\.git)?/?$`),
	}
)

// ForgeFromRemote reads the forge and repo path from a remote URL. A GitHub path is
// exactly owner/name; a GitLab path (gitlab.com or a host in gitlabHosts) has at least
// two segments. Every segment must match repoPart. Hosts compare case-insensitively; an
// entry of gitlabHosts that is not a hostname is ignored.
func ForgeFromRemote(remoteURL string, gitlabHosts []string) (Forge, bool) {
	for _, re := range remoteForms {
		m := re.FindStringSubmatch(remoteURL)
		if m == nil {
			continue
		}
		host := strings.ToLower(m[1])
		segments := strings.Split(m[2], "/")
		for _, seg := range segments {
			if !repoPart.MatchString(seg) {
				return Forge{}, false
			}
		}
		switch {
		case host == "github.com":
			if len(segments) != 2 {
				return Forge{}, false
			}
			return Forge{Kind: "github", Repo: m[2]}, true
		case host == "gitlab.com" && len(segments) >= 2:
			return Forge{Kind: "gitlab", Repo: m[2]}, true
		case len(segments) >= 2:
			for _, h := range gitlabHosts {
				if hostName.MatchString(h) && strings.ToLower(h) == host {
					return Forge{Kind: "gitlab", Repo: m[2], Host: host}, true
				}
			}
		}
		return Forge{}, false
	}
	return Forge{}, false
}

// CoreTables are the tables pack/core proposes: [project] always, [forge] when the
// repo has a recognised remote.
func CoreTables(f Forge, haveRepo bool) []Table {
	tables := []Table{{Name: "project", Keys: []KV{{Key: "language", Value: `"en"`}}}}
	if haveRepo {
		keys := []KV{
			{Key: "kind", Value: strconv.Quote(f.Kind)},
			{Key: "repo", Value: strconv.Quote(f.Repo)},
		}
		if f.Host != "" {
			keys = append(keys, KV{Key: "host", Value: strconv.Quote(f.Host)})
		}
		tables = append(tables, Table{Name: "forge", Keys: keys})
	}
	return tables
}

// DefaultLabelsPath is where `init --labels` puts the taxonomy file when lighthouse.toml
// has no [paths] labels. It is a path in the target repository, not a file Go reads here.
var DefaultLabelsPath = path.Join("docs", "developer", "labels.md")

// Default paths of the direction documents, for a repository that wants them and sets none.
// They are paths in the target repository, not files Go reads here.
var (
	DefaultStrategyPath = path.Join("docs", "developer", "strategie.md")
	DefaultTenetsPath   = path.Join("docs", "developer", "uitgangspunten.md")
	DefaultAreasPath    = path.Join("docs", "developer", "areas")
)

// DirectionTables are the [paths] keys of the direction documents, with the default paths;
// AppendMissing adds only the keys a lighthouse.toml lacks.
func DirectionTables() []Table {
	return []Table{{Name: "paths", Keys: []KV{
		{Key: "strategy", Value: strconv.Quote(DefaultStrategyPath)},
		{Key: "tenets", Value: strconv.Quote(DefaultTenetsPath)},
		{Key: "areas", Value: strconv.Quote(DefaultAreasPath)},
	}}}
}

// DefaultGlossaryPath is where `init` seeds the glossary when lighthouse.toml has no
// [paths] glossary. It is a path in the target repository, not a file Go reads here.
var DefaultGlossaryPath = path.Join("docs", "glossary.md")

// GlossaryTables is the [paths] key of the glossary, with the default path; AppendMissing
// adds it only when a lighthouse.toml lacks it.
func GlossaryTables() []Table {
	return []Table{{Name: "paths", Keys: []KV{
		{Key: "glossary", Value: strconv.Quote(DefaultGlossaryPath)},
	}}}
}

// WorkTables are the [paths] keys that move the specs and plans to the ignored work directory;
// only init writes them, the defaults of the config readers stay the old docs folders, and
// AppendMissing leaves a value the repo already sets.
func WorkTables() []Table {
	return []Table{{Name: "paths", Keys: []KV{
		{Key: "specs", Value: `".lighthouse/work/specs"`},
		{Key: "plans", Value: `".lighthouse/work/plans"`},
	}}}
}

// LabelTables are the tables `init --labels` proposes: [paths] labels and [labels]
// with the defaults of the config reader (internal/config). No area_prefix: a fresh repo has
// no area labels, and a prefix without them makes write-issue demand a label that cannot exist;
// the repo sets it once it has filled in the Areas table.
func LabelTables(path string) []Table {
	return []Table{
		{Name: "paths", Keys: []KV{{Key: "labels", Value: strconv.Quote(path)}}},
		{Name: "labels", Keys: []KV{
			{Key: "blocked_issue", Value: `"blocked-issue"`},
			{Key: "blocked_external", Value: `"blocked-external"`},
			{Key: "needs_session", Value: `"needs-session"`},
			{Key: "needs_action", Value: `"needs-action"`},
		}},
	}
}

var (
	fragmentHeader = regexp.MustCompile(`^\[([a-z_]+(?:\.[a-z_]+)*)\]$`)
	fragmentKey    = regexp.MustCompile(`^([a-z_]+)\s*=\s*(.*)$`)
)

// ParseFragment reads the lighthouse.toml.fragment of a package (plan M0 (c),
// design choice 4): `[table]` header lines and one-line `key = value` lines, plus
// comments and blank lines, which are dropped. Each value is kept as it is written, so
// AppendMissing can insert it without rewriting it. Every error names the line.
func ParseFragment(data []byte) ([]Table, error) {
	var tables []Table
	seen := map[string]bool{} // table names and table.key paths
	header := 0               // line of the current table's header
	closeTable := func() error {
		if len(tables) > 0 && len(tables[len(tables)-1].Keys) == 0 {
			return fmt.Errorf("line %d: table [%s] has no keys", header, tables[len(tables)-1].Name)
		}
		return nil
	}
	for i, raw := range strings.Split(string(data), "\n") {
		n := i + 1
		line := strings.TrimSpace(strings.TrimSuffix(raw, "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if m := fragmentHeader.FindStringSubmatch(line); m != nil {
			if err := closeTable(); err != nil {
				return nil, err
			}
			if seen[m[1]] {
				return nil, fmt.Errorf("line %d: [%s] is already defined", n, m[1])
			}
			seen[m[1]] = true
			tables = append(tables, Table{Name: m[1]})
			header = n
			continue
		}
		m := fragmentKey.FindStringSubmatch(line)
		switch {
		case m == nil:
			return nil, fmt.Errorf("line %d: not a [table] header or a key = value line", n)
		case len(tables) == 0:
			return nil, fmt.Errorf("line %d: key %s before the first [table]", n, m[1])
		}
		t := &tables[len(tables)-1]
		path := t.Name + "." + m[1]
		if seen[path] {
			return nil, fmt.Errorf("line %d: %s is already defined", n, path)
		}
		value := strings.TrimSpace(m[2])
		if !oneValue(value) {
			return nil, fmt.Errorf("line %d: %s: the value is not one TOML value on one line, without a comment", n, path)
		}
		seen[path] = true
		t.Keys = append(t.Keys, KV{Key: m[1], Value: value})
	}
	if err := closeTable(); err != nil {
		return nil, err
	}
	// The whole fragment must be TOML too: this catches a table that is also a key,
	// such as [t] a = 1 with [t.a].
	var v map[string]any
	if _, err := toml.Decode(string(data), &v); err != nil {
		var pe toml.ParseError
		if errors.As(err, &pe) {
			return nil, fmt.Errorf("line %d: %s", pe.Position.Line, pe.Message)
		}
		return nil, err
	}
	return tables, nil
}

// oneValue reports whether value is exactly one TOML value. Inside an array, a trailing
// comment would swallow the closing bracket, so `[value]` fails for one.
func oneValue(value string) bool {
	if value == "" {
		return false
	}
	var v map[string]any
	_, err := toml.Decode("v = ["+value+"]", &v)
	return err == nil
}

// afterLeadingComments is the index after a block of comment lines at the start of the file
// that a blank line or the end of the top section closes. A comment that sits directly above
// the first table header belongs to that table, so then it is 0.
func afterLeadingComments(lines []string, top int) int {
	i := 0
	for i < top && strings.HasPrefix(strings.TrimSpace(lines[i]), "#") {
		i++
	}
	if i < top && strings.TrimSpace(lines[i]) != "" {
		return 0
	}
	if i == top && top < len(lines) {
		return 0 // the block runs straight into a header
	}
	return i
}

// SetTopLevel sets the top-level key to value, a TOML literal such as `"light"`. An
// existing top-level line keeps its comment and position; a missing key is inserted
// after the last top-level key line, before the first table header. A key of the same
// name inside a table is left alone. Invalid TOML, before or after, is an error.
func SetTopLevel(existing []byte, key, value string) ([]byte, error) {
	var probe map[string]any
	if _, err := toml.Decode(string(existing), &probe); err != nil {
		return nil, fmt.Errorf("lighthouse.toml: not valid TOML: %w", err)
	}
	lines := strings.SplitAfter(string(existing), "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	top := len(lines) // first header line, or the end
	for i, l := range lines {
		if header.MatchString(strings.TrimRight(l, "\r\n")) {
			top = i
			break
		}
	}
	own := regexp.MustCompile(`^(\s*` + regexp.QuoteMeta(key) + `\s*=\s*)("(?:[^"\\]|\\.)*"|'[^']*'|[^#\r\n]*?)(\s*(?:#.*)?)$`)
	last := -1 // last top-level key line
	replaced := false
	for i := 0; i < top; i++ {
		body := strings.TrimRight(lines[i], "\r\n")
		if m := own.FindStringSubmatch(body); m != nil {
			lines[i] = m[1] + value + m[3] + lines[i][len(body):]
			replaced = true
			break
		}
		if t := strings.TrimSpace(body); t != "" && !strings.HasPrefix(t, "#") {
			last = i
		}
	}
	if !replaced {
		at := last + 1
		if last < 0 {
			at = afterLeadingComments(lines, top)
		}
		if at > 0 && !strings.HasSuffix(lines[at-1], "\n") {
			lines[at-1] += "\n"
		}
		ins := key + " = " + value + "\n"
		attached := at == 0 && at < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[at]), "#")
		if at < len(lines) && (attached || header.MatchString(strings.TrimRight(lines[at], "\r\n"))) {
			ins += "\n" // keep a blank line before a header that follows directly
		}
		lines = append(lines[:at], append([]string{ins}, lines[at:]...)...)
	}
	out := strings.Join(lines, "")
	var check map[string]any
	if _, err := toml.Decode(out, &check); err != nil {
		return nil, fmt.Errorf("lighthouse.toml: setting %s would break the file: %w", key, err)
	}
	return []byte(out), nil
}

// bareKey matches a key name that needs no quotes.
var bareKey = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// keyLiteral is name as it is written on a key line: quoted unless it is a bare key.
func keyLiteral(name string) string {
	if bareKey.MatchString(name) {
		return name
	}
	return strconv.Quote(name)
}

// SetKey sets key (`table.key`) to value, a TOML literal. An existing line keeps its position
// and, for a one-line value, its comment; a multi-line value is replaced as a whole. A missing
// key goes after the last key line of its `[table]`; a missing table goes at the end. A key
// name outside [A-Za-z0-9_-] is written quoted. Invalid TOML, before or after, is an error.
func SetKey(src []byte, key, value string) ([]byte, error) {
	table, name := splitKey(key)
	if table == "" {
		return SetTopLevel(src, name, value)
	}
	var probe map[string]any
	if _, err := toml.Decode(string(src), &probe); err != nil {
		return nil, fmt.Errorf("lighthouse.toml: not valid TOML: %w", err)
	}
	text := string(src)
	lines := strings.Split(text, "\n")
	if first, last, ok := findKey(lines, table, name); ok {
		lines = append(append(lines[:first:first], replaceLine(lines[first], last == first, name, value)), lines[last+1:]...)
		text = strings.Join(lines, "\n")
	} else if out, ok := insertInSection(text, table, []KV{{Key: keyLiteral(name), Value: value}}); ok {
		text = out
	} else {
		var tail strings.Builder
		writeNewTable(&tail, table, []KV{{Key: keyLiteral(name), Value: value}})
		text = withTail(text, tail.String())
	}
	var check map[string]any
	if _, err := toml.Decode(text, &check); err != nil {
		return nil, fmt.Errorf("lighthouse.toml: setting %s would break the file: %w", key, err)
	}
	return []byte(text), nil
}

// replaceLine is the line of a key with a new value. A one-line entry keeps its key token,
// indentation and trailing comment when it can be told apart.
func replaceLine(line string, single bool, name, value string) string {
	if single {
		re := regexp.MustCompile(`^(\s*(?:` + regexp.QuoteMeta(name) + `|"(?:[^"\\]|\\.)*")\s*=\s*)("(?:[^"\\]|\\.)*"|'[^']*'|[^#\r\n]*?)(\s*(?:#.*)?)$`)
		if m := re.FindStringSubmatch(line); m != nil {
			return m[1] + value + m[3]
		}
	}
	return keyLiteral(name) + " = " + value
}
