package dispatch

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/CorneeldH/lighthouse/internal/workplace"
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

func TestRenderDetailOrder(t *testing.T) {
	d := Detail{LastText: "eerste\ntweede", LastTool: "Bash — go test", Permission: "Edit — a.go", Roborev: "a.go (3 rondes): high — x"}
	git := &workplace.GitStand{Modified: 1, LastCommit: "abc1234 feat: x", Measured: true}
	want := "laatste tekst: eerste\n  tweede\nlaatste tool: Bash — go test\ngit status: 1 gewijzigd\n" +
		"laatste commit: abc1234 feat: x\npermissie: Edit — a.go\nroborev terug: a.go (3 rondes): high — x"
	if got := RenderDetail(d, git, true, "nl"); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestRenderDetailNoRunReturnOnlyRoborev(t *testing.T) {
	git := &workplace.GitStand{Measured: true}
	if got := RenderDetail(Detail{}, git, false, "nl"); got != "" {
		t.Errorf("empty detail: got %q", got)
	}
	d := Detail{LastText: "x", LastTool: "y", Permission: "z", Roborev: "r"}
	if got := RenderDetail(d, git, false, "nl"); got != "roborev terug: r" {
		t.Errorf("got %q", got)
	}
}

func TestRenderDetailUnreadable(t *testing.T) {
	for _, d := range []Detail{{Gone: true}, {TextUnreadable: true}} {
		got := RenderDetail(d, &workplace.GitStand{Measured: true}, true, "nl")
		if !strings.HasPrefix(got, "laatste tekst: niet te lezen\nlaatste tool: niet te lezen\n") {
			t.Errorf("%+v: got %q", d, got)
		}
	}
	got := RenderDetail(Detail{}, nil, true, "nl")
	if want := "git status: niet te lezen\nlaatste commit: niet te lezen"; got != want {
		t.Errorf("nil git: got %q, want %q", got, want)
	}
	got = RenderDetail(Detail{Gone: true}, &workplace.GitStand{Measured: true}, true, "nl")
	if !strings.HasSuffix(got, "git status: niet te lezen\nlaatste commit: niet te lezen") {
		t.Errorf("gone: got %q", got)
	}
}

func TestRenderDetailCleanVersusOldServe(t *testing.T) {
	if got := RenderDetail(Detail{}, &workplace.GitStand{Measured: true}, true, "nl"); !strings.Contains(got, "git status: schoon") {
		t.Errorf("clean: got %q", got)
	}
	if got := RenderDetail(Detail{}, &workplace.GitStand{}, true, "nl"); !strings.Contains(got, "git status: niet te lezen") {
		t.Errorf("old serve: got %q", got)
	}
}

func TestRenderDetailGitCounts(t *testing.T) {
	git := &workplace.GitStand{Modified: 3, Added: 1, Deleted: 1, Measured: true}
	got := RenderDetail(Detail{}, git, true, "nl")
	if !strings.Contains(got, "git status: 3 gewijzigd, 1 nieuw, 1 verwijderd") {
		t.Errorf("got %q", got)
	}
}

func TestRenderDetailMeasuredWithoutCommit(t *testing.T) {
	got := RenderDetail(Detail{}, &workplace.GitStand{Measured: true}, true, "nl")
	if want := "git status: schoon\nlaatste commit: niet te lezen"; !strings.HasSuffix(got, want) {
		t.Errorf("got %q", got)
	}
}
