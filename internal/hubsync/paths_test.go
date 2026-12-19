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
		{"prefix sibling", "/a/bc", []string{"/a/b"}, ""},
		{"root itself", "/d", []string{"/d"}, ""},
		{"no roots", "/d/a", nil, ""},
		{"stored relative", ".lighthouse/work/plans/p.md", []string{"/r"}, ".lighthouse/work/plans/p.md"},
		{"relative unclean", "plans/../plans/./p.md", []string{"/r"}, "plans/p.md"},
		{"relative escape to parent", "../p.md", []string{"/r"}, ""},
		{"relative dot", ".", []string{"/r"}, ""},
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
		{"longer name", "/home/user/x", "/home/u", "/home/user/x"},
		{"trailing slash", "/home/u/x", "/home/u/", "~/x"},
		{"at end", "in /home/u", "/home/u", "in ~"},
		{"sentence end", "wrote /home/u.", "/home/u", "wrote ~."},
		{"dotted sibling", "/home/u.bak", "/home/u", "~.bak"},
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
