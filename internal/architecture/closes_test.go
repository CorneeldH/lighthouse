package architecture

import (
	"errors"
	"reflect"
	"testing"
)

const closesFront = "---\non_the_way:\n  - path: b/\n    issue: 891\n    summary: B is coming.\nrepo_only:\n  - path: c/\n    issue: 893\n    reason: C is local.\n---\n# Factory\n"

// Classification: pure-function. Fails when a keyword, the word boundary before it or the exact
// number after it stops being read as the spec says.
func TestClosingNumbers(t *testing.T) {
	cases := map[string]struct {
		body string
		want []int
	}{
		"closes":          {"Closes #891", []int{891}},
		"close":           {"close #5", []int{5}},
		"closed":          {"closed #5", []int{5}},
		"fix":             {"fix #5", []int{5}},
		"fixes":           {"fixes #5", []int{5}},
		"fixed":           {"fixed #5", []int{5}},
		"resolve":         {"resolve #5", []int{5}},
		"resolves":        {"resolves #5", []int{5}},
		"resolved":        {"resolved #5", []int{5}},
		"upper case":      {"FIXES #891", []int{891}},
		"lower resolved":  {"resolved #891", []int{891}},
		"longer number":   {"Closes #8910", []int{8910}},
		"no keyword":      {"see #891", nil},
		"closest":         {"closest #891", nil},
		"prefixes":        {"prefixes #891", nil},
		"empty":           {"", nil},
		"two":             {"Closes #1, closes #2", []int{1, 2}},
		"sorted deduped":  {"Closes #2\nFixes #1\ncloses #2", []int{1, 2}},
		"in a sentence":   {"This PR closes #7.", []int{7}},
		"no number after": {"Closes #abc", nil},
	}
	for name, c := range cases {
		if got := ClosingNumbers(c.body); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %q gives %v, want %v", name, c.body, got, c.want)
		}
	}
}

// Classification: file-read. Fails when repo_only counts as on the way, a number matches by prefix,
// or a missing factory.md stops being an error.
func TestClosesOnTheWay(t *testing.T) {
	files := factoryFiles()
	files[fxFactoryDoc] = closesFront
	root := fixtureRepo(t, files)
	cfg := Config{Dir: "docs/architecture"}
	cases := []struct {
		body string
		want []CloseHit
	}{
		{"Closes #891", []CloseHit{{Issue: 891, Path: "b/"}}},
		{"Closes #893", nil},
		{"Closes #8910", nil},
		{"see #891", nil},
		{"", nil},
	}
	for _, c := range cases {
		got, err := ClosesOnTheWay(root, cfg, c.body)
		if err != nil || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%q: got %v, err %v, want %v", c.body, got, err, c.want)
		}
	}
	delete(files, fxFactoryDoc)
	if _, err := ClosesOnTheWay(fixtureRepo(t, files), cfg, "Closes #891"); err == nil {
		t.Error("a missing factory.md must be an error")
	}
}

// Classification: file-read. Fails when closes reads an issue value less leniently than check and
// the rendered link do: a quoted "#891" or " 891" must still hit.
func TestClosesOnTheWayReadsIssueLikeCheck(t *testing.T) {
	for _, issue := range []string{`"#891"`, `" 891"`, `" #891"`} {
		files := factoryFiles()
		files[fxFactoryDoc] = "---\non_the_way:\n  - path: b/\n    issue: " + issue + "\n    summary: B.\n---\n# Factory\n"
		got, err := ClosesOnTheWay(fixtureRepo(t, files), Config{Dir: "docs/architecture"}, "Closes #891")
		if err != nil || len(got) != 1 {
			t.Errorf("issue %s: got %v, err %v, want one hit", issue, got, err)
		}
	}
}

// Classification: file-read. Fails when closes in a repo without cmd/lighthouse asks for a
// factory.md instead of saying it is not the lighthouse repo.
func TestClosesWithoutLighthousePackage(t *testing.T) {
	root := fixtureRepo(t, map[string]string{"docs/architecture/README.md": "# System\n"})
	_, err := ClosesOnTheWay(root, Config{Dir: "docs/architecture"}, "Closes #5")
	if !errors.Is(err, ErrNoFactoryRepo) {
		t.Fatalf("want ErrNoFactoryRepo, got %v", err)
	}
}

// Classification: pure-function. Fails when hasBinaryPackage drops the go.mod condition, accepts a
// nested path under cmd/lighthouse or a non-Go file there.
func TestHasBinaryPackage(t *testing.T) {
	cases := []struct {
		name    string
		tracked []string
		want    bool
	}{
		{"go.mod only", []string{"go.mod"}, false},
		{"main only", []string{"cmd/lighthouse/main.go"}, false},
		{"both", []string{"cmd/lighthouse/main.go", "go.mod"}, true},
		{"nested only", []string{"cmd/lighthouse/sub/x.go", "go.mod"}, false},
		{"non-Go file", []string{"cmd/lighthouse/README.md", "go.mod"}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := hasBinaryPackage(c.tracked); got != c.want {
				t.Fatalf("hasBinaryPackage(%v) = %v, want %v", c.tracked, got, c.want)
			}
		})
	}
}
