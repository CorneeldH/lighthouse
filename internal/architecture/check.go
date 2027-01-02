package architecture

import (
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

const (
	maxSystemWords = 1000
	maxAreaWords   = 5000
	maxSummary     = 120
	// maxParagraphWords is the word limit of one paragraph of any doc.
	maxParagraphWords = 150
	// maxCoreWords is the limit of the core area: core is the broad area (decision #836).
	maxCoreWords = 7500
)

// areaLimit is the word limit of the doc of one area.
func areaLimit(name string) int {
	if name == "core" {
		return maxCoreWords
	}
	return maxAreaWords
}

// Result is what Check found.
type Result struct {
	Findings []string // "path:line: message", sorted by path, then line
	Notes    []string // lines for stderr: the (no test yet) counts
}

type finding struct {
	path string
	line int
	msg  string
	warn bool // a length finding: a note, not a finding, outside the lighthouse repo
}

// Check never writes. The error means COULD NOT CHECK.
func Check(root string, cfg Config) (Result, error) {
	r, err := Load(root, cfg)
	if err != nil {
		return Result{}, err
	}
	system, areas, parts, err := ReadDocs(root, cfg)
	if err != nil {
		return Result{}, err
	}
	var fs []finding
	add := func(p string, line int, format string, args ...any) {
		fs = append(fs, finding{path: p, line: line, msg: fmt.Sprintf(format, args...)})
	}
	readme := path.Join(cfg.Dir, "README.md")

	owners := Owners(r, areas)
	checkPackages(r, owners, readme, add)
	checkSkills(r, owners, readme, add)
	checkMultiOwned(owners, areas, add)
	checkRetiredDir(r, add)

	if system == nil {
		add(readme, 1, "system doc is missing")
	} else {
		fs = append(fs, checkBlock(system, SystemBlock(r, areas), maxSystemWords)...)
	}
	for _, d := range areas {
		checkArea(r, d, cfg, add)
		fs = append(fs, checkBlock(d, AreaBlock(r, areas, d), areaLimit(areaName(d)))...)
	}

	if r.IsLighthouse() {
		ff, err := checkFactoryDoc(root, cfg, r, areas, add)
		if err != nil {
			return Result{}, err
		}
		fs = append(fs, ff...)
	}

	for _, d := range parts {
		checkPart(d, areas, add)
		fs = append(fs, checkLength(d, maxAreaWords)...)
	}

	notes, err := checkProse(r, system, areas, parts, func(p string, line int, msg string) {
		fs = append(fs, finding{path: p, line: line, msg: msg})
	})
	if err != nil {
		return Result{}, err
	}

	sortFindings(fs)
	res := Result{Notes: notes}
	for _, f := range fs {
		if f.warn && !r.IsLighthouse() {
			res.Notes = append(res.Notes, fmt.Sprintf("warning: %s:%d: %s", f.path, f.line, f.msg))
			continue
		}
		res.Findings = append(res.Findings, fmt.Sprintf("%s:%d: %s", f.path, f.line, f.msg))
	}
	return res, nil
}

// addFunc records one finding with a formatted message.
type addFunc func(p string, line int, format string, args ...any)

// checkPackages reports packages without an area or a package comment.
func checkPackages(r *Repo, owners map[string][]string, readme string, add addFunc) {
	for _, p := range r.Packages {
		if len(owners[p.Dir]) == 0 {
			add(readme, 1, "package %s has no area: claim it in the packages of an area doc", p.Dir)
		}
		if p.Doc == "" {
			add(firstOr(p.FirstFile, p.Dir), 1, "package %s has no package comment", p.Dir)
		}
	}
}

// checkSkills reports skills without an area, a source or a description.
func checkSkills(r *Repo, owners map[string][]string, readme string, add addFunc) {
	for _, s := range r.Skills {
		if len(owners[s.Dir]) == 0 {
			add(readme, 1, "skill %s has no area: claim it in the skills of an area doc", s.Dir)
		}
		switch {
		case s.Source == "":
			add(s.Dir+"/SKILL.md", 1, "skill %s has neither SKILL.md nor both variants claude/SKILL.md and agents/SKILL.md", s.Dir)
		case s.Doc == "":
			add(s.Source, 1, "skill %s has no description", s.Dir)
		}
	}
}

// checkRetiredDir reports each tracked file under a directory of [paths] retired.
func checkRetiredDir(r *Repo, add addFunc) {
	for _, dir := range r.Config.Retired {
		prefix := normRetired(dir) + "/"
		for _, t := range r.Tracked {
			if strings.HasPrefix(t, prefix) {
				add(t, 1, "file under %s: the directory is retired (see [paths] retired in lighthouse.toml)", prefix)
			}
		}
	}
}

// checkMultiOwned reports each claim on a unit that more than one area owns.
func checkMultiOwned(owners map[string][]string, areas []*Doc, add addFunc) {
	for dir, names := range owners {
		if len(names) < 2 {
			continue
		}
		for _, d := range areas {
			for _, e := range append(append([]Entry{}, d.Front.Packages...), d.Front.Skills...) {
				if claims(e.Value, dir) {
					add(d.Path, e.Line, "%s is claimed by more than one area (%s)", dir, strings.Join(names, ", "))
				}
			}
		}
	}
}

// checkArea reports what is wrong with the name, the units and the summary of one area doc.
func checkArea(r *Repo, d *Doc, cfg Config, add addFunc) {
	name := areaName(d)
	if cfg.AreasDir != "" && !contains(r.Areas, name) {
		add(d.Path, 1, "area %s has no direction doc %s/%s.md", name, cfg.AreasDir, name)
	}
	if d.Front.Area == "" {
		add(d.Path, 1, "front matter area is missing: it must be %q", name)
	}
	if len(d.Front.Packages)+len(d.Front.Skills)+len(d.Front.Paths) == 0 {
		add(d.Path, 1, "area doc has no unit: list a package, a skill or a path")
	}
	checkAreaEntries(r, d, add)
	checkSummary(d, add)
}

// mdLinkRe matches the target of an inline markdown link.
var mdLinkRe = regexp.MustCompile(`\]\(([^)\s]+)\)`)

// checkPart reports what is wrong with a part doc: an area without a doc, units of its own, or no
// link from the main doc of its area. The heading contract does not apply to a part doc.
func checkPart(d *Doc, areas []*Doc, add addFunc) {
	main := mainDocOf(d, areas)
	if main == nil {
		add(d.Path, 1, "part doc names area %s, which has no doc", d.Front.Area)
		return
	}
	if len(d.Front.Packages)+len(d.Front.Skills)+len(d.Front.Paths) > 0 {
		add(d.Path, 1, "a part doc carries no units: claim them in %s", path.Base(main.Path))
	}
	if !linksTo(main, path.Base(d.Path)) {
		add(d.Path, 1, "part doc is not linked from %s", path.Base(main.Path))
	}
}

// mainDocOf is the main doc of the area a part doc belongs to, nil when there is none.
func mainDocOf(part *Doc, areas []*Doc) *Doc {
	for _, a := range areas {
		if areaName(a) == part.Front.Area {
			return a
		}
	}
	return nil
}

// linksTo is whether the prose of d holds a markdown link to the file base name.
func linksTo(d *Doc, base string) bool {
	linked := false
	d.ProseLines(func(_ int, text string) {
		for _, m := range mdLinkRe.FindAllStringSubmatch(text, -1) {
			if target, _, _ := strings.Cut(m[1], "#"); target == base {
				linked = true
			}
		}
	})
	return linked
}

// checkAreaEntries reports the entries of an area doc that match nothing.
func checkAreaEntries(r *Repo, d *Doc, add addFunc) {
	for _, e := range d.Front.Packages {
		if !anyPackage(r, e.Value) {
			add(d.Path, e.Line, "package entry %s matches no Go package", e.Value)
		}
	}
	for _, e := range d.Front.Skills {
		if !anySkill(r, e.Value) {
			add(d.Path, e.Line, "skill entry %s matches no skill directory", e.Value)
		}
	}
	for _, p := range d.Front.Paths {
		if !r.HasPath(p.Path) {
			add(d.Path, p.Line, "path %s does not exist", p.Path)
		}
	}
}

// checkSummary reports a summary that is missing, empty, multiline or too long.
func checkSummary(d *Doc, add addFunc) {
	line := d.Front.SummaryLine
	if line == 0 {
		line = 1
	}
	switch {
	case d.Front.SummaryLine == 0 || strings.TrimSpace(d.Front.Summary) == "":
		add(d.Path, line, "summary is missing or empty")
	case d.Front.SummaryMultiline:
		add(d.Path, line, "summary must be one line")
	case utf8.RuneCountInString(d.Front.Summary) > maxSummary:
		add(d.Path, line, "summary has %d characters, the limit is %d", utf8.RuneCountInString(d.Front.Summary), maxSummary)
	}
}

// sortFindings orders by path, then line, then message.
func sortFindings(fs []finding) {
	sort.SliceStable(fs, func(i, j int) bool {
		if fs[i].path != fs[j].path {
			return fs[i].path < fs[j].path
		}
		if fs[i].line != fs[j].line {
			return fs[i].line < fs[j].line
		}
		return fs[i].msg < fs[j].msg
	})
}

// checkBlock is the findings about the block and the length of one doc.
func checkBlock(d *Doc, want string, limit int) []finding {
	var out []finding
	if d.BlockBegin == 0 {
		out = append(out, finding{path: d.Path, line: 1, msg: "no generated block: run lighthouse architecture generate"})
	} else {
		got := ""
		if d.BlockEnd > d.BlockBegin+1 {
			got = strings.Join(d.Lines[d.BlockBegin:d.BlockEnd-1], "\n") + "\n"
		}
		if got != want {
			out = append(out, finding{path: d.Path, line: d.BlockBegin, msg: "generated block is out of date: run lighthouse architecture generate"})
		}
	}
	return append(out, checkLength(d, limit)...)
}

// checkLength is the findings when d has more words than limit or a paragraph is too long.
func checkLength(d *Doc, limit int) []finding {
	out := checkParagraphs(d)
	if words := d.Words(); words > limit {
		out = append(out, finding{d.Path, 1, fmt.Sprintf("doc has %d words, the limit is %d: shorten the doc or split it by topic (see docs/levende-docs.md)", words, limit), true})
	}
	return out
}

// checkParagraphs is a finding on the first line of each paragraph of d over maxParagraphWords.
func checkParagraphs(d *Doc) []finding {
	var out []finding
	for _, p := range d.Paragraphs() {
		if p.Words > maxParagraphWords {
			out = append(out, finding{d.Path, p.Line, fmt.Sprintf("paragraph has %d words, the limit is %d: split it or shorten it (see docs/levende-docs.md)", p.Words, maxParagraphWords), true})
		}
	}
	return out
}

func firstOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func anyPackage(r *Repo, pattern string) bool {
	for _, p := range r.Packages {
		if claims(pattern, p.Dir) {
			return true
		}
	}
	return false
}

func anySkill(r *Repo, pattern string) bool {
	for _, s := range r.Skills {
		if claims(pattern, s.Dir) {
			return true
		}
	}
	return false
}

// checkFactoryDoc reads factory.md and checks it; a missing doc is one finding.
func checkFactoryDoc(root string, cfg Config, r *Repo, areas []*Doc, add addFunc) ([]finding, error) {
	f, err := ReadFactory(root, cfg)
	if err != nil {
		return nil, err
	}
	if f == nil {
		add(path.Join(cfg.Dir, factoryFile), 1, "factory doc is missing: write it by hand, generate never creates it")
		return nil, nil
	}
	return checkFactory(r, f, areas, add)
}

// checkFactory reports what is wrong with the hand list of factory.md and with its block.
func checkFactory(r *Repo, f *Doc, areas []*Doc, add addFunc) ([]finding, error) {
	list := factoryList(f)
	for _, it := range list {
		checkFactoryItem(r, f, it, add)
	}
	checkFactoryOverlap(f, list, add)
	block, err := FactoryBlock(r, areas, f)
	if err != nil {
		return nil, err
	}
	return checkBlock(f, block, maxAreaWords), nil
}

// factoryItem is one hand-list entry with the list it came from.
type factoryItem struct {
	FactoryEntry
	key       string
	wantText  string // the key of the required text: summary or reason
	needIssue bool   // the issue is required
}

// factoryList is the on_the_way and repo_only entries in file order per list.
func factoryList(f *Doc) []factoryItem {
	var out []factoryItem
	for _, e := range f.Front.OnTheWay {
		out = append(out, factoryItem{e, "on_the_way", "summary", true})
	}
	for _, e := range f.Front.RepoOnly {
		out = append(out, factoryItem{e, "repo_only", "reason", false})
	}
	return out
}

// checkFactoryItem reports a missing field, a bad issue number or a path git does not track.
func checkFactoryItem(r *Repo, f *Doc, it factoryItem, add addFunc) {
	missing := func(field string) {
		add(f.Path, it.Line, "%s entry has no %s", it.key, field)
	}
	if it.Path == "" {
		missing("path")
	} else if !r.HasPath(it.Path) {
		add(f.Path, it.Line, "path %s does not exist", it.Path)
	}
	if it.Text == "" {
		missing(it.wantText)
	}
	switch {
	case it.Issue == "" && it.needIssue:
		missing("issue")
	case it.Issue != "":
		if _, ok := issueNumber(it.Issue); !ok {
			add(f.Path, it.Line, "%s entry has issue %q: want a positive number", it.key, it.Issue)
		}
	}
}

// checkFactoryOverlap reports each entry whose path equals, or lies under or over, an earlier one.
func checkFactoryOverlap(f *Doc, list []factoryItem, add addFunc) {
	for i, a := range list {
		for _, b := range list[:i] {
			if a.Path != "" && b.Path != "" && (underPath(a.Path, b.Path) || underPath(b.Path, a.Path)) {
				add(f.Path, a.Line, "path %s overlaps %s on line %d", a.Path, b.Path, b.Line)
			}
		}
	}
}
