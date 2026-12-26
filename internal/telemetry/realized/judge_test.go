package realized

import (
	"strings"
	"testing"
)

func TestJudge(t *testing.T) {
	const (
		base        = "# Spec\n\n## 3. Ontwerp\nEen kolom.\n\n## 4. Tests\nGeen.\n"
		changed     = "# Spec\n\n## 3. Ontwerp\nTwee kolommen.\n\n## 4. Tests\nGeen.\n"
		noDesign    = "# Spec\n\n## 4. Tests\nGeen.\n"
		withRefBoth = "# Spec\n\n## 3. Ontwerp\nZie #900 voor de rest.\n"
	)
	tests := []struct {
		name            string
		reason          string
		reviewed, final string
		want            string
		wantReason      bool
	}{
		{"section changed", "", base, changed, "yes", false},
		{"reason names other issue", "Dat staat in #900.", base, base, "yes", false},
		{"reason names the issue itself", "Zie #831.", base, base, "no", false},
		{"equal and no reference", "Klopt niet.", base, base, "no", false},
		{"section missing in final", "", base, noDesign, "unknown", true},
		{"section missing and reason refers to another issue", "Zie #900.", base, noDesign, "yes", false},
		{"section missing and reason refers to the issue itself", "Zie #831.", base, noDesign, "unknown", true},
		{"section missing in reviewed", "", noDesign, base, "unknown", true},
		{"reviewed empty", "", "", base, "not_measurable", true},
		{"final empty", "", base, "", "not_measurable", true},
		{"reference in both versions does not count", "", withRefBoth, withRefBoth, "no", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := Judge("ontwerp", "", tc.reason, tc.reviewed, tc.final, 831)
			if got.Label != tc.want {
				t.Fatalf("Label = %q, want %q (reason %q)", got.Label, tc.want, got.Reason)
			}
			if tc.wantReason && got.Reason == "" {
				t.Errorf("Reason is empty for label %q", got.Label)
			}
		})
	}
}

func TestJudgeReferenceInFinalSection(t *testing.T) {
	reviewed := "## Ontwerp\nEen kolom.\n"
	final := "## Ontwerp\nEen kolom. Zie #900.\n"
	if got := Judge("ontwerp", "", "", reviewed, final, 831); got.Label != "yes" {
		t.Errorf("Label = %q, want yes", got.Label)
	}
}

func TestJudgeColourCodeIsNoReference(t *testing.T) {
	doc := "## Ontwerp\nKleur #1f2937 en &#123;.\n"
	if got := Judge("ontwerp", "", "Kleur #1f2937", doc, doc, 831); got.Label != "no" {
		t.Errorf("Label = %q, want no", got.Label)
	}
}

const sectionBody = "body\n"

func TestSection(t *testing.T) {
	doc := "# Spec\n\n## 3. Ontwerp\nregel een\n```\n# geen kop\n```\n### Detail\nonder\n\n## 4. Tests\nandere\n"
	tests := []struct {
		name, doc, query string
		want             string
		ok               bool
	}{
		{"numbered heading matches", doc, "ontwerp", "regel een\n```\n# geen kop\n```\n### Detail\nonder\n\n", true},
		{"stops at equal level", doc, "Tests", "andere\n", true},
		{"missing heading", doc, "Rollout", "", false},
		{"hash in code block is no heading", doc, "geen kop", "", false},
		{"task token fallback", "## Task 2: Zuivere functie\nbody\n## Task 3: Ander\nx\n", "Task 2", "body\n", true},
		{"taak token fallback with a line suffix", "### Taak 2: Foo\nbody\n### Taak 3: Bar\nx\n", "Taak 2 regel dev_shape", sectionBody, true},
		{"taak 2 does not find taak 20", "### Taak 20: Foo\nbody\n", "Taak 2 regel x", "", false},
		{"taak token with a step suffix", "### Taak 5: Foo\nbody\n", "Taak 5 Stap 2", sectionBody, true},
		{"task token needs prefix", "## Intro Task 2\nbody\n", "Task 2 extra", "", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := Section(tc.doc, tc.query)
			if ok != tc.ok || got != tc.want {
				t.Errorf("Section() = %q, %v; want %q, %v", got, ok, tc.want, tc.ok)
			}
		})
	}
}

func TestJudgeEdgeCases(t *testing.T) {
	doc := "## Ontwerp\nEen kolom.\n"
	crlf := strings.ReplaceAll(doc, "\n", "\r\n")
	tests := []struct {
		name, section, reason, reviewed, final, want string
	}{
		{"empty section name is unknown", "", "", doc, doc, "unknown"},
		{"blank section name is unknown", "  ", "", doc, doc, "unknown"},
		{"line ending change is no change", "ontwerp", "", doc, crlf, "no"},
		{"task 2 does not find task 20", "Task 2", "", "## Task 20: x\nA\n", "## Task 20: x\nB\n", "unknown"},
		{"task fallback finds the token heading", "Task 2 Zuivere functie", "",
			"## Task 2: Zuivere\nA\n## Task 20: x\nQ\n", "## Task 2: Zuivere\nB\n## Task 20: x\nQ\n", "yes"},
		{"task fallback ignores task 20 change", "Task 2 Zuivere functie", "",
			"## Task 2: Zuivere\nA\n## Task 20: x\nQ\n", "## Task 2: Zuivere\nA\n## Task 20: x\nR\n", "no"},
		{"digits glued to hash are no reference", "ontwerp", "#12abc en #0", doc, doc, "no"},
		{"existing other reference unchanged", "ontwerp", "", "## Ontwerp\nZie #28.\n", "## Ontwerp\nZie #28.\n", "no"},
		{"duplicate heading, first wins", "ontwerp", "", "## Ontwerp\nA\n## Ontwerp\nB\n", "## Ontwerp\nA\n## Ontwerp\nC\n", "no"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := Judge(tc.section, "", tc.reason, tc.reviewed, tc.final, 831); got.Label != tc.want {
				t.Errorf("Label = %q, want %q (reason %q)", got.Label, tc.want, got.Reason)
			}
		})
	}
}

func TestSectionFences(t *testing.T) {
	tests := []struct {
		name, doc, query, want string
		ok                     bool
	}{
		{"tilde fence hides hash", "## A\n~~~\n# Verborgen\n~~~\n", "verborgen", "", false},
		{"longer fence holds shorter backtick lines", "## A\n````\n```\n# Verborgen\n```\n````\n## B\nx\n", "verborgen", "", false},
		{"fence is closed only by the same char", "## A\n~~~\n```\n# Verborgen\n~~~\n## B\nx\n", "verborgen", "", false},
		{"fence with info string does not close", "## A\n```\n```go\n# Verborgen\n```\n## B\nx\n", "verborgen", "", false},
		{"heading after the fence is found", "## A\n```\ncode\n```\n## B\nx\n", "b", "x\n", true},
		{"indented four spaces is no fence", "## A\n    ```\n## B\nx\n", "b", "x\n", true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := Section(tc.doc, tc.query)
			if ok != tc.ok || got != tc.want {
				t.Errorf("Section() = %q, %v; want %q, %v", got, ok, tc.want, tc.ok)
			}
		})
	}
}

func TestSectionEmptyName(t *testing.T) {
	if got, ok := Section("## A\nx\n", ""); ok || got != "" {
		t.Errorf("Section(empty name) = %q, %v; want \"\", false", got, ok)
	}
}

func TestSectionTaskBoundary(t *testing.T) {
	doc := "## Task 20: x\nA\n## Task 2: y\nB\n"
	if got, ok := Section(doc, "Task 2"); !ok || got != "B\n" {
		t.Errorf("Section(Task 2) = %q, %v; want \"B\\n\", true", got, ok)
	}
}
