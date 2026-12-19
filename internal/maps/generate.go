package maps

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/orderedjson"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

const (
	emptyCatalog = `{"items": []}`
	blobSegment  = "/blob/"
)

// writer collects the files Generate changed.
type writer struct {
	root    string
	changed []string
}

// Generate fills the catalogs of repo from the code under root and repairs the source of
// view items. It adds an item per cover source that has none, overwrites derived fields with
// the derived value and never removes an item or replaces text a human wrote. It returns the
// repo paths of the files it changed, sorted.
func Generate(root string, repo repoconfig.Repo) ([]string, error) {
	w := &writer{root: root}
	known := refPaths{}
	for _, m := range repo.Maps {
		if m.Role != roleCatalog {
			continue
		}
		refs, err := w.catalog(repo, m)
		if err != nil {
			return nil, err
		}
		for id, paths := range refs {
			known[id] = paths
		}
	}
	for _, m := range repo.Maps {
		if m.Role != roleView || !isJSON(m.File) {
			continue
		}
		if err := w.view(repo, m, known); err != nil {
			return nil, err
		}
	}
	slices.Sort(w.changed)
	return w.changed, nil
}

func isJSON(file string) bool { return strings.ToLower(filepath.Ext(file)) == ".json" }

// save writes v to rel when its bytes differ from the file, and notes the change.
func (w *writer) save(rel string, v any) error {
	data, err := orderedjson.Marshal(v)
	if err != nil {
		return err
	}
	full := filepath.Join(w.root, filepath.FromSlash(rel))
	if old, err := os.ReadFile(full); err == nil && bytes.Equal(old, data) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(full, data, 0o644); err != nil {
		return err
	}
	w.changed = append(w.changed, rel)
	return nil
}

// catalog generates one catalog and returns the repo paths of its refs per id.
func (w *writer) catalog(repo repoconfig.Repo, m repoconfig.Map) (refPaths, error) {
	if !isJSON(m.File) {
		return nil, fmt.Errorf("%s: generate supports JSON only", m.File)
	}
	doc, err := loadOrCreate(w.root, m.File)
	if err != nil {
		return nil, err
	}
	c := &checker{root: w.root, repo: repo, file: m.File}
	if err := addMissing(w.root, doc, m); err != nil {
		return nil, err
	}
	items, err := Select(doc, m.Items)
	if err != nil {
		return nil, err
	}
	es := entriesOf(items)
	if err := overwriteDerived(c, es, m.Derive); err != nil {
		return nil, err
	}
	if err := w.save(m.File, doc.Root); err != nil {
		return nil, err
	}
	return c.catalogRefs(es), nil
}

// loadOrCreate loads rel, or an empty catalog when the file does not exist yet.
func loadOrCreate(root, rel string) (Doc, error) {
	doc, err := Load(root, rel)
	if err == nil || !errors.Is(err, fs.ErrNotExist) {
		return doc, err
	}
	v, err := orderedjson.Parse([]byte(emptyCatalog))
	return Doc{Path: rel, Root: v}, err
}

// addMissing appends an item for every cover source the catalog has no item for.
func addMissing(root string, doc Doc, m repoconfig.Map) error {
	items, err := Select(doc, m.Items)
	if err != nil {
		return err
	}
	have := map[string]bool{}
	for _, e := range entriesOf(items) {
		have[e.id] = true
	}
	var added []any
	for _, cv := range m.Cover {
		srcs, err := Sources(root, cv)
		if err != nil {
			return err
		}
		for _, s := range srcs {
			if !have[s.ID] {
				have[s.ID] = true
				added = append(added, newItem(s, m.Text))
			}
		}
	}
	return appendItems(doc, m.Items, added)
}

// newItem is the catalog item for s with every text field still a placeholder.
func newItem(s Source, text []string) *orderedjson.Object {
	o := orderedjson.NewObject()
	o.Set(fieldID, s.ID)
	o.Set(fieldKind, s.Kind)
	o.Set(fieldStatus, statusWorks)
	if s.Path != "" {
		ref := orderedjson.NewObject()
		ref.Set(fieldPath, s.Path)
		o.Set(fieldRef, ref)
	}
	for _, f := range text {
		o.Set(f, Placeholder)
	}
	return o
}

// appendItems adds items to the list the selection path items ends in.
func appendItems(doc Doc, path string, items []any) error {
	if len(items) == 0 {
		return nil
	}
	parentPath, last := "", path
	if i := strings.LastIndex(path, "."); i >= 0 {
		parentPath, last = path[:i], path[i+1:]
	}
	name, ok := strings.CutSuffix(last, listSuffix)
	if !ok || name == "" {
		return fmt.Errorf("%s: items path %q does not end in a named list", doc.Path, path)
	}
	parents, err := Select(doc, parentPath)
	if err != nil || len(parents) != 1 {
		return fmt.Errorf("%s: items path %q has no single parent", doc.Path, path)
	}
	obj, ok := parents[0].Value.(*orderedjson.Object)
	if !ok {
		return fmt.Errorf("%s: parent of %q is not an object", doc.Path, path)
	}
	list, _ := obj.Get(name)
	cur, _ := list.([]any)
	obj.Set(name, append(cur, items...))
	return nil
}

// overwriteDerived sets every derive field to the derived value, unless that value is empty.
func overwriteDerived(c *checker, es []entry, ds []repoconfig.Derive) error {
	for _, e := range es {
		obj, ok := e.item.Value.(*orderedjson.Object)
		if !ok {
			continue
		}
		for _, d := range ds {
			if d.Kind != "" && d.Kind != e.kind {
				continue
			}
			if err := setDerived(c, e, obj, d); err != nil {
				return err
			}
		}
	}
	return nil
}

func setDerived(c *checker, e entry, obj *orderedjson.Object, d repoconfig.Derive) error {
	rel, ok := c.firstRefPath(e)
	if !ok {
		return nil
	}
	want, err := DeriveValue(c.root, d, rel)
	if err != nil {
		return err
	}
	if want != "" && want != strField(e.item, d.Field) {
		obj.Set(d.Field, want)
	}
	return nil
}

// view repairs the source of every view item that matches and has a known catalog id.
func (w *writer) view(repo repoconfig.Repo, m repoconfig.Map, known refPaths) error {
	if m.Source == "" {
		return nil
	}
	doc, err := Load(w.root, m.File)
	if err != nil {
		return err
	}
	items, err := Select(doc, m.Items)
	if err != nil {
		return err
	}
	fixed := false
	for _, it := range items {
		if matches(it, m.Match) && repairSource(repo.Slug, m, it, known) {
			fixed = true
		}
	}
	if !fixed {
		return nil
	}
	return w.save(m.File, doc.Root)
}

// repairSource sets the source of it to the first ref of its catalog item when it is not one
// of that item's refs. It reports whether it changed the item.
func repairSource(slug string, m repoconfig.Map, it Item, known refPaths) bool {
	obj, ok := it.Value.(*orderedjson.Object)
	src := strField(it, m.Source)
	paths := known[catalogIDOf(it, m.CatalogID)]
	if !ok || src == "" || len(paths) == 0 {
		return false
	}
	if rel, err := RepoPath(src, slug); err == nil && slices.Contains(paths, rel) {
		return false
	}
	obj.Set(m.Source, sourceLike(src, slug, paths[0]))
	return true
}

// sourceLike writes rel in the form of old: a blob URL of slug on the same branch, else a
// repo path.
func sourceLike(old, slug, rel string) string {
	prefix := "https://" + githubHost + "/" + slug + blobSegment
	rest, ok := strings.CutPrefix(old, prefix)
	if !ok {
		return rel
	}
	branch, _, _ := strings.Cut(rest, "/")
	return prefix + branch + "/" + rel
}
