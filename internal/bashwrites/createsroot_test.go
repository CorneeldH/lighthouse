package bashwrites

import "testing"

func TestCreatesRoot(t *testing.T) {
	cases := []struct {
		command string
		want    bool
	}{
		{"git init x", true},
		{"git clone https://example.org/r.git", true},
		{"git worktree add ../w", true},
		{"git -C x init", true},
		{"git init x && cd x && git commit -m a", true},
		{"cd /tmp; git init", true},
		{"(git init y)", true},
		{"git commit -m a", false},
		{"git -C x commit -m a", false},
		{"git worktree list", false},
		{"echo git init", false},
		// Documented false positive: no shell parse, a quoted separator counts.
		{`git commit -m "a; git init"`, true},
	}
	for _, c := range cases {
		if got := createsRoot(c.command); got != c.want {
			t.Errorf("createsRoot(%q) = %v, want %v", c.command, got, c.want)
		}
	}
}
