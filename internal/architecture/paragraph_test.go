package architecture

import (
	"strconv"
	"strings"
	"testing"
)

const (
	areaDocPath  = "docs/architecture/x.md"
	paragraphMsg = "paragraph has 151 words, the limit is 150: split it or shorten it (see docs/levende-docs.md)"
)

// nWords is n words of filler on one line.
func nWords(n int) string { return strings.TrimSpace(strings.Repeat("filler ", n)) }

// appendAtLine appends text after a blank line and returns the 1-based line where text starts.
func appendAtLine(t *testing.T, root, rel, text string) int {
	t.Helper()
	content := readRel(t, root, rel)
	edit(t, root, rel, content+"\n"+text+"\n")
	return strings.Count(content, "\n") + 2
}

// Classification: behavioural. Fails when no paragraph maximum is checked or it is misplaced.
func TestCheckParagraphTooLong(t *testing.T) {
	for name, tc := range map[string]struct {
		words int
		clean bool
	}{"150": {150, true}, "151": {151, false}} {
		t.Run(name, func(t *testing.T) {
			root := cleanRoot(t, checkFiles())
			line := appendAtLine(t, root, areaDocPath, nWords(tc.words))
			got := checkFindings(t, root)
			if tc.clean {
				if len(got) != 0 {
					t.Fatalf("want none, got %v", got)
				}
				return
			}
			wantFindings(t, got, [2]string{areaDocPath + ":" + strconv.Itoa(line), paragraphMsg})
		})
	}
}

// Classification: behavioural. Fails when merging paragraphs gets past the check (AC 2).
func TestCheckMergedParagraphsStayRed(t *testing.T) {
	root := cleanRoot(t, checkFiles())
	line := appendAtLine(t, root, areaDocPath, strings.Repeat(nWords(60)+"\n", 4))
	got := checkFindings(t, root)
	wantFindings(t, got, [2]string{areaDocPath + ":" + strconv.Itoa(line), "paragraph has 240 words"})
}

// Classification: behavioural. Fails when lists, tables or code count as one paragraph or as prose.
func TestCheckParagraphStructures(t *testing.T) {
	long := nWords(400)
	item := func(pre string) string { return pre + nWords(100) + "\n" }
	for name, body := range map[string]string{
		"table and code": "| " + long + " |\n\n```\n" + long + "\n```",
		"list items":     item("- ") + item("- ") + item("- "),
		"nested items":   "- top\n" + item("  - ") + item("  - "),
		"numbered items": item("1. ") + item("2. ") + item("3. "),
	} {
		t.Run(name, func(t *testing.T) {
			root := cleanRoot(t, checkFiles())
			appendAtLine(t, root, areaDocPath, body)
			if got := checkFindings(t, root); len(got) != 0 {
				t.Fatalf("want none, got %v", got)
			}
		})
	}
	t.Run("indented continuation", func(t *testing.T) {
		root := cleanRoot(t, checkFiles())
		line := appendAtLine(t, root, areaDocPath, "- top\n  "+nWords(100)+"\n  "+nWords(100))
		got := checkFindings(t, root)
		wantFindings(t, got, [2]string{areaDocPath + ":" + strconv.Itoa(line), "paragraph has 202 words"})
	})
}

// Classification: behavioural. Fails when a doc kind is left out of the paragraph check.
func TestCheckParagraphEveryDocKind(t *testing.T) {
	for _, rel := range []string{"docs/architecture/README.md", areaDocPath, partPath, fxFactoryDoc} {
		t.Run(rel, func(t *testing.T) {
			root := partRoot(t, "---\narea: x\n---\n# Extra\n", true)
			line := appendAtLine(t, root, rel, nWords(151))
			got := checkFindings(t, root)
			wantFindings(t, got, [2]string{rel + ":" + strconv.Itoa(line), paragraphMsg})
		})
	}
}

// Classification: behavioural. Fails when another repo gets a finding instead of a warning note.
func TestCheckParagraphOtherRepoWarns(t *testing.T) {
	files := checkFiles()
	delete(files, fixtureMainFile)
	delete(files, fxFactoryDoc)
	delete(files, "docs/areas/zbin.md")
	delete(files, "docs/architecture/zbin.md")
	root := cleanRoot(t, files)
	line := appendAtLine(t, root, areaDocPath, nWords(151))
	res, err := Check(root, genCfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Findings) != 0 {
		t.Fatalf("want no findings, got %v", res.Findings)
	}
	want := "warning: " + areaDocPath + ":" + strconv.Itoa(line) + ": " + paragraphMsg
	if len(res.Notes) != 1 || res.Notes[0] != want {
		t.Errorf("notes = %v, want %q", res.Notes, want)
	}
}
