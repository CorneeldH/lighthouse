package direction

import (
	"strings"
	"testing"
)

const (
	colStrategyHead = "# Strategie\n\n## Diagnose\n\nx\n\n## Voor wie\n\nx\n\n## Leidend beleid\n\n"
	colStrategyTail = "\n## Roadmap\n\nx\n"
	colStrategyPath = "docs/strategy.md"
	colTenetsPath   = "docs/tenets.md"
	colCorePath     = "docs/areas/core.md"
	colInitPath     = "docs/areas/init.md"
	colNotNow       = "\n## Bewust niet\n\n"
	colOpen         = "\n## Bewust open\n\n- **O1** x\n"
)

// colStrategy builds a strategy with the given policy and not-now bullets.
func colStrategy(policy, notNow string) string {
	return colStrategyHead + policy + colNotNow + notNow + colOpen + colStrategyTail
}

// Classification: unit; guards the opt-in: a repo without any column field stays clean (AC 5).
// A change that checks columns without a field anywhere fails it.
func TestColumnsOffWithoutFields(t *testing.T) {
	if errs := Check(fixture(t, nil)); len(errs) != 0 {
		t.Fatalf("want no findings, got %q", errs)
	}
}

// Classification: unit; guards that once one field exists every point is named when it lacks one.
// A change that skips a kind of point, or names it wrongly, fails it.
func TestColumnsMissingNamesPoint(t *testing.T) {
	long := "beleidspunt dat veel te lang is om helemaal in een melding te passen"
	errs := Check(fixture(t, map[string]string{
		colStrategyPath: colStrategy("- "+long+"\n", "- **S1** *Kolom: intent* een\n- **S2** twee\n"),
		colTenetsPath:   "# Uitgangspunten\n\n## A. Een boven twee\n\n*Kolom: taste*\n\n*Bewijs*: [a](a.md), [b](a.md)\n\n## B. Drie boven vier\n\n*Bewijs*: [a](a.md), [b](a.md)\n",
		colCorePath:     "# Area\n\n*Kolom: context*\n\n## Crux\n\nx\n\n## Leidend beleid\n\n- x\n\n## Bewust niet\n\n- **N1** niet dit → init\n",
	}))
	got := strings.Join(errs, "\n")
	for _, w := range []string{
		"uitgangspunt B heeft geen kolom",
		"S2 heeft geen kolom",
		`beleidspunt "` + string([]rune(long)[:40]) + `" heeft geen kolom`,
		"area init heeft geen kolom",
		"O1 heeft geen kolom",
	} {
		if !strings.Contains(got, w) {
			t.Errorf("findings lack %q: %q", w, errs)
		}
	}
	if strings.Contains(got, "S1 heeft") || strings.Contains(got, "uitgangspunt A") || strings.Contains(got, "area core") {
		t.Errorf("a point with a field is named: %q", errs)
	}
}

// Classification: unit; guards the closed value list.
// A change that accepts any value fails it.
func TestColumnsUnknownValue(t *testing.T) {
	errs := Check(fixture(t, map[string]string{
		colStrategyPath: colStrategy("", "- **S1** *Kolom: tast* een\n- **S2** twee\n"),
	}))
	got := strings.Join(errs, "\n")
	if !strings.Contains(got, "S1 heeft een onbekende kolom tast (intent, taste of context)") {
		t.Errorf("no unknown-value finding: %q", errs)
	}
}

// Classification: unit; guards that a point carries one column only.
// A change that reads only the first field fails it.
func TestColumnsTwoFields(t *testing.T) {
	errs := Check(fixture(t, map[string]string{
		colStrategyPath: colStrategy("", "- **S1** *Kolom: intent* een *Kolom: taste*\n- **S2** *Kolom: intent* twee\n"),
	}))
	if got := strings.Join(errs, "\n"); !strings.Contains(got, "S1 heeft twee kolommen") {
		t.Errorf("no two-fields finding: %q", errs)
	}
}

// Classification: unit; guards that fenced code is no document content.
// A change that reads inside a fence fails it.
func TestColumnsFencedFieldIgnored(t *testing.T) {
	errs := Check(fixture(t, map[string]string{
		colStrategyPath: colStrategy("", "- **S1** een\n- **S2** twee\n\n```\n- **S3** *Kolom: intent* x\n```\n"),
	}))
	if len(errs) != 0 {
		t.Errorf("fenced field switches the check on: %q", errs)
	}
}

// Classification: unit; guards that a lapsed tenet needs no column.
// A change that demands one of it fails it.
func TestColumnsLapsedTenetExempt(t *testing.T) {
	errs := Check(fixture(t, map[string]string{
		colTenetsPath: "# Uitgangspunten\n\n## A. Een boven twee\n\n*Kolom: taste*\n\n*Bewijs*: [a](a.md), [b](a.md)\n\n## B. Drie boven vier\n\n*Kolom: intent*\n\n*Bewijs*: [a](a.md), [b](a.md)\n\n## C. x boven y (vervallen)\n\nx\n",
	}))
	for _, e := range errs {
		if strings.Contains(e, "uitgangspunt C") {
			t.Errorf("lapsed tenet named: %q", errs)
		}
	}
}

// Classification: unit; guards the English label variant.
// A change that reads only the language of the repo fails it: the English fields then vanish,
// and the point with the Dutch field switches the check on and names every other one.
func TestColumnsEnglishLabel(t *testing.T) {
	strategy := colStrategy("- *Column: taste* x\n", "- **S1** *Kolom: intent* een\n- **S2** *Column: taste* twee\n")
	strategy = strings.Replace(strategy, "- **O1** x", "- **O1** *Column: context* x", 1)
	errs := Check(fixture(t, map[string]string{
		colStrategyPath: strategy,
		colTenetsPath:   colTenetsWith("*Column: context*"),
		colCorePath:     colAreaWith("*Column: intent*"),
		colInitPath:     colAreaWith("*Kolom: intent*"),
	}))
	if len(errs) != 0 {
		t.Errorf("English field not accepted: %q", errs)
	}
}

// colTenetsWith is a tenets file whose two tenets both carry field.
func colTenetsWith(field string) string {
	ev := "*Bewijs*: [a](a.md), [b](a.md)\n"
	return "# Uitgangspunten\n\n## A. Een boven twee\n\n" + field + "\n\n" + ev +
		"\n## B. Drie boven vier\n\n" + field + "\n\n" + ev
}

// colAreaWith is an area file that carries field; its not-now bullet points at the other area.
func colAreaWith(field string) string {
	return "# Area\n\n" + field + "\n\n## Crux\n\nx\n\n## Leidend beleid\n\n- x\n\n## Bewust niet\n\n- **N1** niets\n"
}

// Classification: unit; guards the position rule: a field in the middle of a bullet does not count
// for that point, yet it still switches the column check on.
// A change that reads a field anywhere in the bullet fails it.
func TestColumnsFieldInMiddleOfBulletIgnored(t *testing.T) {
	errs := Check(fixture(t, map[string]string{
		colStrategyPath: colStrategy("", "- **S1** een *Kolom: intent* daarna\n"),
	}))
	if got := strings.Join(errs, "\n"); !strings.Contains(got, "S1 heeft geen kolom") {
		t.Errorf("no missing-column finding for a misplaced field: %q", errs)
	}
}
