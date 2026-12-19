package workplace

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/testpath"
)

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t",
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// newRepo returns a clone with one pushed commit on main and a bare origin.
func newRepo(t *testing.T) (repo, bare string) {
	t.Helper()
	root := t.TempDir()
	bare = filepath.Join(root, "origin.git")
	repo = filepath.Join(root, "work")
	git(t, root, "init", "--bare", "-b", "main", bare)
	git(t, root, "init", "-b", "main", repo)
	git(t, repo, "remote", "add", "origin", bare)
	if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("a"), 0o600); err != nil {
		t.Fatal(err)
	}
	git(t, repo, "add", "a.txt")
	git(t, repo, "commit", "-m", "init")
	git(t, repo, "push", "origin", "main")
	return repo, bare
}

func commitFile(t *testing.T, repo, name string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(repo, name), []byte(name), 0o600); err != nil {
		t.Fatal(err)
	}
	git(t, repo, "add", name)
	git(t, repo, "commit", "-m", name)
}

func TestDirtyClean(t *testing.T) {
	t.Parallel()
	repo, _ := newRepo(t)
	got, err := Dirty(context.Background(), ExecRunner(), repo)
	if err != nil || got {
		t.Fatalf("got %v %v, want false nil", got, err)
	}
}

func TestDirtyUntracked(t *testing.T) {
	t.Parallel()
	repo, _ := newRepo(t)
	if err := os.WriteFile(filepath.Join(repo, "new.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := Dirty(context.Background(), ExecRunner(), repo)
	if err != nil || !got {
		t.Fatalf("got %v %v, want true nil", got, err)
	}
}

func TestUnpushedAfterPush(t *testing.T) {
	t.Parallel()
	repo, _ := newRepo(t)
	got, err := Unpushed(context.Background(), ExecRunner(), repo, "")
	if err != nil || got {
		t.Fatalf("got %v %v, want false nil", got, err)
	}
}

func TestUnpushedLocalCommit(t *testing.T) {
	t.Parallel()
	repo, _ := newRepo(t)
	commitFile(t, repo, "b.txt")
	got, err := Unpushed(context.Background(), ExecRunner(), repo, "")
	if err != nil || !got {
		t.Fatalf("got %v %v, want true nil", got, err)
	}
}

func TestUnpushedWithoutRemoteBranch(t *testing.T) {
	t.Parallel()
	repo, _ := newRepo(t)
	git(t, repo, "checkout", "-b", "feature")
	commitFile(t, repo, "b.txt")
	got, err := Unpushed(context.Background(), ExecRunner(), repo, "")
	if err != nil || !got {
		t.Fatalf("got %v %v, want true nil", got, err)
	}
}

func TestUnpushedSquashMergedPruned(t *testing.T) {
	t.Parallel()
	repo, bare := newRepo(t)
	git(t, repo, "checkout", "-b", "feature")
	commitFile(t, repo, "b.txt")
	git(t, repo, "push", "origin", "feature")
	head := git(t, repo, "rev-parse", "HEAD")
	git(t, bare, "branch", "-D", "feature")
	git(t, repo, "fetch", "--prune", "origin")

	ctx := context.Background()
	got, err := Unpushed(ctx, ExecRunner(), repo, head)
	if err != nil || got {
		t.Errorf("with mergedHead: got %v %v, want false nil", got, err)
	}
	got, err = Unpushed(ctx, ExecRunner(), repo, "")
	if err != nil || !got {
		t.Errorf("without mergedHead: got %v %v, want true nil", got, err)
	}
	got, err = Unpushed(ctx, ExecRunner(), repo, strings.Repeat("0", 40))
	if err == nil {
		t.Errorf("unfetchable mergedHead: got %v nil, want error", got)
	}
}

// mergedElsewhere gives repo a pushed branch feature with one commit, then a commit on that
// branch from another clone, as a fix from another session does. The PR head is kept under
// refs/pull/1/head, as GitHub does, and the branch is deleted and pruned. fetched says whether
// repo fetched the PR head before the prune. It returns the PR head.
func mergedElsewhere(t *testing.T, fetched bool) (repo, mergedHead string) {
	t.Helper()
	repo, bare := newRepo(t)
	git(t, repo, "checkout", "-b", "feature")
	commitFile(t, repo, "b.txt")
	git(t, repo, "push", "origin", "feature")
	other := filepath.Join(t.TempDir(), "other")
	git(t, repo, "clone", "-b", "feature", bare, other)
	commitFile(t, other, "c.txt")
	git(t, other, "push", "origin", "feature")
	mergedHead = git(t, other, "rev-parse", "HEAD")
	if fetched {
		git(t, repo, "fetch", "origin")
	}
	git(t, bare, "update-ref", "refs/pull/1/head", mergedHead)
	git(t, bare, "branch", "-D", "feature")
	git(t, repo, "fetch", "--prune", "origin")
	return repo, mergedHead
}

func TestUnpushedBehindMergedHead(t *testing.T) {
	t.Parallel()
	for _, fetched := range []bool{true, false} {
		repo, mergedHead := mergedElsewhere(t, fetched)
		got, err := Unpushed(context.Background(), ExecRunner(), repo, mergedHead)
		if err != nil || got {
			t.Errorf("fetched=%v: got %v %v, want false nil", fetched, got, err)
		}
	}
}

func TestUnpushedOwnCommitAfterMergedHead(t *testing.T) {
	t.Parallel()
	repo, mergedHead := mergedElsewhere(t, true)
	git(t, repo, "merge", "--ff-only", mergedHead)
	commitFile(t, repo, "d.txt")
	got, err := Unpushed(context.Background(), ExecRunner(), repo, mergedHead)
	if err != nil || !got {
		t.Errorf("got %v %v, want true nil", got, err)
	}
}

func TestUnpushedOwnCommitBesideMergedHead(t *testing.T) {
	t.Parallel()
	for _, fetched := range []bool{true, false} {
		repo, mergedHead := mergedElsewhere(t, fetched)
		commitFile(t, repo, "d.txt")
		got, err := Unpushed(context.Background(), ExecRunner(), repo, mergedHead)
		if err != nil || !got {
			t.Errorf("fetched=%v: got %v %v, want true nil", fetched, got, err)
		}
	}
}

func TestGitUnmeasurable(t *testing.T) {
	t.Parallel()
	missing := filepath.Join(t.TempDir(), "nope")
	if got, err := Dirty(context.Background(), ExecRunner(), missing); err == nil {
		t.Errorf("Dirty: got %v nil, want error", got)
	}
	if got, err := Unpushed(context.Background(), ExecRunner(), missing, ""); err == nil {
		t.Errorf("Unpushed: got %v nil, want error", got)
	}
}

func TestGitRunnerErrorPropagates(t *testing.T) {
	t.Parallel()
	run := func(context.Context, time.Duration, string, ...string) (string, int, error) {
		return "", -1, context.DeadlineExceeded
	}
	if _, err := Dirty(context.Background(), run, testpath.Abs("x")); err == nil {
		t.Error("Dirty: want error")
	}
	if _, err := Unpushed(context.Background(), run, testpath.Abs("x"), ""); err == nil {
		t.Error("Unpushed: want error")
	}
}

// standRunner answers git for ReadGitStand: porcelain for status, headOK for rev-parse and
// log for the last commit. It records the arguments of every call.
type standRunner struct {
	porcelain string
	statusErr bool
	headOK    bool
	log       string
	calls     [][]string
}

func (s *standRunner) run(_ context.Context, _ time.Duration, _ string, args ...string) (string, int, error) {
	s.calls = append(s.calls, args)
	joined := strings.Join(args, " ")
	switch {
	case strings.Contains(joined, "status"):
		if s.statusErr {
			return "", 128, nil
		}
		return s.porcelain, 0, nil
	case strings.Contains(joined, "rev-parse"):
		if s.headOK {
			return "abc1234\n", 0, nil
		}
		return "", 1, nil
	case strings.Contains(joined, "log"):
		return s.log + "\n", 0, nil
	}
	return "", 0, nil
}

func TestStandCounts(t *testing.T) {
	t.Parallel()
	s := &standRunner{porcelain: " M a\nA  b\n D c\n?? d\n", headOK: true, log: "abc1234 feat: x"}
	got, err := ReadGitStand(context.Background(), s.run, "/w")
	if err != nil {
		t.Fatal(err)
	}
	want := GitStand{Modified: 1, Added: 1, Deleted: 1, Untracked: 1, LastCommit: "abc1234 feat: x", Measured: true}
	if got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if !strings.Contains(strings.Join(s.calls[0], " "), "--no-optional-locks -C /w status --porcelain") {
		t.Errorf("status call = %v", s.calls[0])
	}
}

func TestStandCleanIsMeasured(t *testing.T) {
	t.Parallel()
	s := &standRunner{headOK: true, log: "abc1234 x"}
	got, err := ReadGitStand(context.Background(), s.run, "/w")
	if err != nil || !got.Measured || got.Modified+got.Added+got.Deleted+got.Untracked != 0 {
		t.Errorf("got %+v, %v; want measured and all zero", got, err)
	}
}

func TestStandGitErrorIsError(t *testing.T) {
	t.Parallel()
	s := &standRunner{statusErr: true}
	got, err := ReadGitStand(context.Background(), s.run, "/w")
	if err == nil || got.Measured {
		t.Errorf("got %+v, %v; want an error and not measured", got, err)
	}
}

func TestStandNoCommitHasEmptyLastCommit(t *testing.T) {
	t.Parallel()
	s := &standRunner{porcelain: "?? a\n", headOK: false}
	got, err := ReadGitStand(context.Background(), s.run, "/w")
	if err != nil || !got.Measured || got.LastCommit != "" || got.Untracked != 1 {
		t.Errorf("got %+v, %v; want measured, no last commit", got, err)
	}
	for _, c := range s.calls {
		if strings.Contains(strings.Join(c, " "), " log ") {
			t.Errorf("git log called without a commit: %v", c)
		}
	}
}

func TestStandRealRepo(t *testing.T) {
	t.Parallel()
	repo, _ := newRepo(t)
	if err := os.WriteFile(filepath.Join(repo, "n.txt"), []byte("n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := ReadGitStand(context.Background(), ExecRunner(), repo)
	if err != nil || !got.Measured || got.Untracked != 1 || !strings.HasSuffix(got.LastCommit, " init") {
		t.Errorf("got %+v, %v", got, err)
	}
}

func writeFile(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// conflictMerge returns the clone and a linked worktree on branch issue-1 that stands in an
// unfinished merge of origin/main: f.txt conflicts, g.txt comes in cleanly, h.txt was
// committed on the branch only.
func conflictMerge(t *testing.T) (clone, worktree string) {
	t.Helper()
	clone, _ = newRepo(t)
	worktree = filepath.Join(t.TempDir(), "wt")
	git(t, clone, "worktree", "add", worktree, "-b", "issue-1")
	writeFile(t, worktree, "f.txt", "branch")
	writeFile(t, worktree, "h.txt", "h")
	git(t, worktree, "add", "f.txt", "h.txt")
	git(t, worktree, "commit", "-m", "branch")
	writeFile(t, clone, "f.txt", "main")
	writeFile(t, clone, "g.txt", "g")
	git(t, clone, "add", "f.txt", "g.txt")
	git(t, clone, "commit", "-m", "main")
	git(t, clone, "push", "origin", "main")
	cmd := exec.Command("git", "-C", worktree, "merge", "origin/main")
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t",
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
	if out, err := cmd.CombinedOutput(); err == nil {
		t.Fatalf("merge did not conflict:\n%s", out)
	}
	return clone, worktree
}

func TestMergeHeadDuringConflict(t *testing.T) {
	t.Parallel()
	_, wt := conflictMerge(t)
	got, err := MergeHead(context.Background(), ExecRunner(), wt)
	want := git(t, wt, "rev-parse", "origin/main")
	if err != nil || got != want {
		t.Fatalf("got %q %v, want %q nil", got, err, want)
	}
}

func TestMergeHeadNone(t *testing.T) {
	t.Parallel()
	repo, _ := newRepo(t)
	got, err := MergeHead(context.Background(), ExecRunner(), repo)
	if err != nil || got != "" {
		t.Fatalf("got %q %v, want empty nil", got, err)
	}
}

func TestMergeOnlyDirt(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		setup func(t *testing.T, wt string)
		want  bool
	}{
		{"conflict only", func(*testing.T, string) {}, true},
		{"untracked file", func(t *testing.T, wt string) { writeFile(t, wt, "x.txt", "x") }, false},
		{"unstaged own edit", func(t *testing.T, wt string) { writeFile(t, wt, "h.txt", "changed") }, false},
		{"staged own edit", func(t *testing.T, wt string) {
			writeFile(t, wt, "h.txt", "changed")
			git(t, wt, "add", "h.txt")
		}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, wt := conflictMerge(t)
			tt.setup(t, wt)
			head, err := MergeHead(context.Background(), ExecRunner(), wt)
			if err != nil || head == "" {
				t.Fatalf("MergeHead = %q %v", head, err)
			}
			got, err := MergeOnlyDirt(context.Background(), ExecRunner(), wt, head)
			if err != nil || got != tt.want {
				t.Fatalf("got %v %v, want %v nil", got, err, tt.want)
			}
		})
	}
}

func TestOnOriginMergeHead(t *testing.T) {
	t.Parallel()
	_, wt := conflictMerge(t)
	head, err := MergeHead(context.Background(), ExecRunner(), wt)
	if err != nil {
		t.Fatal(err)
	}
	got, err := OnOrigin(context.Background(), ExecRunner(), wt, head)
	if err != nil || !got {
		t.Fatalf("MERGE_HEAD: got %v %v, want true nil", got, err)
	}
	local := git(t, wt, "rev-parse", "HEAD")
	got, err = OnOrigin(context.Background(), ExecRunner(), wt, local)
	if err != nil || got {
		t.Fatalf("local commit: got %v %v, want false nil", got, err)
	}
}

// octopusMerge finds the MERGE_HEAD file of a linked worktree (git names it by an absolute
// path) and of a main checkout (a path relative to it); a merge of one head is no octopus.
func TestOctopusMergeOneHead(t *testing.T) {
	t.Parallel()
	_, wt := conflictMerge(t)
	main, _ := newRepo(t)
	git(t, main, "checkout", "-b", "side")
	writeFile(t, main, "a.txt", "side")
	git(t, main, "commit", "-am", "side")
	git(t, main, "checkout", "main")
	writeFile(t, main, "a.txt", "main")
	git(t, main, "commit", "-am", "main")
	cmd := exec.Command("git", "-C", main, "merge", "side")
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
	if out, err := cmd.CombinedOutput(); err == nil {
		t.Fatalf("merge did not conflict:\n%s", out)
	}
	for _, dir := range []string{wt, main} {
		got, err := octopusMerge(context.Background(), ExecRunner(), dir)
		if err != nil || got {
			t.Errorf("%s: octopusMerge = %v %v, want false nil", dir, got, err)
		}
	}
}
