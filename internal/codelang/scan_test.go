package codelang

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"
)

// wantFinding is one expected row, [line, kind, text, doubt], of scan.json.
type wantFinding struct {
	Line  int
	Kind  string
	Text  string
	Doubt bool
}

func (w *wantFinding) UnmarshalJSON(raw []byte) error {
	var row []any
	if err := json.Unmarshal(raw, &row); err != nil {
		return err
	}
	if len(row) != 4 {
		return errors.New("a want row has four fields")
	}
	line, _ := row[0].(float64)
	kind, _ := row[1].(string)
	text, _ := row[2].(string)
	doubt, _ := row[3].(bool)
	*w = wantFinding{int(line), kind, text, doubt}
	return nil
}

func TestScanFixture(t *testing.T) {
	var cases []struct {
		Language    string        `json:"lang"`
		Name        string        `json:"name"`
		Source      string        `json:"source"`
		Want        []wantFinding `json:"want"`
		CannotCheck bool          `json:"cannot_check"`
	}
	readFixture(t, "scan.json", &cases)
	scorer, err := DefaultScorer()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		t.Run(c.Language+"/"+c.Name, func(t *testing.T) {
			found, err := Scan(scorer, c.Language, c.Source)
			if c.CannotCheck {
				var cc *CannotCheckError
				if !errors.As(err, &cc) {
					t.Fatalf("want a CannotCheckError, got %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			got := []wantFinding{}
			for _, f := range found {
				got = append(got, wantFinding{f.Line, f.Kind, f.Text, f.Doubt})
			}
			want := c.Want
			if want == nil {
				want = []wantFinding{}
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("got %+v, want %+v", got, want)
			}
		})
	}
}

func TestScanUnknownLanguage(t *testing.T) {
	scorer, err := DefaultScorer()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Scan(scorer, "cobol", "x"); err == nil {
		t.Fatal("an unknown language must be an error")
	}
}

// A name on a marked line is not even judged: it produces no unit, so layer 1 is not asked.
func TestMarkedNameProducesNoUnit(t *testing.T) {
	src := "lees_bestand=1 # lighthouse: allow-language\nresultaat=2\n"
	units := scanShell(src)
	var names []string
	for _, u := range units {
		if u.Name {
			names = append(names, u.Text)
		}
	}
	if !reflect.DeepEqual(names, []string{"resultaat"}) {
		t.Errorf("names = %v, want [resultaat]", names)
	}
}

// A comment block keeps the line, text and body Python's Finding carried, marked lines out.
func TestCommentUnitShape(t *testing.T) {
	units := scanGo("package p\n\n// first\n// dit is niet goed // lighthouse: allow-language\nvar x int\n")
	var got []Unit
	for _, u := range units {
		if u.Kind == "comment" {
			got = append(got, u)
		}
	}
	want := []Unit{{Line: 3, Kind: "comment", Text: "first", Body: "first", LineBreaks: true}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestMarkdownUnitShape(t *testing.T) {
	units := scanMarkdown("# Titel [link](x.md)\n\nDit is een alinea\nover twee regels.\n")
	want := []Unit{
		{Line: 1, Kind: "prose", Text: "Titel link", Body: "Titel link"},
		{Line: 3, Kind: "prose", Text: "Dit is een alinea over twee regels.", Body: "Dit is een alinea over twee regels."},
	}
	if !reflect.DeepEqual(units, want) {
		t.Errorf("got %+v, want %+v", units, want)
	}
}

// The hand-written lookarounds and offsets, as a table with literal expectations.
func TestScanLookaroundEdges(t *testing.T) {
	tests := []struct {
		name string
		scan func(string) []Unit
		src  string
		want []string // names, in order
	}{
		{"qualified assignment is no new name", scanGo, "package p\n\nfunc f() {\n\ta.b := 1\n}\n", []string{"p", "f"}},
		{"multibyte word rune before :=", scanGo, "package p\n\nfunc f() {\n\téx := 1\n}\n", []string{"p", "f"}},
		{"ASCII start after a space is a name", scanGo, "package p\n\nfunc f() {\n\té x := 1\n}\n", []string{"p", "f", "x"}},
		{"multibyte word rune before func(", scanGo, "package p\n\nvar v = éfunc(a b)\n", []string{"p", "v"}},
		{"multibyte word rune before struct{", scanGo, "package p\n\nvar v = éstruct{\n\ta b\n}\n", []string{"p", "v"}},
		{"xfunc( is no func literal", scanGo, "package p\n\nvar v = xfunc(a b)\n", []string{"p", "v"}},
		{"xstruct{ is no struct", scanGo, "package p\n\nvar v = xstruct{\n\ta b\n}\n", []string{"p", "v"}},
		{"struct{ has fields", scanGo, "package p\n\nvar v = struct{\n\ta int\n}{}\n", []string{"p", "v", "a"}},
		{"localx is no declaration", scanShell, "localx=1\n", []string{"localx"}},
		{"keyword inside a longer word", scanShell, "localx abc=1\nlocalé=2\n", []string{"localé"}},
		{"local declares", scanShell, "local abc def=1\n", []string{"abc", "def"}},
		{"unterminated block comment", scanGo, "package p\n\nvar a int\n/* open", []string{"p", "a"}},
		{"CRLF input", scanShell, "abc=1\r\ndef=2\r\n", []string{"abc", "def"}},
		{"CRLF input in Go", scanGo, "package p\r\n\r\nvar a int\r\n", []string{"p", "a"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := []string{}
			for _, u := range tt.scan(tt.src) {
				if u.Name {
					got = append(got, u.Text)
				}
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("names = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestFindingBodyFallsBackToText(t *testing.T) {
	scorer, err := DefaultScorer()
	if err != nil {
		t.Fatal(err)
	}
	found := judge(scorer, []Unit{
		{Line: 1, Kind: "name", Text: "lees_bestand", Name: true},
		{Line: 2, Kind: "comment", Text: "dit is niet goed", Body: "dit is niet goed", LineBreaks: true},
	})
	if len(found) != 2 {
		t.Fatalf("found %d, want 2", len(found))
	}
	if found[0].Body != "lees_bestand" || found[1].Body != "dit is niet goed" {
		t.Errorf("bodies = %q, %q", found[0].Body, found[1].Body)
	}
}

// scanShellText per line kind and state: heredocs queued on one line, an empty delimiter
// that never closes, a quote that spans lines and holds the heredoc back, escapes, here
// strings, shifts inside (( and the shebang, which only the first line has.
func TestScanShellTextStates(t *testing.T) {
	tests := []struct {
		name   string
		src    string
		code   []string
		blocks [][]numbered
	}{
		{
			"two heredocs on one line are read in turn",
			"cat <<A <<\"B\"\none\nA\ntwo\nB\necho x # c\n",
			[]string{"cat < <", "", "", "", "", "echo x "},
			[][]numbered{{{6, "c"}}},
		},
		{
			"an empty delimiter never closes",
			"cat <<''\nbody\n\n# no comment\n",
			[]string{"cat <", "", "", ""},
			nil,
		},
		{
			"an escaped quote inside double quotes",
			"echo \"a\\\"# b\" # c\n",
			[]string{"echo \"\" "},
			[][]numbered{{{1, "c"}}},
		},
		{
			"a dashed heredoc closes on a tab-indented delimiter",
			"cat <<-EOF\n\tbody\n\tEOF\nx=1 # d\n",
			[]string{"cat <", "", "", "x=1 "},
			[][]numbered{{{4, "d"}}},
		},
		{
			"an open quote holds the heredoc back to the next line",
			"cat <<A 'x\ny' # e\nbody\nA\n",
			[]string{"cat < '", "' ", "", ""},
			[][]numbered{{{2, "e"}}},
		},
		{
			"a here string opens no heredoc",
			"cat <<< 1 # f\nx=1 # g\n",
			[]string{"cat <<< 1 ", "x=1 "},
			[][]numbered{{{1, "f"}, {2, "g"}}},
		},
		{
			"a shift inside (( opens no heredoc",
			"((y = 1<<x)) # g\nz=1 # h\n",
			[]string{"((y = 1<<x)) ", "z=1 "},
			[][]numbered{{{1, "g"}, {2, "h"}}},
		},
		{
			"only the first line is a shebang; adjacent comments form one block",
			"#!/bin/sh\n# h\n#!i\nx=1;# j\n",
			[]string{"", "", "", "x=1;"},
			[][]numbered{{{2, "h"}, {3, "!i"}, {4, "j"}}},
		},
		{
			"a code line between comments starts a new block",
			"# a\nx=1\n# b\n",
			[]string{"", "x=1", ""},
			[][]numbered{{{1, "a"}}, {{3, "b"}}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, blocks := scanShellText(tt.src)
			if !reflect.DeepEqual(code, tt.code) {
				t.Errorf("code = %q, want %q", code, tt.code)
			}
			if !reflect.DeepEqual(blocks, tt.blocks) {
				t.Errorf("blocks = %+v, want %+v", blocks, tt.blocks)
			}
		})
	}
}

// scanGoText per state: a line comment at the end of the source, a line break that ends an
// interpreted string, block comments, raw strings and runes.
func TestScanGoTextStates(t *testing.T) {
	tests := []struct {
		name   string
		src    string
		code   string
		blocks [][]numbered
	}{
		{
			"a line comment without a final line break",
			"x := 1 // tail",
			"x := 1        ",
			[][]numbered{{{1, "tail"}}},
		},
		{
			"a line break ends an unterminated string",
			"s := \"abc\nt := 1 // c\n",
			"s := \"   \nt := 1     \n",
			[][]numbered{{{2, "c"}}},
		},
		{
			"line comments, a block comment, a raw string, a rune and an escape",
			"// a\n// b\n/* c\n * d */\n// e\nx := `p\nq` + 'r' + \"\\\"s\" // f\n",
			"    \n    \n    \n       \n    \nx := ` \n ` + ' ' + \"   \"     \n",
			[][]numbered{{{1, "a"}, {2, "b"}}, {{3, "c"}, {4, "d"}}, {{5, "e"}}, {{7, "f"}}},
		},
		{
			"a line comment after a block comment starts a new block",
			"// a\n/* b */ // c\n",
			"    \n            \n",
			[][]numbered{{{1, "a"}}, {{2, "b"}}, {{2, "c"}}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, blocks := scanGoText(tt.src)
			if code != tt.code {
				t.Errorf("code = %q, want %q", code, tt.code)
			}
			if !reflect.DeepEqual(blocks, tt.blocks) {
				t.Errorf("blocks = %+v, want %+v", blocks, tt.blocks)
			}
		})
	}
}

// scanMarkdown per line kind: frontmatter, heading, paragraph with an indented continuation,
// fences of both kinds, an indented code block (a tab-indented fence inside it is code) and
// the line that ends it, list items with a continuation, an indented line inside a list,
// a table with its separator, and a heading that ends a list.
func TestScanMarkdownLineKinds(t *testing.T) {
	src := "---\ntitle: Een\n---\n# Kop\n\nTekst een\n    twee\n```go\ncode\n```\n\n    indented code\n\tmore\n\t```\nna code\n" +
		"- item een\n  vervolg\n\n    nog in lijst\n1. tweede\n\n    niet code in lijst\n| a | b |\n|---|---|\n| c |  |\n~~~\nx\n~~~ \nslot\n" +
		"- lijst\n# Kop twee\n\n    code na kop\n"
	prose := func(line int, text string) Unit {
		return Unit{Line: line, Kind: "prose", Text: text, Body: text}
	}
	want := []Unit{
		prose(2, "Een"), prose(4, "Kop"), prose(6, "Tekst een twee"), prose(15, "na code"),
		prose(16, "item een vervolg"), prose(19, "nog in lijst"), prose(20, "tweede"),
		prose(22, "niet code in lijst"), prose(23, "a"), prose(23, "b"), prose(25, "c"),
		prose(29, "slot"), prose(30, "lijst"), prose(31, "Kop twee"),
	}
	if got := scanMarkdown(src); !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}
