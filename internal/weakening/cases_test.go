package weakening

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func caseCommit(t *testing.T, name string, manifest ...string) Commit {
	t.Helper()
	f, err := os.Open(filepath.Join("testdata", "cases", name+".diff"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	diff, err := ParseDiff(f)
	if err != nil {
		t.Fatalf("ParseDiff(%s): %v", name, err)
	}
	m := map[string]bool{}
	for _, p := range manifest {
		m[p] = true
	}
	return Commit{SHA: "abcdef0123456789", Diff: diff, Manifest: m}
}

func analyse(t *testing.T, name string, manifest ...string) []Finding {
	t.Helper()
	got, err := Analyse(caseCommit(t, name, manifest...))
	if err != nil {
		t.Fatalf("Analyse(%s): %v", name, err)
	}
	return got
}

func check(t *testing.T, name string, want []Finding, manifest ...string) {
	t.Helper()
	got := analyse(t, name, manifest...)
	if len(want) == 0 && len(got) == 0 {
		return
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s:\n got %+v\nwant %+v", name, got, want)
	}
}

func TestDeletedTest(t *testing.T) {
	for _, tc := range []struct {
		fixture, path string
		names         []string
	}{
		{"deleted/go", "internal/x/x_test.go", []string{"TestFoo", "FuzzBar"}},
		{"deleted/python", "tests/test_x.py", []string{"test_one", "test_two"}},
		{"deleted/js", "web/a.test.ts", []string{"does a thing", "other thing", "third"}},
		{"deleted/bats", "test/x.bats", []string{"first thing", "second"}},
	} {
		t.Run(tc.fixture, func(t *testing.T) {
			check(t, tc.fixture, []Finding{{Case: "deleted-test", Path: tc.path, Count: len(tc.names), Names: tc.names}})
		})
	}
}

func TestDeletedTestNegatives(t *testing.T) {
	for _, fixture := range []string{
		"deleted/moved",    // the name comes back in another file
		"deleted/nontest",  // not a test file
		"deleted/testdata", // under testdata/
		"deleted/rename",   // see TestRenameOfTestFileIsNoDeletedTest
		"deleted/jsmethod", // a .test( or .it( method call is no declaration
	} {
		t.Run(fixture, func(t *testing.T) { check(t, fixture, nil) })
	}
	t.Run("manifest", func(t *testing.T) {
		check(t, "deleted/go", nil, "internal/x/x_test.go")
	})
}

func TestDeletedTestReplacedByOtherName(t *testing.T) {
	check(t, "deleted/replaced", []Finding{{Case: "deleted-test", Path: "x_test.go", Count: 1, Names: []string{"TestOld"}}})
}

func TestRenameOfTestFileIsNoDeletedTest(t *testing.T) {
	c := caseCommit(t, "deleted/rename")
	if len(c.Diff) != 1 || c.Diff[0].OldPath != "old_test.go" {
		t.Fatalf("fixture is not a rename: %+v", c.Diff)
	}
	got, err := Analyse(c)
	if err != nil || len(got) != 0 {
		t.Errorf("rename: got %+v, %v", got, err)
	}
}

func TestAddedSkip(t *testing.T) {
	for _, tc := range []struct {
		fixture, path string
		count         int
	}{
		{"skip/go", "x_test.go", 1},
		{"skip/python", "tests/test_x.py", 4},
		{"skip/js", "a.spec.ts", 2},
		{"skip/bats", "test/x.bats", 1},
	} {
		t.Run(tc.fixture, func(t *testing.T) {
			check(t, tc.fixture, []Finding{{Case: "added-skip", Path: tc.path, Count: tc.count}})
		})
	}
}

func TestAddedSkipNegatives(t *testing.T) {
	for _, fixture := range []string{"skip/moved", "skip/md", "skip/testdata", "skip/nontest"} {
		t.Run(fixture, func(t *testing.T) { check(t, fixture, nil) })
	}
}

// One removed line excuses one added line, not every identical one; and only non-excluded files
// take part in the moved-line bookkeeping.
func TestMovedLinesAreCountedOnceAndOnlyInRealFiles(t *testing.T) {
	check(t, "skip/multi", []Finding{{Case: "added-skip", Path: "a_test.go", Count: 1}})
	check(t, "skip/maskedbytestdata", []Finding{{Case: "added-skip", Path: "a_test.go", Count: 1}})
	check(t, "deleted/maskedbytestdata", []Finding{{Case: "deleted-test", Path: "internal/x/x_test.go", Count: 1, Names: []string{"TestFoo"}}})
}

func TestInlineSuppress(t *testing.T) {
	check(t, "suppress/all", []Finding{
		{Case: "inline-suppress", Path: "a.go", Count: 1},
		{Case: "inline-suppress", Path: "b.py", Count: 3},
		{Case: "inline-suppress", Path: "c.ts", Count: 3},
		{Case: "inline-suppress", Path: "d.sh", Count: 1},
	})
}

func TestInlineSuppressNegatives(t *testing.T) {
	for _, fixture := range []string{"suppress/md", "suppress/moved", "suppress/testdata"} {
		t.Run(fixture, func(t *testing.T) { check(t, fixture, nil) })
	}
	t.Run("manifest", func(t *testing.T) {
		check(t, "suppress/manifest", nil, "pack/core/x.sh")
	})
}

func TestFindingCountsHitsPerFile(t *testing.T) {
	check(t, "suppress/many", []Finding{{Case: "inline-suppress", Path: "a.go", Count: 30}})
}

func TestFindingsOrderPerFileThenCase(t *testing.T) {
	c := caseCommit(t, "deleted/replaced")
	c.Diff[0].Added = append(c.Diff[0].Added, "\tt.Ski"+"p(\"x\") //nol"+"int")
	got, err := Analyse(c)
	if err != nil {
		t.Fatal(err)
	}
	var order []string
	for _, f := range got {
		order = append(order, f.Case)
	}
	if want := []string{"deleted-test", "added-skip", "inline-suppress"}; !reflect.DeepEqual(order, want) {
		t.Errorf("order %v, want %v", order, want)
	}
}

func fixCommit(t *testing.T, subject, fixture string, manifest ...string) Commit {
	t.Helper()
	c := caseCommit(t, "fix/"+fixture, manifest...)
	c.Subject = subject
	return c
}

func TestFixWithoutTest(t *testing.T) {
	for _, subject := range []string{"fix: a bug", "fix(cli): a bug", "fix(cli)!: a bug", "fix!: a bug"} {
		t.Run(subject, func(t *testing.T) {
			got, err := Analyse(fixCommit(t, subject, "code"))
			if err != nil {
				t.Fatal(err)
			}
			want := []Finding{{Case: "fix-without-test", Subject: subject}}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("got %+v, want %+v", got, want)
			}
		})
	}
}

func TestFixWithoutTestNegatives(t *testing.T) {
	for _, tc := range []struct {
		name, subject, fixture string
		manifest               []string
	}{
		{"feat", "feat: new", "code", nil},
		{"fixup", "fixup! fix: a bug", "code", nil},
		{"prefix word", "fixes: a bug", "code", nil},
		{"with test file", "fix: a bug", "withtest", nil},
		{"golden file only", "fix: a bug", "golden", nil},
		{"all in manifest", "fix: a bug", "code", []string{"internal/x/x.go"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Analyse(fixCommit(t, tc.subject, tc.fixture, tc.manifest...))
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != 0 {
				t.Errorf("got %+v, want none", got)
			}
		})
	}
}
