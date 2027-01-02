package dispatch

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/CorneeldH/lighthouse/internal/workplace"
)

func TestLastTextDetail(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
	d := Detail{LastText: "eerste\ntweede", LastTool: "Bash — go test", Permission: "Edit — a.go", Roborev: "a.go (3 rondes): high — x"}
	git := &workplace.GitStand{Modified: 1, LastCommit: "abc1234 feat: x", Measured: true}
	want := "laatste tekst: eerste\n  tweede\nlaatste tool: Bash — go test\ngit status: 1 gewijzigd\n" +
		"laatste commit: abc1234 feat: x\npermissie: Edit — a.go\nroborev terug: a.go (3 rondes): high — x"
	if got := RenderDetail(d, git, true, "nl"); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestRenderDetailNoRunReturnOnlyRoborev(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
	if got := RenderDetail(Detail{}, &workplace.GitStand{Measured: true}, true, "nl"); !strings.Contains(got, "git status: schoon") {
		t.Errorf("clean: got %q", got)
	}
	if got := RenderDetail(Detail{}, &workplace.GitStand{}, true, "nl"); !strings.Contains(got, "git status: niet te lezen") {
		t.Errorf("old serve: got %q", got)
	}
}

func TestRenderDetailGitCounts(t *testing.T) {
	t.Parallel()
	git := &workplace.GitStand{Modified: 3, Added: 1, Deleted: 1, Measured: true}
	got := RenderDetail(Detail{}, git, true, "nl")
	if !strings.Contains(got, "git status: 3 gewijzigd, 1 nieuw, 1 verwijderd") {
		t.Errorf("got %q", got)
	}
}

func TestRenderDetailMeasuredWithoutCommit(t *testing.T) {
	t.Parallel()
	got := RenderDetail(Detail{}, &workplace.GitStand{Measured: true}, true, "nl")
	if want := "git status: schoon\nlaatste commit: niet te lezen"; !strings.HasSuffix(got, want) {
		t.Errorf("got %q", got)
	}
}

// maxFieldsDetail is a Detail with every field at its own maximum, and a git stand with all four
// counts and a full-width last commit.
func maxFieldsDetail() (Detail, *workplace.GitStand) {
	d := Detail{
		LastText:   lastTextDetail(strings.Repeat("abcd ", 100)),
		LastTool:   strings.Repeat("t", detailFieldRunes),
		Permission: strings.Repeat("p", detailFieldRunes),
		Roborev:    strings.Repeat("r", detailRoborevRunes),
	}
	git := &workplace.GitStand{Modified: 10, Added: 10, Deleted: 10, Untracked: 10,
		LastCommit: strings.Repeat("c", detailFieldRunes), Measured: true}
	return d, git
}

func TestRenderDetailTotalCapShrinksRoborevFirst(t *testing.T) {
	t.Parallel()
	d, git := maxFieldsDetail()
	uncapped := renderDetailUncapped(d, git, true, "nl")
	if n := utf8.RuneCountInString(uncapped); n <= detailTotalRunes {
		t.Fatalf("precondition: uncapped block is %d runes, want more than %d", n, detailTotalRunes)
	}
	got := RenderDetail(d, git, true, "nl")
	if n := utf8.RuneCountInString(got); n > detailTotalRunes {
		t.Errorf("block is %d runes, want at most %d", n, detailTotalRunes)
	}
	if !strings.Contains(got, strings.ReplaceAll(d.LastText, "\n", "\n  ")) {
		t.Errorf("last text was shortened: %q", got)
	}
	if !strings.Contains(got, "\nroborev terug: rrr") || !strings.HasSuffix(got, "…") {
		t.Errorf("roborev not shortened with an ellipsis: %q", got)
	}
	for _, label := range []string{"laatste tekst: ", "laatste tool: ", "git status: ", "laatste commit: ", "permissie: "} {
		if !strings.Contains(got, label) {
			t.Errorf("label %q missing", label)
		}
	}
	if !strings.HasPrefix(uncapped, got[:strings.Index(got, "roborev terug")]) {
		t.Errorf("fields before roborev changed or reordered")
	}
}

func TestRenderDetailTotalCapThenLastText(t *testing.T) {
	t.Parallel()
	d, git := maxFieldsDetail()
	// The three 160-rune fields, the git line and the labels leave less room than the last text
	// needs, with roborev gone.
	d.LastTool = strings.Repeat("t", 500)
	d.Permission = strings.Repeat("p", 500)
	git.LastCommit = strings.Repeat("c", 500)
	uncapped := renderDetailUncapped(d, git, true, "nl")
	if n := utf8.RuneCountInString(uncapped); n-utf8.RuneCountInString(d.Roborev)-len("roborev terug: ")-1 <= detailTotalRunes {
		t.Fatalf("precondition: block without roborev is still within the cap (%d runes)", n)
	}
	got := RenderDetail(d, git, true, "nl")
	if n := utf8.RuneCountInString(got); n > detailTotalRunes {
		t.Errorf("block is %d runes, want at most %d", n, detailTotalRunes)
	}
	if strings.Contains(got, "roborev terug") {
		t.Errorf("roborev should be gone: %q", got)
	}
	lastText := got[:strings.Index(got, "laatste tool")]
	if !strings.Contains(lastText, "…") {
		t.Errorf("last text not shortened with an ellipsis: %q", lastText)
	}
	if !strings.HasPrefix(got, "laatste tekst: ") {
		t.Errorf("last text label lost: %q", got)
	}
}

func TestRenderDetailMultibyteStaysValidUTF8(t *testing.T) {
	t.Parallel()
	for _, r := range []string{"é", "日", "😀"} {
		for extra := 0; extra < 4; extra++ {
			d, git := maxFieldsDetail()
			d.Roborev = strings.Repeat(r, detailRoborevRunes)
			d.LastTool = strings.Repeat(r, detailFieldRunes)
			d.Permission = strings.Repeat(r, detailFieldRunes)
			d.LastText = lastTextDetail(strings.Repeat(r+"x ", 200))
			git.LastCommit = strings.Repeat(r, detailFieldRunes+extra)
			got := RenderDetail(d, git, true, "nl")
			if !utf8.ValidString(got) {
				t.Errorf("%q extra %d: invalid UTF-8", r, extra)
			}
			if n := utf8.RuneCountInString(got); n > detailTotalRunes {
				t.Errorf("%q extra %d: %d runes", r, extra, n)
			}
		}
	}
}
