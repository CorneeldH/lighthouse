package maps

import (
	"slices"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

const alphaItem = `{"id":"skill:alpha","kind":"skill","status":"works","ref":{"path":"pack/core/skills/alpha"},"what":"Does alpha things","why":"Because"}`

func checkFixture() map[string]string {
	return map[string]string{
		"pack/core/skills/alpha/SKILL.md": "---\nname: alpha\ndescription: Does alpha things\n---\nbody\n",
		"pack/core/skills/beta/SKILL.md":  "---\nname: beta\ndescription: 'It''s beta'\n---\nbody\n",
	}
}

func checkRepo() repoconfig.Repo {
	return repoconfig.Repo{Slug: "o/r", Maps: []repoconfig.Map{{
		Name: "catalog", Role: "catalog", File: "catalog.json", Items: "items[]",
		Text:   []string{"what", "why"},
		Cover:  []repoconfig.Cover{{Kind: "skill", Each: "pack/*/skills/*", ID: "skill:{name}"}},
		Derive: []repoconfig.Derive{{Kind: "skill", Field: "what", From: "frontmatter:description"}},
	}}}
}

const betaItem = `{"id":"skill:beta","kind":"skill","status":"works","ref":{"path":"pack/core/skills/beta"},"what":"It's beta","why":"Because"}`

// checkItems runs Check on a catalog holding the given item JSON objects.
func checkItems(t *testing.T, items ...string) []string {
	t.Helper()
	files := checkFixture()
	files["catalog.json"] = `{"items":[` + strings.Join(items, ",") + `]}`
	res, err := Check(fixtureRepo(t, files), checkRepo())
	if err != nil {
		t.Fatal(err)
	}
	return res.Problems
}

func wantProblem(t *testing.T, got []string, want string) {
	t.Helper()
	if !slices.Contains(got, want) {
		t.Errorf("problems %q lack %q", got, want)
	}
}

func TestCheckClean(t *testing.T) {
	manual := `{"id":"job:triage","kind":"job","status":"works","manual":true,"ref":{"path":"pack/core/skills/alpha"},"what":"Does alpha things","why":"y"}`
	if got := checkItems(t, alphaItem, betaItem, manual); len(got) != 0 {
		t.Errorf("clean catalog has problems: %q", got)
	}
}

func TestCheckRef(t *testing.T) {
	missing := strings.Replace(alphaItem, `"ref":{"path":"pack/core/skills/alpha"},`, "", 1)
	got := checkItems(t, missing, betaItem)
	wantProblem(t, got, "catalog.json: skill:alpha: ref: missing")

	gone := strings.Replace(alphaItem, "skills/alpha", "skills/nope", 1)
	got = checkItems(t, gone, betaItem)
	wantProblem(t, got, "catalog.json: skill:alpha: ref: path pack/core/skills/nope does not exist")

	bad := strings.Replace(alphaItem, `{"path":"pack/core/skills/alpha"}`, `"text"`, 1)
	got = checkItems(t, bad, betaItem)
	wantProblem(t, got, "catalog.json: skill:alpha: ref: ref is not an object")
}

func TestCheckCoverMissing(t *testing.T) {
	got := checkItems(t, alphaItem)
	wantProblem(t, got, "catalog.json: skill:beta: not in the catalog (run: lighthouse map generate)")
}

func TestCheckSourceGone(t *testing.T) {
	ghost := `{"id":"skill:ghost","kind":"skill","status":"works","ref":{"path":"pack/core/skills/alpha"},"what":"Does alpha things","why":"y"}`
	got := checkItems(t, alphaItem, betaItem, ghost)
	wantProblem(t, got, "catalog.json: skill:ghost: source gone: skill:ghost")

	manual := strings.Replace(ghost, `"status":"works",`, `"status":"works","manual":true,`, 1)
	planned := `{"id":"skill:soon","kind":"skill","status":"planned","issue":"#1","what":"w","why":"y"}`
	idea := `{"id":"skill:maybe","kind":"skill","status":"idea","what":"w","why":"y"}`
	if got := checkItems(t, alphaItem, betaItem, manual, planned, idea); len(got) != 0 {
		t.Errorf("manual, planned and idea items without source have problems: %q", got)
	}
}

func TestCheckDerivedDrift(t *testing.T) {
	drift := strings.Replace(alphaItem, "Does alpha things", "Old text", 1)
	got := checkItems(t, drift, betaItem)
	wantProblem(t, got, "catalog.json: skill:alpha: derived field what differs from the code")
}

func TestDeriveUnquotes(t *testing.T) {
	root := fixtureRepo(t, checkFixture())
	d := repoconfig.Derive{Field: "what", From: "frontmatter:description"}
	got, err := DeriveValue(root, d, "pack/core/skills/beta")
	if err != nil || got != "It's beta" {
		t.Errorf("DeriveValue = %q, %v; want %q", got, err, "It's beta")
	}
	dn := repoconfig.Derive{Field: "name", From: "dir-name"}
	if got, _ := DeriveValue(root, dn, "pack/core/skills/beta"); got != "beta" {
		t.Errorf("dir-name = %q, want beta", got)
	}
}

func TestDeriveFilesFallback(t *testing.T) {
	root := fixtureRepo(t, map[string]string{"s/claude/SKILL.md": "---\ndescription: via variant\n---\n"})
	d := repoconfig.Derive{Field: "what", From: "frontmatter:description", Files: []string{"SKILL.md", "claude/SKILL.md"}}
	if got, err := DeriveValue(root, d, "s"); err != nil || got != "via variant" {
		t.Errorf("DeriveValue = %q, %v", got, err)
	}
}

func TestCheckNotWritten(t *testing.T) {
	empty := strings.Replace(betaItem, `"why":"Because"`, `"why":""`, 1)
	todo := strings.Replace(alphaItem, `"why":"Because"`, `"why":"`+Placeholder+`"`, 1)
	got := checkItems(t, todo, empty)
	wantProblem(t, got, "catalog.json: skill:alpha: why not written")
	wantProblem(t, got, "catalog.json: skill:beta: why not written")
}

func TestCheckShape(t *testing.T) {
	dup := alphaItem
	kind := strings.Replace(betaItem, `"kind":"skill"`, `"kind":"gizmo"`, 1)
	status := `{"id":"x","kind":"skill","status":"partial","what":"w","why":"y"}`
	planned := `{"id":"y","kind":"skill","status":"planned","what":"w","why":"y"}`
	got := checkItems(t, alphaItem, dup, kind, status, planned)
	wantProblem(t, got, "catalog.json: skill:alpha: duplicate id")
	wantProblem(t, got, "catalog.json: skill:beta: unknown kind gizmo")
	wantProblem(t, got, "catalog.json: x: unknown status partial")
	wantProblem(t, got, "catalog.json: y: planned without issue")
}

func TestCheckSorted(t *testing.T) {
	got := checkItems(t)
	if !slices.IsSorted(got) || len(got) != 2 {
		t.Errorf("want two sorted problems, got %q", got)
	}
}

func TestCheckCouldNotCheck(t *testing.T) {
	for name, body := range map[string]string{
		"invalid":   `{"items":[`,
		"duplicate": `{"items":[],"items":[]}`,
	} {
		files := checkFixture()
		files["catalog.json"] = body
		if _, err := Check(fixtureRepo(t, files), checkRepo()); err == nil {
			t.Errorf("%s catalog: no error", name)
		}
	}
	if _, err := Check(fixtureRepo(t, checkFixture()), checkRepo()); err == nil {
		t.Error("missing catalog: no error")
	}
}

// A planned item may carry its issue as a number, the form loop.json uses ("issue": 168).
func TestCheckPlannedNumericIssue(t *testing.T) {
	planned := `{"id":"skill:soon","kind":"skill","status":"planned","issue":168,"what":"w","why":"y"}`
	if got := checkItems(t, alphaItem, betaItem, planned); len(got) != 0 {
		t.Errorf("planned item with a numeric issue has problems: %q", got)
	}
}

func TestCheckMissingID(t *testing.T) {
	noID := strings.Replace(alphaItem, `"id":"skill:alpha",`, "", 1)
	got := checkItems(t, betaItem, noID)
	wantProblem(t, got, "catalog.json: (item 1): missing id")
}
