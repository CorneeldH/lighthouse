package maps

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/orderedjson"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

func readFile(t *testing.T, root, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, rel))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// generateRepo runs Generate on a fixture holding the given catalog (none when "").
func generateRepo(t *testing.T, catalog string) string {
	t.Helper()
	files := checkFixture()
	if catalog != "" {
		files[catalogFile] = catalog
	}
	return fixtureRepo(t, files)
}

func mustGenerate(t *testing.T, root string, repo repoconfig.Repo) []string {
	t.Helper()
	changed, err := Generate(root, repo)
	if err != nil {
		t.Fatal(err)
	}
	return changed
}

func TestGenerateAddsMissing(t *testing.T) {
	root := generateRepo(t, `{"items":[]}`)
	if got := mustGenerate(t, root, checkRepo()); !slices.Equal(got, []string{catalogFile}) {
		t.Errorf(fmtChanged, got)
	}
	got := readFile(t, root, catalogFile)
	doc, err := Load(root, catalogFile)
	if err != nil {
		t.Fatal(err)
	}
	items, _ := Select(doc, itemsSel)
	if len(items) != 2 {
		t.Fatalf("items = %d in %s", len(items), got)
	}
	o := items[0].Value.(*orderedjson.Object)
	if k := strings.Join(o.Keys(), ","); k != "id,kind,status,ref,what,why" {
		t.Errorf("key order = %s", k)
	}
	if w := strField(items[0], fWhat); w != alphaWhat {
		t.Errorf("what = %q", w)
	}
	if w := strField(items[0], fWhy); w != Placeholder {
		t.Errorf("why = %q", w)
	}
	res, err := Check(root, checkRepo())
	if err != nil {
		t.Fatal(err)
	}
	wantProbs := []string{"catalog.json: skill:alpha: why not written", "catalog.json: skill:beta: why not written"}
	if !slices.Equal(res.Problems, wantProbs) {
		t.Errorf("problems = %q", res.Problems)
	}
}

func TestGenerateVariantSkill(t *testing.T) {
	root := fixtureRepo(t, map[string]string{
		"pack/core/skills/rp/claude/SKILL.md": "---\ndescription: via variant\n---\n",
		catalogFile:                           `{"items":[]}`,
	})
	repo := checkRepo()
	repo.Maps[0].Derive[0].Files = []string{"SKILL.md", "claude/SKILL.md"}
	mustGenerate(t, root, repo)
	doc, _ := Load(root, catalogFile)
	items, _ := Select(doc, itemsSel)
	if len(items) != 1 || strField(items[0], fWhat) != "via variant" {
		t.Errorf("catalog = %s", readFile(t, root, catalogFile))
	}
}

func TestGenerateIdempotent(t *testing.T) {
	root := generateRepo(t, `{"items":[]}`)
	mustGenerate(t, root, checkRepo())
	first := readFile(t, root, catalogFile)
	if got := mustGenerate(t, root, checkRepo()); len(got) != 0 {
		t.Errorf("second run changed %q", got)
	}
	if second := readFile(t, root, catalogFile); second != first {
		t.Errorf("bytes differ:\n%s\n%s", first, second)
	}
}

func TestGenerateKeepsWrittenText(t *testing.T) {
	root := generateRepo(t, `{"items":[]}`)
	mustGenerate(t, root, checkRepo())
	edited := strings.Replace(readFile(t, root, catalogFile), Placeholder, "My own why", 1)
	if err := os.WriteFile(filepath.Join(root, catalogFile), []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		mustGenerate(t, root, checkRepo())
		if got := readFile(t, root, catalogFile); got != edited {
			t.Fatalf("written text lost:\n%s", got)
		}
	}
}

// formatted is what orderedjson.Marshal writes for the given JSON.
func formatted(t *testing.T, raw string) string {
	t.Helper()
	v, err := orderedjson.Parse([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	b, err := orderedjson.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

const (
	catalogFile = "catalog.json"
	aViewFile   = "a-view.json"
	itemsSel    = "items[]"
	fWhat       = "what"
	fWhy        = "why"
	fSource     = "source"
	idAlpha     = "skill:alpha"
	ownerLH     = "lighthouse"
	xSrc        = "x"
	fmtChanged  = "changed = %q"
	alphaWhat   = "Does alpha things"
	alphaDir    = "pack/core/skills/alpha"
)

const keepZ = `{"id":"z:last","kind":"skill","status":"idea","manual":true,"what":"w","why":"y"}`

func TestGenerateKeepsOrder(t *testing.T) {
	catalog := formatted(t, `{"items":[`+keepZ+`,`+alphaItem+`]}`)
	root := generateRepo(t, catalog)
	mustGenerate(t, root, checkRepo())
	got := readFile(t, root, catalogFile)
	if !strings.HasPrefix(got, strings.TrimSuffix(catalog, "\n  ]\n}\n")) {
		t.Errorf("existing lines changed:\n%s", got)
	}
	if strings.Index(got, "z:last") > strings.Index(got, idAlpha) {
		t.Error("item order changed")
	}
	if !strings.Contains(got, "skill:beta") {
		t.Error("missing item not added")
	}
}

func TestGenerateNormalizesIndent(t *testing.T) {
	raw := `{"items":[` + keepZ + `,` + alphaItem + `,` + betaItem + `], "note": "x"}`
	root := generateRepo(t, "{\n    \"items\": [\n"+strings.TrimSuffix(strings.TrimPrefix(raw, `{"items":[`), `], "note": "x"}`)+"\n    ],\n    \"note\": \"x\"\n}\n")
	mustGenerate(t, root, checkRepo())
	if got, want := readFile(t, root, catalogFile), formatted(t, raw); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestGenerateDerivedOverwrites(t *testing.T) {
	drift := strings.Replace(alphaItem, alphaWhat, "Old text", 1)
	own := strings.Replace(betaItem, `"why":"Because"`, `"why":"Mine"`, 1)
	root := generateRepo(t, `{"items":[`+drift+`,`+own+`]}`)
	mustGenerate(t, root, checkRepo())
	doc, _ := Load(root, catalogFile)
	items, _ := Select(doc, itemsSel)
	if w := strField(items[0], fWhat); w != alphaWhat {
		t.Errorf("what = %q, want derived", w)
	}
	if w := strField(items[1], fWhy); w != "Mine" {
		t.Errorf("why = %q, want kept", w)
	}
}

func TestGenerateDerivedEmptyKeeps(t *testing.T) {
	root := fixtureRepo(t, map[string]string{
		"pack/core/skills/alpha/SKILL.md": "---\nname: alpha\n---\n",
		catalogFile:                       `{"items":[` + alphaItem + `]}`,
	})
	mustGenerate(t, root, checkRepo())
	doc, _ := Load(root, catalogFile)
	items, _ := Select(doc, itemsSel)
	if w := strField(items[0], fWhat); w != alphaWhat {
		t.Errorf("what = %q, want kept when the derived value is empty", w)
	}
}

func TestGenerateViewSource(t *testing.T) {
	blob := "https://github.com/o/r/blob/dev/pack/core/skills/"
	view := `{"chips":[` +
		`{"id":"c1","owner":"lighthouse","catalog":"skill:alpha","source":"` + blob + `beta"},` +
		`{"id":"c2","owner":"lighthouse","catalog":"skill:alpha","source":"pack/core/skills/beta"},` +
		`{"id":"c3","owner":"lighthouse","catalog":"skill:alpha"},` +
		`{"id":"c4","owner":"lighthouse","catalog":"skill:nope","source":"x"},` +
		`{"id":"c5","owner":"other","catalog":"skill:alpha","source":"x"},` +
		`{"id":"c6","owner":"lighthouse","catalog":"skill:both","source":"` + blob + `beta"}]}`
	files := checkFixture()
	both := strings.Replace(alphaItem, `"id":"skill:alpha"`, `"id":"skill:both"`, 1)
	both = strings.Replace(both, `{"path":"pack/core/skills/alpha"}`, `[{"path":"pack/core/skills/alpha"},{"path":"pack/core/skills/beta"}]`, 1)
	files[catalogFile] = strings.Replace(viewCatalog, `]}`, `,`+both+`]}`, 1)
	files[aViewFile] = view
	root := fixtureRepo(t, files)
	repo := checkRepo()
	vm := viewMap()
	vm.File = aViewFile
	repo.Maps = append(repo.Maps, vm)
	if got := mustGenerate(t, root, repo); !slices.Equal(got, []string{aViewFile, catalogFile}) {
		t.Errorf(fmtChanged, got)
	}
	doc, _ := Load(root, aViewFile)
	items, _ := Select(doc, "chips[]")
	want := []string{blob + "alpha", alphaDir, "", xSrc, xSrc, blob + "beta"}
	for i, it := range items {
		if got := strField(it, fSource); got != want[i] {
			t.Errorf("chip %d source = %q, want %q", i+1, got, want[i])
		}
	}
	if _, ok := Field(items[2], fSource); ok {
		t.Error("item without source got one")
	}
	if got := mustGenerate(t, root, repo); len(got) != 0 {
		t.Errorf("second run changed %q", got)
	}
}

func TestGenerateCreatesCatalog(t *testing.T) {
	root := generateRepo(t, "")
	if got := mustGenerate(t, root, checkRepo()); !slices.Equal(got, []string{catalogFile}) {
		t.Errorf(fmtChanged, got)
	}
	if got := readFile(t, root, catalogFile); !strings.Contains(got, idAlpha) || !strings.Contains(got, "skill:beta") {
		t.Errorf("catalog = %s", got)
	}
}

func TestGenerateYAMLRefused(t *testing.T) {
	root := generateRepo(t, "")
	repo := checkRepo()
	repo.Maps[0].File = "catalog.yaml"
	_, err := Generate(root, repo)
	if err == nil || !strings.Contains(err.Error(), "generate supports JSON only") {
		t.Errorf("err = %v", err)
	}
}

func TestGenerateNoRefWhenPathEmpty(t *testing.T) {
	root := fixtureRepo(t, map[string]string{"catalog.json": `{"items":[]}`})
	repo := repoconfig.Repo{Slug: "o/r", Maps: []repoconfig.Map{{
		Name: "c", Role: "catalog", File: catalogFile, Items: itemsSel, Text: []string{fWhat},
		Cover: []repoconfig.Cover{{Kind: "job", Registry: "scheduled-jobs", ID: "job:{name}"}},
	}}}
	mustGenerate(t, root, repo)
	doc, _ := Load(root, catalogFile)
	items, _ := Select(doc, itemsSel)
	if len(items) == 0 {
		t.Fatal("no jobs added")
	}
	if _, ok := Field(items[0], "ref"); ok {
		t.Error("item without a path has a ref")
	}
}

func TestGenerateViewUntouched(t *testing.T) {
	view := `{"chips": [{"id":"c1","owner":"lighthouse","catalog":"skill:alpha","source":"pack/core/skills/alpha"}]}`
	files := checkFixture()
	files[catalogFile] = formatted(t, viewCatalog)
	files["view.json"] = view
	root := fixtureRepo(t, files)
	repo := checkRepo()
	repo.Maps = append(repo.Maps, viewMap())
	if got := mustGenerate(t, root, repo); len(got) != 0 {
		t.Errorf(fmtChanged, got)
	}
	if got := readFile(t, root, "view.json"); got != view {
		t.Errorf("view rewritten: %s", got)
	}
}
