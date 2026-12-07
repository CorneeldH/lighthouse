package protocol

import (
	"reflect"
	"strings"
	"testing"
)

// metaFields is the JSON of a valid first line, one field per entry, in the writer's order.
func metaFields() []string {
	return []string{
		`"kind":"spec"`, `"version":2`, `"part":1`, `"parts":3`, `"file":"specs/x.md"`,
		`"commit":"` + strings.Repeat("a", 40) + `"`, `"hash":"` + strings.Repeat("0", 12) + `"`, `"replaces":null`,
	}
}

// metaBody writes the first line of an artefact comment from fields, after replacing the
// field that starts with the key of each override (a key of "" appends).
func metaBody(overrides ...string) string {
	fields := metaFields()
	for _, o := range overrides {
		key, _, _ := strings.Cut(o, ":")
		replaced := false
		for i, f := range fields {
			if strings.HasPrefix(f, key+":") {
				fields[i], replaced = o, true
			}
		}
		if !replaced {
			fields = append(fields, o)
		}
	}
	return "<!-- lighthouse: {" + strings.Join(fields, ",") + "} -->\n<sub>x</sub>\n\nbody"
}

// without drops the field with the given key from the valid fields.
func without(keys ...string) string {
	var kept []string
	for _, f := range metaFields() {
		drop := false
		for _, k := range keys {
			drop = drop || strings.HasPrefix(f, k+":")
		}
		if !drop {
			kept = append(kept, f)
		}
	}
	return "<!-- lighthouse: {" + strings.Join(kept, ",") + "} -->"
}

func TestParseArtefactMetaInvalid(t *testing.T) {
	invalid := map[string]string{
		"empty body":          "",
		"no marker":           "plain text",
		"not json":            "<!-- lighthouse: {nope} -->",
		"missing kind":        without(`"kind"`),
		"missing version":     without(`"version"`),
		"missing part":        without(`"part"`),
		"missing parts":       without(`"parts"`),
		"missing file":        without(`"file"`),
		"missing commit":      without(`"commit"`),
		"missing hash":        without(`"hash"`),
		"missing replaces":    without(`"replaces"`),
		"kind not a string":   metaBody(`"kind":1`),
		"kind unknown":        metaBody(`"kind":"memo"`),
		"file not a string":   metaBody(`"file":1`),
		"commit not a string": metaBody(`"commit":1`),
		"commit short":        metaBody(`"commit":"abc"`),
		"hash not a string":   metaBody(`"hash":1`),
		"hash upper case":     metaBody(`"hash":"` + strings.Repeat("A", 12) + `"`),
		"version a string":    metaBody(`"version":"2"`),
		"version zero":        metaBody(`"version":0`),
		"part zero":           metaBody(`"part":0`),
		"part a float":        metaBody(`"part":1.5`),
		"parts negative":      metaBody(`"parts":-1`),
		"part after parts":    metaBody(`"part":4`),
		"replaces a number":   metaBody(`"replaces":5`),
		"replaces a list":     metaBody(`"replaces":[]`),
	}
	for name, body := range invalid {
		t.Run("invalid "+name, func(t *testing.T) {
			if m, ok := ParseArtefactMeta(body); ok {
				t.Errorf("ParseArtefactMeta read %+v, want false", m)
			}
		})
	}
}

func strPtr(s string) *string { return &s }

func TestParseArtefactMetaValid(t *testing.T) {
	sha, hash := strings.Repeat("a", 40), strings.Repeat("0", 12)
	legacy := `<!-- paia: {"soort":"plan","versie":2,"deel":1,"delen":3,"bestand":"p.md","commit":"` + sha + `","hash":"` + hash + `","vervangt":"u"} -->`
	tests := []struct {
		name, body string
		want       ArtefactMeta
	}{
		{"plain", metaBody(), ArtefactMeta{Kind: "spec", Version: 2, Part: 1, Parts: 3, File: "specs/x.md", Commit: sha, Hash: hash}},
		{"part equals parts", metaBody(`"part":3`), ArtefactMeta{Kind: "spec", Version: 2, Part: 3, Parts: 3, File: "specs/x.md", Commit: sha, Hash: hash}},
		{"kind plan", metaBody(`"kind":"plan"`), ArtefactMeta{Kind: "plan", Version: 2, Part: 1, Parts: 3, File: "specs/x.md", Commit: sha, Hash: hash}},
		{"replaces a string", metaBody(`"replaces":"u"`), ArtefactMeta{Kind: "spec", Version: 2, Part: 1, Parts: 3, File: "specs/x.md", Commit: sha, Hash: hash, Replaces: strPtr("u")}},
		{"replaces an empty string", metaBody(`"replaces":""`), ArtefactMeta{Kind: "spec", Version: 2, Part: 1, Parts: 3, File: "specs/x.md", Commit: sha, Hash: hash, Replaces: strPtr("")}},
		{"legacy keys", legacy, ArtefactMeta{Kind: "plan", Version: 2, Part: 1, Parts: 3, File: "p.md", Commit: sha, Hash: hash, Replaces: strPtr("u")}},
		{"a legacy key after the current one wins", metaBody(`"soort":"plan"`), ArtefactMeta{Kind: "plan", Version: 2, Part: 1, Parts: 3, File: "specs/x.md", Commit: sha, Hash: hash}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := ParseArtefactMeta(tt.body)
			if !ok || !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %+v, %v, want %+v", got, ok, tt.want)
			}
		})
	}
}

func TestParseArtefactMetaExtra(t *testing.T) {
	m, ok := ParseArtefactMeta(metaBody(`"zeta":1`, `"alpha":"x"`))
	if !ok || m.Extra == nil || strings.Join(m.Extra.Keys(), ",") != "zeta,alpha" {
		t.Fatalf("got %+v, %v", m, ok)
	}
	if v, _ := m.Extra.Get("alpha"); v != "x" {
		t.Errorf("alpha = %v", v)
	}
}
