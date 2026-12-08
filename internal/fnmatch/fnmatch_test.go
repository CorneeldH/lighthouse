package fnmatch

import "testing"

func TestMatch(t *testing.T) {
	cases := []struct {
		glob, name string
		want       bool
	}{
		{"pack/**", "pack/a/b.md", true},
		{"pack/**", "notes/a.md", false},
		{"*.py", "a/b.py", true}, // fnmatch: * also crosses /
		{"*.py", "a.pyc", false},
		{"?.md", "a.md", true},
		{"?.md", "ab.md", false},
		{"[!a]x", "bx", true},
		{"[!a]x", "ax", false},
		{"[a-c]x", "bx", true},
		{"[a-c]x", "dx", false},
		{"[]a]x", "]x", true},
		{"[!-a]x", "-x", false},
		{"[z-a]x", "zx", false}, // an empty range matches nothing
		{"[!z-a]x", "qx", true}, // ... and its negation any character
		// No POSIX classes: the set is "a[:digit:" and the last "]" is literal.
		{"[a[:digit:]]", "[]", true},
		{"[a[:digit:]]", "[", false},
		{"[a[:digit:]]", "5]", false},
		{"[ -#]", "\"", true}, // a range over punctuation
		{"x[", "x[", true},    // an unclosed bracket is literal
		{"x[", "xa", false},
		{"a.b", "aXb", false}, // regexp metacharacters are literal
		{"a+b", "a+b", true},
		{"tests/fixtures/*", "tests/fixtures/a/b.py", true},
		{"pack/", "pack/x", false},
	}
	for _, c := range cases {
		if got := Match(c.glob, c.name); got != c.want {
			t.Errorf("Match(%q, %q) = %v, want %v", c.glob, c.name, got, c.want)
		}
	}
}
