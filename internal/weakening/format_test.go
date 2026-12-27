package weakening

import (
	"strings"
	"testing"
)

func TestLineFormats(t *testing.T) {
	const sha = "a1b2c3d4e5f6"
	for _, tc := range []struct {
		f    Finding
		want string
	}{
		{Finding{Case: "deleted-test", Path: "internal/x/x_test.go", Count: 2, Names: []string{"TestFoo", "TestBar"}},
			"deleted-test: a1b2c3d internal/x/x_test.go (2×) TestFoo, TestBar"},
		{Finding{Case: "added-skip", Path: "tests/test_x.py", Count: 1},
			"added-skip: a1b2c3d tests/test_x.py (1×)"},
		{Finding{Case: "inline-suppress", Path: "internal/y/y.go", Count: 3},
			"inline-suppress: a1b2c3d internal/y/y.go (3×)"},
		{Finding{Case: "loosened-config", Path: ".golangci.yml", Count: 1},
			"loosened-config: a1b2c3d .golangci.yml (1×)"},
		{Finding{Case: "loosened-config", Path: "complexity-baseline.toml", Count: 1, Names: []string{"go.cognitive_over_15 549→560"}},
			"loosened-config: a1b2c3d complexity-baseline.toml (1×) go.cognitive_over_15 549→560"},
		{Finding{Case: "fix-without-test", Subject: "fix(cli): …"},
			"fix-without-test: a1b2c3d fix(cli): …"},
	} {
		if got := tc.f.Line(sha); got != tc.want {
			t.Errorf("got %q, want %q", got, tc.want)
		}
	}
}

func TestLineKeepsSpacesAndUnicode(t *testing.T) {
	got := Finding{Case: "added-skip", Path: "tests/mijn map/tëst_é.py", Count: 1}.Line("a1b2c3d")
	if want := "added-skip: a1b2c3d tests/mijn map/tëst_é.py (1×)"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestLineStripsControlCharacters(t *testing.T) {
	for _, f := range []Finding{
		{Case: "added-skip", Path: "a\nb\r\nc\td\x00e\x1b[0mf.py", Count: 1},
		{Case: "deleted-test", Path: "x_test.go", Count: 1, Names: []string{"Test\nA"}},
		{Case: "fix-without-test", Subject: "fix: one\ntwo\r\nthree\x07"},
	} {
		got := f.Line("a1b2c3d")
		if strings.ContainsFunc(got, func(r rune) bool { return r < ' ' || r == 0x7f }) {
			t.Errorf("control character left in %q", got)
		}
	}
	got := Finding{Case: "added-skip", Path: "a\nb.py", Count: 1}.Line("a1b2c3d")
	if want := "added-skip: a1b2c3d a b.py (1×)"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestLineShortSHA(t *testing.T) {
	got := Finding{Case: "added-skip", Path: "x_test.go", Count: 1}.Line("abc")
	if want := "added-skip: abc x_test.go (1×)"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
