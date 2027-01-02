package direction

import (
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/protocol"
)

// Direction is the direction of a repo as data: the strategy and one entry per area.
type Direction struct {
	Configured bool      `json:"configured"` // false: none of paths.strategy/tenets/areas set
	Commit     string    `json:"commit"`     // HEAD of root at read time; "" when not a git repo
	Branch     string    `json:"branch"`     // current branch of root; "" when detached or no git
	Dirty      bool      `json:"dirty"`      // a read document differs from HEAD (uncommitted)
	OnOrigin   bool      `json:"on_origin"`  // HEAD is reachable from origin/<default branch>
	Strategy   *Strategy `json:"strategy"`   // null when paths.strategy is unset or unreadable
	Areas      []Area    `json:"areas"`      // sorted by name; [] when none
	Findings   []string  `json:"findings"`   // Check(root); [] when clean
	// DefaultBranch is [forge] default_branch, "main" when unset; "" when not configured.
	DefaultBranch string `json:"default_branch"`
}

// Strategy is the strategy document.
type Strategy struct {
	Path      string  `json:"path"` // repo-relative
	URL       string  `json:"url"`  // blob URL at commit, without anchor; "" when no link
	Diagnosis Section `json:"diagnosis"`
	Audience  []Item  `json:"audience"` // numbered list items
	Policy    []Item  `json:"policy"`
	NotNow    []Item  `json:"not_now"` // with ID "S1", ...
	// The struct-wide override makes the type nullable in the schema (Direction.Strategy is nil
	// without a strategy); huma panics on nullable:"true" on an object field.
	_ struct{} `nullable:"true"`
}

// Area is one area file.
type Area struct {
	Name   string  `json:"name"` // file name without .md
	Path   string  `json:"path"`
	URL    string  `json:"url"` // as Strategy.URL
	Crux   Section `json:"crux"`
	Policy []Item  `json:"policy"`
	NotNow []Item  `json:"not_now"` // with ID "N1", ...; Target is the → <area> neighbour
}

// Section is the text of one section; Text is empty when the section is missing or unfilled.
type Section struct {
	Text string `json:"text"` // whole paragraph(s), markdown as written
	Line int    `json:"line"` // 1-based line of the heading, for the link; 0 when missing
}

// Item is one list item of a section.
type Item struct {
	ID     string `json:"id"`     // "S3", "N1", or "" for policy and audience
	Text   string `json:"text"`   // full text without the bold ID, markdown as written
	Line   int    `json:"line"`   // 1-based line of the item
	Target string `json:"target"` // area after "→", "" when none
}

var leadingID = regexp.MustCompile(`^\*\*([SN]\d+)\*\*\s*`)

// Read reads the direction documents that the lighthouse.toml of root names, from the file
// system. It fails only on a lighthouse.toml or headings.toml that does not parse; a missing or
// malformed document is a missing part of the result and a finding of Check.
func Read(root string, src protocol.Source) (Direction, error) {
	out := Direction{Areas: []Area{}, Findings: []string{}}
	cfg, err := readPaths(root)
	if err != nil {
		return out, err
	}
	if cfg.Paths.Strategy == "" && cfg.Paths.Tenets == "" && cfg.Paths.Areas == "" {
		return out, nil
	}
	out.Configured = true
	out.DefaultBranch = defaultBranchName(cfg.Forge.DefaultBranch)
	table, err := config.LoadHeadingsFile(filepath.Join(root, ".lighthouse", "headings.toml"))
	if err != nil {
		return out, err
	}
	v := &vocab{table: table, language: cfg.Language}
	out.Findings = append(out.Findings, Check(root)...)

	if cfg.Paths.Strategy != "" {
		if d, err := readDoc(root, cfg.Paths.Strategy); err == nil {
			d.lines = stripComments(d.lines)
			out.Strategy = readStrategy(d, v)
		}
	}
	if cfg.Paths.Areas != "" {
		out.Areas = readAreas(root, cfg.Paths.Areas, v)
	}
	applyGit(root, src, &out)
	return out, nil
}

// applyGit sets the git fields of out and the URL of every read document that may be linked: HEAD
// is on origin and the document is tracked and unchanged.
func applyGit(root string, src protocol.Source, out *Direction) {
	var paths []string
	if out.Strategy != nil {
		paths = append(paths, out.Strategy.Path)
	}
	for _, a := range out.Areas {
		paths = append(paths, a.Path)
	}
	g := gitState(root, paths, out.DefaultBranch)
	out.Commit, out.Branch, out.Dirty, out.OnOrigin = g.Commit, g.Branch, g.Dirty, g.OnOrigin
	if g.Commit == "" || !g.OnOrigin {
		return
	}
	url := func(rel string) string {
		if !linkable(root, rel) {
			return ""
		}
		return src.BlobURL(g.Commit, rel)
	}
	if out.Strategy != nil {
		out.Strategy.URL = url(out.Strategy.Path)
	}
	for i := range out.Areas {
		out.Areas[i].URL = url(out.Areas[i].Path)
	}
}

func readStrategy(d doc, v *vocab) *Strategy {
	s := &Strategy{Path: d.path, Audience: []Item{}, Policy: []Item{}, NotNow: []Item{}}
	s.Diagnosis = d.text(v, "strategy_diagnosis")
	s.Audience = d.list(v, "strategy_audience", true, false)
	s.Policy = d.list(v, "policy", false, false)
	s.NotNow = d.list(v, "not_now", false, false)
	return s
}

func readAreas(root, dir string, v *vocab) []Area {
	areas := []Area{}
	entries, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(dir)))
	if err != nil {
		return areas
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		rel := path.Join(dir, e.Name())
		d, err := readDoc(root, rel)
		if err != nil {
			continue
		}
		d.lines = stripComments(d.lines)
		areas = append(areas, Area{
			Name:   strings.TrimSuffix(e.Name(), ".md"),
			Path:   rel,
			Crux:   d.text(v, "area_crux"),
			Policy: d.list(v, "policy", false, false),
			NotNow: d.list(v, "not_now", false, true),
		})
	}
	sort.Slice(areas, func(i, j int) bool { return areas[i].Name < areas[j].Name })
	return areas
}

// text is the section key of d: its non-empty lines, paragraphs separated by one blank line.
func (d doc) text(v *vocab, key string) Section {
	from, to, ok := d.section(v, key)
	if !ok {
		return Section{}
	}
	var paras []string
	var cur []string
	flush := func() {
		if len(cur) > 0 {
			paras = append(paras, strings.Join(cur, "\n"))
			cur = nil
		}
	}
	for n := from; n <= to && n <= len(d.lines); n++ {
		l := strings.TrimRight(d.lines[n-1], " \t\r")
		if strings.TrimSpace(l) == "" {
			flush()
			continue
		}
		cur = append(cur, l)
	}
	flush()
	return Section{Text: strings.Join(paras, "\n\n"), Line: from - 1}
}

// list is the items of section key of d: bullets, or numbered lines. With target set, a "→ <area>"
// of an item becomes its Target.
func (d doc) list(v *vocab, key string, numbered, target bool) []Item {
	items := []Item{}
	from, to, ok := d.section(v, key)
	if !ok {
		return items
	}
	if to > len(d.lines) {
		to = len(d.lines)
	}
	bs := d.bullets(from, to)
	if numbered {
		bs = d.numbered(from, to)
	}
	for _, b := range bs {
		it := Item{Text: strings.TrimSpace(b.text), Line: b.line}
		if m := leadingID.FindStringSubmatch(it.Text); m != nil {
			it.ID = m[1]
			it.Text = strings.TrimSpace(it.Text[len(m[0]):])
		}
		if target {
			if m := targetRe.FindStringSubmatch(it.Text); m != nil {
				it.Target = m[1]
			}
		}
		items = append(items, it)
	}
	return items
}

// stripComments blanks every <!-- ... --> of lines, also across lines, the way readDoc blanks
// fenced code: line numbers stay the same. A "<!--" inside a code span is text, not a comment.
func stripComments(lines []string) []string {
	rest := strings.Join(lines, "\n")
	var b strings.Builder
	for rest != "" {
		i := strings.IndexAny(rest, "`<")
		if i < 0 {
			break
		}
		b.WriteString(rest[:i])
		rest = rest[i:]
		n := codeSpanLen(rest)
		if n == 0 && strings.HasPrefix(rest, "<!--") {
			body, after, _ := strings.Cut(rest[4:], "-->")
			b.WriteString(strings.Repeat("\n", strings.Count(body, "\n")))
			rest = after
			continue
		}
		n = max(n, 1)
		b.WriteString(rest[:n])
		rest = rest[n:]
	}
	b.WriteString(rest)
	return strings.Split(b.String(), "\n")
}

var blankLine = regexp.MustCompile(`\n[ \t\r]*\n`)

// codeSpanLen is the length of the code span that s starts with; for backticks without a closing
// run of the same length in the paragraph it is the length of those backticks, else 0.
func codeSpanLen(s string) int {
	open := len(s) - len(strings.TrimLeft(s, "`"))
	if open == 0 {
		return 0
	}
	para := s
	if loc := blankLine.FindStringIndex(s); loc != nil {
		para = s[:loc[0]]
	}
	for i := open; i < len(para); {
		if para[i] != '`' {
			i++
			continue
		}
		run := len(para[i:]) - len(strings.TrimLeft(para[i:], "`"))
		i += run
		if run == open {
			return i
		}
	}
	return open
}
