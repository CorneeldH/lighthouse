package maps

import (
	"fmt"
	"slices"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

const (
	roleView      = "view"
	tmplValue     = "{value}"
	tmplOpen      = "{"
	problemNoID   = "missing catalog id"
	problemNoItem = "catalog id %s not in the catalog"
	problemSource = "source %s is not a ref of %s"
)

// refPaths maps a catalog id to the repo paths of its refs.
type refPaths map[string][]string

// catalogRefs indexes the catalog entries by id.
func (c *checker) catalogRefs(es []entry) refPaths {
	out := refPaths{}
	for _, e := range es {
		out[e.id] = nil
		v, ok := Field(e.item, fieldRef)
		if !ok {
			continue
		}
		refs, err := Refs(v)
		if err != nil {
			continue
		}
		for _, r := range refs {
			if rel, err := RepoPath(r.Path, c.repo.Slug); err == nil {
				out[e.id] = append(out[e.id], rel)
			}
		}
	}
	return out
}

// view checks every item of a view that Match selects against the catalog.
func (c *checker) view(m repoconfig.Map, known refPaths) error {
	doc, err := Load(c.root, m.File)
	if err != nil {
		return err
	}
	items, err := Select(doc, m.Items)
	if err != nil {
		return err
	}
	for _, it := range items {
		if matches(it, m.Match) {
			c.viewItem(m, it, known)
		}
	}
	return nil
}

func (c *checker) viewItem(m repoconfig.Map, it Item, known refPaths) {
	id := viewItemID(it)
	cid := catalogIDOf(it, m.CatalogID)
	if cid == "" {
		if !present(it, m.Exempt) {
			c.add(id, problemNoID)
		}
		return
	}
	paths, ok := known[cid]
	if !ok {
		c.add(id, fmt.Sprintf(problemNoItem, cid))
		return
	}
	if src := strField(it, m.Source); m.Source != "" && src != "" && !c.isRef(src, paths) {
		c.add(id, fmt.Sprintf(problemSource, src, cid))
	}
}

// isRef reports whether the repo path of src is one of paths.
func (c *checker) isRef(src string, paths []string) bool {
	rel, err := RepoPath(src, c.repo.Slug)
	return err == nil && slices.Contains(paths, rel)
}

// matches reports whether every Match field of it holds one of its values.
func matches(it Item, match map[string][]string) bool {
	for field, values := range match {
		if !slices.Contains(values, strField(it, field)) {
			return false
		}
	}
	return true
}

// present reports whether the named field of it is set and not empty.
func present(it Item, name string) bool {
	v, ok := Field(it, name)
	if !ok || v == nil {
		return false
	}
	s, isStr := v.(string)
	return !isStr || strings.TrimSpace(s) != ""
}

// viewItemID is the id field, else the scalar value, else "#<index>".
func viewItemID(it Item) string {
	if id := strField(it, fieldID); id != "" {
		return id
	}
	if s, ok := it.Value.(string); ok && s != "" {
		return s
	}
	return fmt.Sprintf("#%d", it.Index)
}

// catalogIDOf reads the catalog id of it: the field named spec, or spec as a template in which
// {value} is the scalar value and {<field>} a field. "" when a part is missing.
func catalogIDOf(it Item, spec string) string {
	if !strings.Contains(spec, tmplOpen) {
		return strings.TrimSpace(strField(it, spec))
	}
	out := spec
	if s, ok := it.Value.(string); ok {
		out = strings.ReplaceAll(out, tmplValue, s)
	}
	for _, name := range placeholders(out) {
		v := strings.TrimSpace(strField(it, name))
		if v == "" {
			return ""
		}
		out = strings.ReplaceAll(out, tmplOpen+name+"}", v)
	}
	if strings.Contains(out, tmplValue) {
		return ""
	}
	return out
}

// placeholders lists the {name} parts of s.
func placeholders(s string) []string {
	var out []string
	for {
		_, rest, ok := strings.Cut(s, tmplOpen)
		if !ok {
			return out
		}
		name, after, ok := strings.Cut(rest, "}")
		if !ok {
			return out
		}
		if name != "" && name != "value" {
			out = append(out, name)
		}
		s = after
	}
}
