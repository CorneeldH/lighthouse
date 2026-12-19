package maps

import (
	"testing"

	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

const viewCatalog = `{"items":[` + alphaItem + `,` + betaItem + `]}`

func viewMap() repoconfig.Map {
	return repoconfig.Map{
		Name: "overview", Role: "view", File: "view.json", Items: "chips[]",
		CatalogID: "catalog", Source: "source", Exempt: "issue",
		Match: map[string][]string{"owner": {"lighthouse"}},
	}
}

// checkView runs Check on the catalog fixture plus a view with the given document.
func checkView(t *testing.T, m repoconfig.Map, doc string) []string {
	t.Helper()
	files := checkFixture()
	files["catalog.json"] = viewCatalog
	files["view.json"] = doc
	repo := checkRepo()
	repo.Maps = append(repo.Maps, m)
	res, err := Check(fixtureRepo(t, files), repo)
	if err != nil {
		t.Fatal(err)
	}
	return res.Problems
}

func TestCheckViewUnknownID(t *testing.T) {
	got := checkView(t, viewMap(), `{"chips":[{"id":"c1","owner":"lighthouse","catalog":"skill:nope"}]}`)
	wantProblem(t, got, "view.json: c1: catalog id skill:nope not in the catalog")
	got = checkView(t, viewMap(), `{"chips":[{"id":"c1","owner":"lighthouse","catalog":"skill:alpha"}]}`)
	if len(got) != 0 {
		t.Errorf("known id has problems: %q", got)
	}
}

func TestCheckViewMissingID(t *testing.T) {
	got := checkView(t, viewMap(), `{"chips":[{"id":"c1","owner":"lighthouse"}]}`)
	wantProblem(t, got, "view.json: c1: missing catalog id")
	clean := `{"chips":[{"id":"c2","owner":"superpowers"},{"id":"c3","owner":"lighthouse","issue":"#5"}]}`
	if got := checkView(t, viewMap(), clean); len(got) != 0 {
		t.Errorf("ignored and exempt chips have problems: %q", got)
	}
	got = checkView(t, viewMap(), `{"chips":[{"owner":"lighthouse"}]}`)
	wantProblem(t, got, "view.json: #0: missing catalog id")
}

func TestCheckViewSource(t *testing.T) {
	blob := "https://github.com/o/r/blob/main/pack/core/skills/alpha"
	other := "https://github.com/o/r/blob/main/pack/core/skills/beta"
	doc := func(src string) string {
		return `{"chips":[{"id":"c1","owner":"lighthouse","catalog":"skill:alpha","source":"` + src + `"}]}`
	}
	if got := checkView(t, viewMap(), doc(blob)); len(got) != 0 {
		t.Errorf("matching source has problems: %q", got)
	}
	got := checkView(t, viewMap(), doc(other))
	wantProblem(t, got, "view.json: c1: source "+other+" is not a ref of skill:alpha")
}

func TestCheckViewTemplate(t *testing.T) {
	m := repoconfig.Map{Name: "v", Role: "view", File: "view.json", Items: "[].skills[]", CatalogID: "skill:{value}", Exempt: "issue"}
	doc := `[{"skills":["alpha","gone"]},{"skills":["beta"]}]`
	got := checkView(t, m, doc)
	wantProblem(t, got, "view.json: gone: catalog id skill:gone not in the catalog")
	if len(got) != 1 {
		t.Errorf("want one problem, got %q", got)
	}
}
