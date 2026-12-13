package repoconfig

import (
	"errors"
	"fmt"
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
	var errs []error
	for _, k := range md.Undecoded() {
		if key := k.String(); key == "map" || strings.HasPrefix(key, "map.") {
			errs = append(errs, fmt.Errorf("unknown key %s", key))
		}
	}
	var out []Map
	seen := map[string]bool{}
	catalogs := 0
	for i, r := range raws {
		at := fmt.Sprintf("map[%d]", i)
		if r.Name != "" {
			at = fmt.Sprintf("map[%d] %q", i, r.Name)
		}
		fail := func(format string, a ...any) {
			errs = append(errs, fmt.Errorf("%s: %s", at, fmt.Sprintf(format, a...)))
		}
		switch {
		case r.Name == "":
			fail("name is required")
		case seen[r.Name]:
			fail("duplicate name %q", r.Name)
		}
		seen[r.Name] = true
		switch r.Role {
		case "catalog":
			if catalogs++; catalogs > 1 {
				fail("more than one block has role \"catalog\"")
			}
		case "view":
		default:
			fail("role %q is not catalog or view", r.Role)
		}
		if r.File == "" {
			fail("file is required")
		}
		if r.Items == "" {
			fail("items is required")
		}
		for j, c := range r.Cover {
			switch {
			case c.Each == "" && c.Registry == "":
				fail("cover[%d]: each or registry is required", j)
			case c.Registry != "" && !slices.Contains(mapRegistries, c.Registry):
				fail("cover[%d]: registry %q is not one of %s", j, c.Registry, strings.Join(mapRegistries, ", "))
			}
		}
		m := Map{
			Name: r.Name, Role: r.Role, File: r.File, Items: r.Items,
			Text: r.Text, Cover: r.Cover, Derive: r.Derive,
			CatalogID: r.CatalogID, Source: r.Source, Exempt: r.Exempt, Match: r.Match,
		}
		if m.Role == "view" && m.Exempt == "" {
			m.Exempt = defaultMapExempt
		}
		out = append(out, m)
	}
	return out, errors.Join(errs...)
}

// ScheduleJobs returns a copy of the jobs a [[schedule]] can name.
func ScheduleJobs() []string { return slices.Clone(scheduleJobs) }
