package gitinvocations

import "testing"

// TestCommandStart pins where the command begins, for each way a word can be skipped: an
// assignment, a shell keyword, a wrapper with its flags (with and without a value) and its
// positional words, and the interleaving of these. The odd rows are what the code does today.
func TestCommandStart(t *testing.T) {
	cases := []struct {
		name  string
		words []string
		want  int
	}{
		{"no words", nil, 0},
		{"plain command", []string{"git", "status"}, 0},
		{"assignment", []string{"A=1", "git"}, 1},
		{"two assignments", []string{"A=1", "B=2", "git"}, 2},
		{"not an assignment", []string{"=1", "git"}, 0},
		{"keyword", []string{"if", "git"}, 1},
		{"keyword then assignment", []string{"then", "A=1", "git"}, 2},
		{"only skipped words", []string{"A=1", "fi"}, 2},
		{"wrapper", []string{"sudo", "git"}, 1},
		{"wrapper by path", []string{"/usr/bin/sudo", "git"}, 1},
		{"wrapper flag without value", []string{"sudo", "-E", "git"}, 2},
		{"wrapper flag with value", []string{"sudo", "-u", "root", "git"}, 3},
		{"wrapper flag with value after equals", []string{"sudo", "--user=root", "git"}, 2},
		{"wrapper flag that takes no value is one word", []string{"time", "-u", "git"}, 2},
		{"a lone dash is not a flag", []string{"sudo", "-", "git"}, 1},
		{"wrapper after wrapper", []string{"sudo", "nice", "-n", "5", "git"}, 4},
		{"assignment after a wrapper", []string{"sudo", "B=2", "git"}, 2},
		{"keyword after a wrapper", []string{"time", "!", "git"}, 2},
		{"assignment before a wrapper", []string{"A=1", "env", "git"}, 2},
		{"wrapper positional", []string{"timeout", "5", "git"}, 2},
		{"wrapper positional after flag", []string{"timeout", "-k", "1", "5", "git"}, 4},
		{"a lone dash is no positional word", []string{"timeout", "-", "git"}, 1},
		{"wrapper positional missing", []string{"timeout"}, 1},
		{"wrapper positional is not a flag", []string{"timeout", "--", "git"}, 3},
		{"flag value runs past the end", []string{"sudo", "-u"}, 3},
		{"wrapper without anything after", []string{"sudo"}, 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := commandStart(c.words); got != c.want {
				t.Fatalf("commandStart(%q) = %d, want %d", c.words, got, c.want)
			}
		})
	}
}
