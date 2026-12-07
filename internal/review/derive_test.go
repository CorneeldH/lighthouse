package review

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func ip(n int) *int { return &n }

type deriveFakes struct {
	shaIn      map[string]bool // dir -> has the sha
	pathIn     map[string]bool // dir -> path in history
	subject    string
	head       string
	addOK      bool
	pathCalls  int
	addCalls   int
	addDefault string
}

func (f *deriveFakes) install(t *testing.T) {
	oh, op, oa := hasCommit, pathInHistory, addCommit
	t.Cleanup(func() { hasCommit, pathInHistory, addCommit = oh, op, oa })
	hasCommit = func(dir, sha string) bool { return f.shaIn[dir] }
	pathInHistory = func(dir, path string) bool { f.pathCalls++; return f.pathIn[dir] }
	addCommit = func(dir, def, path string) (string, string, bool) {
		f.addCalls++
		f.addDefault = def
		return f.subject, f.head, f.addOK
	}
}

func TestDerive(t *testing.T) {
	a := ServedRepo{Slug: "o/a", Dir: "/a"}
	b := ServedRepo{Slug: "o/b", Dir: "/b", DefaultBranch: "trunk"}
	both := []ServedRepo{a, b}
	tests := []struct {
		name      string
		in        deriveInput
		repos     []ServedRepo
		f         deriveFakes
		want      Derivation
		wantPath  int
		wantAdd   int
		wantDefBr string
	}{
		{name: "chain_key and sha", in: deriveInput{ChainKey: "issue-12-x", ReviewedSHA: "s"}, repos: both,
			f:    deriveFakes{shaIn: map[string]bool{"/a": true}},
			want: Derivation{Trajectory: Trajectory{"o/a", 12}, Repo: a, LinkedBy: "chain_key+reviewed_sha"}},
		{name: "issue_spec", in: deriveInput{ChainKey: "x", IssueSpec: ip(7), ReviewedSHA: "s"}, repos: both,
			f:    deriveFakes{shaIn: map[string]bool{"/a": true}},
			want: Derivation{Trajectory: Trajectory{"o/a", 7}, Repo: a, LinkedBy: "issue_spec+reviewed_sha"}},
		{name: "chain vs spec conflict", in: deriveInput{ChainKey: "issue-12", IssueSpec: ip(13), ReviewedSHA: "s"}, repos: both,
			f:    deriveFakes{shaIn: map[string]bool{"/a": true}},
			want: Derivation{Reason: "issue_conflict"}},
		{name: "two issues in chain_key", in: deriveInput{ChainKey: "issue-1-issue-2", ReviewedSHA: "s"}, repos: both,
			f:    deriveFakes{shaIn: map[string]bool{"/a": true}},
			want: Derivation{Reason: "issue_conflict"}},
		{name: "issue-5bar is no issue", in: deriveInput{ChainKey: "issue-5bar", ReviewedSHA: "s"}, repos: both,
			f:    deriveFakes{shaIn: map[string]bool{"/a": true}},
			want: Derivation{Reason: "no_issue"}},
		{name: "sha in two clones", in: deriveInput{ChainKey: "issue-1", ReviewedSHA: "s"}, repos: both,
			f:    deriveFakes{shaIn: map[string]bool{"/a": true, "/b": true}},
			want: Derivation{Reason: "no_repo"}},
		{name: "path in one history", in: deriveInput{ChainKey: "issue-1", ReviewedSHA: "s", DocPath: "docs/p.md"}, repos: both,
			f:        deriveFakes{pathIn: map[string]bool{"/b": true}},
			want:     Derivation{Trajectory: Trajectory{"o/b", 1}, Repo: b, LinkedBy: "chain_key+plan_path"},
			wantPath: 2},
		{name: "path in two histories", in: deriveInput{ChainKey: "issue-1", ReviewedSHA: "s", DocPath: "docs/p.md"}, repos: both,
			f:        deriveFakes{pathIn: map[string]bool{"/a": true, "/b": true}},
			want:     Derivation{Reason: "no_repo"},
			wantPath: 2},
		{name: "absolute path", in: deriveInput{ChainKey: "issue-1", ReviewedSHA: "s", DocPath: "/abs/plan.md"}, repos: both,
			f:    deriveFakes{pathIn: map[string]bool{"/a": true}},
			want: Derivation{Reason: "no_repo"}},
		{name: "subject gives issue", in: deriveInput{ChainKey: "x", ReviewedSHA: "s", DocPath: "docs/p.md"}, repos: both,
			f:       deriveFakes{shaIn: map[string]bool{"/b": true}, subject: "docs: plan (#574) (#650)", head: "574 3", addOK: true},
			want:    Derivation{Trajectory: Trajectory{"o/b", 574}, Repo: b, LinkedBy: "commit_subject+reviewed_sha"},
			wantAdd: 1, wantDefBr: "trunk"},
		{name: "head names only other", in: deriveInput{ChainKey: "x", ReviewedSHA: "s", DocPath: "docs/p.md"}, repos: both,
			f:       deriveFakes{shaIn: map[string]bool{"/a": true}, subject: "docs: plan (#574) (#650)", head: "999", addOK: true},
			want:    Derivation{Reason: "issue_conflict"},
			wantAdd: 1, wantDefBr: "main"},
		{name: "head names nothing", in: deriveInput{ChainKey: "x", ReviewedSHA: "s", DocPath: "docs/p.md"}, repos: both,
			f:        deriveFakes{pathIn: map[string]bool{"/a": true}, subject: "docs: plan (#574) (#650)", addOK: true},
			want:     Derivation{Trajectory: Trajectory{"o/a", 574}, Repo: a, LinkedBy: "commit_subject+plan_path"},
			wantPath: 2, wantAdd: 1, wantDefBr: "main"},
		// A subject issue below 1 or out of range is no issue, also when the head names others.
		{name: "subject issue zero", in: deriveInput{ChainKey: "x", ReviewedSHA: "s", DocPath: "docs/p.md"}, repos: both,
			f:       deriveFakes{shaIn: map[string]bool{"/a": true}, subject: "docs: plan (#0) (#650)", head: "999", addOK: true},
			want:    Derivation{Reason: "no_issue"},
			wantAdd: 1, wantDefBr: "main"},
		{name: "subject issue out of range", in: deriveInput{ChainKey: "x", ReviewedSHA: "s", DocPath: "docs/p.md"}, repos: both,
			f:       deriveFakes{shaIn: map[string]bool{"/a": true}, subject: "docs: plan (#99999999999999999999) (#650)", addOK: true},
			want:    Derivation{Reason: "no_issue"},
			wantAdd: 1, wantDefBr: "main"},
		{name: "subject without tail", in: deriveInput{ChainKey: "x", ReviewedSHA: "s", DocPath: "docs/p.md"}, repos: both,
			f:       deriveFakes{shaIn: map[string]bool{"/a": true}, subject: "docs: plan (#574)", addOK: true},
			want:    Derivation{Reason: "no_issue"},
			wantAdd: 1, wantDefBr: "main"},
		{name: "addCommit not ok", in: deriveInput{ChainKey: "x", ReviewedSHA: "s", DocPath: "docs/p.md"}, repos: both,
			f:       deriveFakes{shaIn: map[string]bool{"/a": true}},
			want:    Derivation{Reason: "no_issue"},
			wantAdd: 1, wantDefBr: "main"},
		{name: "no doc path for subject", in: deriveInput{ChainKey: "x", ReviewedSHA: "s"}, repos: both,
			f:    deriveFakes{shaIn: map[string]bool{"/a": true}, subject: "x (#1) (#2)", addOK: true},
			want: Derivation{Reason: "no_issue"}},
		{name: "chain_key skips addCommit", in: deriveInput{ChainKey: "issue-3", ReviewedSHA: "s", DocPath: "docs/p.md"}, repos: both,
			f:    deriveFakes{shaIn: map[string]bool{"/a": true}, subject: "x (#9) (#2)", addOK: true},
			want: Derivation{Trajectory: Trajectory{"o/a", 3}, Repo: a, LinkedBy: "chain_key+reviewed_sha"}},
		{name: "no repos", in: deriveInput{ChainKey: "issue-3", ReviewedSHA: "s"}, repos: nil,
			want: Derivation{Reason: "no_repos"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := tc.f
			f.install(t)
			got := derive(tc.in, tc.repos)
			if got != tc.want {
				t.Fatalf("derive = %+v, want %+v", got, tc.want)
			}
			if f.pathCalls != tc.wantPath {
				t.Errorf("pathInHistory calls = %d, want %d", f.pathCalls, tc.wantPath)
			}
			if f.addCalls != tc.wantAdd {
				t.Errorf("addCommit calls = %d, want %d", f.addCalls, tc.wantAdd)
			}
			if tc.wantAdd > 0 && f.addDefault != tc.wantDefBr {
				t.Errorf("default branch = %q, want %q", f.addDefault, tc.wantDefBr)
			}
		})
	}
}

func TestDeriveWithRealGit(t *testing.T) {
	root := t.TempDir()
	run := func(dir string, args ...string) string {
		t.Helper()
		c := exec.Command("git", args...)
		c.Dir = dir
		c.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
		out, err := c.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	origin := filepath.Join(root, "origin.git")
	run(root, "init", "--bare", "-b", "main", origin)
	clone := filepath.Join(root, "clone")
	run(root, "clone", origin, clone)
	run(clone, "checkout", "-b", "main")
	if err := os.WriteFile(filepath.Join(clone, "README"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run(clone, "add", ".")
	run(clone, "commit", "-m", "init")
	plan := "docs/developer/planning/plans/p.md"
	if err := os.MkdirAll(filepath.Join(clone, filepath.Dir(plan)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(clone, plan), []byte("# Plan voor #574\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run(clone, "add", ".")
	run(clone, "commit", "-m", "docs: plan (#574) (#650)")
	run(clone, "push", "origin", "main")
	run(clone, "fetch", "origin")

	repos := []ServedRepo{{Slug: "o/r", Dir: clone, DefaultBranch: "main"}}
	got := derive(deriveInput{ChainKey: "x", ReviewedSHA: strings.Repeat("0", 40), DocPath: plan}, repos)
	want := Derivation{Trajectory: Trajectory{"o/r", 574}, Repo: repos[0], LinkedBy: "commit_subject+plan_path"}
	if got != want {
		t.Fatalf("derive = %+v, want %+v", got, want)
	}

	// A failed `git show` is no accepted guess: the pathspec glob matches the add commit in
	// `git log`, but `git show <sha>:<pathspec>` fails.
	if subj, nums, ok := addCommit(clone, "main", ":(icase)DOCS/developer/planning/plans/P.md"); ok {
		t.Errorf("addCommit with a failing git show = (%q, %q, true), want ok=false", subj, nums)
	}
}
