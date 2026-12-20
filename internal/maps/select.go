package maps

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/CorneeldH/lighthouse/internal/orderedjson"
)

const listSuffix = "[]"

// Doc is a loaded document. Root is an orderedjson value for JSON and a
// yaml.v3-decoded value for YAML (read-only).
type Doc struct {
	Path string
	Root any
}

// Item is one selected element: an object, a scalar, and its position in the selection.
type Item struct {
	Value any
	Index int
}

// Load reads rel under root and decodes it by extension: .json, .yaml or .yml.
func Load(root, rel string) (Doc, error) {
	data, err := os.ReadFile(filepath.Join(root, rel))
	if err != nil {
		return Doc{}, err
	}
	var v any
	switch strings.ToLower(filepath.Ext(rel)) {
	case ".json":
		v, err = orderedjson.Parse(data)
	case ".yaml", ".yml":
		err = yaml.Unmarshal(data, &v)
	default:
		err = fmt.Errorf("unknown document type")
	}
	if err != nil {
		return Doc{}, fmt.Errorf("%s: %w", rel, err)
	}
	return Doc{Path: rel, Root: v}, nil
}

// Field returns the named field of an object item; false for a scalar or a missing field.
func Field(it Item, name string) (any, bool) {
	return fieldOf(it.Value, name)
}

func fieldOf(v any, name string) (any, bool) {
	switch o := v.(type) {
	case *orderedjson.Object:
		return o.Get(name)
	case map[string]any:
		x, ok := o[name]
		return x, ok
	}
	return nil, false
}

// Select applies a path: segments separated by ".", "name" is a field, "name[]"
// every element of the list in that field, and a leading "[]" every element of the root.
func Select(d Doc, path string) ([]Item, error) {
	cur := []any{d.Root}
	for _, seg := range strings.Split(path, ".") {
		next, err := step(cur, seg)
		if err != nil {
			return nil, fmt.Errorf("%s: path %q: %w", d.Path, path, err)
		}
		cur = next
	}
	items := make([]Item, len(cur))
	for i, v := range cur {
		items[i] = Item{Value: v, Index: i}
	}
	return items, nil
}

func step(cur []any, seg string) ([]any, error) {
	name, isList := strings.CutSuffix(seg, listSuffix)
	var out []any
	for _, v := range cur {
		if name != "" {
			f, ok := fieldOf(v, name)
			if !ok {
				return nil, fmt.Errorf("field %q not found", name)
			}
			v = f
		}
		if !isList {
			out = append(out, v)
			continue
		}
		list, ok := v.([]any)
		if !ok {
			return nil, fmt.Errorf("%q is not a list", seg)
		}
		out = append(out, list...)
	}
	return out, nil
}
