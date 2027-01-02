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
		colStrategyPath:      colStrategy("- "+long+"\n", "- **S1** *Kolom: intent* een\n- **S2** twee\n"),
		colTenetsPath:        "# Uitgangspunten\n\n## A. Een boven twee\n\n*Kolom: taste*\n\n*Bewijs*: [a](a.md), [b](a.md)\n\n## B. Drie boven vier\n\n*Bewijs*: [a](a.md), [b](a.md)\n",
		"docs/areas/core.md": "# Area\n\n*Kolom: context*\n\n## Crux\n\nx\n\n## Leidend beleid\n\n- x\n\n## Bewust niet\n\n- **N1** niet dit → init\n",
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
		colStrategyPath: colStrategy("", "- **S1** *Kolom: tast* een\n- **S2** *Kolom: intent* twee\n"),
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
// A change that reads only the language of the repo fails it.
func TestColumnsEnglishLabel(t *testing.T) {
	errs := Check(fixture(t, map[string]string{
		colStrategyPath: colStrategy("", "- **S1** *Column: taste* een\n- **S2** *Column: intent* twee\n"),
	}))
	for _, e := range errs {
		if strings.Contains(e, "S1") || strings.Contains(e, "S2") {
			t.Errorf("English field not accepted: %q", errs)
		}
	}
}
