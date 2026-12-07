package agentaudit

import (
	"path/filepath"
	"reflect"
	"testing"
)

func TestWords(t *testing.T) {
	cases := []struct {
		name    string
		command string
		want    []string
	}{
		{"empty input", "", nil},
		{"only whitespace", " \t\n\r ", nil},
		{"plain words", "a  b\tc\nd", []string{"a", "b", "c", "d"}},
		{"quotes dropped", `"$X"/x.sh 'a b'`, []string{"$X/x.sh", "a b"}},
		{"empty quotes are a word", `a "" b`, []string{"a", "", "b"}},
		{"unbalanced double quote runs to the end", `a "b c`, []string{"a", "b c"}},
		{"unbalanced single quote runs to the end", `a 'b;c | d`, []string{"a", "b;c | d"}},
		{"quote right after the opening", `a "`, []string{"a", ""}},
		{"backslash at the end is a plain character", `a b\`, []string{"a", `b\`}},
		{"operators inside quotes stay", `"a;b" 'c&&d'`, []string{"a;b", "c&&d"}},
		{"semicolon ends the word", "x.sh;", []string{"x.sh", ";"}},
		{"run of operators is one word", "a&&./b.sh", []string{"a", "&&", "./b.sh"}},
		{"pipe then word", "a|b", []string{"a", "|", "b"}},
		{"quote after operator splits", `a;"b"`, []string{"a", ";", "b"}},
		{"redirect with target glued", "a >out", []string{"a", ">out"}},
		{"redirect glued to a word splits", "a>out", []string{"a", ">out"}},
		{"fd redirect stays whole", "a 2>&1", []string{"a", "2>&1"}},
		{"fd redirect glued to a word", "a2>&1", []string{"a2", ">&1"}},
		{"ampersand redirect", "a &>>f", []string{"a", "&>>f"}},
		{"input redirect", "a <in", []string{"a", "<in"}},
		{"redirect after operator", "a;>f", []string{"a", ";", ">f"}},
		{"ampersand glued to angle after word", "a>&2", []string{"a", ">&2"}},
		{"trailing ampersand", "a &", []string{"a", "&"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := words(tc.command); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("words(%q) = %q, want %q", tc.command, got, tc.want)
			}
		})
	}
}

func TestScriptPathEdgeInput(t *testing.T) {
	root := t.TempDir()
	missing := filepath.Join(root, "missing.sh")
	cases := []struct {
		name    string
		command string
		want    string
	}{
		{"empty", "", ""},
		{"only whitespace", "   ", ""},
		{"unbalanced quote keeps the missing script", `bash -c "./missing.sh`, missing},
		{"-c without its code", "bash -c", ""},
		{"cd without a directory", "cd", ""},
		{"redirection without its target", "echo >", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := scriptPath(tc.command, root, ""); got != tc.want {
				t.Errorf("scriptPath(%q) = %q, want %q", tc.command, got, tc.want)
			}
		})
	}
}
