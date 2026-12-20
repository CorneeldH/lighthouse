package maps

import (
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/frontmatter"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

// Placeholder is what generate writes in a text field nobody has written yet.
const Placeholder = "TODO: write this"

const (
	roleCatalog     = "catalog"
	statusWorks     = "works"
	statusPlanned   = "planned"
	statusIdea      = "idea"
	fieldID         = "id"
	fieldKind       = "kind"
	fieldStatus     = "status"
	fieldRef        = "ref"
	fieldIssue      = "issue"
	fieldManual     = "manual"
	deriveDirName   = "dir-name"
	deriveFrontPref = "frontmatter:"
	defaultSkillDoc = "SKILL.md"
	runGenerate     = " (run: lighthouse map generate)"
)

var (
	catalogKinds    = []string{"skill", "agent", "hook", "workflow", "job", "area", "component"}
	catalogStatuses = []string{statusWorks, statusPlanned, statusIdea}
)

// Result is the outcome of Check: one line per problem, "<file>: <id>: <problem>", sorted.
type Result struct{ Problems []string }

type problem struct{ file, id, text string }

// entry is one catalog item with the fields every check needs.
type entry struct {
	item             Item
	id, kind, status string
	manual           bool
}

type checker struct {
	root  string
	repo  repoconfig.Repo
	file  string
	probs []problem
}

func (c *checker) add(id, text string) {
	c.probs = append(c.probs, problem{c.file, id, text})
}

// Check verifies every catalog of repo against the code under root. A problem is a line in
// the result; an error means the check itself could not run (COULD NOT CHECK).
func Check(root string, repo repoconfig.Repo) (Result, error) {
	all, err := checkMaps(root, repo)
	if err != nil {
		return Result{}, err
	}
	slices.SortFunc(all, compareProblems)
	lines := make([]string, len(all))
	for i, p := range all {
		lines[i] = fmt.Sprintf("%s: %s: %s", p.file, p.id, p.text)
	}
	return Result{Problems: lines}, nil
}

// checkMaps checks the catalogs, then every view against them.
func checkMaps(root string, repo repoconfig.Repo) ([]problem, error) {
	var all []problem
	known := refPaths{}
	for _, m := range repo.Maps {
		if m.Role != roleCatalog {
			continue
		}
		c := &checker{root: root, repo: repo, file: m.File}
		es, err := c.catalog(m)
		if err != nil {
			return nil, err
		}
		maps.Copy(known, c.catalogRefs(es))
		all = append(all, c.probs...)
	}
	for _, m := range repo.Maps {
		if m.Role != roleView {
			continue
		}
		c := &checker{root: root, repo: repo, file: m.File}
		if err := c.view(m, known); err != nil {
			return nil, err
		}
		all = append(all, c.probs...)
	}
	return all, nil
}

func compareProblems(a, b problem) int {
	if d := strings.Compare(a.file, b.file); d != 0 {
		return d
	}
	if d := strings.Compare(a.id, b.id); d != 0 {
		return d
	}
	return strings.Compare(a.text, b.text)
}

func (c *checker) catalog(m repoconfig.Map) ([]entry, error) {
	doc, err := Load(c.root, m.File)
	if err != nil {
		return nil, err
	}
	items, err := Select(doc, m.Items)
	if err != nil {
		return nil, err
	}
	es := entriesOf(items)
	c.shape(es)
	c.refs(es)
	c.text(es, m.Text)
	if err := c.derived(es, m.Derive); err != nil {
		return nil, err
	}
	return es, c.cover(es, m.Cover)
}

func strField(it Item, name string) string {
	v, _ := Field(it, name)
	s, _ := v.(string)
	return s
}

func entriesOf(items []Item) []entry {
	es := make([]entry, len(items))
	for i, it := range items {
		manual, _ := Field(it, fieldManual)
		b, _ := manual.(bool)
		es[i] = entry{item: it, id: strField(it, fieldID), kind: strField(it, fieldKind), status: strField(it, fieldStatus), manual: b}
		if es[i].id == "" {
			es[i].id = fmt.Sprintf("(item %d)", it.Index)
		}
	}
	return es
}

// shape checks ids, kinds, statuses and the fields a status requires.
func (c *checker) shape(es []entry) {
	seen := map[string]bool{}
	for _, e := range es {
		if strField(e.item, fieldID) == "" {
			c.add(e.id, "missing id")
		}
		if seen[e.id] {
			c.add(e.id, "duplicate id")
		}
		seen[e.id] = true
		c.kindAndStatus(e)
		c.plannedIssue(e)
	}
}

func (c *checker) kindAndStatus(e entry) {
	if !slices.Contains(catalogKinds, e.kind) {
		c.add(e.id, "unknown kind "+e.kind)
	}
	if !slices.Contains(catalogStatuses, e.status) {
		c.add(e.id, "unknown status "+e.status)
	}
}

func (c *checker) plannedIssue(e entry) {
	if e.status == statusPlanned && !present(e.item, fieldIssue) {
		c.add(e.id, "planned without issue")
	}
}

// refs checks that a ref is present for a working item and that every ref resolves.
func (c *checker) refs(es []entry) {
	for _, e := range es {
		v, ok := Field(e.item, fieldRef)
		if !ok {
			if e.status == statusWorks {
				c.add(e.id, "ref: missing")
			}
			continue
		}
		c.resolveAll(e, v)
	}
}

func (c *checker) resolveAll(e entry, v any) {
	refs, err := Refs(v)
	if err != nil {
		c.add(e.id, "ref: "+err.Error())
		return
	}
	for _, r := range refs {
		if err := Resolve(c.root, r, c.repo.Slug); err != nil {
			c.add(e.id, "ref: "+err.Error())
		}
	}
}

// text reports a field that is empty or still the placeholder.
func (c *checker) text(es []entry, fields []string) {
	for _, e := range es {
		for _, f := range fields {
			s := strings.TrimSpace(strField(e.item, f))
			if s == "" || s == Placeholder {
				c.add(e.id, f+" not written")
			}
		}
	}
}

// derived reports a derived field that differs from what the code says.
func (c *checker) derived(es []entry, ds []repoconfig.Derive) error {
	for _, e := range es {
		for _, d := range ds {
			if d.Kind != "" && d.Kind != e.kind {
				continue
			}
			if err := c.deriveOne(e, d); err != nil {
				return err
			}
		}
	}
	return nil
}

func (c *checker) deriveOne(e entry, d repoconfig.Derive) error {
	rel, ok := c.firstRefPath(e)
	if !ok {
		return nil
	}
	want, err := DeriveValue(c.root, d, rel)
	if err != nil {
		return err
	}
	if want != "" && want != strings.TrimSpace(strField(e.item, d.Field)) {
		c.add(e.id, fmt.Sprintf("derived field %s differs from the code", d.Field))
	}
	return nil
}

// firstRefPath is the repo path of the first ref of e; false when e has no usable ref.
func (c *checker) firstRefPath(e entry) (string, bool) {
	v, ok := Field(e.item, fieldRef)
	if !ok {
		return "", false
	}
	refs, err := Refs(v)
	if err != nil || len(refs) == 0 {
		return "", false
	}
	rel, err := RepoPath(refs[0].Path, c.repo.Slug)
	return rel, err == nil
}

// DeriveValue computes a derive rule for the item whose ref is the repo path rel: the last path
// component for dir-name, a frontmatter field of the first existing file for frontmatter:<key>.
// The value is trimmed; "" means the code has nothing to say.
func DeriveValue(root string, d repoconfig.Derive, rel string) (string, error) {
	if d.From == deriveDirName {
		return path.Base(rel), nil
	}
	key, ok := strings.CutPrefix(d.From, deriveFrontPref)
	if !ok {
		return "", fmt.Errorf("derive %s: from %q is unknown", d.Field, d.From)
	}
	files := d.Files
	if len(files) == 0 {
		files = []string{defaultSkillDoc}
	}
	for _, f := range files {
		full := filepath.Join(root, filepath.FromSlash(rel), f)
		if _, err := os.Stat(full); err == nil {
			return strings.TrimSpace(unquote(frontmatter.Field(full, key))), nil
		}
	}
	return "", nil
}

// unquote removes one pair of surrounding quotes from a raw YAML flow scalar.
func unquote(s string) string {
	s = strings.TrimSpace(s)
	if len(s) < 2 || s[0] != s[len(s)-1] {
		return s
	}
	switch s[0] {
	case '\'':
		return strings.ReplaceAll(s[1:len(s)-1], "''", "'")
	case '"':
		return s[1 : len(s)-1]
	}
	return s
}

// cover compares the catalog with what the covers say the code holds.
func (c *checker) cover(es []entry, covers []repoconfig.Cover) error {
	have := map[string]bool{}
	for _, e := range es {
		have[e.id] = true
	}
	wanted := map[string]bool{}
	kinds := map[string]bool{}
	for _, cv := range covers {
		kinds[cv.Kind] = true
		srcs, err := Sources(c.root, cv)
		if err != nil {
			return err
		}
		for _, s := range srcs {
			wanted[s.ID] = true
			kinds[s.Kind] = true
			if !have[s.ID] {
				c.add(s.ID, "not in the catalog"+runGenerate)
			}
		}
	}
	c.gone(es, wanted, kinds)
	return nil
}

// gone reports an item of a covered kind that no cover yields any more.
func (c *checker) gone(es []entry, wanted, kinds map[string]bool) {
	for _, e := range es {
		if !kinds[e.kind] || wanted[e.id] || e.manual {
			continue
		}
		if e.status == statusPlanned || e.status == statusIdea {
			continue
		}
		c.add(e.id, "source gone: "+e.id)
	}
}
