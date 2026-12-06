package dispatch

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestLastTextDetail(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"empty", "", ""},
		{"collapses whitespace", "  a\n\tb  ", "a b"},
		{"wraps at 100", strings.Repeat("abcd ", 30),
			strings.Repeat("abcd ", 19) + "abcd\n" + strings.Repeat("abcd ", 9) + "abcd"},
		{"cuts at 300", strings.Repeat("abcd ", 100),
			strings.Repeat(strings.Repeat("abcd ", 19)+"abcd\n", 2) + strings.Repeat("abcd ", 19) + "abcd…"},
		{"long word own line", "kort " + strings.Repeat("x", 120) + " eind",
			"kort\n" + strings.Repeat("x", 120) + "\neind"},
		{"cuts runes", strings.Repeat("é", 400), strings.Repeat("é", 300) + "…"},
	}
	for _, c := range cases {
		got := lastTextDetail(c.in)
		if got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
		if !utf8.ValidString(got) {
			t.Errorf("%s: invalid UTF-8", c.name)
		}
	}
}
