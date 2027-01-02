package architecture

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/agentsmd"
)

// areaName is the area a doc describes: its file name without ".md".
func areaName(d *Doc) string { return strings.TrimSuffix(path.Base(d.Path), ".md") }

// claims is whether pattern claims dir; "x/..." claims x and everything below it.
func claims(pattern, dir string) bool {
	if base, ok := strings.CutSuffix(pattern, "/..."); ok {
		return dir == base || strings.HasPrefix(dir, base+"/")
	}
	return pattern == dir
}

func (d *Doc) claimed(dir string, entries []Entry) bool {
	for _, e := range entries {
		if claims(e.Value, dir) {
			return true
		}
	}
	return false
}

// Owners maps each package Dir and skill Dir to the areas whose front matter claims it, in
// area order. "x/..." claims x and every package below it.
func Owners(r *Repo, areas []*Doc) map[string][]string {
	out := map[string][]string{}
	add := func(dir string, entries func(*Doc) []Entry) {
		for _, d := range areas {
			if d.claimed(dir, entries(d)) {
				out[dir] = append(out[dir], areaName(d))
			}
		}
	}
	for _, p := range r.Packages {
		add(p.Dir, func(d *Doc) []Entry { return d.Front.Packages })
	}
	for _, s := range r.Skills {
		add(s.Dir, func(d *Doc) []Entry { return d.Front.Skills })
	}
	return out
}

// deps is, per area, the areas it depends on: a package of the area imports a package of the
// other. A package with no owner or two owners does not count.
func deps(r *Repo, areas []*Doc) map[string]map[string]bool {
	owners := Owners(r, areas)
	out := map[string]map[string]bool{}
	for _, p := range r.Packages {
		from := owners[p.Dir]
		if len(from) != 1 {
			continue
		}
		for _, imp := range p.Imports {
			to := owners[imp]
			if len(to) != 1 || to[0] == from[0] {
				continue
			}
			if out[from[0]] == nil {
				out[from[0]] = map[string]bool{}
			}
			out[from[0]][to[0]] = true
		}
	}
	return out
}

// relFromDir is the link from the architecture dir to a repo path.
func relFromDir(cfg Config, p string) string {
	rel, err := filepath.Rel(filepath.FromSlash(cfg.Dir), filepath.FromSlash(p))
	if err != nil {
		return p
	}
	return filepath.ToSlash(rel)
}

func hasDoc(areas []*Doc, name string) bool {
	for _, d := range areas {
		if areaName(d) == name {
			return true
		}
	}
	return false
}

func areaLink(r *Repo, areas []*Doc, name string) string {
	target := name + ".md"
	if !hasDoc(areas, name) && r.Config.AreasDir != "" {
		target = relFromDir(r.Config, path.Join(r.Config.AreasDir, name+".md"))
	}
	return fmt.Sprintf("[%s](%s)", name, target)
}

func cell(s string) string { return strings.ReplaceAll(s, "|", `\|`) }

func row(r *Repo, p, desc string) string {
	return fmt.Sprintf("| [%s](%s) | %s |\n", cell(p), relFromDir(r.Config, p), cell(desc))
}

func areaList(r *Repo, areas []*Doc, names map[string]bool) string {
	if len(names) == 0 {
		return "none"
	}
	var sorted []string
	for n := range names {
		sorted = append(sorted, n)
	}
	sort.Strings(sorted)
	var links []string
	for _, n := range sorted {
		links = append(links, areaLink(r, areas, n))
	}
	return strings.Join(links, ", ")
}

// AreaBlock is the body between the markers of the area doc d.
func AreaBlock(r *Repo, areas []*Doc, d *Doc) string {
	var b strings.Builder
	b.WriteString("| Unit | Description |\n|---|---|\n")
	for _, p := range r.Packages {
		if d.claimed(p.Dir, d.Front.Packages) {
			b.WriteString(row(r, p.Dir, p.Doc))
		}
	}
	for _, s := range r.Skills {
		if d.claimed(s.Dir, d.Front.Skills) {
			b.WriteString(row(r, s.Dir, s.Doc))
		}
	}
	for _, p := range d.Front.Paths {
		b.WriteString(row(r, p.Path, p.Summary))
	}
	if len(r.Packages) == 0 {
		return b.String()
	}
	name := areaName(d)
	all := deps(r, areas)
	used := map[string]bool{}
	for from, tos := range all {
		if tos[name] {
			used[from] = true
		}
	}
	fmt.Fprintf(&b, "\n**Depends on:** %s\n\n**Used by:** %s\n", areaList(r, areas, all[name]), areaList(r, areas, used))
	return b.String()
}

// SystemBlock is the body between the markers of the system doc.
func SystemBlock(r *Repo, areas []*Doc) string {
	var b strings.Builder
	b.WriteString("| Area | Summary |\n|---|---|\n")
	for _, a := range r.Areas {
		var doc *Doc
		for _, d := range areas {
			if areaName(d) == a {
				doc = d
			}
		}
		if doc != nil {
			fmt.Fprintf(&b, "| %s | %s |\n", areaLink(r, areas, a), cell(doc.Front.Summary))
		} else {
			fmt.Fprintf(&b, "| %s | no code of its own |\n", areaLink(r, areas, a))
		}
	}
	if len(r.Packages) > 0 {
		b.WriteString(mermaidGraph(r, areas))
	}
	return b.String()
}

// mermaidGraph is the fenced graph of the areas and the dependencies between them.
func mermaidGraph(r *Repo, areas []*Doc) string {
	var b strings.Builder
	b.WriteString("\n```mermaid\ngraph LR\n")
	for _, a := range r.Areas {
		fmt.Fprintf(&b, "  %s\n", a)
	}
	all := deps(r, areas)
	var froms []string
	for f := range all {
		froms = append(froms, f)
	}
	sort.Strings(froms)
	for _, f := range froms {
		var tos []string
		for t := range all[f] {
			tos = append(tos, t)
		}
		sort.Strings(tos)
		for _, t := range tos {
			fmt.Fprintf(&b, "  %s --> %s\n", f, t)
		}
	}
	b.WriteString("```\n")
	return b.String()
}

// SetBlock replaces the block of content by body, or inserts it after the first "# " line
// (else after the front matter, else at the top) with one blank line around it. It keeps CRLF.
func SetBlock(content []byte, body string) ([]byte, error) {
	if !strings.HasSuffix(body, "\n") {
		body += "\n"
	}
	_, found, err := agentsmd.Find(content, "architecture")
	if err != nil {
		return nil, err
	}
	if found {
		return agentsmd.Set(content, "architecture", []byte(body))
	}
	nl := "\n"
	if strings.Contains(string(content), "\r\n") {
		nl = "\r\n"
	}
	lines := strings.SplitAfter(string(content), "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	trim := trimEOL
	at := insertionPoint(lines, frontMatterEnd(lines)) // index of the first line after the insertion point
	head, rest := strings.Join(lines[:at], ""), lines[at:]
	if head != "" && !strings.HasSuffix(head, "\n") {
		head += nl
	}
	block := Begin() + nl + strings.ReplaceAll(body, "\n", nl) + End() + nl
	out := head
	if head != "" {
		out += nl
	}
	out += block
	if len(rest) > 0 {
		if trim(rest[0]) != "" {
			out += nl
		}
		out += strings.Join(rest, "")
	}
	return []byte(out), nil
}

// trimEOL cuts the line ending off a line.
func trimEOL(l string) string { return strings.TrimRight(l, "\r\n") }

// frontMatterEnd is the index of the first line after the front matter, or 0 when there is none.
func frontMatterEnd(lines []string) int {
	if len(lines) == 0 || trimEOL(lines[0]) != "---" {
		return 0
	}
	for i := 1; i < len(lines); i++ {
		if trimEOL(lines[i]) == "---" {
			return i + 1
		}
	}
	return 0
}

// insertionPoint is the index of the line after the first "# " line outside a code fence,
// from start on, else start.
func insertionPoint(lines []string, start int) int {
	fenced := false
	for i := start; i < len(lines); i++ {
		t := trimEOL(lines[i])
		if strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			fenced = !fenced
		}
		if !fenced && strings.HasPrefix(t, "# ") {
			return i + 1
		}
	}
	return start
}

// Begin and End are the markers of the block.
func Begin() string { return agentsmd.Begin("architecture") }

// End is the end marker of the block.
func End() string { return agentsmd.End("architecture") }

// ErrFactoryMissing is returned by Generate when factory.md is absent: it never creates the doc.
var ErrFactoryMissing = errors.New("factory.md is missing")

// Generate writes every block that differs and returns the paths it changed, sorted. It never
// creates factory.md: when that is absent it writes the other blocks and returns ErrFactoryMissing
// with the changed paths.
func Generate(root string, cfg Config) ([]string, error) {
	if cfg.Dir == "" {
		return nil, nil
	}
	r, err := Load(root, cfg)
	if err != nil {
		return nil, err
	}
	system, areas, _, err := ReadDocs(root, cfg)
	if err != nil {
		return nil, err
	}
	var changed []string
	write := func(d *Doc, body string) error {
		full := filepath.Join(root, filepath.FromSlash(d.Path))
		if fi, err := os.Lstat(full); err != nil {
			return err
		} else if fi.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%s: refusing to write through a symlink", d.Path)
		}
		old, err := os.ReadFile(full)
		if err != nil {
			return err
		}
		out, err := SetBlock(old, body)
		if err != nil {
			return fmt.Errorf("%s: %w", d.Path, err)
		}
		if string(out) == string(old) {
			return nil
		}
		if err := os.WriteFile(full, out, 0o644); err != nil {
			return err
		}
		changed = append(changed, d.Path)
		return nil
	}
	if system != nil {
		if err := write(system, SystemBlock(r, areas)); err != nil {
			return nil, err
		}
	}
	for _, d := range areas {
		if err := write(d, AreaBlock(r, areas, d)); err != nil {
			return nil, err
		}
	}
	missing, err := writeFactory(root, cfg, r, areas, write)
	if err != nil {
		return nil, err
	}
	sort.Strings(changed)
	if missing {
		return changed, ErrFactoryMissing
	}
	return changed, nil
}

// writeFactory writes the block of factory.md; missing is true when the doc is absent.
func writeFactory(root string, cfg Config, r *Repo, areas []*Doc, write func(*Doc, string) error) (missing bool, err error) {
	if !r.IsLighthouse() {
		return false, nil
	}
	f, err := ReadFactory(root, cfg)
	if err != nil || f == nil {
		return f == nil && err == nil, err
	}
	body, err := FactoryBlock(r, areas, f)
	if err != nil {
		return false, err
	}
	return false, write(f, body)
}
