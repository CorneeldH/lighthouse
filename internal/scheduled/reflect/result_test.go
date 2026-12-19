package reflect

import (
	"path/filepath"
	"strings"
	"testing"

	lhconfig "github.com/CorneeldH/lighthouse/internal/config"
)

// Classification: unit (the parser over the headings of the pack). The regression surface is
// what the result format reads: the two sections in every language variant, the fields of a
// lesson, its decision (tick, `→ #<nr>`, new evidence) and the one checkbox per block. Each test
// names the production change that makes it fail.

func packHeadings(t *testing.T) headings {
	t.Helper()
	h, err := lhconfig.LoadHeadingsFile(filepath.Join("..", "..", "..", "pack", "core", "headings.toml"))
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestParseResultReadsTheFieldsOfALesson(t *testing.T) {
	// Fails if a field is read from the wrong line, bold labels are not read, or the ids are not
	// split on commas and backticks.
	body := doc(candidateBlock("c", true), "### Les een (`een`)\n\n**Bestemming:** `area-doc`\nVoor: reviewer\n"+ // lighthouse: allow-language
		"Plek: docs/architecture/x.md\nBevindingen: `rr:1`, `rr:2`\nVoorstel: schrijf het op.\n→ #12\n\n"+box(false)+"\n") // lighthouse: allow-language
	res, err := parseResult([]byte(body), packHeadings(t))
	if err != nil {
		t.Fatal(err)
	}
	l := res.Lessons[0]
	if l.Key != "een" || l.Name != "Les een" || l.Destination != "area-doc" || l.For != "reviewer" || // lighthouse: allow-language
		l.Place != "docs/architecture/x.md" || strings.Join(l.IDs, "|") != "rr:1|rr:2" || l.Proposal != "schrijf het op." || // lighthouse: allow-language
		l.Issue != 12 || l.Rejected {
		t.Errorf("lesson = %+v", l)
	}
	if c := res.Candidates[0]; c.Key != "c" || !c.Rejected {
		t.Errorf("candidate = %+v, want c ticked", c)
	}
}

func TestParseResultReadsEnglishHeadings(t *testing.T) {
	// Fails if only the Dutch variants of the headings and labels are read.
	body := "## Skill candidates\n\n## Lessons\n\n### A (`a`)\n\nDestination: hook\nFor: reviewer\nFindings: rr:1\n\n" + box(false) + "\n"
	res, err := parseResult([]byte(body), packHeadings(t))
	if err != nil || len(res.Lessons) != 1 || res.Lessons[0].Destination != destHook {
		t.Fatalf("result = %+v, %v", res, err)
	}
}

func TestParseResultRefusesABadFormat(t *testing.T) {
	// Fails if a missing section, a block without a key, a duplicate key or a block without
	// exactly one checkbox passes.
	for name, tc := range map[string]struct{ body, want string }{
		"no lessons section": {"## Skill-kandidaten\n\n", "missing heading reflect_lessons"},                // lighthouse: allow-language
		"no key":             {doc("", "### Zonder sleutel\n\n"+box(false)+"\n"), "needs a name and a key"}, // lighthouse: allow-language
		"duplicate key":      {doc("", valid(lessonKey)+valid(lessonKey)), "duplicate key les-a"},           // lighthouse: allow-language
		"two boxes":          {doc(candidateBlock("c", false)+box(true)+"\n", ""), "has 2 checkbox lines"},  // lighthouse: allow-language
		"empty":              {" \n", "empty"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := parseResult([]byte(tc.body), packHeadings(t))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("parseResult = %v, want an error containing %q", err, tc.want)
			}
		})
	}
}

func TestParseResultReadsNewEvidence(t *testing.T) {
	// Fails if the evidence phrase is not seen, or seen in every lesson.
	h := packHeadings(t)
	again := strings.Replace(valid(lessonKey), "Voor:", "Eerder afgewezen, opnieuw omdat x.\nVoor:", 1) // lighthouse: allow-language
	res, err := parseResult([]byte(doc("", again+valid("les-b"))), h)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Lessons[0].Again || res.Lessons[1].Again {
		t.Errorf("again = %v, %v; want true, false", res.Lessons[0].Again, res.Lessons[1].Again)
	}
}

func TestWithCheckboxesTicksPerSection(t *testing.T) {
	// Fails if a tick of a candidate lands on the lesson with the same key, or a tick is lost.
	h := packHeadings(t)
	res, err := parseResult([]byte(doc(candidateBlock("k", false), valid("k"))), h)
	if err != nil {
		t.Fatal(err)
	}
	got := res.WithCheckboxes(map[string]bool{"k": true}, nil)
	cand, less, _ := strings.Cut(got, "## Lessen") // lighthouse: allow-language
	if !strings.Contains(cand, box(true)) || strings.Contains(less, box(true)) {
		t.Errorf("body = %q, want only the candidate ticked", got)
	}
}

func TestParseResultReadsTheIssueOnlyAtTheStartOfALine(t *testing.T) {
	// Fails if an issue reference inside the proposal text counts as the decision of the lesson.
	h := packHeadings(t)
	inline := strings.Replace(valid(lessonKey), "een regel.", "zoals → #9 al deed.", 1) // lighthouse: allow-language
	res, err := parseResult([]byte(doc("", inline)), h)
	if err != nil || res.Lessons[0].Issue != 0 {
		t.Fatalf("lesson = %+v, %v; want no issue", res.Lessons, err)
	}
}
