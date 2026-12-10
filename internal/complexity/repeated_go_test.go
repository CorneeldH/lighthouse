package complexity

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// repeatedOf writes src to a temp dir, measures it and returns the repeated_strings findings.
func repeatedOf(t *testing.T, src string) []Score {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "x.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	scores, err := MeasureGo(dir, []string{"x.go"})
	if err != nil {
		t.Fatalf("MeasureGo: %v", err)
	}
	var out []Score
	for _, s := range scores {
		if s.Axis == RepeatedStrings {
			out = append(out, s)
		}
	}
	return out
}

func wantOne(t *testing.T, got []Score, value string, score, line int) {
	t.Helper()
	if len(got) != 1 {
		t.Fatalf("findings = %+v, want exactly one", got)
	}
	g := got[0]
	if g.Lang != LangGo || g.File != "x.go" || g.Func != value || g.Score != score || g.Line != line {
		t.Errorf("finding = %+v, want %s score %d line %d", g, value, score, line)
	}
}

func TestGoRepeatedCountsPositions(t *testing.T) {
	cases := map[string]string{
		"eq":  "func f(s string) bool { return s == \"open\" || s == \"open\" || \"open\" == s }\n",
		"neq": "func f(s string) bool { return s != \"open\" && s != \"open\" && s != \"open\" }\n",
		"mapkey": "var m = map[string]int{\"open\": 1, \"x\": 2}\n" +
			"var n = map[string]int{\"open\": 1}\n" +
			"var o = map[string]int{\"open\": 1}\n",
		"nested": "var m = []map[string]int{{\"open\": 1}, {\"open\": 2}, {\"open\": 3}}\n",
		"index":  "func f(r map[string]int) int { return r[\"open\"] + r[\"open\"] + r[\"open\"] }\n",
		"case":   "func f(s string) {\n\tswitch s {\n\tcase \"open\":\n\tcase \"open\":\n\tcase \"open\":\n\t}\n}\n",
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			line := 3
			if name == "case" {
				line = 5
			}
			wantOne(t, repeatedOf(t, "package x\n\n"+body), `"open"`, 3, line)
		})
	}
}

func TestGoRepeatedLineIsFirstOccurrence(t *testing.T) {
	src := "package x\n\nfunc f(s string) bool {\n\n\treturn s == \"open\" ||\n\t\ts == \"open\" ||\n\t\ts == \"open\"\n}\n"
	wantOne(t, repeatedOf(t, src), `"open"`, 3, 5)
}

func TestGoRepeatedIgnoresOtherPositions(t *testing.T) {
	src := `package x

import (
	"fmt"
	"fmt"
	"fmt"
)

type T struct {
	A string ` + "`json:\"a\"`" + `
	B string ` + "`json:\"a\"`" + `
	C string ` + "`json:\"a\"`" + `
}

func f(s string) string {
	fmt.Println("a", "a", "a")
	x := "a"
	x = "a"
	if s == "" || s != "" || s == "" {
		return "a"
	}
	return "a"
}
`
	if got := repeatedOf(t, src); len(got) != 0 {
		t.Fatalf("findings = %+v, want none", got)
	}
}

func TestGoRepeatedTwoIsNotEnough(t *testing.T) {
	src := "package x\n\nfunc f(s string) bool { return s == \"open\" || s == \"open\" }\n"
	if got := repeatedOf(t, src); len(got) != 0 {
		t.Fatalf("findings = %+v, want none", got)
	}
}

func TestGoRepeatedRawAndInterpretedAreOne(t *testing.T) {
	src := "package x\n\nfunc f(s string) bool { return s == \"a\" || s == `a` || s == \"a\" }\n"
	wantOne(t, repeatedOf(t, src), `"a"`, 3, 3)
}

func TestGoRepeatedRawWithNewlineKeepsQuotedFunc(t *testing.T) {
	src := "package x\n\nfunc f(s string) bool { return s == `a\nb` || s == \"a\\nb\" || s == `a\nb` }\n"
	got := repeatedOf(t, src)
	wantOne(t, got, `"a\nb"`, 3, 3)
	if strings.Contains(got[0].Func, "\n") {
		t.Errorf("Func %q contains a raw newline", got[0].Func)
	}
}

func TestGoRepeatedParensAndMultiCase(t *testing.T) {
	src := `package x

func f(s string) bool {
	switch s {
	case "x", "y":
	}
	return ("x") == s || s != "x"
}
`
	wantOne(t, repeatedOf(t, src), `"x"`, 3, 5)
}

func TestGoRepeatedCaseOfTypeSwitchDoesNotCount(t *testing.T) {
	src := `package x

func f(v any) {
	switch v.(type) {
	case "a":
	case "a":
	case "a":
	}
}
`
	// Invalid Go semantically, but it parses: a type switch holds types, never values.
	if got := repeatedOf(t, src); len(got) != 0 {
		t.Fatalf("findings = %+v, want none", got)
	}
}

func TestGoRepeatedMultipleValuesSortedByLine(t *testing.T) {
	src := `package x

func f(s string) bool {
	return s == "b" || s == "a" || s == "b" || s == "a" || s == "b" || s == "a" || s == "c"
}
`
	got := repeatedOf(t, src)
	if len(got) != 2 || got[0].Func != `"b"` || got[1].Func != `"a"` || got[0].Score != 3 || got[1].Score != 3 {
		t.Fatalf("findings = %+v, want \"b\" then \"a\", score 3 each", got)
	}
}

func TestGoRepeatedCountsPerFile(t *testing.T) {
	dir := t.TempDir()
	one := "package x\n\nfunc f(s string) bool { return s == \"a\" || s == \"a\" }\n"
	for _, n := range []string{"a.go", "b.go"} {
		if err := os.WriteFile(filepath.Join(dir, n), []byte(one), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	scores, err := MeasureGo(dir, []string{"a.go", "b.go"})
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range scores {
		if s.Axis == RepeatedStrings {
			t.Fatalf("finding %+v: two per file, four over the repo, must not count", s)
		}
	}
}

func TestGoRepeatedIgnoresNolint(t *testing.T) {
	src := `package x

func f(s string) bool {
	//nolint:goconst
	a := s == "open"
	//nolint
	b := s == "open"
	c := s == "open" //nolint:goconst
	return a && b && c
}
`
	wantOne(t, repeatedOf(t, src), `"open"`, 3, 5)
}

func TestGoRepeatedSkipsGenerated(t *testing.T) {
	src := "// Code generated by hand. DO NOT EDIT.\n\npackage x\n\nfunc f(s string) bool { return s == \"a\" || s == \"a\" || s == \"a\" }\n"
	if got := repeatedOf(t, src); len(got) != 0 {
		t.Fatalf("findings = %+v, want none", got)
	}
}
