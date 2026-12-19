package hubsync

import "testing"

func TestRelPath(t *testing.T) {
	cases := []struct {
		name, p string
		roots   []string
		want    string
	}{
		{"inside root", "/d/rec/a.json", []string{"/d"}, "rec/a.json"},
		{"outside root", "/x/a.json", []string{"/d"}, ""},
		{"parent escape", "/d/../x", []string{"/d"}, ""},
		{"relative escape", "../x", []string{"."}, ""},
		{"empty", "", []string{"/d"}, ""},
		{"second root", "/r/plan.md", []string{"/d", "/r"}, "plan.md"},
		{"no roots", "/d/a", nil, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := RelPath(c.p, c.roots...); got != c.want {
				t.Errorf("RelPath(%q, %v) = %q, want %q", c.p, c.roots, got, c.want)
			}
		})
	}
}

func TestScrubHome(t *testing.T) {
	cases := []struct{ name, line, home, want string }{
		{"one", "/home/u/.claude/x", "/home/u", "~/.claude/x"},
		{"empty home", "/home/u/x", "", "/home/u/x"},
		{"root home", "/a/b", "/", "/a/b"},
		{"twice", "/home/u/a and /home/u/b", "/home/u", "~/a and ~/b"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := ScrubHome(c.line, c.home); got != c.want {
				t.Errorf("ScrubHome = %q, want %q", got, c.want)
			}
		})
	}
}
