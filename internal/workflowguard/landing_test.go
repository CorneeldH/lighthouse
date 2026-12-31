package workflowguard

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const (
	ci   = ".github/workflows/ci.yml"
	wfX  = ".github/workflows/x.yml"
	wfY  = ".github/workflows/y.yml"
	wf1  = ".github/workflows/own1.yml"
	wf2  = ".github/workflows/own2.yml"
	wfNw = ".github/workflows/new.yml"
)

// lines is a ten-line file whose line n (1-based) reads value; every other line is fixed, so two
// edits of different lines merge without a conflict and git still sees a rename (>50% alike).
func lines(edits map[int]string) string {
	var b strings.Builder
	for i := 1; i <= 10; i++ {
		if v, ok := edits[i]; ok {
			b.WriteString(v + "\n")
		} else {
			b.WriteString("line " + string(rune('a'+i)) + "\n")
		}
	}
	return b.String()
}

func (r *repo) gitFn() Git {
	return func(args ...string) (string, error) {
		out, err := exec.Command("git", append([]string{"-C", r.dir}, args...)...).Output()
		return string(out), err
	}
}

func (r *repo) head() string { r.t.Helper(); return r.git("rev-parse", "HEAD") }
func (r *repo) main() string { r.t.Helper(); return r.git("rev-parse", "origin/main") }

// mergeTree is T: the tree of the squash result of m and h.
func (r *repo) mergeTree(m, h string) string {
	r.t.Helper()
	first, _, _ := strings.Cut(r.git("merge-tree", "--write-tree", m, h), "\n")
	return first
}

// conflictThenResolve merges origin/main into the branch, expecting a conflict in name, and
// resolves it with text.
func (r *repo) conflictThenResolve(name, text string) {
	r.t.Helper()
	if out, err := exec.Command("git", "-C", r.dir, "merge", "-q", "--no-edit", "origin/main").CombinedOutput(); err == nil {
		r.t.Fatalf("merge did not conflict:\n%s", out)
	}
	if err := os.WriteFile(filepath.Join(r.dir, name), []byte(text), 0o600); err != nil {
		r.t.Fatal(err)
	}
	r.git("add", "--", name)
	r.git("commit", "-q", "--no-edit")
}

// sharedCI puts a ci.yml on main and in the branch, as the common ground of a scenario.
func (r *repo) sharedCI() {
	r.t.Helper()
	r.onMain(map[string]string{ci: lines(nil)})
	r.mergeMain()
	r.git("push", "-q", "origin", "issue-1-x")
}

// conflictScenario leaves the branch at R with an own ci.yml edit and main with a different one.
func (r *repo) conflictScenario() (branchText string) {
	r.t.Helper()
	r.sharedCI()
	branchText = lines(map[int]string{3: "branch"})
	r.commit(ci, branchText)
	r.git("push", "-q", "origin", "issue-1-x")
	r.onMain(map[string]string{ci: lines(map[int]string{3: "main"})})
	return branchText
}

type scenario struct {
	name        string
	setup       func(r *repo) (rSHA, hSHA string)
	wantMerge   bool
	wantTouched []string
}

func scenarios() []scenario {
	return []scenario{
		{"A main changes workflows the branch does not", func(r *repo) (string, string) {
			r.commit(wfX, "on: push\n")
			rr := r.head()
			r.onMain(map[string]string{wfY: "on: push\n"})
			r.mergeMain()
			return rr, r.head()
		}, true, nil},
		{"B both change one file, merged cleanly", func(r *repo) (string, string) {
			r.sharedCI()
			r.commit(ci, lines(map[int]string{1: "branch"}))
			rr := r.head()
			r.onMain(map[string]string{ci: lines(map[int]string{9: "main"})})
			r.mergeMain()
			return rr, r.head()
		}, false, []string{ci}},
		{"B' main changed a file the branch changes, after the last merge", func(r *repo) (string, string) {
			r.sharedCI()
			r.commit(ci, lines(map[int]string{1: "branch", 9: "same"}))
			rr := r.head()
			r.onMain(map[string]string{ci: lines(map[int]string{9: "same"})})
			return rr, rr
		}, false, nil},
		{"C conflict resolved by hand", func(r *repo) (string, string) {
			r.conflictScenario()
			rr := r.head()
			r.conflictThenResolve(ci, lines(map[int]string{3: "hand"}))
			return rr, r.head()
		}, false, []string{ci}},
		{"C2 conflict resolved with the reviewed version", func(r *repo) (string, string) {
			branchText := r.conflictScenario()
			rr := r.head()
			r.conflictThenResolve(ci, branchText)
			return rr, r.head()
		}, false, nil},
		{"C3 conflict resolved with the version of main", func(r *repo) (string, string) {
			r.conflictScenario()
			rr := r.head()
			r.conflictThenResolve(ci, lines(map[int]string{3: "main"}))
			return rr, r.head()
		}, true, nil},
		{"D fix outside the workflows", func(r *repo) (string, string) {
			r.commit(wfX, "on: push\n")
			rr := r.head()
			r.commit("src/fix.go", "package src\n")
			return rr, r.head()
		}, true, nil},
		{"E1 a workflow is net different from the review", func(r *repo) (string, string) {
			r.commit(wfX, "on: push\n")
			rr := r.head()
			r.commit(wfX, "on: pull_request\n")
			return rr, r.head()
		}, false, []string{wfX}},
		{"E2 a workflow is changed and put back", func(r *repo) (string, string) {
			r.commit(wfX, "on: push\n")
			rr := r.head()
			r.commit(wfX, "on: pull_request\n")
			r.commit(wfX, "on: push\n")
			return rr, r.head()
		}, true, []string{wfX}},
		{"E3 the branch drops its workflow change", func(r *repo) (string, string) {
			r.sharedCI()
			r.commit(ci, lines(map[int]string{2: "branch"}))
			rr := r.head()
			r.commit(ci, lines(nil))
			return rr, r.head()
		}, true, []string{ci}},
		{"G main moves on without overlap", func(r *repo) (string, string) {
			r.commit(wfX, "on: push\n")
			rr := r.head()
			r.onMain(map[string]string{wfY: "on: push\n", "README": "more\n"})
			return rr, rr
		}, true, nil},
		{"N1 main renames a workflow the branch changes", func(r *repo) (string, string) {
			r.onMain(map[string]string{".github/workflows/old.yml": lines(nil)})
			r.mergeMain()
			r.git("push", "-q", "origin", "issue-1-x")
			r.commit(".github/workflows/old.yml", lines(map[int]string{1: "branch"}))
			rr := r.head()
			r.git("checkout", "-q", "main")
			r.git("mv", ".github/workflows/old.yml", wfNw)
			r.commit(wfNw, lines(map[int]string{9: "main"}))
			r.git("push", "-q", "origin", "main")
			r.git("checkout", "-q", "issue-1-x")
			return rr, rr
		}, false, nil},
		{"N2 the branch moves a file into the workflows, main edits it", func(r *repo) (string, string) {
			t := r.t
			r.onMain(map[string]string{"scripts/ci.yml": lines(nil)})
			r.mergeMain()
			r.git("push", "-q", "origin", "issue-1-x")
			if err := os.MkdirAll(filepath.Join(r.dir, filepath.Dir(ci)), 0o755); err != nil {
				t.Fatal(err)
			}
			r.git("mv", "scripts/ci.yml", ci)
			r.git("commit", "-q", "-m", "move ci.yml")
			rr := r.head()
			r.onMain(map[string]string{"scripts/ci.yml": lines(map[int]string{9: "main"})})
			return rr, rr
		}, false, nil},
		{"H #762 ci.yml of main by a merge, two own workflows unchanged", func(r *repo) (string, string) {
			r.commit(wf1, "on: push\n")
			r.commit(wf2, "on: push\n")
			rr := r.head()
			r.onMain(map[string]string{ci: "on: push\n"})
			r.mergeMain()
			return rr, r.head()
		}, true, nil},
	}
}

func TestLandingScenarios(t *testing.T) {
	for _, sc := range scenarios() {
		t.Run(sc.name, func(t *testing.T) {
			r := newRepo(t)
			rSHA, hSHA := sc.setup(r)
			m := r.main()
			res, err := Landing(r.gitFn(), rSHA, hSHA, m, r.mergeTree(m, hSHA))
			if err != nil {
				t.Fatalf("Landing: %v", err)
			}
			if got := len(res.Deviating) == 0; got != sc.wantMerge {
				t.Errorf("merge = %v, want %v (deviating %+v)", got, sc.wantMerge, res.Deviating)
			}
			touched, err := Touched(r.gitFn(), rSHA, hSHA, "origin/main")
			if err != nil {
				t.Fatalf("Touched: %v", err)
			}
			wantPaths(t, touched, sc.wantTouched...)
		})
	}
}

func landingOf(t *testing.T, r *repo, rSHA, hSHA string) Result {
	t.Helper()
	m := r.main()
	res, err := Landing(r.gitFn(), rSHA, hSHA, m, r.mergeTree(m, hSHA))
	if err != nil {
		t.Fatalf("Landing: %v", err)
	}
	return res
}

func TestLandingReasons(t *testing.T) {
	byName := map[string]scenario{}
	for _, sc := range scenarios() {
		byName[strings.Fields(sc.name)[0]] = sc
	}
	for key, want := range map[string]string{"B'": ReasonMainMoved, "E1": ReasonNotReviewed} {
		t.Run(key, func(t *testing.T) {
			r := newRepo(t)
			rSHA, hSHA := byName[key].setup(r)
			res := landingOf(t, r, rSHA, hSHA)
			if len(res.Deviating) != 1 || res.Deviating[0].Reason != want {
				t.Fatalf("deviating %+v, want one with reason %q", res.Deviating, want)
			}
		})
	}
}

func TestLandingListsLandingAndDeviatingPathsSorted(t *testing.T) {
	r := newRepo(t)
	r.commit(wfY, "on: push\n")
	r.commit(wfX, "on: push\n")
	rSHA := r.head()
	r.commit(wfY, "on: pull_request\n")
	res := landingOf(t, r, rSHA, r.head())
	if got, want := strings.Join(res.Landing, ","), wfX+","+wfY; got != want {
		t.Errorf("Landing = %s, want %s", got, want)
	}
	if len(res.Deviating) != 1 || res.Deviating[0] != (Deviation{Path: wfY, Reason: ReasonNotReviewed}) {
		t.Errorf("Deviating = %+v, want only %s", res.Deviating, wfY)
	}
}

func TestLandingPathsWithOddNames(t *testing.T) {
	const odd = ".github/workflows/a b/é.yml"
	r := newRepo(t)
	r.commit(odd, "on: push\n")
	rSHA := r.head()
	res := landingOf(t, r, rSHA, rSHA)
	if len(res.Landing) != 1 || res.Landing[0] != odd || len(res.Deviating) != 0 {
		t.Fatalf("reviewed odd path: %+v", res)
	}
	r.commit(odd, "on: pull_request\n")
	res = landingOf(t, r, rSHA, r.head())
	if len(res.Deviating) != 1 || res.Deviating[0].Path != odd || res.Deviating[0].Reason != ReasonNotReviewed {
		t.Fatalf("changed odd path: %+v", res)
	}
}

func TestLandingModeChangeDeviates(t *testing.T) {
	r := newRepo(t)
	r.commit(wfX, "on: push\n")
	rSHA := r.head()
	r.git("update-index", "--chmod=+x", wfX)
	r.git("commit", "-q", "-m", "chmod")
	res := landingOf(t, r, rSHA, r.head())
	if len(res.Deviating) != 1 || res.Deviating[0].Reason != ReasonNotReviewed {
		t.Fatalf("mode change: %+v", res)
	}
}

func TestLandingEmptyInputIsAnError(t *testing.T) {
	r := newRepo(t)
	sha := r.head()
	args := []string{sha, sha, sha, sha}
	for i := range args {
		in := append([]string(nil), args...)
		in[i] = ""
		if _, err := Landing(r.gitFn(), in[0], in[1], in[2], in[3]); err == nil {
			t.Errorf("empty argument %d: no error", i)
		}
	}
	if _, err := Landing(r.gitFn(), sha, sha, sha, "0123456789012345678901234567890123456789"); err == nil {
		t.Error("unknown tree: no error")
	}
}

// Both rules fail on one path: main moved it after the review and the branch changed it again.
// The reason is the first rule.
func TestLandingBothRulesFailGivesNotReviewed(t *testing.T) {
	r := newRepo(t)
	r.sharedCI()
	r.commit(ci, lines(map[int]string{1: "branch"}))
	rSHA := r.head()
	r.onMain(map[string]string{ci: lines(map[int]string{9: "main"})})
	r.commit(ci, lines(map[int]string{1: "branch", 2: "later"}))
	res := landingOf(t, r, rSHA, r.head())
	if len(res.Deviating) != 1 || res.Deviating[0] != (Deviation{Path: ci, Reason: ReasonNotReviewed}) {
		t.Fatalf("Deviating = %+v, want %s as %s", res.Deviating, ci, ReasonNotReviewed)
	}
}

// A path that is gone in T (version "") lands: the squash deletes it from main.
func TestLandingDeletedPathLands(t *testing.T) {
	r := newRepo(t)
	r.sharedCI()
	r.remove(ci)
	rSHA := r.head()
	res := landingOf(t, r, rSHA, rSHA)
	if len(res.Landing) != 1 || res.Landing[0] != ci || len(res.Deviating) != 0 {
		t.Fatalf("reviewed deletion: %+v", res)
	}
	r2 := newRepo(t)
	r2.sharedCI()
	r2.commit(ci, lines(map[int]string{1: "branch"}))
	rSHA = r2.head()
	r2.remove(ci)
	res = landingOf(t, r2, rSHA, r2.head())
	if len(res.Deviating) != 1 || res.Deviating[0] != (Deviation{Path: ci, Reason: ReasonNotReviewed}) {
		t.Fatalf("unreviewed deletion: %+v", res)
	}
}
