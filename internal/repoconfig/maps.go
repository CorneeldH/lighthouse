package repoconfig

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
)

// Map is one [[map]] block: the catalog (the one source of truth about the parts) or a view
// that points at it.
type Map struct {
	Name, Role, File, Items string // Role: "catalog" | "view"
	Text                    []string
	Cover                   []Cover
	Derive                  []Derive
	CatalogID               string              // view: field name, or a template with "{value}"/"{<field>}"
	Source                  string              // view: field compared with the catalog ref, "" = none
	Exempt                  string              // view: field that excuses a missing catalog id, default "issue"
	Match                   map[string][]string // view: only items whose field is one of the values
}

// Cover says which code a catalog must have an item for.
type Cover struct {
	Kind, Each, Registry, ID string
	Except                   []string
}

// Derive says how a catalog field follows from the code.
type Derive struct {
	Kind, Field, From string
	Files             []string
}

type rawMap struct {
	Name      string              `toml:"name"`
	Role      string              `toml:"role"`
	File      string              `toml:"file"`
	Items     string              `toml:"items"`
	Text      []string            `toml:"text"`
	Cover     []Cover             `toml:"cover"`
	Derive    []Derive            `toml:"derive"`
	CatalogID string              `toml:"catalog_id"`
	Source    string              `toml:"source"`
	Exempt    string              `toml:"exempt"`
	Match     map[string][]string `toml:"match"`
}

// mapRegistries are the registries a cover can name instead of a glob.
var mapRegistries = []string{"hooks-json", "levels-components", "scheduled-jobs"}

// defaultMapExempt is the view field that excuses a missing catalog id when exempt is not set.
const defaultMapExempt = "issue"

// mapsFrom validates the [[map]] blocks. It reports every problem, naming the block by its
// position and, when it has one, its name.
func mapsFrom(raws []rawMap, md toml.MetaData) ([]Map, error) {
	errs := unknownMapKeys(md)
	var out []Map
	seen := map[string]bool{}
	catalogs := 0
	for i, r := range raws {
		at := fmt.Sprintf("map[%d]", i)
		if r.Name != "" {
			at = fmt.Sprintf("map[%d] %q", i, r.Name)
		}
		for _, msg := range checkMap(r, seen, &catalogs) {
			errs = append(errs, fmt.Errorf("%s: %s", at, msg))
		}
		seen[r.Name] = true
		m := Map(r)
		if m.Role == "view" && m.Exempt == "" {
			m.Exempt = defaultMapExempt
		}
		out = append(out, m)
	}
	if len(raws) > 0 && catalogs == 0 {
		errs = append(errs, fmt.Errorf(`map: no block has role "catalog"`))
	}
	return out, errors.Join(errs...)
}

// unknownMapKeys reports every undecoded key under map.
func unknownMapKeys(md toml.MetaData) []error {
	var errs []error
	for _, k := range md.Undecoded() {
		if key := k.String(); key == "map" || strings.HasPrefix(key, "map.") {
			errs = append(errs, fmt.Errorf("unknown key %s", key))
		}
	}
	return errs
}

// checkMap returns the problems of one block. seen holds the names of the blocks before it;
// catalogs counts the catalog blocks so far and is raised for this one.
func checkMap(r rawMap, seen map[string]bool, catalogs *int) []string {
	var msgs []string
	switch {
	case r.Name == "":
		msgs = append(msgs, "name is required")
	case seen[r.Name]:
		msgs = append(msgs, fmt.Sprintf("duplicate name %q", r.Name))
	}
	switch r.Role {
	case "catalog":
		if *catalogs++; *catalogs > 1 {
			msgs = append(msgs, `more than one block has role "catalog"`)
		}
	case "view":
	default:
		msgs = append(msgs, fmt.Sprintf("role %q is not catalog or view", r.Role))
	}
	if msg := checkFile(r.File); msg != "" {
		msgs = append(msgs, msg)
	}
	if r.Items == "" {
		msgs = append(msgs, "items is required")
	}
	for j, c := range r.Cover {
		if msg := checkCover(c); msg != "" {
			msgs = append(msgs, fmt.Sprintf("cover[%d]: %s", j, msg))
		}
	}
	return msgs
}

// checkCover returns the problem of one cover, or "".
func checkCover(c Cover) string {
	switch {
	case c.Each == "" && c.Registry == "":
		return "each or registry is required"
	case c.Registry != "" && !slices.Contains(mapRegistries, c.Registry):
		return fmt.Sprintf("registry %q is not one of %s", c.Registry, strings.Join(mapRegistries, ", "))
	}
	return ""
}

// ScheduleJobs returns a copy of the jobs a [[schedule]] can name.
func ScheduleJobs() []string { return slices.Clone(scheduleJobs) }

// checkFile returns the problem of a map file path, or "".
func checkFile(file string) string {
	switch {
	case file == "":
		return "file is required"
	case !filepath.IsLocal(filepath.FromSlash(file)):
		return "file must stay inside the repository"
	}
	return ""
}
