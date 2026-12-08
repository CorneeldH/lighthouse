package cli

import (
	"strings"
	"testing"
)

func TestPackBehind(t *testing.T) {
	// A stub that always returns false, nil fails the true rows and the error row;
	// an always-true implementation fails the false rows.
	tests := []struct {
		manifest, binary string
		behind           bool
		wantErr          bool
	}{
		{"v0.9.0", "v0.22.0", true, false},
		{"v0.22.0", "v0.22.0", false, false},
		{"v0.22.0", "v0.22.3", false, false},
		{"v0.22.0", "v0.23.0-rc.1", true, false},
		{"dev", "v0.22.0", false, false},
		{"v0.22.0", "dev", false, false},
		{"v0.23.0", "v0.22.0", false, false},
		{"v0.9.0", "v1.0.0", true, false},
		{"nonsense", "v0.22.0", false, true},
		{"v0.22.0", "nonsense", false, true},
	}
	for _, tc := range tests {
		t.Run(tc.manifest+"_"+tc.binary, func(t *testing.T) {
			got, err := packBehind(tc.manifest, tc.binary)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
			if got != tc.behind {
				t.Errorf("packBehind(%q, %q) = %v, want %v", tc.manifest, tc.binary, got, tc.behind)
			}
		})
	}
}

const testAC = "Acceptance criteria"

// criteriaSection is the text from the criteria heading to the first machine line.
func criteriaSection(t *testing.T, body string) string {
	t.Helper()
	i := strings.Index(body, "### "+testAC)
	j := strings.Index(body, packBehindMarker)
	if i < 0 || j < i {
		t.Fatalf("no criteria section in %q", body)
	}
	return body[i:j]
}

func TestPackIssueTextNL(t *testing.T) {
	// Fails with a stub returning empty strings; each ordered fragment fails when its
	// part of the body is dropped; the version check fails if a version leaks into a criterion.
	title, body := packIssueText("nl", testAC, "v0.9.0", "v0.22.0")
	if title != "Pakket loopt achter: v0.9.0 → v0.22.0" {
		t.Errorf("title = %q", title)
	}
	pos := 0
	for _, frag := range []string{
		"v0.9.0", "v0.22.0",
		"Controller", "/lighthouse-upgrade",
		"lighthouse init --upgrade",
		"### " + testAC,
		packBehindMarker, packFromMarker("v0.9.0"), packTargetMarker("v0.22.0"),
	} {
		i := strings.Index(body[pos:], frag)
		if i < 0 {
			t.Fatalf("fragment %q missing or out of order after offset %d in:\n%s", frag, pos, body)
		}
		pos += i + len(frag)
	}
	for _, tag := range []string{"releases/tag/v0.9.0", "releases/tag/v0.22.0"} {
		if !strings.Contains(body, tag) {
			t.Errorf("body lacks release link %q", tag)
		}
	}
	ac := criteriaSection(t, body)
	if strings.Contains(ac, "v0.") || strings.Contains(ac, "0.22") {
		t.Errorf("criteria name a version: %q", ac)
	}
	if n := strings.Count(ac, "- [ ] "); n != 3 {
		t.Errorf("checkboxes = %d, want 3", n)
	}
}

func TestPackIssueTextEN(t *testing.T) {
	title, body := packIssueText("en", testAC, "v0.9.0", "v0.22.0")
	if title != "Pack is behind: v0.9.0 → v0.22.0" {
		t.Errorf("title = %q", title)
	}
	if strings.Contains(body, "Pakket") {
		t.Errorf("English body holds Dutch text: %s", body)
	}
	if n := strings.Count(criteriaSection(t, body), "- [ ] "); n != 3 {
		t.Errorf("checkboxes = %d, want 3", n)
	}
}

func TestPackMarkerValue(t *testing.T) {
	body := "text\n" + packBehindMarker + "\n" + packFromMarker("v0.9.0") + "\n" + packTargetMarker("v0.22.0") + "\n"
	if v, ok := packMarkerValue(body, "from"); !ok || v != "v0.9.0" {
		t.Errorf("from = %q, %v", v, ok)
	}
	if v, ok := packMarkerValue(body, "target"); !ok || v != "v0.22.0" {
		t.Errorf("target = %q, %v", v, ok)
	}
	// A shorter version is not found as a prefix of a longer one.
	if v, _ := packMarkerValue("<!-- lighthouse-pack-target: v0.22.0 -->", "target"); v == "v0.2.0" || v != "v0.22.0" {
		t.Errorf("target = %q", v)
	}
	if _, ok := packMarkerValue("no markers here", "from"); ok {
		t.Error("ok = true without a line")
	}
}

func TestPackRefreshKeepsCriteriaAndFrom(t *testing.T) {
	_, body := packIssueText("nl", testAC, "v0.9.0", "v0.22.0")
	body = strings.Replace(body, "- [ ] ", "- [x] ", 1)
	title, nb := packRefresh("nl", testAC, body, "v0.23.0")
	if title != "Pakket loopt achter: v0.9.0 → v0.23.0" {
		t.Errorf("title = %q", title)
	}
	if criteriaSection(t, nb) != criteriaSection(t, body) {
		t.Errorf("criteria changed:\n%s\nvs\n%s", criteriaSection(t, nb), criteriaSection(t, body))
	}
	if v, _ := packMarkerValue(nb, "from"); v != "v0.9.0" {
		t.Errorf("from = %q", v)
	}
	if v, _ := packMarkerValue(nb, "target"); v != "v0.23.0" {
		t.Errorf("target = %q", v)
	}
	if !strings.Contains(nb, "releases/tag/v0.23.0") || strings.Contains(nb, "v0.22.0") {
		t.Errorf("text not refreshed: %s", nb)
	}
}

func TestPackRefreshWithoutHeading(t *testing.T) {
	body := "my own notes\n" + packBehindMarker + "\n" + packFromMarker("v0.9.0") + "\n" + packTargetMarker("v0.22.0") + "\nmore\n"
	title, nb := packRefresh("en", testAC, body, "v0.23.0")
	want := strings.Replace(body, packTargetMarker("v0.22.0"), packTargetMarker("v0.23.0"), 1)
	if nb != want {
		t.Errorf("body = %q, want %q", nb, want)
	}
	if title != "Pack is behind: v0.9.0 → v0.23.0" {
		t.Errorf("title = %q", title)
	}
}

func TestPackRefreshWithoutFrom(t *testing.T) {
	// Fails if packRefresh ignores the missing from line (title "v -> ..." or a rewritten
	// body with `pack-from: v` and a release link ending in /tag/v).
	_, fresh := packIssueText("nl", testAC, "v0.9.0", "v0.22.0")
	body := strings.Replace(fresh, packFromMarker("v0.9.0")+"\n", "", 1)
	title, nb := packRefresh("nl", testAC, body, "v0.23.0")
	if title != "" {
		t.Errorf("title = %q, want empty (unchanged)", title)
	}
	want := strings.Replace(body, packTargetMarker("v0.22.0"), packTargetMarker("v0.23.0"), 1)
	if nb != want {
		t.Errorf("body = %q, want %q", nb, want)
	}
}
