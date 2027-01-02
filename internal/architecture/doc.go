package architecture

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/CorneeldH/lighthouse/internal/agentsmd"
)

// Entry is one scalar of a front matter list.
type Entry struct {
	Value string
	Line  int // 1-based line in the file
}

// PathEntry is one hand-written path with its one-line summary. Affects is false when the
// front matter says `affects: false`: a change there does not make the area affected.
type PathEntry struct {
	Path, Summary string
	Line          int
	Affects       bool
}

// FactoryEntry is one item of the hand-written on_the_way or repo_only list of factory.md.
// Issue is the raw value ("" when absent; validated by the check); Text is the summary of an
// on_the_way item or the reason of a repo_only item.
type FactoryEntry struct {
	Path, Issue, Text string
	Line              int
}

const notAListFmt = "front matter: %s is not a list"

// factoryFile is the doc that holds the factory lists; it is no area doc.
const factoryFile = "factory.md"

// FrontMatter is the YAML header of a doc.
type FrontMatter struct {
	Area             string
	Summary          string
	SummaryLine      int  // 0 when the key is absent
	SummaryMultiline bool // literal/folded style, or the value takes more than its own line
	Packages, Skills []Entry
	Paths            []PathEntry
	OnTheWay         []FactoryEntry
	RepoOnly         []FactoryEntry
}

// Doc is one parsed architecture doc.
type Doc struct {
	Path       string   // relative to root, slash-separated
	Lines      []string // the file split on "\n", "\r" trimmed, no trailing empty line
	Front      FrontMatter
	BodyStart  int // index in Lines of the first line after the front matter
	BlockBegin int // 1-based line of the begin marker; 0 when absent
	BlockEnd   int // 1-based line of the end marker; 0 when absent
}

// Heading is a heading or bullet with its 1-based line.
type Heading struct {
	Text string
	Line int
}

// ParseDoc parses one doc; the error (COULD NOT CHECK) is unparsable YAML, an unknown front
// matter key, or markers that are unbalanced, nested or doubled.
func ParseDoc(rel string, content []byte) (*Doc, error) {
	d := &Doc{Path: rel}
	text := strings.TrimSuffix(string(content), "\n")
	if text != "" || len(content) > 0 {
		d.Lines = strings.Split(text, "\n")
		for i, l := range d.Lines {
			d.Lines[i] = strings.TrimSuffix(l, "\r")
		}
	}
	if len(d.Lines) > 0 && d.Lines[0] == "---" {
		end := -1
		for i := 1; i < len(d.Lines); i++ {
			if d.Lines[i] == "---" {
				end = i
				break
			}
		}
		if end < 0 {
			return nil, fmt.Errorf("%s: front matter is not closed", rel)
		}
		if err := d.parseFront(end); err != nil {
			return nil, fmt.Errorf("%s: %w", rel, err)
		}
		d.BodyStart = end + 1
	}
	if err := d.findMarkers(); err != nil {
		return nil, fmt.Errorf("%s: %w", rel, err)
	}
	return d, nil
}

// parseFront decodes Lines[1:end]; end is the index of the closing "---".
func (d *Doc) parseFront(end int) error {
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(strings.Join(d.Lines[1:end], "\n")), &doc); err != nil {
		return fmt.Errorf("front matter: %w", err)
	}
	if doc.Kind == 0 {
		return nil
	}
	m := doc.Content[0]
	if m.Kind != yaml.MappingNode {
		return fmt.Errorf("front matter is not a mapping")
	}
	closing := end + 1 // 1-based line of the closing "---"
	for i := 0; i+1 < len(m.Content); i += 2 {
		k, v := m.Content[i], m.Content[i+1]
		switch k.Value {
		case "area":
			d.Front.Area = v.Value
		case "summary":
			d.setSummary(m, i, closing)
		case "packages", "skills", "on_the_way", "repo_only":
			if err := d.parseList(k.Value, v); err != nil {
				return err
			}
		case "paths":
			if err := d.parsePaths(v); err != nil {
				return err
			}
		default:
			return fmt.Errorf("front matter line %d: unknown key %q", k.Line+1, k.Value)
		}
	}
	return nil
}

// setSummary reads the summary at key index i of mapping m; closing is the 1-based line of the closing "---".
func (d *Doc) setSummary(m *yaml.Node, i, closing int) {
	k, v := m.Content[i], m.Content[i+1]
	d.Front.Summary = v.Value
	d.Front.SummaryLine = k.Line + 1
	next := closing
	if i+2 < len(m.Content) {
		next = m.Content[i+2].Line + 1
	}
	d.Front.SummaryMultiline = v.Style&(yaml.LiteralStyle|yaml.FoldedStyle) != 0 || next != d.Front.SummaryLine+1 ||
		strings.ContainsAny(v.Value, "\r\n")
}

// parsePaths appends the entries of the paths list v to Front.Paths.
func (d *Doc) parsePaths(v *yaml.Node) error {
	if v.Kind != yaml.SequenceNode {
		return fmt.Errorf("front matter: paths is not a list")
	}
	for _, item := range v.Content {
		pe, err := pathEntry(item)
		if err != nil {
			return err
		}
		d.Front.Paths = append(d.Front.Paths, pe)
	}
	return nil
}

// pathEntry decodes one item of the paths list.
func pathEntry(item *yaml.Node) (PathEntry, error) {
	if item.Kind != yaml.MappingNode {
		return PathEntry{}, fmt.Errorf("front matter line %d: a paths entry is not a mapping", item.Line+1)
	}
	pe := PathEntry{Line: item.Line + 1, Affects: true}
	for j := 0; j+1 < len(item.Content); j += 2 {
		switch pk := item.Content[j]; pk.Value {
		case "path":
			pe.Path = item.Content[j+1].Value
		case "summary":
			pe.Summary = item.Content[j+1].Value
		case "affects":
			v := item.Content[j+1]
			if err := v.Decode(&pe.Affects); err != nil {
				return PathEntry{}, fmt.Errorf("front matter line %d: affects is not a boolean", v.Line+1)
			}
		default:
			return PathEntry{}, fmt.Errorf("front matter line %d: unknown paths key %q", pk.Line+1, pk.Value)
		}
	}
	return pe, nil
}

// parseList reads the list key (packages, skills, on_the_way or repo_only) with node v into Front.
func (d *Doc) parseList(key string, v *yaml.Node) error {
	var err error
	switch key {
	case "packages":
		d.Front.Packages, err = entries(v, key)
	case "skills":
		d.Front.Skills, err = entries(v, key)
	case "on_the_way":
		d.Front.OnTheWay, err = factoryEntries(v, key, "summary")
	default:
		d.Front.RepoOnly, err = factoryEntries(v, key, "reason")
	}
	return err
}

// factoryEntry decodes one item of a factory list.
func factoryEntry(item *yaml.Node, key, textKey string) (FactoryEntry, error) {
	if item.Kind != yaml.MappingNode {
		return FactoryEntry{}, fmt.Errorf("front matter line %d: a %s entry is not a mapping", item.Line+1, key)
	}
	fe := FactoryEntry{Line: item.Line + 1}
	for j := 0; j+1 < len(item.Content); j += 2 {
		k, val := item.Content[j], item.Content[j+1]
		switch k.Value {
		case "path":
			fe.Path = val.Value
		case "issue":
			fe.Issue = val.Value
		case textKey:
			fe.Text = val.Value
		default:
			return FactoryEntry{}, fmt.Errorf("front matter line %d: unknown %s key %q", k.Line+1, key, k.Value)
		}
	}
	return fe, nil
}

// factoryEntries decodes the list key of factory.md; textKey is the one key besides path and
// issue that list takes (summary or reason).
func factoryEntries(v *yaml.Node, key, textKey string) ([]FactoryEntry, error) {
	if v.Kind != yaml.SequenceNode {
		return nil, fmt.Errorf(notAListFmt, key)
	}
	var out []FactoryEntry
	for _, item := range v.Content {
		fe, err := factoryEntry(item, key, textKey)
		if err != nil {
			return nil, err
		}
		out = append(out, fe)
	}
	return out, nil
}

func entries(v *yaml.Node, key string) ([]Entry, error) {
	if v.Kind != yaml.SequenceNode {
		return nil, fmt.Errorf(notAListFmt, key)
	}
	var out []Entry
	for _, item := range v.Content {
		if item.Kind != yaml.ScalarNode {
			return nil, fmt.Errorf("front matter line %d: a %s entry is not a string", item.Line+1, key)
		}
		out = append(out, Entry{item.Value, item.Line + 1})
	}
	return out, nil
}

func (d *Doc) findMarkers() error {
	begin, end := agentsmd.Begin("architecture"), agentsmd.End("architecture")
	for i := d.BodyStart; i < len(d.Lines); i++ {
		switch strings.TrimSpace(d.Lines[i]) {
		case begin:
			if d.BlockBegin != 0 {
				return fmt.Errorf("line %d: second begin marker (first on line %d)", i+1, d.BlockBegin)
			}
			d.BlockBegin = i + 1
		case end:
			if d.BlockBegin == 0 {
				return fmt.Errorf("line %d: end marker without a begin marker", i+1)
			}
			if d.BlockEnd != 0 {
				return fmt.Errorf("line %d: second end marker (first on line %d)", i+1, d.BlockEnd)
			}
			d.BlockEnd = i + 1
		}
	}
	if d.BlockBegin != 0 && d.BlockEnd == 0 {
		return fmt.Errorf("line %d: begin marker without an end marker", d.BlockBegin)
	}
	return nil
}

// isDocFile is whether e is a markdown file ReadDocs reads: factory.md is read by ReadFactory.
func isDocFile(e os.DirEntry) bool {
	return !e.IsDir() && strings.HasSuffix(e.Name(), ".md") && e.Name() != factoryFile
}

// ReadFactory reads <Dir>/factory.md; nil, nil when the file is absent or Dir is off.
func ReadFactory(root string, cfg Config) (*Doc, error) {
	if cfg.Dir == "" {
		return nil, nil
	}
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(cfg.Dir), factoryFile))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return ParseDoc(path.Join(cfg.Dir, factoryFile), b)
}

// IsPart is whether d is a part doc: a doc of an area that sits next to its main doc, named
// <area>-<topic>.md, with front matter area set to the area it belongs to.
func (d *Doc) IsPart() bool { return d.Front.Area != "" && d.Front.Area != areaName(d) }

// ReadDocs reads <Dir>/README.md (nil when absent) and every other <Dir>/*.md except factory.md,
// sorted by Path. Part docs (see IsPart) are returned in parts, not in areas.
func ReadDocs(root string, cfg Config) (system *Doc, areas []*Doc, parts []*Doc, err error) {
	if cfg.Dir == "" {
		return nil, nil, nil, nil
	}
	dir := filepath.Join(root, filepath.FromSlash(cfg.Dir))
	ents, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil, nil, nil
	}
	if err != nil {
		return nil, nil, nil, err
	}
	for _, e := range ents {
		if !isDocFile(e) {
			continue
		}
		d, err := readDocFile(dir, cfg.Dir, e.Name())
		if err != nil {
			return nil, nil, nil, err
		}
		switch {
		case e.Name() == "README.md":
			system = d
		case d.IsPart():
			parts = append(parts, d)
		default:
			areas = append(areas, d)
		}
	}
	sort.Slice(areas, func(i, j int) bool { return areas[i].Path < areas[j].Path })
	sort.Slice(parts, func(i, j int) bool { return parts[i].Path < parts[j].Path })
	return system, areas, parts, nil
}

// readDocFile parses the doc <dir>/<name> (dir absolute), whose Path is <rel>/<name>.
func readDocFile(dir, rel, name string) (*Doc, error) {
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return nil, err
	}
	return ParseDoc(path.Join(rel, name), b)
}

// prose calls fn for each 1-based line outside the front matter, the block and fenced code;
// fence is true for the fence lines themselves, which are not prose either.
func (d *Doc) prose(fn func(line int, text string)) {
	var open fence
	for i := d.BodyStart; i < len(d.Lines); i++ {
		n := i + 1
		if d.BlockBegin != 0 && n >= d.BlockBegin && n <= d.BlockEnd {
			continue
		}
		t := strings.TrimSpace(d.Lines[i])
		if open.n == 0 {
			if f := openingFence(t); f.n > 0 {
				open = f
				continue
			}
		} else {
			if open.closes(t) {
				open = fence{}
			}
			continue
		}
		fn(n, d.Lines[i])
	}
}

// fence is an open code fence: its character and the length of its opening run.
type fence struct {
	char byte
	n    int
}

// fenceRun is the length of the leading run of c in t.
func fenceRun(t string, c byte) int {
	n := 0
	for n < len(t) && t[n] == c {
		n++
	}
	return n
}

// openingFence is the fence t opens (n is 0 when it opens none): three or more backticks or
// tildes; an info string is allowed.
func openingFence(t string) fence {
	if t == "" || (t[0] != '`' && t[0] != '~') {
		return fence{}
	}
	if n := fenceRun(t, t[0]); n >= 3 {
		return fence{t[0], n}
	}
	return fence{}
}

// closes is whether t closes f: the same character, at least as long, and nothing after it.
func (f fence) closes(t string) bool {
	n := fenceRun(t, f.char)
	return n >= f.n && n == len(t)
}

// Words is the number of words in the prose of d: outside the front matter, the block and fenced
// code, and without table lines (lines that start with a pipe).
func (d *Doc) Words() int {
	n := 0
	d.prose(func(_ int, text string) {
		if t := strings.TrimSpace(text); !strings.HasPrefix(t, "|") {
			n += len(strings.Fields(t))
		}
	})
	return n
}

// ProseLines reports each line outside the front matter, the block and fenced code, 1-based.
func (d *Doc) ProseLines(fn func(line int, text string)) { d.prose(fn) }

// Headings is every "## " line outside the front matter, the block and fenced code.
func (d *Doc) Headings() []Heading {
	var out []Heading
	d.prose(func(n int, t string) {
		if s, ok := strings.CutPrefix(t, "## "); ok {
			out = append(out, Heading{strings.TrimSpace(s), n})
		}
	})
	return out
}

// Section is the 1-based line range after the "## " heading that matches one of variants, up
// to the next "## " heading; ok is false when there is none.
func (d *Doc) Section(variants []string) (from, to int, ok bool) {
	hs := d.Headings()
	for i, h := range hs {
		for _, v := range variants {
			if strings.EqualFold(h.Text, strings.TrimSpace(v)) {
				to = len(d.Lines)
				if i+1 < len(hs) {
					to = hs[i+1].Line - 1
				}
				return h.Line + 1, to, true
			}
		}
	}
	return 0, 0, false
}

// Bullets is every top-level "- " bullet between two 1-based lines; Text is the bullet with its
// continuation lines joined by a space, Line its first line.
func (d *Doc) Bullets(from, to int) []Heading {
	var out []Heading
	cur := -1
	d.prose(func(n int, t string) {
		if n < from || n > to {
			return
		}
		switch {
		case strings.HasPrefix(t, "- "):
			out = append(out, Heading{strings.TrimSpace(t[2:]), n})
			cur = n
		case cur >= 0 && n == cur+1 && (strings.HasPrefix(t, " ") || strings.HasPrefix(t, "\t")) && strings.TrimSpace(t) != "":
			out[len(out)-1].Text += " " + strings.TrimSpace(t)
			cur = n
		default:
			cur = -1
		}
	})
	return out
}

// Paragraph is a run of prose lines: Line is its first 1-based line, Words its word count.
type Paragraph struct {
	Line, Words int
}

// listMarker matches the start of a list item after its indentation.
var listMarker = regexp.MustCompile(`^([-*]|\d+\.) `)

// Paragraphs is the paragraphs of d: runs of adjacent prose lines. A blank line, a heading, a
// table line, a fence or the block ends one. Every list item starts its own paragraph, a nested
// one too; indented continuation lines belong to the item above them.
func (d *Doc) Paragraphs() []Paragraph {
	var out []Paragraph
	last := -1 // the line of the previous paragraph line, -1 when no paragraph is open
	d.prose(func(n int, text string) {
		t := strings.TrimSpace(text)
		if t == "" || strings.HasPrefix(t, "#") || strings.HasPrefix(t, "|") {
			last = -1
			return
		}
		if last != n-1 || listMarker.MatchString(t) {
			out = append(out, Paragraph{Line: n})
		}
		out[len(out)-1].Words += len(strings.Fields(t))
		last = n
	})
	return out
}
