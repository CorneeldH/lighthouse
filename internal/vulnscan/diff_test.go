package vulnscan

import (
	"strings"
	"testing"
)

func fnd(lockfile, pkg, version, id string, aliases ...string) Finding {
	return Finding{Lockfile: lockfile, Package: pkg, Version: version, ID: id, Aliases: append([]string{id}, aliases...)}
}

func ids(fs []Finding) []string {
	var out []string
	for _, f := range fs {
		out = append(out, f.ID)
	}
	return out
}

func TestCompareOnlyNewBlocks(t *testing.T) {
	a := fnd("go.mod", "m", "1", "A")
	b := fnd("go.mod", "m", "1", "B")
	v := Compare([]Finding{a}, []Finding{a, b}, nil)
	if len(v.New) != 1 || v.New[0].ID != "B" || v.Existing != 1 {
		t.Errorf("verdict = %+v, want New [B], Existing 1", v)
	}
}

func TestCompareUpgradeWithinSameAdvisory(t *testing.T) {
	base := fnd("go.mod", "m", "1.0", "A")
	head := fnd("go.mod", "m", "1.1", "A")
	v := Compare([]Finding{base}, []Finding{head}, nil)
	if len(v.New) != 0 || v.Existing != 1 {
		t.Errorf("verdict = %+v", v)
	}
}

func TestSameAdvisoryInNewLockfileIsNew(t *testing.T) {
	base := fnd("web/package-lock.json", "x", "1", "ID")
	head := []Finding{base, fnd("app/package-lock.json", "x", "1", "ID")}
	v := Compare([]Finding{base}, head, nil)
	if len(v.New) != 1 || v.New[0].Lockfile != "app/package-lock.json" {
		t.Errorf("verdict = %+v", v)
	}
}

func TestSamePackageOtherAdvisoryIsNew(t *testing.T) {
	v := Compare([]Finding{fnd("go.mod", "m", "1", "A")}, []Finding{fnd("go.mod", "other", "1", "A")}, nil)
	if len(v.New) != 1 {
		t.Errorf("same ID in another package must be new: %+v", v)
	}
}

func TestAcceptMatchesAlias(t *testing.T) {
	f := fnd("go.mod", "m", "1", "GHSA-aaaa", "GO-2020-0015", "CVE-1")
	v := Compare(nil, []Finding{f}, []Accept{{ID: "GO-2020-0015", Reason: "r"}})
	if len(v.New) != 0 || len(v.Accepted) != 1 {
		t.Errorf("verdict = %+v, want Accepted 1", v)
	}
	v = Compare(nil, []Finding{f}, []Accept{{ID: "GO-9999-0000", Reason: "r"}})
	if len(v.New) != 1 || len(v.Accepted) != 0 {
		t.Errorf("an unrelated accept must not match: %+v", v)
	}
}

func TestBaseMatchesOnAlias(t *testing.T) {
	base := fnd("go.mod", "m", "1", "GHSA-old", "CVE-1")
	head := fnd("go.mod", "m", "1", "GHSA-aaa", "CVE-1", "GO-1")
	v := Compare([]Finding{base}, []Finding{head}, nil)
	if len(v.New) != 0 || v.Existing != 1 {
		t.Errorf("verdict = %+v", v)
	}
}

func TestCompareClassifiesEach(t *testing.T) {
	old := fnd("go.mod", "m", "1", "OLD")
	acc := fnd("go.mod", "m", "1", "ACC")
	nw := fnd("go.mod", "m", "1", "NEW")
	v := Compare([]Finding{old}, []Finding{old, acc, nw}, []Accept{{ID: "ACC"}})
	if got := ids(v.New); len(got) != 1 || got[0] != "NEW" {
		t.Errorf("New = %v", got)
	}
	if got := ids(v.Accepted); len(got) != 1 || got[0] != "ACC" {
		t.Errorf("Accepted = %v", got)
	}
	if v.Existing != 1 {
		t.Errorf("Existing = %d", v.Existing)
	}
}

func TestFixedListsAdvisoryGoneInHead(t *testing.T) {
	a := fnd("go.mod", "m", "1", "A")
	b := fnd("go.mod", "n", "1", "B")
	got := ids(Fixed([]Finding{a, b}, []Finding{b}))
	if len(got) != 1 || got[0] != "A" {
		t.Errorf("Fixed = %v, want [A]", got)
	}
}

func TestFixedIgnoresAdvisoryStillInHead(t *testing.T) {
	base := fnd("go.mod", "m", "1.0", "A")
	head := fnd("go.mod", "m", "1.1", "A")
	if got := Fixed([]Finding{base}, []Finding{head}); len(got) != 0 {
		t.Errorf("Fixed = %v, want none: the advisory is still there", got)
	}
}

func TestFixedMatchesByAlias(t *testing.T) {
	base := fnd("go.mod", "m", "1", "GO-1", "CVE-1")
	head := fnd("go.mod", "m", "1", "GHSA-1", "CVE-1")
	if got := Fixed([]Finding{base}, []Finding{head}); len(got) != 0 {
		t.Errorf("Fixed = %v, want none: shared alias is the same finding", got)
	}
}

func TestFixedCountsReplacedAdvisory(t *testing.T) {
	a := fnd("go.mod", "m", "1", "A")
	b := fnd("go.mod", "m", "2", "B")
	got := ids(Fixed([]Finding{a}, []Finding{b}))
	if len(got) != 1 || got[0] != "A" {
		t.Errorf("Fixed = %v, want [A]: A is gone although B is new", got)
	}
}

func TestFixedSamePackageOtherLockfileIsGone(t *testing.T) {
	base := fnd("a/go.mod", "m", "1", "A")
	head := fnd("b/go.mod", "m", "1", "A")
	if got := Fixed([]Finding{base}, []Finding{head}); len(got) != 1 {
		t.Errorf("Fixed = %v, want the finding of a/go.mod", got)
	}
}

func TestFixLinesAreSortedAndUnique(t *testing.T) {
	a := fnd("go.mod", "m", "1", "A")
	z := fnd("go.mod", "m", "1", "Z")
	got := FixLines([]Finding{z, a, a})
	want := []string{"fixes: A m go.mod", "fixes: Z m go.mod"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("FixLines = %v, want %v", got, want)
	}
	if none := FixLines(nil); len(none) != 1 || none[0] != "fixes: none" {
		t.Errorf("FixLines(nil) = %v, want [fixes: none]", none)
	}
}
