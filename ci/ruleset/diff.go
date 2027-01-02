package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"
)

// bypassField is the field GitHub leaves out for a reader who may not edit the ruleset.
const bypassField = "bypass_actors"

// The fields of a ruleset that carry meaning. GitHub adds its own (id, _links, created_at, …).
var comparedFields = []string{"name", "target", "enforcement", "conditions", "rules", bypassField}

// diff compares the wanted ruleset with the one GitHub holds: one line per difference, none when
// they are equal. A field that only GitHub has counts only when it is not empty, and every list is
// a set. Without a bypass list in got it is not compared: GitHub leaves it out for a reader who
// may not edit the ruleset.
func diff(want, got map[string]any) []string {
	w, g := map[string]any{}, map[string]any{}
	for _, field := range comparedFields {
		if field == bypassField && !bypassVisible(got) {
			continue
		}
		if v, ok := want[field]; ok {
			w[field] = v
		}
		if v, ok := got[field]; ok {
			g[field] = v
		}
	}
	return diffKeys(w, g, func(key string) string { return key }, empty)
}

func diffValue(path string, want, got any) []string {
	switch w := want.(type) {
	case map[string]any:
		if g, ok := got.(map[string]any); ok {
			return diffKeys(w, g, func(key string) string { return path + "." + key }, empty)
		}
	case []any:
		if g, ok := got.([]any); ok {
			never := func(any) bool { return false }
			return diffKeys(asSet(w), asSet(g), func(key string) string { return path + "[" + key + "]" }, never)
		}
	}
	if reflect.DeepEqual(want, got) {
		return nil
	}
	return []string{line(path, asJSON(want), asJSON(got))}
}

// diffKeys compares two maps key by key; an extra value in got does not count when ignore says so.
func diffKeys(want, got map[string]any, path func(string) string, ignore func(any) bool) []string {
	keys := map[string]bool{}
	for k := range want {
		keys[k] = true
	}
	for k, v := range got {
		if _, inWant := want[k]; inWant || !ignore(v) {
			keys[k] = true
		}
	}
	var lines []string
	for _, k := range slices.Sorted(maps.Keys(keys)) {
		w, inWant := want[k]
		g, inGot := got[k]
		switch {
		case !inGot:
			lines = append(lines, line(path(k), asJSON(w), "nothing"))
		case !inWant:
			lines = append(lines, line(path(k), "nothing", asJSON(g)))
		default:
			lines = append(lines, diffValue(path(k), w, g)...)
		}
	}
	return lines
}

// asSet keys the elements of a list by what identifies them. A repeated key gets a number, so a
// second rule of one type still shows.
func asSet(list []any) map[string]any {
	set := map[string]any{}
	for _, v := range list {
		base := identity(v)
		key := base
		for n := 2; ; n++ {
			if _, taken := set[key]; !taken {
				break
			}
			key = fmt.Sprintf("%s#%d", base, n)
		}
		set[key] = v
	}
	return set
}

func identity(v any) string {
	if o, ok := v.(map[string]any); ok {
		switch {
		case o["context"] != nil:
			return fmt.Sprint(o["context"])
		case o["actor_type"] != nil:
			return fmt.Sprintf("%v %s", o["actor_type"], asJSON(o["actor_id"]))
		case o["type"] != nil:
			return fmt.Sprint(o["type"])
		}
	}
	if s, ok := v.(string); ok {
		return s
	}
	return asJSON(v)
}

// empty reports whether v says nothing: false, 0, "", null, [], or an object of only such values.
func empty(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case bool:
		return !x
	case float64:
		return x == 0
	case string:
		return x == ""
	case []any:
		return len(x) == 0
	case map[string]any:
		for _, inner := range x {
			if !empty(inner) {
				return false
			}
		}
		return true
	}
	return false
}

func line(path, want, got string) string {
	return fmt.Sprintf("%s: want %s, got %s", path, want, got)
}

func asJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprint(v)
	}
	return string(b)
}
