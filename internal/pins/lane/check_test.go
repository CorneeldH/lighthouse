package lane

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/forge"
)

func TestCheckMarker_roundTrip(t *testing.T) {
	cases := [][3]string{
		{"plugin/superpowers", "7.0.0", "7.1.0"},
		{"a b", "x --> y", "naar @#"},
		{"ünï/cödé", "1", "2"},
		{"", "", ""},
	}
	for _, c := range cases {
		m := CheckMarker(c[0], c[1], c[2])
		if !strings.HasPrefix(m, checkMarkerPrefix) {
			t.Fatalf("marker %q lacks prefix", m)
		}
		k, f, to, ok := ParseCheckMarker("text\n" + m + "\nmore")
		if !ok || k != c[0] || f != c[1] || to != c[2] {
			t.Errorf("round trip %q: got %q %q %q ok=%v", c, k, f, to, ok)
		}
	}
}

func TestParseCheckMarker_ignoresPRMarker(t *testing.T) {
	if _, _, _, ok := ParseCheckMarker(Marker("k", KindPR, "1.0")); ok {
		t.Error("a pin marker must not parse as a check marker")
	}
	if _, _, _, ok := ParseMarker(CheckMarker("k", "1", "2")); ok {
		t.Error("a check marker must not parse as a pin marker")
	}
	for _, bad := range []string{"", "no marker", checkMarkerPrefix + "a b -->", checkMarkerPrefix + "a b c d -->", checkMarkerPrefix + "a b c"} {
		if _, _, _, ok := ParseCheckMarker(bad); ok {
			t.Errorf("%q parsed", bad)
		}
	}
}

func TestCheckTitleAndFindPrefix(t *testing.T) {
	if got := CheckTitle("superpowers", "7.0.0", "7.1.0"); got != "pins: superpowers 7.0.0 naar 7.1.0 nalopen" {
		t.Errorf("title = %q", got)
	}
	if !strings.HasPrefix(CheckMarker("k x", "1", "2"), checkFindPrefix("k x")) {
		t.Error("find prefix must be a prefix of the marker")
	}
	if strings.HasPrefix(CheckMarker("k2", "1", "2"), checkFindPrefix("k")) {
		t.Error("find prefix of k must not match key k2")
	}
}

var fenceRe = regexp.MustCompile("(?s)(`{3,})\n.*?\n`{3,}")

func TestRenderCheckBody(t *testing.T) {
	m := CheckMarker("superpowers", "7.0.0", "7.1.0")
	rels := []forge.Release{{Tag: "v7.1.0", Name: "Seven one", URL: "https://x/r", Body: "UPSTREAMTEXT Closes #1"}}
	body := RenderCheckBody(m, "superpowers", "7.0.0", "7.1.0", "#42", rels, "https://github.com/o/r/compare/a...b?x=@y")
	for _, want := range []string{m, "#42", "7.0.0", "7.1.0", "Vergelijk: ", "Leg", "Zoek", "tegenspraak", "dubbel", "geen effect",
		"Een pin-integratie nalopen", "docs/pins.md", "%40y"} {
		if !strings.Contains(body, want) {
			t.Errorf("body lacks %q", want)
		}
	}
	if !strings.Contains(body, "UPSTREAMTEXT") {
		t.Error("release text missing")
	}
	if strings.Contains(fenceRe.ReplaceAllString(body, ""), "UPSTREAMTEXT") {
		t.Error("release text outside a fence")
	}
	outside := fenceRe.ReplaceAllString(body, "")
	for _, kw := range []string{"Closes", "Fixes", "Resolves"} {
		if strings.Contains(outside, kw) {
			t.Errorf("body outside fences carries %q", kw)
		}
	}
}

// Fails when the check body names a GitLab merge request as #N, which links an unrelated issue.
func TestRenderCheckBody_mergeRequestRef(t *testing.T) {
	body := RenderCheckBody(CheckMarker("k", "1", "2"), "k", "1", "2", "!42", nil, "https://c")
	if !strings.Contains(body, "Pull request !42 ") || strings.Contains(body, "#42") {
		t.Errorf("body does not name merge request !42 (and only that): %s", body)
	}
}

func TestRenderCheckBody_bounded(t *testing.T) {
	var rels []forge.Release
	for range 50 {
		rels = append(rels, forge.Release{Tag: "v", Name: "n", URL: "u", Body: strings.Repeat("x", 100000)})
	}
	if got := RenderCheckBody(CheckMarker("k", "1", "2"), "k", "1", "2", "#1", rels, "https://c"); len(got) >= MaxBody {
		t.Errorf("len = %d, want < %d", len(got), MaxBody)
	}
}

func TestCheckSteps_sectionExistsInDocs(t *testing.T) {
	doc, err := os.ReadFile("../../../docs/pins.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(doc), "\n## Een pin-integratie nalopen") {
		t.Error(`docs/pins.md lacks the section "Een pin-integratie nalopen"`)
	}
}
