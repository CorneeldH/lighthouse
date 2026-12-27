package hooks

import (
	"bytes"
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/hook"
	"github.com/CorneeldH/lighthouse/internal/levels"
)

const weakeningFixtures = "testdata/test-weakening-check"

// weakRepo is a temporary git repository whose commits are built from the fixture trees under
// testdata/test-weakening-check: every file of a tree is written, a file `<name>.rm` removes
// `<name>`.
type weakRepo struct {
	t   *testing.T
	dir string
	n   int // tool_use_id counter
}

func newWeakRepo(t *testing.T) *weakRepo {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	t.Setenv("LIGHTHOUSE_CONTROLLER_RUN", "")
	r := &weakRepo{t: t, dir: realDir(t, t.TempDir())}
	r.git("init", "-q", "-b", "main")
	return r
}

func (r *weakRepo) git(args ...string) string {
	r.t.Helper()
	return gitOut(r.t, r.dir, args...)
}

func gitOut(t *testing.T, dir string, args ...string) string {
	t.Helper()
	full := append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.com",
		"-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null"}, args...)
	out, err := exec.Command("git", full...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// apply writes the fixture tree into the working copy of dir.
func applyTree(t *testing.T, dir, tree string) {
	t.Helper()
	src := filepath.Join(weakeningFixtures, tree)
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		if name, removed := strings.CutSuffix(rel, ".rm"); removed {
			return os.Remove(filepath.Join(dir, name))
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		writeFile(t, filepath.Join(dir, rel), string(data))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// commit applies the tree and commits it with subject; it returns the commit.
func (r *weakRepo) commit(tree, subject string) string {
	r.t.Helper()
	applyTree(r.t, r.dir, tree)
	r.git("add", "-A")
	r.git("commit", "-q", "-m", subject)
	return r.git("rev-parse", "HEAD")
}

// call runs the hook as the Bash call number id of the session.
func (r *weakRepo) call(stand, command, id string) hook.Result {
	r.t.Helper()
	return call(r.t, TestWeakeningCheck, stand, r.payload(command, id))
}

// payload is the hook payload of the Bash call number id of the session.
func (r *weakRepo) payload(command, id string) map[string]any {
	return map[string]any{
		"session_id": "s1", "tool_use_id": id, "cwd": r.dir,
		"tool_input": map[string]any{"command": command},
	}
}

func (r *weakRepo) nextID() string {
	r.n++
	return "toolu_" + string(rune('a'+r.n))
}

// seeded is a repository with the base tree committed.
func seeded(t *testing.T) *weakRepo {
	t.Helper()
	r := newWeakRepo(t)
	r.commit("base", "feat: base")
	return r
}

func short(sha string) string { return sha[:7] }

func wantLines(t *testing.T, res hook.Result, want ...string) {
	t.Helper()
	if res.Code != 0 {
		t.Fatalf("code %d, stderr %q", res.Code, res.Stderr)
	}
	if strings.Join(res.LogLines, "\n") != strings.Join(want, "\n") {
		t.Fatalf("log lines:\n%q\nwant:\n%q", res.LogLines, want)
	}
}

func TestPostCountsOwnCommit(t *testing.T) {
	r := seeded(t)
	id := r.nextID()
	r.call("pre", "git commit -m x", id)
	sha := r.commit("skip", "test: skip")
	wantLines(t, r.call("post", "git commit -m x", id), "added-skip: "+short(sha)+" calc_test.go (1×)")
}

func TestPostTwoCommitsInOneCallBothCount(t *testing.T) {
	r := seeded(t)
	id := r.nextID()
	r.call("pre", "git commit -m a && git commit -m b", id)
	first := r.commit("skip", "test: skip")
	second := r.commit("delete", "test: drop")
	res := r.call("post", "git commit -m a && git commit -m b", id)
	wantLines(t, res,
		"deleted-test: "+short(second)+" calc_test.go (2×) TestAdd, TestSub",
		"added-skip: "+short(first)+" calc_test.go (1×)")
}

// A whole-file deletion goes through the real git diff-tree, with its `deleted file mode` and
// `+++ /dev/null` lines.
func TestDeletedTestFileIsFoundThroughRealDiffTree(t *testing.T) {
	r := seeded(t)
	id := r.nextID()
	r.call("pre", "git commit -m x", id)
	sha := r.commit("delete", "test: drop")
	wantLines(t, r.call("post", "git commit -m x", id), "deleted-test: "+short(sha)+" calc_test.go (2×) TestAdd, TestSub")
}

func TestPostFailedCommitCountsNothing(t *testing.T) {
	r := seeded(t)
	id := r.nextID()
	r.call("pre", "git commit -m x", id)
	applyTree(t, r.dir, "skip") // written and staged, never committed
	r.git("add", "-A")
	wantLines(t, r.call("post", "git commit -m x", id))
}

func TestPostFetchMergeFFThenCommitCountsOnlyOwnCommit(t *testing.T) {
	remote := filepath.Join(t.TempDir(), "origin.git")
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	gitOut(t, t.TempDir(), "init", "-q", "--bare", "-b", "main", remote)
	r := newWeakRepo(t)
	r.git("remote", "add", "origin", remote)
	r.commit("base", "feat: base")
	r.git("push", "-q", "origin", "main")

	other := realDir(t, t.TempDir())
	gitOut(t, other, "clone", "-q", remote, other+"/w")
	applyTree(t, other+"/w", "remoteskip")
	gitOut(t, other+"/w", "commit", "-q", "-am", "test: skip elsewhere")
	gitOut(t, other+"/w", "push", "-q", "origin", "main")

	command := "git fetch && git merge --ff-only origin/main && git commit -m own"
	id := r.nextID()
	r.call("pre", command, id)
	r.git("fetch", "-q")
	r.git("merge", "-q", "--ff-only", "origin/main")
	r.commit("plain", "docs: own")
	wantLines(t, r.call("post", command, id))
}

func TestPostCommitThenPushCountsCommit(t *testing.T) {
	remote := filepath.Join(t.TempDir(), "origin.git")
	gitOut(t, t.TempDir(), "init", "-q", "--bare", "-b", "main", remote)
	r := seeded(t)
	r.git("remote", "add", "origin", remote)
	command := "git commit -m x && git push origin main"
	id := r.nextID()
	r.call("pre", command, id)
	sha := r.commit("skip", "test: skip")
	r.git("push", "-q", "origin", "main")
	wantLines(t, r.call("post", command, id), "added-skip: "+short(sha)+" calc_test.go (1×)")
}

func TestPostWithoutRecordLogsNothing(t *testing.T) {
	r := seeded(t)
	r.commit("skip", "test: skip")
	wantLines(t, r.call("post", "git commit -m x", r.nextID()))
}

func TestPreWithoutCommitWritesNoRecord(t *testing.T) {
	r := seeded(t)
	id := r.nextID()
	r.call("pre", "git status", id)
	r.commit("skip", "test: skip")
	wantLines(t, r.call("post", "git status", id))
}

func TestPostReflogGapIsCouldNotCheck(t *testing.T) {
	r := seeded(t)
	id := r.nextID()
	r.call("pre", "git commit -m x", id)
	r.git("reflog", "expire", "--expire=now", "--all")
	r.commit("skip", "test: skip")
	res := r.call("post", "git commit -m x", id)
	if res.Code != 0 || len(res.LogLines) != 1 ||
		!strings.HasPrefix(res.LogLines[0], "test-weakening-check: COULD NOT CHECK — reflog gap:") {
		t.Fatalf("got %d %q", res.Code, res.LogLines)
	}
	if msg, _ := res.Output["systemMessage"].(string); msg != res.LogLines[0] {
		t.Fatalf("systemMessage %q", msg)
	}
}

func TestMergeCommitCountsNothing(t *testing.T) {
	r := seeded(t)
	r.git("checkout", "-q", "-b", "feature")
	r.commit("skip", "test: skip")
	r.git("checkout", "-q", "main")
	r.commit("plain", "docs: plain")
	id := r.nextID()
	r.call("pre", "git merge --no-ff feature", id)
	r.git("merge", "-q", "--no-ff", "-m", "merge feature", "feature")
	wantLines(t, r.call("post", "git merge --no-ff feature", id))
}

// A fast-forward merge followed by a commit that failed: HEAD moved, nothing was committed.
func TestPostMergeThenFailedCommitLogsNothing(t *testing.T) {
	r := seeded(t)
	r.git("checkout", "-q", "-b", "feature")
	r.commit("skip", "test: skip")
	r.git("checkout", "-q", "main")
	command := "git merge --ff-only feature && git commit -m x"
	id := r.nextID()
	r.call("pre", command, id)
	r.git("merge", "-q", "--ff-only", "feature")
	wantLines(t, r.call("post", command, id))
}

func TestFirstCommitOfRepoIsRead(t *testing.T) {
	r := newWeakRepo(t)
	id := r.nextID()
	r.call("pre", "git commit -m first", id)
	sha := r.commit("skip", "test: first")
	wantLines(t, r.call("post", "git commit -m first", id), "added-skip: "+short(sha)+" calc_test.go (1×)")
}

func TestAmendCountsSameContentAgain(t *testing.T) {
	r := seeded(t)
	id := r.nextID()
	r.call("pre", "git commit -m x", id)
	first := r.commit("skip", "test: skip")
	wantLines(t, r.call("post", "git commit -m x", id), "added-skip: "+short(first)+" calc_test.go (1×)")

	id = r.nextID()
	r.call("pre", "git commit --amend --no-edit", id)
	r.git("commit", "-q", "--amend", "--no-edit", "--date=2001-01-01T00:00:00")
	amended := r.git("rev-parse", "HEAD")
	if amended == first {
		t.Fatal("amend did not change the commit")
	}
	wantLines(t, r.call("post", "git commit --amend --no-edit", id), "added-skip: "+short(amended)+" calc_test.go (1×)")
}

func TestOnStandGivesSystemMessageNoBlock(t *testing.T) {
	r := seeded(t)
	id := r.nextID()
	r.call("pre", "git commit -m x", id)
	r.commit("skip", "test: skip")
	r.commit("delete", "test: drop")
	r.commit("plain", "fix: plain")
	res := r.call("post", "git commit -m x", id)
	if res.Code != 0 || res.Stderr != "" {
		t.Fatalf("blocked: %d %q", res.Code, res.Stderr)
	}
	want := "added-skip: 1 in 1 files\ndeleted-test: 2 in 1 files\nfix-without-test: 1"
	got, _ := res.Output["systemMessage"].(string)
	if lines := strings.Split(got, "\n"); len(lines) != 3 {
		t.Fatalf("systemMessage %q", got)
	}
	// One line per case, whatever the order of the commits.
	for _, line := range strings.Split(want, "\n") {
		if !strings.Contains("\n"+got+"\n", "\n"+line+"\n") {
			t.Errorf("systemMessage %q lacks %q", got, line)
		}
	}
}

const (
	commitCommand = "git commit -m x"
	skipTree      = "skip"
	skipSubject   = "test: skip"
	messageKey    = "systemMessage"
	skipCase      = "added-skip: "
	preMode       = "pre"
	postMode      = "post"
)

// runThroughHook runs the registered hook as the Bash call id of the session, at the given
// component stand, and returns the exit code, stdout and stderr.
func (r *weakRepo) runThroughHook(stand levels.Stand, mode, command, id string) (int, string, string) {
	r.t.Helper()
	const name = "test-weakening-check"
	env := hook.Env{Root: r.dir, Level: levels.Installed{Components: map[string]levels.Stand{name: stand}}}
	raw, err := json.Marshal(r.payload(command, id))
	if err != nil {
		r.t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	code := hook.Run(context.Background(), name, mode, bytes.NewReader(raw), &out, &errOut, env)
	return code, out.String(), errOut.String()
}

// red if hook.Run on stand on blocks, drops the systemMessage line, or does not find the hook by
// its registered name.
func TestOnStandThroughHookRunPrintsSystemMessageExitZero(t *testing.T) {
	r := seeded(t)
	id := r.nextID()
	if code, out, errOut := r.runThroughHook(levels.StandOn, preMode, commitCommand, id); code != 0 || errOut != "" {
		t.Fatalf("pre: code %d, out %q, err %q", code, out, errOut)
	}
	r.commit(skipTree, skipSubject)
	code, out, errOut := r.runThroughHook(levels.StandOn, postMode, commitCommand, id)
	if code != 0 || errOut != "" {
		t.Fatalf("post: code %d, err %q, want exit 0 and no stderr", code, errOut)
	}
	var printed map[string]any
	if err := json.Unmarshal([]byte(out), &printed); err != nil {
		t.Fatalf("stdout %q is not one JSON object: %v", out, err)
	}
	if msg, _ := printed[messageKey].(string); !strings.Contains(msg, skipCase) {
		t.Fatalf("systemMessage %q, want an added-skip line", msg)
	}
}

func TestSilentPostHasNoOutput(t *testing.T) {
	r := seeded(t)
	id := r.nextID()
	r.call("pre", "git commit -m x", id)
	r.commit("plain", "docs: plain")
	res := r.call("post", "git commit -m x", id)
	if res.Output != nil || res.Stderr != "" || res.Code != 0 {
		t.Fatalf("got %+v", res)
	}
}

// Analyse gives up on a config it cannot read; the hook says so once and never reports a
// silent zero.
func TestUnreadableConfigIsOneCouldNotCheckLine(t *testing.T) {
	r := seeded(t)
	id := r.nextID()
	r.call("pre", "git commit -m x", id)
	r.commit("badbaseline", "chore: baseline")
	res := r.call("post", "git commit -m x", id)
	if res.Code != 0 || len(res.LogLines) != 1 ||
		!strings.HasPrefix(res.LogLines[0], "test-weakening-check: COULD NOT CHECK — ") ||
		strings.Contains(res.LogLines[0], "\n") {
		t.Fatalf("got %d %q", res.Code, res.LogLines)
	}
}

func TestUnknownModeIsCouldNotCheck(t *testing.T) {
	const want = weakeningName + ": COULD NOT CHECK — unknown mode, expected pre or post"
	for _, stand := range []string{"", "bogus"} {
		res := call(t, TestWeakeningCheck, stand, map[string]any{"tool_input": map[string]any{"command": "git commit -m x"}})
		// Exit 0: the hook runs on PreToolUse Bash too and never blocks, on any stand.
		if res.Code != 0 || res.Stderr != "" || len(res.LogLines) != 1 || res.LogLines[0] != want {
			t.Fatalf("got %d %q %q", res.Code, res.Stderr, res.LogLines)
		}
		if msg, _ := res.Output[messageKey].(string); msg != want {
			t.Fatalf("systemMessage %q, want %q", msg, want)
		}
	}
}

func TestWeakeningDeadlineIsBelowTheTimeout(t *testing.T) {
	// The timeouts of pack/core/hooks/hooks.json: pre 15 s, post 30 s.
	if weakeningPreDeadline > 15*time.Second-5*time.Second || weakeningPostDeadline > 30*time.Second-5*time.Second {
		t.Errorf("deadlines %v and %v are not well below the hook timeouts", weakeningPreDeadline, weakeningPostDeadline)
	}
}

func TestPreWritesRecordInOwnSubdirectory(t *testing.T) {
	r := seeded(t)
	id := r.nextID()
	r.call("pre", "git -C \""+r.dir+"\" commit -m x", id)
	// ReadDir, not Glob: a TMPDIR with a backslash is an escape to Glob (the hostile TMPDIR of CI).
	recordDir := filepath.Join(os.Getenv("XDG_RUNTIME_DIR"), "lighthouse-commit-test-gate", "s1", "test-weakening-check")
	entries, _ := os.ReadDir(recordDir)
	if len(entries) != 1 || !strings.HasSuffix(entries[0].Name(), ".json") {
		t.Fatalf("records: %v", entries)
	}
	var rec map[string]string
	data, _ := os.ReadFile(filepath.Join(recordDir, entries[0].Name()))
	if err := json.Unmarshal(data, &rec); err != nil || rec[r.dir] != r.git("rev-parse", "HEAD") {
		t.Fatalf("record %s (%v)", data, err)
	}
}
