package vulnscan

import "testing"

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
