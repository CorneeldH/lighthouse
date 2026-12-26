package realized

import "testing"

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
