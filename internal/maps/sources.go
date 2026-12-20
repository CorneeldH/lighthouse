package maps

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/levels"
	"github.com/CorneeldH/lighthouse/internal/packs"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

// Source is one piece of code a catalog must have an item for. Path is "" when the source has
// no file of its own (a component of levels.toml, a scheduled job).
type Source struct{ ID, Kind, Path string }

const (
	registryHooksJSON  = "hooks-json"
	registryLevels     = "levels-components"
	registryJobs       = "scheduled-jobs"
	namePlaceholder    = "{name}"
	skillComponentPref = "skill:"
	skillKind          = "skill"
)

// Sources lists what a cover says the catalog must contain, sorted by ID and without
// duplicate IDs. Except compares with the path for a glob and with the name for a registry.
func Sources(root string, c repoconfig.Cover) ([]Source, error) {
	var (
		srcs []Source
		err  error
	)
	switch c.Registry {
	case "":
		srcs, err = globSources(root, c)
	case registryHooksJSON:
		srcs, err = fileRegistrySources(root, c, hooksJSONNames)
	case registryLevels:
		srcs, err = fileRegistrySources(root, c, levelsNames)
	case registryJobs:
		srcs = namedSources(c, repoconfig.ScheduleJobs(), "")
	default:
		return nil, fmt.Errorf("cover registry %q is unknown", c.Registry)
	}
	if err != nil {
		return nil, err
	}
	return finishSources(srcs)
}

// finishSources sorts by ID and rejects a duplicate ID.
func finishSources(srcs []Source) ([]Source, error) {
	slices.SortFunc(srcs, func(a, b Source) int { return strings.Compare(a.ID, b.ID) })
	for i := 1; i < len(srcs); i++ {
		if srcs[i].ID == srcs[i-1].ID {
			return nil, fmt.Errorf("cover yields id %q twice", srcs[i].ID)
		}
	}
	return srcs, nil
}

// globSources has one source per match of c.Each, named after the last path component.
func globSources(root string, c repoconfig.Cover) ([]Source, error) {
	matches, err := globFrom(root, c.Each)
	if err != nil {
		return nil, err
	}
	var out []Source
	for _, m := range matches {
		if slices.Contains(c.Except, m) {
			continue
		}
		base := filepath.Base(m)
		name := strings.TrimSuffix(base, filepath.Ext(base))
		out = append(out, Source{ID: strings.ReplaceAll(c.ID, namePlaceholder, name), Kind: c.Kind, Path: m})
	}
	return out, nil
}

// globFrom returns the matches of pattern under root, as slash paths relative to root. The
// pattern is matched inside root (fs.Glob on os.DirFS), never joined to it: a root that holds a
// glob character (a backslash, `[`, `*`) would otherwise be read as part of the pattern.
func globFrom(root, pattern string) ([]string, error) {
	matches, err := fs.Glob(os.DirFS(root), pattern)
	if err != nil {
		return nil, fmt.Errorf("cover each %q: %w", pattern, err)
	}
	return matches, nil
}

// fileRegistrySources reads each file c.Each matches and takes the names from it.
func fileRegistrySources(root string, c repoconfig.Cover, names func([]byte) ([]string, error)) ([]Source, error) {
	files, err := globFrom(root, c.Each)
	if err != nil {
		return nil, err
	}
	var out []Source
	for _, f := range files {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(f)))
		if err != nil {
			return nil, err
		}
		list, err := names(data)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f, err)
		}
		path := f
		if c.Registry == registryLevels {
			path = ""
		}
		out = append(out, namedSources(c, list, path)...)
	}
	return out, nil
}

// namedSources makes one source per name. A levels component is a skill when it has the
// skill: prefix, otherwise it has the kind of the cover.
func namedSources(c repoconfig.Cover, list []string, path string) []Source {
	var out []Source
	for _, name := range list {
		if slices.Contains(c.Except, name) {
			continue
		}
		kind := c.Kind
		if c.Registry == registryLevels && strings.HasPrefix(name, skillComponentPref) {
			kind = skillKind
		}
		id := strings.ReplaceAll(c.ID, namePlaceholder, name)
		out = append(out, Source{ID: id, Kind: kind, Path: path})
	}
	return out
}

func hooksJSONNames(data []byte) ([]string, error) { return packs.RunShNames(data) }

// levelsNames returns every component a levels.toml names: base, on and the level tables.
func levelsNames(data []byte) ([]string, error) {
	f, err := levels.Parse(data)
	if err != nil {
		return nil, err
	}
	names := append(slices.Clone(f.Base), f.On...)
	for _, t := range f.Levels {
		for name := range t.Components {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return slices.Compact(names), nil
}
