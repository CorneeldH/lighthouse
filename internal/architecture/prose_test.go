package architecture

import (
	"strconv"
	"strings"
	"testing"
)

var enHeadings = []string{"What it does", "Main flows", "Invariants", "Where to start reading", "Rejected approaches", "Known pitfalls"}

const x = "docs/architecture/x.md"

const frontX = "---\narea: x\nsummary: X does things.\npackages:\n  - a\nskills:\n  - pack/core/skills/s\npaths:\n  - path: web/index.html\n    summary: The page.\n---\n# X\n"

// sixHeadings is the body of an area doc with the six headings and no content.
func sixHeadings() string { return headingsBody(enHeadings, "") }

func headingsBody(heads []string, invariants string) string {
	var b strings.Builder
	for _, h := range heads {
		b.WriteString("\n## " + h + "\n")
		if h == "Invariants" || h == "Invarianten" {
			b.WriteString(invariants)
		}
	}
	return b.String()
}

// proseRoot is a clean fixture whose area doc x has the given body after its front matter.
func proseRoot(t *testing.T, body string, extra map[string]string) string {
	t.Helper()
	files := checkFiles()
	files["docs/architecture/x.md"] = frontX + body
	files["a/a_test.go"] = "package a\n\nfunc TestA(t *testing.T) {}\n"
	files["a/a.py"] = "x\n"
	files["tests/test_a.py"] = "def test_thing():\n    pass\n"
	files["web/x/App.test.tsx"] = "x\n"
	for k, v := range extra {
		files[k] = v
	}
	return cleanRoot(t, files)
}

// at is the "path:line" of the first line of rel that contains text.
func at(t *testing.T, root, rel, text string) string {
	t.Helper()
	for i, l := range strings.Split(readRel(t, root, rel), "\n") {
		if strings.Contains(l, text) {
			return rel + ":" + strconv.Itoa(i+1)
		}
	}
	t.Fatalf("%q not in %s", text, rel)
	return ""
}

func invDoc(inv string) string { return headingsBody(enHeadings, inv) }

func TestCheckHeadingsOrder(t *testing.T) {
	swapped := []string{"What it does", "Invariants", "Main flows", "Where to start reading", "Rejected approaches", "Known pitfalls"}
	t.Run("swapped", func(t *testing.T) {
		root := proseRoot(t, headingsBody(swapped, ""), nil)
		wantFindings(t, checkFindings(t, root), [2]string{at(t, root, x, "## Invariants"), "heading ## Invariants where ## Hoofdstromen"})
	})
	t.Run("missing", func(t *testing.T) {
		root := proseRoot(t, headingsBody(enHeadings[:5], ""), nil)
		wantFindings(t, checkFindings(t, root), [2]string{at(t, root, x, "## Rejected approaches") + "", "heading ## Bekende valkuilen / Known pitfalls missing"})
	})
	t.Run("extra", func(t *testing.T) {
		root := proseRoot(t, sixHeadings()+"\n## More\n", nil)
		wantFindings(t, checkFindings(t, root), [2]string{at(t, root, x, "## More"), "extra heading ## More"})
	})
	t.Run("nl variants are clean", func(t *testing.T) {
		nl := []string{"Wat het doet", "Hoofdstromen", "Invarianten", "Waar je begint met lezen", "Afgewezen aanpakken", "Bekende valkuilen"}
		root := proseRoot(t, headingsBody(nl, ""), nil)
		wantFindings(t, checkFindings(t, root))
	})
}

func TestCheckInvariantNoTest(t *testing.T) {
	root := proseRoot(t, invDoc("- It never lies.\n"), nil)
	wantFindings(t, checkFindings(t, root), [2]string{at(t, root, x, "It never lies."), "no test reference"})
}

func TestCheckInvariantNoTestYetIsNote(t *testing.T) {
	root := proseRoot(t, invDoc("- It never lies. (no test yet)\n"), nil)
	res, err := Check(root, genCfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Findings) != 0 {
		t.Fatalf("want none, got %v", res.Findings)
	}
	if len(res.Notes) != 1 || res.Notes[0] != "docs/architecture/x.md: 1 invariant(s) marked (no test yet)" {
		t.Fatalf("notes: %v", res.Notes)
	}
}

func TestCheckTestRefMissingFile(t *testing.T) {
	root := proseRoot(t, invDoc("- It holds. `a/gone_test.go`\n"), nil)
	wantFindings(t, checkFindings(t, root), [2]string{at(t, root, x, "a/gone_test.go"), "a/gone_test.go is not tracked"})
}

func TestCheckTestRefRenamed(t *testing.T) {
	root := proseRoot(t, invDoc("- Ok. `a/a_test.go:TestA`\n- Gone. `a/a_test.go:TestGone`\n"), nil)
	wantFindings(t, checkFindings(t, root), [2]string{at(t, root, x, "TestGone"), "TestGone"})
}

func TestCheckTestRefPython(t *testing.T) {
	root := proseRoot(t, invDoc("- Ok. `tests/test_a.py:test_thing`\n- Gone. `tests/test_a.py:test_gone`\n"), nil)
	wantFindings(t, checkFindings(t, root), [2]string{at(t, root, x, "test_gone"), "test_gone"})
}

func TestCheckTestRefTSX(t *testing.T) {
	root := proseRoot(t, invDoc("- Ok. `web/x/App.test.tsx`\n- Named. `web/x/App.test.tsx:Foo`\n"), nil)
	wantFindings(t, checkFindings(t, root), [2]string{at(t, root, x, "Foo"), "test names are checked in Go and Python only"})
}

func TestCheckRepoPathForms(t *testing.T) {
	clean := "See `a/`, `a/a.go`, `a/a.go:12`, `internal/<name>/`, `x/...` and `go test ./...`.\n\n```\n`a/gone.go`\n```\n"
	root := proseRoot(t, sixHeadings()+"\n"+clean, nil)
	wantFindings(t, checkFindings(t, root))

	root = proseRoot(t, sixHeadings()+"\nSee `a/gone.go`.\n", nil)
	wantFindings(t, checkFindings(t, root), [2]string{at(t, root, x, "See `a/gone.go`"), "a/gone.go"})
}

func TestCheckDeadLink(t *testing.T) {
	root := proseRoot(t, sixHeadings()+"\nSee [it](nope.md).\n", nil)
	wantFindings(t, checkFindings(t, root), [2]string{at(t, root, x, "(nope.md)"), "nope.md"})
}
