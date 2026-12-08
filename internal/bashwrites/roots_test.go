package bashwrites

import "testing"

func TestPathLike(t *testing.T) {
	cases := []struct {
		word string
		want bool
	}{
		{"plain", false},
		{"", false},
		{"dir/file", true},
		{"/abs", true},
		{"~", true},
		{"~user", true},
		{"a~b", false},
	}
	for _, c := range cases {
		t.Run(c.word, func(t *testing.T) {
			if got := pathLike(c.word); got != c.want {
				t.Fatalf("pathLike(%q) = %v, want %v", c.word, got, c.want)
			}
		})
	}
}
