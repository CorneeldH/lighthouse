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
	r.git(dir, "add", name)
	r.git(dir, "commit", "-q", "-m", "change "+name)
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
	r.git(r.origin, "init", "-q", "--bare", "-b", "main")
	r.git(r.root, "init", "-q", "-b", "main")
	r.git(r.root, "remote", "add", "origin", r.origin)
	r.commit(r.root, "README.md", "one\n")
	r.git(r.root, "push", "-q", "origin", "main")
	t.Chdir(r.root) // Collect lists the worktrees of the working directory
	return r
}

// session writes a running session of cwd to the sessions directory of the home.
func (r *auditRepo) session(name, cwd string) {
	r.t.Helper()
	dir := filepath.Join(r.home, ".claude", "sessions")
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
	r.git(r.root, "checkout", "-q", "-b", "issue-414-x")
	r.commit(r.root, "a.txt", "a\n")
	head := r.git(r.root, "rev-parse", "HEAD")
	r.git(r.root, "push", "-q", "origin", "issue-414-x")
	r.commit(r.root, "b.txt", "after the merge\n")
	r.git(r.root, "push", "-q", "origin", "issue-414-x")
	r.git(r.root, "checkout", "-q", "main")
	r.git(r.root, "branch", "-q", "-D", "issue-414-x")
	r.pulls = []forge.PullHead{{Number: 417, State: "MERGED", MergedAt: "2026-12-01T10:00:00Z", HeadRef: "issue-414-x", HeadSHA: head}}

	got, cleanup, _ := r.verdicts()

	requireBlocked(t, "issue-414-x", got, cleanup)
	if want := "1 commits after the merge — review"; got["issue-414-x"].Text != want {
		t.Errorf("text = %q, want %q", got["issue-414-x"].Text, want)
	}
}

// The control of cause 1: a branch still on the head of its merged PR stays safe.
func TestMergedPRWhoseHeadIsTheTipStaysSafe(t *testing.T) {
	r := newAuditRepo(t)
	r.git(r.root, "checkout", "-q", "-b", "issue-415-x")
	r.commit(r.root, "a.txt", "a\n")
	head := r.git(r.root, "rev-parse", "HEAD")
	r.git(r.root, "push", "-q", "origin", "issue-415-x")
	r.git(r.root, "checkout", "-q", "main")
	r.git(r.root, "branch", "-q", "-D", "issue-415-x")
	r.pulls = []forge.PullHead{{Number: 418, State: "MERGED", MergedAt: "2026-12-01T10:00:00Z", HeadRef: "issue-415-x", HeadSHA: head}}

	got, cleanup, _ := r.verdicts()

	if !got["issue-415-x"].Safe() || !strings.Contains(cleanup, "git push origin --delete issue-415-x") {
		t.Errorf("verdict %q, cleanup:\n%s", got["issue-415-x"].Render(), cleanup)
	}
}

// A forge that names no head cannot prove the merged PR holds the branch: unknown, never clean.
func TestMergedPRWithoutHeadSHAIsNotSafe(t *testing.T) {
	r := newAuditRepo(t)
	r.git(r.root, "checkout", "-q", "-b", "issue-416-x")
	r.commit(r.root, "a.txt", "a\n")
	r.git(r.root, "push", "-q", "origin", "issue-416-x")
	r.git(r.root, "checkout", "-q", "main")
	r.git(r.root, "branch", "-q", "-D", "issue-416-x")
	r.pulls = []forge.PullHead{{Number: 419, State: "MERGED", MergedAt: "2026-12-01T10:00:00Z", HeadRef: "issue-416-x"}}

	got, cleanup, _ := r.verdicts()

	requireBlocked(t, "issue-416-x", got, cleanup)
}

// Cause 2: a branch without PR that only edits files the default branch has is unique work.
func TestBranchThatOnlyEditsExistingFilesIsNotSafe(t *testing.T) {
	r := newAuditRepo(t)
	r.git(r.root, "checkout", "-q", "-b", "repro-only-edits")
	r.commit(r.root, "README.md", "edited on the branch\n")
	r.git(r.root, "push", "-q", "origin", "repro-only-edits")
	r.git(r.root, "checkout", "-q", "main")

	got, cleanup, _ := r.verdicts()

	requireBlocked(t, "repro-only-edits", got, cleanup)
	if want := "unique work — review (1 files)"; got["repro-only-edits"].Text != want {
		t.Errorf("text = %q, want %q", got["repro-only-edits"].Text, want)
	}
}

// The control of cause 2: content that the default branch already holds is no unique work.
func TestBranchWhoseEditIsAlreadyInTheDefaultBranchIsSafe(t *testing.T) {
	r := newAuditRepo(t)
	r.git(r.root, "checkout", "-q", "-b", "same-edit")
	r.commit(r.root, "README.md", "edited\n")
	r.git(r.root, "push", "-q", "origin", "same-edit")
	r.git(r.root, "checkout", "-q", "main")
	r.write(r.root, "README.md", "edited\n") // the same content reached main another way
	r.git(r.root, "commit", "-q", "-am", "the same edit, elsewhere")
	r.git(r.root, "push", "-q", "origin", "main")

	got, _, _ := r.verdicts()

	if !got["same-edit"].Safe() {
		t.Errorf("verdict %q, want safe", got["same-edit"].Render())
	}
}

// Cause 5: the branch of an issue that has just started has no own commits yet.
func TestBranchWithoutOwnCommitsIsNotInTheRemovalBlock(t *testing.T) {
	r := newAuditRepo(t)
	r.git(r.root, "branch", "issue-369-just-started")
	r.git(r.root, "push", "-q", "origin", "issue-369-just-started")

	got, cleanup, _ := r.verdicts()

	requireBlocked(t, "issue-369-just-started", got, cleanup)
}

// Cause 4: a session in a subdirectory of a worktree is a session of that worktree.
func TestSessionInASubdirectoryMakesTheWorktreeLive(t *testing.T) {
	r := newAuditRepo(t)
	wt := filepath.Join(r.root, ".claude", "worktrees", "issue-383-x")
	r.git(r.root, "worktree", "add", "-q", "-b", "issue-383-x", wt)
	sub := filepath.Join(wt, "internal", "pkg")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	r.session("s1", sub)

	got, cleanup, _ := r.verdicts()

	requireBlocked(t, "issue-383-x", got, cleanup)
	if got["issue-383-x"].Text != "running session" {
		t.Errorf("verdict %q, want running session", got["issue-383-x"].Render())
	}
}

// A session in the main checkout is no session of a worktree below it.
func TestSessionInTheMainCheckoutDoesNotMakeANestedWorktreeLive(t *testing.T) {
	r := newAuditRepo(t)
	wt := filepath.Join(r.root, ".claude", "worktrees", "issue-5-x")
	r.git(r.root, "worktree", "add", "-q", "-b", "issue-5-x", wt)
	r.git(r.root, "push", "-q", "origin", "issue-5-x")
	r.session("s1", r.root)

	got, _, _ := r.verdicts()

	if got["issue-5-x"].Text == "running session" {
		t.Errorf("the nested worktree is live because of a session one level up")
	}
}

// Cause 3: a kenn-forge workspace is a worktree of another clone of the same origin; a session
// there holds the branch although this clone lists no worktree for it.
func TestSessionInAnotherCloneHoldsItsBranch(t *testing.T) {
	r := newAuditRepo(t)
	r.git(r.root, "checkout", "-q", "-b", "issue-236-x")
	r.commit(r.root, "a.txt", "a\n")
	r.git(r.root, "push", "-q", "origin", "issue-236-x")
	r.git(r.root, "checkout", "-q", "main")
	r.git(r.root, "branch", "-q", "-D", "issue-236-x")
	other := filepath.Join(filepath.Dir(r.root), "forge-clone")
	r.git(filepath.Dir(r.root), "clone", "-q", r.origin, other)
	r.git(other, "checkout", "-q", "issue-236-x")
	r.session("s1", other)

	got, cleanup, _ := r.verdicts()

	requireBlocked(t, "issue-236-x", got, cleanup)
	if got["issue-236-x"].Text != "running session" {
		t.Errorf("verdict %q, want running session", got["issue-236-x"].Render())
	}
}

// A session of another project, or a dead one, holds nothing.
func TestSessionOfAnotherProjectOrADeadOneHoldsNothing(t *testing.T) {
	r := newAuditRepo(t)
	r.git(r.root, "checkout", "-q", "-b", "issue-7-x")
	r.commit(r.root, "a.txt", "a\n")
	r.git(r.root, "push", "-q", "origin", "issue-7-x")
	r.git(r.root, "checkout", "-q", "main")
	r.git(r.root, "branch", "-q", "-D", "issue-7-x")
	stranger := filepath.Join(filepath.Dir(r.root), "stranger")
	strangerOrigin := filepath.Join(filepath.Dir(r.root), "stranger-origin.git")
	r.git(filepath.Dir(r.root), "init", "-q", "--bare", "-b", "main", strangerOrigin)
	r.git(filepath.Dir(r.root), "init", "-q", "-b", "issue-7-x", stranger)
	r.git(stranger, "remote", "add", "origin", strangerOrigin)
	r.session("s1", stranger)

	got, _, _ := r.verdicts()
	if strings.Contains(got["issue-7-x"].Text, "running session") {
		t.Errorf("a session of another project holds the branch: %q", got["issue-7-x"].Render())
	}
}

// AC 4: a session file that cannot be read says so, and no row is safe on its account.
func TestUnreadableSessionFileIsReportedAndBlocksSafeRows(t *testing.T) {
	r := newAuditRepo(t)
	r.git(r.root, "checkout", "-q", "-b", "issue-8-x")
	r.commit(r.root, "a.txt", "a\n")
	head := r.git(r.root, "rev-parse", "HEAD")
	r.git(r.root, "push", "-q", "origin", "issue-8-x")
	r.git(r.root, "checkout", "-q", "main")
	r.git(r.root, "branch", "-q", "-D", "issue-8-x")
	r.pulls = []forge.PullHead{{Number: 9, State: "MERGED", MergedAt: "2026-12-01T10:00:00Z", HeadRef: "issue-8-x", HeadSHA: head}}
	dir := filepath.Join(r.home, ".claude", "sessions")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	r.write(dir, "broken.json", `{"pid": 1, "sessionId": `)

	got, cleanup, stderr := r.verdicts()

	requireBlocked(t, "issue-8-x", got, cleanup)
	if !strings.Contains(stderr, "a session file could not be read") {
		t.Errorf("stderr %q does not report the unreadable file", stderr)
	}
}

// A directory of sessions that cannot be read hides every session in it.
func TestUnreadableSessionsDirectoryIsNotOK(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads every directory")
	}
	dir := filepath.Join(t.TempDir(), "sessions")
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
	r.git(r.root, "checkout", "-q", "-b", "renamer")
	r.git(r.root, "mv", "README.md", "README2.md")
	r.git(r.root, "commit", "-q", "-m", "rename")
	r.git(r.root, "push", "-q", "origin", "renamer")
	r.git(r.root, "checkout", "-q", "main")
	r.write(r.root, "README2.md", "one\n")
	r.git(r.root, "add", "README2.md")
	r.git(r.root, "commit", "-q", "-m", "same content under the new name")
	r.git(r.root, "push", "-q", "origin", "main")

	got, cleanup, _ := r.verdicts()

	requireBlocked(t, "renamer", got, cleanup)
}
