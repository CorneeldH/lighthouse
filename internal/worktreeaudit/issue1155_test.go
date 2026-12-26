package worktreeaudit

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/procrun"
)

// Issue 1155: worktree-audit called branches with unique work or a running session safe to remove.
// These tests run real git against a repository with an origin, and judge what Collect found.

// Literals the tests repeat.
const (
	branch416      = "issue-416-x"
	branch415      = "issue-415-x"
	branch383      = "issue-383-x"
	branchSame     = "same-edit"
	sessionName    = "s1"
	runningSession = "running session"
	branch5        = "issue-5-x"
	stateMerged    = "MERGED"
	claudeDir      = ".claude"
	sessionsDir    = "sessions"
	branchRenamer  = "renamer"
	branch369      = "issue-369-just-started"
	quiet          = "-q"
	gitCheckout    = "checkout"
	gitOrigin      = "origin"
	gitPush        = "push"
	mainBranch     = "main"
	newBranchFlag  = "-b"
	gitBranch      = "branch"
	gitAdd         = "add"
	fileA          = "a.txt"
	deleteFlag     = "-D"
	branch414      = "issue-414-x"
	branch236      = "issue-236-x"
	branch7        = "issue-7-x"
	branch8        = "issue-8-x"
	branchRepro    = "repro-only-edits"
	gitCommit      = "commit"
	readmeFile     = "README.md"
	mergedStamp    = "2026-12-01T10:00:00Z"
	gitRevParse    = "rev-parse"
	gitInit        = "init"
)

type auditRepo struct {
	t      *testing.T
	root   string // the main checkout
	origin string // the bare origin
	home   string
	pulls  []forge.PullHead
	alive  bool
}

func (r *auditRepo) git(dir string, args ...string) string {
	r.t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
	out, err := cmd.CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (r *auditRepo) write(dir, name, text string) {
	r.t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
		r.t.Fatal(err)
	}
}

func (r *auditRepo) commit(dir, name, text string) {
	r.t.Helper()
	r.write(dir, name, text)
	r.git(dir, gitAdd, name)
	r.git(dir, gitCommit, quiet, "-m", "change "+name)
}

func newAuditRepo(t *testing.T) *auditRepo {
	t.Helper()
	tmp, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	r := &auditRepo{t: t, root: filepath.Join(tmp, "repo"), origin: filepath.Join(tmp, "origin.git"), home: filepath.Join(tmp, "home"), alive: true}
	for _, d := range []string{r.root, r.origin, r.home} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	r.git(r.origin, gitInit, quiet, "--bare", newBranchFlag, mainBranch)
	r.git(r.root, gitInit, quiet, newBranchFlag, mainBranch)
	r.git(r.root, "remote", gitAdd, gitOrigin, r.origin)
	r.commit(r.root, readmeFile, "one\n")
	r.git(r.root, gitPush, quiet, gitOrigin, mainBranch)
	t.Chdir(r.root) // Collect lists the worktrees of the working directory
	return r
}

// session writes a running session of cwd to the sessions directory of the home.
func (r *auditRepo) session(name, cwd string) {
	r.t.Helper()
	dir := filepath.Join(r.home, claudeDir, sessionsDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		r.t.Fatal(err)
	}
	raw, _ := json.Marshal(map[string]any{"pid": 4242, "sessionId": name, "cwd": cwd})
	r.write(dir, name+".json", string(raw))
}

// verdicts collects the audit and returns the verdict per branch name, with the cleanup text.
func (r *auditRepo) verdicts() (map[string]Verdict, string, string) {
	r.t.Helper()
	var stderr strings.Builder
	env := Env{
		Run:   procrun.Exec(GitTimeout),
		Forge: opens(&fakeForge{pulls: r.pulls}),
		Config: func() (*config.Config, error) {
			return config.Parse([]byte("[forge]\nrepo = \"o/r\"\n"), "lighthouse.toml")
		},
		Alive:  func(int) *bool { return ptr(r.alive) },
		Home:   r.home,
		Stderr: &stderr,
	}
	audit, err := Collect(context.Background(), env, r.root)
	if err != nil {
		r.t.Fatal(err)
	}
	view := View{Policy: audit.Policy, Alive: env.Alive, Root: audit.Root}
	out := map[string]Verdict{}
	for _, p := range view.judge(audit.Rows) {
		out[p.row.Name] = p.verdict
	}
	return out, view.Cleanup(audit.Rows), stderr.String()
}

func requireBlocked(t *testing.T, name string, got map[string]Verdict, cleanup string) {
	t.Helper()
	v, ok := got[name]
	if !ok {
		t.Fatalf("no row %s in %v", name, got)
	}
	if v.Safe() {
		t.Errorf("%s: verdict %q is safe", name, v.Render())
	}
	if strings.Contains(cleanup, "git push origin --delete "+name) || strings.Contains(cleanup, "git branch -D "+name) {
		t.Errorf("%s is in a removal command:\n%s", name, cleanup)
	}
}

// Cause 1: a commit pushed to the branch after its PR merged is no longer in that PR.
func TestMergedPRWithACommitPushedAfterTheMergeIsNotSafe(t *testing.T) {
	r := newAuditRepo(t)
	r.git(r.root, gitCheckout, quiet, newBranchFlag, branch414)
	r.commit(r.root, fileA, "a\n")
	head := r.git(r.root, gitRevParse, "HEAD")
	r.git(r.root, gitPush, quiet, gitOrigin, branch414)
	r.commit(r.root, "b.txt", "after the merge\n")
	r.git(r.root, gitPush, quiet, gitOrigin, branch414)
	r.git(r.root, gitCheckout, quiet, mainBranch)
	r.git(r.root, gitBranch, quiet, deleteFlag, branch414)
	r.pulls = []forge.PullHead{{Number: 417, State: stateMerged, MergedAt: mergedStamp, HeadRef: branch414, HeadSHA: head}}

	got, cleanup, _ := r.verdicts()

	requireBlocked(t, branch414, got, cleanup)
	if want := "1 commits after the merge — review"; got[branch414].Text != want {
		t.Errorf("text = %q, want %q", got[branch414].Text, want)
	}
}

// The control of cause 1: a branch still on the head of its merged PR stays safe.
func TestMergedPRWhoseHeadIsTheTipStaysSafe(t *testing.T) {
	r := newAuditRepo(t)
	r.git(r.root, gitCheckout, quiet, newBranchFlag, branch415)
	r.commit(r.root, fileA, "a\n")
	head := r.git(r.root, gitRevParse, "HEAD")
	r.git(r.root, gitPush, quiet, gitOrigin, branch415)
	r.git(r.root, gitCheckout, quiet, mainBranch)
	r.git(r.root, gitBranch, quiet, deleteFlag, branch415)
	r.pulls = []forge.PullHead{{Number: 418, State: stateMerged, MergedAt: mergedStamp, HeadRef: branch415, HeadSHA: head}}

	got, cleanup, _ := r.verdicts()

	if !got[branch415].Safe() || !strings.Contains(cleanup, "git push origin --delete issue-415-x") {
		t.Errorf("verdict %q, cleanup:\n%s", got[branch415].Render(), cleanup)
	}
}

// A forge that names no head cannot prove the merged PR holds the branch: unknown, never clean.
func TestMergedPRWithoutHeadSHAIsNotSafe(t *testing.T) {
	r := newAuditRepo(t)
	r.git(r.root, gitCheckout, quiet, newBranchFlag, branch416)
	r.commit(r.root, fileA, "a\n")
	r.git(r.root, gitPush, quiet, gitOrigin, branch416)
	r.git(r.root, gitCheckout, quiet, mainBranch)
	r.git(r.root, gitBranch, quiet, deleteFlag, branch416)
	r.pulls = []forge.PullHead{{Number: 419, State: stateMerged, MergedAt: mergedStamp, HeadRef: branch416}}

	got, cleanup, _ := r.verdicts()

	requireBlocked(t, branch416, got, cleanup)
}

// Cause 2: a branch without PR that only edits files the default branch has is unique work.
func TestBranchThatOnlyEditsExistingFilesIsNotSafe(t *testing.T) {
	r := newAuditRepo(t)
	r.git(r.root, gitCheckout, quiet, newBranchFlag, branchRepro)
	r.commit(r.root, readmeFile, "edited on the branch\n")
	r.git(r.root, gitPush, quiet, gitOrigin, branchRepro)
	r.git(r.root, gitCheckout, quiet, mainBranch)

	got, cleanup, _ := r.verdicts()

	requireBlocked(t, branchRepro, got, cleanup)
	if want := "unique work — review (1 files)"; got[branchRepro].Text != want {
		t.Errorf("text = %q, want %q", got[branchRepro].Text, want)
	}
}

// The control of cause 2: content that the default branch already holds is no unique work.
func TestBranchWhoseEditIsAlreadyInTheDefaultBranchIsSafe(t *testing.T) {
	r := newAuditRepo(t)
	r.git(r.root, gitCheckout, quiet, newBranchFlag, branchSame)
	r.commit(r.root, readmeFile, "edited\n")
	r.git(r.root, gitPush, quiet, gitOrigin, branchSame)
	r.git(r.root, gitCheckout, quiet, mainBranch)
	r.write(r.root, readmeFile, "edited\n") // the same content reached main another way
	r.git(r.root, gitCommit, quiet, "-am", "the same edit, elsewhere")
	r.git(r.root, gitPush, quiet, gitOrigin, mainBranch)

	got, _, _ := r.verdicts()

	if !got[branchSame].Safe() {
		t.Errorf("verdict %q, want safe", got[branchSame].Render())
	}
}

// Cause 5: the branch of an issue that has just started has no own commits yet.
func TestBranchWithoutOwnCommitsIsNotInTheRemovalBlock(t *testing.T) {
	r := newAuditRepo(t)
	r.git(r.root, gitBranch, branch369)
	r.git(r.root, gitPush, quiet, gitOrigin, branch369)

	got, cleanup, _ := r.verdicts()

	requireBlocked(t, branch369, got, cleanup)
}

// Cause 4: a session in a subdirectory of a worktree is a session of that worktree.
func TestSessionInASubdirectoryMakesTheWorktreeLive(t *testing.T) {
	r := newAuditRepo(t)
	wt := filepath.Join(r.root, claudeDir, "worktrees", branch383)
	r.git(r.root, "worktree", gitAdd, quiet, newBranchFlag, branch383, wt)
	sub := filepath.Join(wt, "internal", "pkg")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	r.session(sessionName, sub)

	got, cleanup, _ := r.verdicts()

	requireBlocked(t, branch383, got, cleanup)
	if got[branch383].Text != runningSession {
		t.Errorf("verdict %q, want running session", got[branch383].Render())
	}
}

// A session in the main checkout is no session of a worktree below it.
func TestSessionInTheMainCheckoutDoesNotMakeANestedWorktreeLive(t *testing.T) {
	r := newAuditRepo(t)
	wt := filepath.Join(r.root, claudeDir, "worktrees", branch5)
	r.git(r.root, "worktree", gitAdd, quiet, newBranchFlag, branch5, wt)
	r.git(r.root, gitPush, quiet, gitOrigin, branch5)
	r.session(sessionName, r.root)

	got, _, _ := r.verdicts()

	if got[branch5].Text == runningSession {
		t.Errorf("the nested worktree is live because of a session one level up")
	}
}

// Cause 3: a kenn-forge workspace is a worktree of another clone of the same origin; a session
// there holds the branch although this clone lists no worktree for it.
func TestSessionInAnotherCloneHoldsItsBranch(t *testing.T) {
	r := newAuditRepo(t)
	r.git(r.root, gitCheckout, quiet, newBranchFlag, branch236)
	r.commit(r.root, fileA, "a\n")
	r.git(r.root, gitPush, quiet, gitOrigin, branch236)
	r.git(r.root, gitCheckout, quiet, mainBranch)
	r.git(r.root, gitBranch, quiet, deleteFlag, branch236)
	other := filepath.Join(filepath.Dir(r.root), "forge-clone")
	r.git(filepath.Dir(r.root), "clone", quiet, r.origin, other)
	r.git(other, gitCheckout, quiet, branch236)
	r.session(sessionName, other)

	got, cleanup, _ := r.verdicts()

	requireBlocked(t, branch236, got, cleanup)
	if got[branch236].Text != runningSession {
		t.Errorf("verdict %q, want running session", got[branch236].Render())
	}
}

// A session of another project, or a dead one, holds nothing.
func TestSessionOfAnotherProjectOrADeadOneHoldsNothing(t *testing.T) {
	r := newAuditRepo(t)
	r.git(r.root, gitCheckout, quiet, newBranchFlag, branch7)
	r.commit(r.root, fileA, "a\n")
	r.git(r.root, gitPush, quiet, gitOrigin, branch7)
	r.git(r.root, gitCheckout, quiet, mainBranch)
	r.git(r.root, gitBranch, quiet, deleteFlag, branch7)
	stranger := filepath.Join(filepath.Dir(r.root), "stranger")
	strangerOrigin := filepath.Join(filepath.Dir(r.root), "stranger-origin.git")
	r.git(filepath.Dir(r.root), gitInit, quiet, "--bare", newBranchFlag, mainBranch, strangerOrigin)
	r.git(filepath.Dir(r.root), gitInit, quiet, newBranchFlag, branch7, stranger)
	r.git(stranger, "remote", gitAdd, gitOrigin, strangerOrigin)
	r.session(sessionName, stranger)

	got, _, _ := r.verdicts()
	if strings.Contains(got[branch7].Text, runningSession) {
		t.Errorf("a session of another project holds the branch: %q", got[branch7].Render())
	}
}

// AC 4: a session file that cannot be read says so, and no row is safe on its account.
func TestUnreadableSessionFileIsReportedAndBlocksSafeRows(t *testing.T) {
	r := newAuditRepo(t)
	r.git(r.root, gitCheckout, quiet, newBranchFlag, branch8)
	r.commit(r.root, fileA, "a\n")
	head := r.git(r.root, gitRevParse, "HEAD")
	r.git(r.root, gitPush, quiet, gitOrigin, branch8)
	r.git(r.root, gitCheckout, quiet, mainBranch)
	r.git(r.root, gitBranch, quiet, deleteFlag, branch8)
	r.pulls = []forge.PullHead{{Number: 9, State: stateMerged, MergedAt: mergedStamp, HeadRef: branch8, HeadSHA: head}}
	dir := filepath.Join(r.home, claudeDir, sessionsDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	r.write(dir, "broken.json", `{"pid": 1, "sessionId": `)

	got, cleanup, stderr := r.verdicts()

	requireBlocked(t, branch8, got, cleanup)
	if !strings.Contains(stderr, "a session file could not be read") {
		t.Errorf("stderr %q does not report the unreadable file", stderr)
	}
}

// A directory of sessions that cannot be read hides every session in it.
func TestUnreadableSessionsDirectoryIsNotOK(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads every directory")
	}
	dir := filepath.Join(t.TempDir(), sessionsDir)
	if err := os.Mkdir(dir, 0o000); err != nil {
		t.Fatal(err)
	}
	if _, ok := loadSessions(dir); ok {
		t.Error("ok = true for a directory that cannot be read")
	}
}

// A rename shows as a delete plus an add, so the removal of the old path counts as unique work.
func TestRenameOfAFileTheDefaultBranchKeepsIsNotSafe(t *testing.T) {
	r := newAuditRepo(t)
	r.git(r.root, gitCheckout, quiet, newBranchFlag, branchRenamer)
	r.git(r.root, "mv", readmeFile, "README2.md")
	r.git(r.root, gitCommit, quiet, "-m", "rename")
	r.git(r.root, gitPush, quiet, gitOrigin, branchRenamer)
	r.git(r.root, gitCheckout, quiet, mainBranch)
	r.write(r.root, "README2.md", "one\n")
	r.git(r.root, gitAdd, "README2.md")
	r.git(r.root, gitCommit, quiet, "-m", "same content under the new name")
	r.git(r.root, gitPush, quiet, gitOrigin, mainBranch)

	got, cleanup, _ := r.verdicts()

	requireBlocked(t, branchRenamer, got, cleanup)
}
