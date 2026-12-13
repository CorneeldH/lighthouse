package prbody

import (
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

// FuzzCheckBody: no PR body crashes CheckBody, ClosesTargets or StripComments, on either forge.
// Red if one of them panics on some input (an index out of range, a nil regexp on GitHub).
func FuzzCheckBody(f *testing.F) {
	for _, seed := range []string{
		"", "Closes #1", "Refs #2 — reden", "No issue: reden", "<!-- onafgesloten",
		"Closes", "Closes #", "Fixes #99999999999999999999999", "Closes #1\r\n<!-- x -->\r\nRefs #2",
		"closes Acme/widgets#3, #4 and #5", "\xff\xfe Closes #1 \xc3",
	} {
		f.Add(seed)
	}
	repos := []Repo{
		{Kind: "github"}, {Kind: "github", Slug: "Acme/widgets", PRGate: "required"},
		{Kind: "gitlab", Slug: "g/p", Host: "gl.example"}, {Kind: "gitlab"},
	}
	acCount := func(nr int) (int, bool, string) { return nr % 4, nr%2 == 0, "cause" }
	f.Fuzz(func(t *testing.T, body string) {
		StripComments(body)
		for _, repo := range repos {
			ClosesTargets(body, repo)
			CheckBody(body, repo, acCount)
		}
	})
}

// FuzzClosesTargetsFindsEmbedded: a `Closes #N` line is found whatever text surrounds it.
// Red if ClosesTargets drops a target (for instance the first number or one that follows
// other text), or lets a neighbouring line change what a closing line yields.
func FuzzClosesTargetsFindsEmbedded(f *testing.F) {
	f.Add("", "", uint16(1))
	f.Add("Titel\n\nBody", "Rest van de body", uint16(856))
	f.Add("Refs #2 — reden", "", uint16(0))
	f.Add("\xff", "\xfe", uint16(65535))
	f.Add("a\r", "\nb", uint16(7))
	repo := Repo{Kind: "github"}
	f.Fuzz(func(t *testing.T, prefix, suffix string, n uint16) {
		for _, text := range []string{prefix, suffix} {
			for _, marker := range []string{"<!--", "-->", "`", "~~~"} {
				if strings.Contains(text, marker) {
					t.Skip("comment, code span or fence: legitimately not counted")
				}
			}
		}
		// A word character, `/` or digit right after the number is no boundary: not a target.
		if r, _ := utf8.DecodeRuneInString(suffix); suffix != "" && boundary(r) {
			t.Skip("suffix continues the number")
		}
		body := prefix + "\nCloses #" + strconv.Itoa(int(n)) + "\n" + suffix
		if got := ClosesTargets(body, repo); !slices.Contains(got, int(n)) {
			t.Errorf("ClosesTargets(%q) = %v, want it to contain %d", body, got, n)
		}
	})
}
