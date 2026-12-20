package designmetrics

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	lhconfig "github.com/CorneeldH/lighthouse/internal/config"
)

// SearchDirs is paths.search_dirs of c, its default (".") when not set. Every entry is "." or a
// clean relative path inside the repo.
func SearchDirs(c *lhconfig.Config) ([]string, error) {
	v, err := lhconfig.Lookup(c, "paths.search_dirs")
	if err != nil {
		return nil, fmt.Errorf("paths.search_dirs: %w", err)
	}
	list, ok := stringList(v)
	if !ok || len(list) == 0 {
		return nil, errors.New("paths.search_dirs: must be a non-empty list of strings")
	}
	for _, d := range list {
		if d != "." && (filepath.Clean(d) != d || !filepath.IsLocal(d)) {
			return nil, fmt.Errorf("paths.search_dirs: %q is not a clean relative path in the repo", d)
		}
	}
	return list, nil
}

// stringList reads a list of strings from a TOML list or one space-separated string.
func stringList(v any) ([]string, bool) {
	switch x := v.(type) {
	case string:
		return strings.Fields(x), true
	case []string:
		return x, true
	case []any:
		out := make([]string, 0, len(x))
		for _, e := range x {
			s, ok := e.(string)
			if !ok {
				return nil, false
			}
			out = append(out, s)
		}
		return out, true
	}
	return nil, false
}
