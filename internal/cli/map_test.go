package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	mapBase = "[project]\nlanguage = \"en\"\n\n[forge]\nrepo = \"o/r\"\n"
	mapTOML = mapBase + "\n[[map]]\nname = \"catalog\"\nrole = \"catalog\"\n" +
		"file = \"docs/site/data/catalog.json\"\nitems = \"items[]\"\ntext = [\"what\", \"why\"]\n\n" +
		"[[map.cover]]\nkind = \"skill\"\neach = \"pack/*/skills/*\"\nid = \"skill:{name}\"\n"
	mapSkill   = "---\nname: alpha\ndescription: Does alpha\n---\nbody\n"
	mapCatalog = "docs/site/data/catalog.json"
	mapItem    = `{"id":"skill:alpha","kind":"skill","status":"works","ref":{"path":"pack/core/skills/alpha"},"what":"Does alpha","why":"Because"}`
)

func mapRepo(t *testing.T, toml, catalog string) {
	t.Helper()
	files := map[string]string{
		"lighthouse.toml":                 toml,
		"pack/core/skills/alpha/SKILL.md": mapSkill,
	}
	if catalog != "" {
		files[mapCatalog] = catalog
	}
	directionRepo(t, files)
}

func runMap(t *testing.T, sub string) (code int, out, errOut string) {
	t.Helper()
	var o, e bytes.Buffer
	root := NewRoot(strings.NewReader(""), &o, &e)
	root.SetArgs([]string{"map", sub})
	code = execute(root, &e)
	return code, o.String(), e.String()
}

// Classification: cli-output. Fails when a catalog that matches the code stops giving exit 0
// with no output.
func TestMapCheckClean(t *testing.T) {
	mapRepo(t, mapTOML, `{"items":[`+mapItem+`]}`)
	code, out, errOut := runMap(t, "check")
	if code != 0 || out != "" || errOut != "" {
		t.Errorf("code %d out %q err %q", code, out, errOut)
	}
}

// Classification: cli-output. Fails when a problem stops giving exit 1 with one stdout line.
func TestMapCheckProblems(t *testing.T) {
	mapRepo(t, mapTOML, `{"items":[]}`)
	code, out, _ := runMap(t, "check")
	want := mapCatalog + ": skill:alpha: not in the catalog (run: lighthouse map generate)\n"
	if code != 1 || out != want {
		t.Errorf("code %d out %q, want 1 and %q", code, out, want)
	}
}

// Classification: cli-output. Fails when a catalog that is not valid JSON, or has a duplicate
// key, stops giving COULD NOT CHECK on stderr with exit 3.
func TestMapCheckBrokenJSON(t *testing.T) {
	for name, catalog := range map[string]string{
		"invalid":   `{"items":[`,
		"duplicate": `{"items":[` + mapItem + `],"items":[]}`,
	} {
		t.Run(name, func(t *testing.T) {
			mapRepo(t, mapTOML, catalog)
			code, out, errOut := runMap(t, "check")
			if code != 3 || out != "" || !strings.HasPrefix(errOut, "map check: COULD NOT CHECK — ") {
				t.Errorf("code %d out %q err %q", code, out, errOut)
			}
		})
	}
}

// Classification: cli-output. Fails when a repo without [[map]] stops giving the one off line
// on stderr with exit 0.
func TestMapOff(t *testing.T) {
	mapRepo(t, mapBase, "")
	for _, sub := range []string{"check", "generate"} {
		code, out, errOut := runMap(t, sub)
		want := "map " + sub + ": off: no [[map]] in lighthouse.toml\n"
		if code != 0 || out != "" || errOut != want {
			t.Errorf("%s: code %d out %q err %q", sub, code, out, errOut)
		}
	}
}

// Classification: cli-output. Fails when generate stops printing the changed path, or stops
// writing the missing item so that check is clean afterwards.
func TestMapGenerate(t *testing.T) {
	mapRepo(t, mapTOML, `{"items":[]}`)
	code, out, errOut := runMap(t, "generate")
	if code != 0 || out != mapCatalog+"\n" || errOut != "" {
		t.Errorf("code %d out %q err %q", code, out, errOut)
	}
	data, err := os.ReadFile(filepath.Join(".", mapCatalog))
	if err != nil || !strings.Contains(string(data), "skill:alpha") {
		t.Errorf("catalog after generate: %q, %v", data, err)
	}
}

// Classification: cli-output. Fails when an unparsable lighthouse.toml stops giving exit 3.
func TestMapBrokenConfig(t *testing.T) {
	mapRepo(t, mapBase+"[[map]\n", "")
	for _, sub := range []string{"check", "generate"} {
		code, _, errOut := runMap(t, sub)
		if code != 3 || !strings.HasPrefix(errOut, "map "+sub+": COULD NOT CHECK — lighthouse.toml: ") {
			t.Errorf("%s: code %d err %q", sub, code, errOut)
		}
	}
}
