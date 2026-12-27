package architecture

import (
	"errors"
	"fmt"
	"path"
	"sort"
	"strings"
)

const (
	binaryDir    = "cmd/lighthouse"
	noArea       = "—"
	packsArea    = "packs"
	helperLine   = "internal/**/…test"
	dogfoodStart = "lighthouse-"
	workflowsDir = ".github/workflows"
)

// normPath is p without a trailing slash, as Repo.HasPath reads it.
func normPath(p string) string { return strings.TrimSuffix(p, "/") }

// underPath is whether p equals entry or lies below it; the boundary is a slash.
func underPath(p, entry string) bool {
	p, entry = normPath(p), normPath(entry)
	return p == entry || strings.HasPrefix(p, entry+"/")
}

// IsLighthouse is whether the repo has the lighthouse binary package, cmd/lighthouse.
func (r *Repo) IsLighthouse() bool {
	for _, p := range r.Packages {
		if p.Dir == binaryDir {
			return true
		}
	}
	return false
}

// BinaryClosure is the Dirs of the packages in the transitive closure of the imports of cmd/lighthouse,
// that package included. A repo without cmd/lighthouse is an error: an empty closure would move
// everything to "This repo only" without saying so.
func (r *Repo) BinaryClosure() (map[string]bool, error) {
	byDir := map[string]Package{}
	for _, p := range r.Packages {
		byDir[p.Dir] = p
	}
	if _, ok := byDir[binaryDir]; !ok {
		return nil, fmt.Errorf("package %s not found: cannot tell what is in the binary", binaryDir)
	}
	seen := map[string]bool{binaryDir: true}
	queue := []string{binaryDir}
	for len(queue) > 0 {
		dir := queue[0]
		queue = queue[1:]
		for _, imp := range byDir[dir].Imports {
			if !seen[imp] {
				seen[imp] = true
				queue = append(queue, imp)
			}
		}
	}
	return seen, nil
}

type section int

const (
	secFactory section = iota
	secRepoOnly
	secOnTheWay
)

// areaRow is what one area holds in one section.
type areaRow struct {
	pkgs      []string
	workflows int
}

// bucket is the units of one section, per area.
type bucket map[string]*areaRow

func (b bucket) row(area string) *areaRow {
	if b[area] == nil {
		b[area] = &areaRow{}
	}
	return b[area]
}

// factoryPlan sorts the units of the repo over the sections.
type factoryPlan struct {
	r        *Repo
	areas    []*Doc
	f        *Doc
	owners   map[string][]string
	closure  map[string]bool
	factory  bucket
	repoOnly bucket
	packs    []string
	packWork int
	dogfood  int
	helpers  int
}

// handSection is the section a hand-list path moves p to.
func (pl *factoryPlan) handSection(p string) (section, bool) {
	if pl.f == nil {
		return 0, false
	}
	for _, e := range pl.f.Front.RepoOnly {
		if underPath(p, e.Path) {
			return secRepoOnly, true
		}
	}
	for _, e := range pl.f.Front.OnTheWay {
		if underPath(p, e.Path) {
			return secOnTheWay, true
		}
	}
	return 0, false
}

// place is the section of p: the hand list first, then pack/, then the closure.
func (pl *factoryPlan) place(p string, inClosure bool) section {
	if s, ok := pl.handSection(p); ok {
		return s
	}
	if strings.HasPrefix(p, "pack/") || inClosure {
		return secFactory
	}
	return secRepoOnly
}

func (pl *factoryPlan) isTracked(p string) bool {
	i := sort.SearchStrings(pl.r.Tracked, p)
	return i < len(pl.r.Tracked) && pl.r.Tracked[i] == p
}

// areaOfPath is the area of a hand-list path or workflow: the area whose packages: claim it, for a
// file the one that claims its longest package path, then the one whose paths: reach it.
func (pl *factoryPlan) areaOfPath(p string) string {
	p = normPath(p)
	for _, d := range pl.areas {
		if d.claimed(p, d.Front.Packages) {
			return areaName(d)
		}
	}
	if pl.isTracked(p) {
		if a := pl.areaOfPackageAbove(p); a != "" {
			return a
		}
	}
	for _, d := range pl.areas {
		for _, e := range d.Front.Paths {
			if underPath(p, e.Path) {
				return areaName(d)
			}
		}
	}
	return noArea
}

func (pl *factoryPlan) areaOfPackageAbove(file string) string {
	best := ""
	for _, p := range pl.r.Packages {
		if underPath(file, p.Dir) && len(p.Dir) > len(best) && len(pl.owners[p.Dir]) > 0 {
			best = p.Dir
		}
	}
	if best == "" {
		return ""
	}
	return pl.owners[best][0]
}

func (pl *factoryPlan) addPackage(p Package) {
	if _, hand := pl.handSection(p.Dir); hand {
		return
	}
	switch {
	case pl.place(p.Dir, pl.closure[p.Dir]) == secFactory:
		row := pl.factory.row(pl.pkgArea(p.Dir))
		row.pkgs = append(row.pkgs, p.Dir)
	case isTestHelper(p.Dir):
		pl.helpers++
	default:
		row := pl.repoOnly.row(pl.pkgArea(p.Dir))
		row.pkgs = append(row.pkgs, p.Dir)
	}
}

func (pl *factoryPlan) pkgArea(dir string) string {
	if o := pl.owners[dir]; len(o) > 0 {
		return o[0]
	}
	return noArea
}

// isTestHelper is whether the base name of dir marks a package for tests.
func isTestHelper(dir string) bool {
	base := path.Base(dir)
	return strings.HasSuffix(base, "test") || strings.HasPrefix(base, "test")
}

func isYAML(name string) bool {
	return strings.HasSuffix(name, ".yml") || strings.HasSuffix(name, ".yaml")
}

// addWorkflow files one tracked path if it is a workflow: a pack workflow or one of the repo.
func (pl *factoryPlan) addWorkflow(t string) {
	parts := strings.Split(t, "/")
	switch {
	case len(parts) == 4 && parts[0] == "pack" && parts[2] == "workflows" && isYAML(t):
		if pl.place(t, false) == secFactory {
			pl.packWork++
		}
	case len(parts) == 3 && t == path.Join(workflowsDir, parts[2]) && isYAML(t):
		pl.addRepoWorkflow(t, parts[2])
	}
}

func (pl *factoryPlan) addRepoWorkflow(t, name string) {
	if strings.HasPrefix(name, dogfoodStart) {
		pl.dogfood++
		return
	}
	if pl.place(t, false) == secRepoOnly {
		if _, hand := pl.handSection(t); !hand {
			pl.repoOnly.row(pl.areaOfPath(t)).workflows++
		}
	}
}

// addPacks lists the pack directories under pack/ that the hand list leaves in the factory.
func (pl *factoryPlan) addPacks() {
	seen := map[string]bool{}
	for _, t := range pl.r.Tracked {
		parts := strings.Split(t, "/")
		if len(parts) >= 3 && parts[0] == "pack" && !seen[parts[1]] {
			seen[parts[1]] = true
			if pl.place("pack/"+parts[1], false) == secFactory {
				pl.packs = append(pl.packs, parts[1])
			}
		}
	}
}

func newPlan(r *Repo, areas []*Doc, f *Doc) (*factoryPlan, error) {
	closure, err := r.BinaryClosure()
	if err != nil {
		return nil, err
	}
	pl := &factoryPlan{r: r, areas: areas, f: f, owners: Owners(r, areas), closure: closure, factory: bucket{}, repoOnly: bucket{}}
	for _, p := range r.Packages {
		pl.addPackage(p)
	}
	for _, t := range r.Tracked {
		pl.addWorkflow(t)
	}
	pl.addPacks()
	return pl, nil
}

// groupKey is the first two path segments of dir, or all of it when it has one.
func groupKey(dir string) string {
	segs := strings.Split(dir, "/")
	if len(segs) <= 2 {
		return dir
	}
	return strings.Join(segs[:2], "/")
}

// groupDirs summarises dirs by prefix: "internal/x (n)" for n > 1, the full Dir for one.
func groupDirs(dirs []string) string {
	count := map[string]int{}
	last := map[string]string{}
	for _, d := range dirs {
		count[groupKey(d)]++
		last[groupKey(d)] = d
	}
	keys := make([]string, 0, len(count))
	for k := range count {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		if count[k] == 1 {
			out = append(out, last[k])
		} else {
			out = append(out, fmt.Sprintf("%s (%d)", k, count[k]))
		}
	}
	return strings.Join(out, ", ")
}

func (a *areaRow) text() string {
	var parts []string
	if len(a.pkgs) > 0 {
		parts = append(parts, fmt.Sprintf("%d packages: %s", len(a.pkgs), groupDirs(a.pkgs)))
	}
	if a.workflows > 0 {
		parts = append(parts, fmt.Sprintf("%d workflows", a.workflows))
	}
	return strings.Join(parts, "; ")
}

// areaCell is the link of an area, or the dash for none.
func (pl *factoryPlan) areaCell(name string) string {
	if name == noArea {
		return noArea
	}
	return areaLink(pl.r, pl.areas, name)
}

// bucketRows is one table line per area, sorted by area with the dash last.
func (pl *factoryPlan) bucketRows(b bucket) string {
	names := make([]string, 0, len(b))
	for n := range b {
		names = append(names, n)
	}
	sort.Slice(names, func(i, j int) bool {
		if (names[i] == noArea) != (names[j] == noArea) {
			return names[j] == noArea
		}
		return names[i] < names[j]
	})
	var sb strings.Builder
	for _, n := range names {
		fmt.Fprintf(&sb, "| %s | %s |\n", pl.areaCell(n), cell(b[n].text()))
	}
	return sb.String()
}

func (pl *factoryPlan) packRow() string {
	if len(pl.packs) == 0 {
		return ""
	}
	sort.Strings(pl.packs)
	text := fmt.Sprintf("%d packs: %s; %d workflows", len(pl.packs), strings.Join(pl.packs, ", "), pl.packWork)
	return fmt.Sprintf("| %s | %s |\n", areaLink(pl.r, pl.areas, packsArea), cell(text))
}

func (pl *factoryPlan) factorySection() string {
	return "## Factory\n\n| Area | Contents |\n|---|---|\n" + pl.bucketRows(pl.factory) + pl.packRow()
}

func (pl *factoryPlan) repoOnlySection() (string, error) {
	var sb strings.Builder
	sb.WriteString("## This repo only\n\n| Area | Contents |\n|---|---|\n")
	sb.WriteString(pl.bucketRows(pl.repoOnly))
	if pl.helpers > 0 {
		fmt.Fprintf(&sb, "| %s | %s |\n", noArea, cell(fmt.Sprintf("%s (%d)", helperLine, pl.helpers)))
	}
	if pl.dogfood > 0 {
		fmt.Fprintf(&sb, "| %s | %d installed copies of pack workflows |\n", noArea, pl.dogfood)
	}
	if pl.f == nil || len(pl.f.Front.RepoOnly) == 0 {
		return sb.String(), nil
	}
	sb.WriteString("\n| Path | Area | Reason |\n|---|---|---|\n")
	for _, e := range pl.f.Front.RepoOnly {
		reason := cell(e.Text)
		if e.Issue != "" {
			url, err := pl.issueLink(e.Issue)
			if err != nil {
				return "", err
			}
			reason += " " + url
		}
		fmt.Fprintf(&sb, "| %s | %s | %s |\n", cell(normPath(e.Path)), pl.areaCell(pl.areaOfPath(e.Path)), reason)
	}
	return sb.String(), nil
}

func (pl *factoryPlan) onTheWaySection() (string, error) {
	var sb strings.Builder
	sb.WriteString("## On the way in\n\n")
	if pl.f == nil || len(pl.f.Front.OnTheWay) == 0 {
		sb.WriteString("None.\n")
		return sb.String(), nil
	}
	sb.WriteString("| Path | Area | Issue | Summary |\n|---|---|---|---|\n")
	for _, e := range pl.f.Front.OnTheWay {
		url, err := pl.issueLink(e.Issue)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(&sb, "| %s | %s | %s | %s |\n", cell(normPath(e.Path)), pl.areaCell(pl.areaOfPath(e.Path)), url, cell(e.Text))
	}
	return sb.String(), nil
}

// issueLink is "[#N](URL)" with the URL on the configured forge repository.
func (pl *factoryPlan) issueLink(issue string) (string, error) {
	if pl.r.Config.Repo == "" {
		return "", errors.New("the hand list names an issue but the forge repository is not set in lighthouse.toml")
	}
	n, _ := issueNumber(issue) // the check has already refused a value that is no number
	return fmt.Sprintf("[#%d](https://github.com/%s/issues/%d)", n, pl.r.Config.Repo, n), nil
}

// FactoryBlock is the body between the markers of the factory doc f: what is in the binary, what
// is only in this repo and what is on the way in.
func FactoryBlock(r *Repo, areas []*Doc, f *Doc) (string, error) {
	pl, err := newPlan(r, areas, f)
	if err != nil {
		return "", err
	}
	repoOnly, err := pl.repoOnlySection()
	if err != nil {
		return "", err
	}
	onTheWay, err := pl.onTheWaySection()
	if err != nil {
		return "", err
	}
	return pl.factorySection() + "\n" + repoOnly + "\n" + onTheWay, nil
}
