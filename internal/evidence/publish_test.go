//go:build !windows

package evidence

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/prbody"
)

// Classification: behaviour of `evidence publish`. These tests fail when publish prints a link
// for a screenshot its own run did not write, publishes after a refused or failing command,
// force-pushes or builds on a local branch, touches the work tree or current branch, retries
// without a moved origin tip, or prints a link that Task 4's provenance check refuses.

const (
	publishTOML = "[project]\nlanguage = \"en\"\n[evidence]\nui_command = \"sh\"\nui_test_dir = \"e2e/\"\n"
	publishCell = "`sh e2e/make.sh`"
	shotBytes   = "\x89PNG fake"
)

var publishRepo = prbody.Repo{Kind: "github", Slug: "Acme/widgets"}

// pubFixture is a bare origin with a main branch and a work clone on main whose e2e/make.sh is
// the "UI test"; shots/ is ignored, so the PNG it writes leaves `git status` clean.
type pubFixture struct {
	origin, work string
	head         string
}

func newPubFixture(t *testing.T, script string) pubFixture {
	t.Helper()
	withConfig(t, publishTOML)
	isolateGit(t)
	base := t.TempDir()
	f := pubFixture{origin: filepath.Join(base, "origin.git"), work: filepath.Join(base, "work")}
	git(t, base, "init", "-q", "--bare", f.origin)
	git(t, base, "init", "-q", "-b", "main", f.work)
	git(t, f.work, "remote", "add", "origin", f.origin)
	writeFile(t, filepath.Join(f.work, ".gitignore"), "shots/\n", 0o644)
	f.writeScript(t, "make.sh", script)
	git(t, f.work, "add", ".")
	git(t, f.work, "commit", "-q", "-m", "init")
	git(t, f.work, "push", "-q", "origin", "main")
	f.head = git(t, f.work, "rev-parse", "HEAD")
	return f
}

func (f pubFixture) writeScript(t *testing.T, name, script string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(f.work, "e2e"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(f.work, "e2e", name), script, 0o644)
}

// shotScript writes each named PNG under shots/ with the same bytes and exits code.
func shotScript(code int, names ...string) string {
	s := "mkdir -p shots\n"
	for _, n := range names {
		s += "printf '" + shotBytes + "' > 'shots/" + n + "'\n"
	}
	return s + "exit " + string(rune('0'+code)) + "\n"
}

func (f pubFixture) publish(t *testing.T, png, cell string) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	rc := Publish(png, 621, cell, f.work, &out, &errOut)
	return rc, out.String(), errOut.String()
}

// originTip is the sha of lighthouse-evidence on origin, or "" when origin has no such branch.
func (f pubFixture) originTip(t *testing.T) string {
	t.Helper()
	out, err := exec.Command("git", "--git-dir", f.origin, "rev-parse", "--verify", "-q", "refs/heads/lighthouse-evidence").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func (f pubFixture) wantNothingPublished(t *testing.T, rc int, out, errOut string) {
	t.Helper()
	if rc != 1 || out != "" || errOut == "" {
		t.Errorf("rc %d out %q err %q, want 1, no stdout, a reason on stderr", rc, out, errOut)
	}
	if tip := f.originTip(t); tip != "" {
		t.Errorf("origin has lighthouse-evidence at %s, want nothing published", tip)
	}
}

// wantPublished checks the link of a successful publish against ParseImageLink and the
// provenance check of `evidence run`, and the commit on origin; it returns sha and path.
func (f pubFixture) wantPublished(t *testing.T, rc int, out, errOut, cell, name string) (string, string) {
	t.Helper()
	if rc != 0 || errOut != "" || strings.Count(out, "\n") != 1 || !strings.HasSuffix(out, "\n") {
		t.Fatalf("rc %d out %q err %q, want 0 and one line", rc, out, errOut)
	}
	sha, path, reason := prbody.ParseImageLink(strings.TrimSuffix(out, "\n"), publishRepo, 621)
	if reason != "" {
		t.Fatalf("ParseImageLink(%q): %s", out, reason)
	}
	want := regexp.MustCompile(`^621/\d{8}T\d{6}Z-[0-9a-f]{6}-` + regexp.QuoteMeta(name) + `$`)
	if !want.MatchString(path) {
		t.Errorf("path %q, want 621/<id>-%s", path, name)
	}
	if got := git(t, f.origin, "cat-file", "blob", sha+":"+path); got != shotBytes {
		t.Errorf("blob at %s = %q, want the PNG", path, got)
	}
	msg := git(t, f.origin, "show", "-s", "--format=%B", sha)
	if lines := strings.Split(msg, "\n"); lines[len(lines)-1] != trailerKey+" "+cell {
		t.Errorf("last line of the message %q, want the trailer of %s", msg, cell)
	}
	if outcome, reason := (&provenance{cwd: f.work}).check(sha, path, cell); outcome != "" {
		t.Errorf("provenance of the published link: %s %s", outcome, reason)
	}
	f.wantWorkUntouched(t)
	return sha, path
}

func (f pubFixture) wantWorkUntouched(t *testing.T) {
	t.Helper()
	if head := git(t, f.work, "rev-parse", "HEAD"); head != f.head {
		t.Errorf("HEAD moved to %s", head)
	}
	if branch := git(t, f.work, "symbolic-ref", "--short", "HEAD"); branch != "main" {
		t.Errorf("current branch %s, want main", branch)
	}
	if status := git(t, f.work, "status", "--porcelain"); status != "" {
		t.Errorf("work tree changed:\n%s", status)
	}
}

func parents(t *testing.T, dir, sha string) []string {
	t.Helper()
	return strings.Fields(git(t, dir, "rev-list", "--parents", "-n", "1", sha))[1:]
}

func TestPublishHappyPath(t *testing.T) {
	f := newPubFixture(t, shotScript(0, "scherm.png"))
	rc, out, errOut := f.publish(t, "shots/scherm.png", publishCell)
	sha, _ := f.wantPublished(t, rc, out, errOut, publishCell, "scherm.png")
	if tip := f.originTip(t); tip != sha {
		t.Errorf("origin tip %s, want the published commit %s", tip, sha)
	}
	if p := parents(t, f.origin, sha); len(p) != 0 {
		t.Errorf("parents %v, want a root commit on a missing branch", p)
	}
	if out, err := exec.Command("git", "-C", f.work, "rev-parse", "--verify", "-q", "refs/heads/lighthouse-evidence").Output(); err == nil {
		t.Errorf("publish created a local branch: %s", out)
	}
}

func TestPublishRefusesNoPNG(t *testing.T) {
	f := newPubFixture(t, shotScript(0))
	rc, out, errOut := f.publish(t, "shots/scherm.png", publishCell)
	f.wantNothingPublished(t, rc, out, errOut)
}

func TestPublishRefusesSecondPNG(t *testing.T) {
	f := newPubFixture(t, shotScript(0, "scherm.png", "ander.png"))
	rc, out, errOut := f.publish(t, "shots/scherm.png", publishCell)
	f.wantNothingPublished(t, rc, out, errOut)
	if !strings.Contains(errOut, "more than one PNG") {
		t.Errorf("stderr %q, want the reason more than one PNG", errOut)
	}
}

// A fresh sibling with an upper-case extension is a second screenshot as well.
func TestPublishRefusesSecondPNGUpperCase(t *testing.T) {
	f := newPubFixture(t, shotScript(0, "scherm.png", "ander.PNG"))
	rc, out, errOut := f.publish(t, "shots/scherm.png", publishCell)
	f.wantNothingPublished(t, rc, out, errOut)
	if !strings.Contains(errOut, "more than one PNG") {
		t.Errorf("stderr %q, want the reason more than one PNG", errOut)
	}
}

// An old PNG next to the fresh one is not a second screenshot of this run.
func TestPublishAllowsOldPNGNextToIt(t *testing.T) {
	f := newPubFixture(t, shotScript(0, "scherm.png"))
	old := filepath.Join(f.work, "shots", "oud.png")
	if err := os.MkdirAll(filepath.Dir(old), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, old, "old", 0o644)
	hourAgo := time.Now().Add(-time.Hour)
	if err := os.Chtimes(old, hourAgo, hourAgo); err != nil {
		t.Fatal(err)
	}
	rc, out, errOut := f.publish(t, "shots/scherm.png", publishCell)
	f.wantPublished(t, rc, out, errOut, publishCell, "scherm.png")
}

func TestPublishRefusesStalePNG(t *testing.T) {
	f := newPubFixture(t, shotScript(0))
	png := filepath.Join(f.work, "shots", "scherm.png")
	if err := os.MkdirAll(filepath.Dir(png), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, png, shotBytes, 0o644)
	hourAgo := time.Now().Add(-time.Hour)
	if err := os.Chtimes(png, hourAgo, hourAgo); err != nil {
		t.Fatal(err)
	}
	rc, out, errOut := f.publish(t, "shots/scherm.png", publishCell)
	f.wantNothingPublished(t, rc, out, errOut)
	if !strings.Contains(errOut, "not written during this run") {
		t.Errorf("stderr %q, want the stale reason", errOut)
	}
}

func TestPublishRefusesFailingCommand(t *testing.T) {
	f := newPubFixture(t, shotScript(1, "scherm.png"))
	rc, out, errOut := f.publish(t, "shots/scherm.png", publishCell)
	f.wantNothingPublished(t, rc, out, errOut)
}

func TestPublishRefusesCommandOutsideUIForm(t *testing.T) {
	f := newPubFixture(t, "touch ran\n"+shotScript(0, "scherm.png"))
	for _, cell := range []string{"`grep -n x README.md`", "`sh e2e/make.sh --flag`", "`sh`"} {
		rc, out, errOut := f.publish(t, "shots/scherm.png", cell)
		f.wantNothingPublished(t, rc, out, errOut)
		if exists(filepath.Join(f.work, "ran")) {
			t.Fatalf("%s: the command ran", cell)
		}
	}
}

func TestPublishRefusesWithoutUICommand(t *testing.T) {
	f := newPubFixture(t, "touch ran\n"+shotScript(0, "scherm.png"))
	withConfig(t, "[project]\nlanguage = \"en\"\n")
	rc, out, errOut := f.publish(t, "shots/scherm.png", publishCell)
	f.wantNothingPublished(t, rc, out, errOut)
	if exists(filepath.Join(f.work, "ran")) {
		t.Error("the command ran")
	}
}

func TestPublishCouldNotCheckConfig(t *testing.T) {
	f := newPubFixture(t, shotScript(0, "scherm.png"))
	withConfig(t, "[evidence]\nui_command = \"sh\"\n")
	rc, out, errOut := f.publish(t, "shots/scherm.png", publishCell)
	if rc != 3 || out != "" || !strings.HasPrefix(errOut, "COULD NOT CHECK: ") {
		t.Errorf("rc %d out %q err %q, want 3 and COULD NOT CHECK", rc, out, errOut)
	}
}

func TestPublishTwiceSameBytesAddsNewPath(t *testing.T) {
	f := newPubFixture(t, shotScript(0, "scherm.png"))
	rc, out, errOut := f.publish(t, "shots/scherm.png", publishCell)
	first, firstPath := f.wantPublished(t, rc, out, errOut, publishCell, "scherm.png")
	// A local branch with other content must not become the parent.
	git(t, f.work, "branch", "lighthouse-evidence", f.head)
	rc, out, errOut = f.publish(t, "shots/scherm.png", publishCell)
	second, secondPath := f.wantPublished(t, rc, out, errOut, publishCell, "scherm.png")
	if firstPath == secondPath {
		t.Errorf("both publications use %s", firstPath)
	}
	if p := parents(t, f.origin, second); len(p) != 1 || p[0] != first {
		t.Errorf("parents of the second commit %v, want [%s]", p, first)
	}
}

func TestPublishIgnoresLocalOnlyBranch(t *testing.T) {
	f := newPubFixture(t, shotScript(0, "scherm.png"))
	git(t, f.work, "branch", "lighthouse-evidence", f.head)
	// A stale remote-tracking ref of a former fetch must not count either.
	git(t, f.work, "update-ref", evidenceRemoteRef, f.head)
	rc, out, errOut := f.publish(t, "shots/scherm.png", publishCell)
	sha, _ := f.wantPublished(t, rc, out, errOut, publishCell, "scherm.png")
	if p := parents(t, f.origin, sha); len(p) != 0 {
		t.Errorf("parents %v, want a root commit: the branch is missing on origin", p)
	}
	if got := git(t, f.work, "rev-parse", "refs/heads/lighthouse-evidence"); got != f.head {
		t.Errorf("local branch moved to %s", got)
	}
}

func TestPublishFilenameWithSpacesAndUnicode(t *testing.T) {
	f := newPubFixture(t, shotScript(0, "scherm één (1).png"))
	rc, out, errOut := f.publish(t, "shots/scherm één (1).png", publishCell)
	f.wantPublished(t, rc, out, errOut, publishCell, "scherm één (1).png")
	if !strings.Contains(out, "-scherm%20%C3%A9%C3%A9n%20%281%29.png?raw=true") {
		t.Errorf("link %q, want the file name percent-encoded", out)
	}
	if _, _, _, ok := prbody.SplitImage("`1 passed` · ![AC 2](" + strings.TrimSpace(out) + ")"); !ok {
		t.Errorf("SplitImage refuses the image part of %q", out)
	}
}

// installHook writes an update hook on origin that appends a line to the returned log first.
func (f pubFixture) installHook(t *testing.T, body string) string {
	t.Helper()
	log := filepath.Join(t.TempDir(), "hook.log")
	script := "#!/bin/sh\necho \"$1\" >> '" + log + "'\n" +
		"unset GIT_DIR GIT_QUARANTINE_PATH GIT_OBJECT_DIRECTORY GIT_ALTERNATE_OBJECT_DIRECTORIES\n" +
		"O='" + f.origin + "'\n" + body
	writeFile(t, filepath.Join(f.origin, "hooks", "update"), script, 0o755)
	return log
}

func hookCalls(t *testing.T, log string) int {
	t.Helper()
	raw, err := os.ReadFile(log)
	if err != nil {
		return 0
	}
	return strings.Count(string(raw), "\n")
}

// sideCommit is a commit on origin under refs/heads/side, published by another clone.
func (f pubFixture) sideCommit(t *testing.T) string {
	t.Helper()
	other := filepath.Join(t.TempDir(), "other")
	git(t, f.work, "clone", "-q", f.origin, other)
	git(t, other, "checkout", "-q", "--orphan", "side")
	writeFile(t, filepath.Join(other, "side.png"), "side", 0o644)
	git(t, other, "add", "side.png")
	git(t, other, "commit", "-q", "-m", "side")
	git(t, other, "push", "-q", "origin", "side")
	return git(t, other, "rev-parse", "HEAD")
}

func TestPublishRetriesOnNonFastForward(t *testing.T) {
	f := newPubFixture(t, shotScript(0, "scherm.png"))
	side := f.sideCommit(t)
	marker := filepath.Join(t.TempDir(), "moved")
	// The first push meets a parallel publication: the tip moves, the push is refused.
	log := f.installHook(t, "if [ ! -e '"+marker+"' ]; then\n touch '"+marker+"'\n"+
		" git --git-dir=\"$O\" update-ref refs/heads/lighthouse-evidence "+side+"\n exit 1\nfi\nexit 0\n")
	rc, out, errOut := f.publish(t, "shots/scherm.png", publishCell)
	sha, _ := f.wantPublished(t, rc, out, errOut, publishCell, "scherm.png")
	if p := parents(t, f.origin, sha); len(p) != 1 || p[0] != side {
		t.Errorf("parents %v, want the moved tip %s", p, side)
	}
	if n := hookCalls(t, log); n != 2 {
		t.Errorf("%d push attempts, want 2", n)
	}
}

func TestPublishGivesUpAfterThreeAttempts(t *testing.T) {
	f := newPubFixture(t, shotScript(0, "scherm.png"))
	log := f.installHook(t, "n=$(wc -l < \"$O/../hook-count\" 2>/dev/null || echo 0)\necho >> \"$O/../hook-count\"\n"+
		"c=$(git --git-dir=\"$O\" commit-tree $(git --git-dir=\"$O\" mktree </dev/null) -m \"move $n\")\n"+
		"git --git-dir=\"$O\" update-ref refs/heads/lighthouse-evidence \"$c\"\nexit 1\n")
	rc, out, errOut := f.publish(t, "shots/scherm.png", publishCell)
	if rc != 1 || out != "" || !strings.Contains(errOut, "3 attempts") {
		t.Errorf("rc %d out %q err %q, want 1 after 3 attempts", rc, out, errOut)
	}
	if n := hookCalls(t, log); n != 3 {
		t.Errorf("%d push attempts, want 3", n)
	}
}

func TestPublishNoRetryWhenTipUnchanged(t *testing.T) {
	f := newPubFixture(t, shotScript(0, "scherm.png"))
	log := f.installHook(t, "exit 1\n")
	rc, out, errOut := f.publish(t, "shots/scherm.png", publishCell)
	f.wantNothingPublished(t, rc, out, errOut)
	if n := hookCalls(t, log); n != 1 {
		t.Errorf("%d push attempts, want 1", n)
	}
}

// A relative --cwd must not be applied twice to a relative PNG.
func TestPublishRelativeCwd(t *testing.T) {
	f := newPubFixture(t, shotScript(0, "scherm.png"))
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(filepath.Dir(f.work)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(old) })
	var out, errOut bytes.Buffer
	rc := Publish("shots/scherm.png", 621, publishCell, filepath.Base(f.work), &out, &errOut)
	f.wantPublished(t, rc, out.String(), errOut.String(), publishCell, "scherm.png")
}

// A push that lands on origin but reports an error (a lost answer) is a success: no second
// commit with the same tree, and the printed link is the commit that is on origin.
func TestPublishPushLandedButReportedAnError(t *testing.T) {
	f := newPubFixture(t, shotScript(0, "scherm.png"))
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	stubBin(t, "git wrapper that fails after pushing", map[string]string{
		"git": "\"" + realGit + "\" \"$@\"\nrc=$?\ncase \" $* \" in *\" push \"*) exit 1;; esac\nexit $rc\n",
	})
	rc, out, errOut := f.publish(t, "shots/scherm.png", publishCell)
	sha, _ := f.wantPublished(t, rc, out, errOut, publishCell, "scherm.png")
	if p := parents(t, f.origin, sha); len(p) != 0 {
		t.Errorf("parents %v, want the one commit that landed (a root commit)", p)
	}
	if tip := f.originTip(t); tip != sha {
		t.Errorf("origin tip %s, want the printed commit %s", tip, sha)
	}
}

func TestPublishNeverPrintsLinkWhenPushFails(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root writes into a read-only origin")
	}
	f := newPubFixture(t, shotScript(0, "scherm.png"))
	setMode := func(mode os.FileMode) {
		_ = filepath.Walk(f.origin, func(p string, info os.FileInfo, err error) error {
			if err == nil && info.IsDir() {
				_ = os.Chmod(p, mode)
			}
			return nil
		})
	}
	setMode(0o555)
	t.Cleanup(func() { setMode(0o755) })
	rc, out, errOut := f.publish(t, "shots/scherm.png", publishCell)
	f.wantNothingPublished(t, rc, out, errOut)
}

// A push that exits 0 while origin drops the commit afterwards (a post-receive hook) prints no
// link: publish checks the branch on origin once more.
func TestPublishNeverPrintsLinkWhenOriginDropsTheCommit(t *testing.T) {
	f := newPubFixture(t, shotScript(0, "scherm.png"))
	writeFile(t, filepath.Join(f.origin, "hooks", "post-receive"), "#!/bin/sh\n"+
		"unset GIT_DIR GIT_QUARANTINE_PATH GIT_OBJECT_DIRECTORY GIT_ALTERNATE_OBJECT_DIRECTORIES\n"+
		"git --git-dir='"+f.origin+"' update-ref -d refs/heads/lighthouse-evidence\n", 0o755)
	rc, out, errOut := f.publish(t, "shots/scherm.png", publishCell)
	f.wantNothingPublished(t, rc, out, errOut)
}

func TestPublishOriginUnreachable(t *testing.T) {
	f := newPubFixture(t, shotScript(0, "scherm.png"))
	git(t, f.work, "remote", "set-url", "origin", filepath.Join(t.TempDir(), "gone.git"))
	rc, out, errOut := f.publish(t, "shots/scherm.png", publishCell)
	if rc != 1 || out != "" || !strings.Contains(errOut, "origin") {
		t.Errorf("rc %d out %q err %q, want 1 naming origin", rc, out, errOut)
	}
}

func TestPublishParallel(t *testing.T) {
	f := newPubFixture(t, shotScript(0))
	f.writeScript(t, "a.sh", "mkdir -p shots/a\nprintf '"+shotBytes+"' > shots/a/x.png\n")
	f.writeScript(t, "b.sh", "mkdir -p shots/b\nprintf '"+shotBytes+"' > shots/b/x.png\n")
	git(t, f.work, "add", "e2e")
	git(t, f.work, "commit", "-q", "-m", "scripts")
	f.head = git(t, f.work, "rev-parse", "HEAD")
	type res struct {
		rc          int
		out, errOut string
	}
	var results [2]res
	var wg sync.WaitGroup
	for i, name := range []string{"a", "b"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var out, errOut bytes.Buffer
			rc := Publish("shots/"+name+"/x.png", 621, "`sh e2e/"+name+".sh`", f.work, &out, &errOut)
			results[i] = res{rc, out.String(), errOut.String()}
		}()
	}
	wg.Wait()
	tip := f.originTip(t)
	for i, name := range []string{"a", "b"} {
		r := results[i]
		sha, _ := f.wantPublished(t, r.rc, r.out, r.errOut, "`sh e2e/"+name+".sh`", "x.png")
		git(t, f.origin, "merge-base", "--is-ancestor", sha, tip)
	}
	if results[0].out == results[1].out {
		t.Error("both publications printed the same link")
	}
}

func TestImageLink(t *testing.T) {
	sha := strings.Repeat("ab", 20)
	path := "621/20261219T101500Z-a1b2c3-scherm één #1?.png"
	for _, repo := range []prbody.Repo{
		{Kind: "github", Slug: "Acme/widgets"},
		{Kind: "gitlab", Slug: "group/sub/proj"},
		{Kind: "gitlab", Slug: "group/proj", Host: "git.example"},
	} {
		link := imageLink(repo, sha, path)
		gotSha, gotPath, reason := prbody.ParseImageLink(link, repo, 621)
		if reason != "" || gotSha != sha || gotPath != path {
			t.Errorf("%+v: %s parses to (%s, %q, %q)", repo, link, gotSha, gotPath, reason)
		}
	}
	want := "https://github.com/Acme/widgets/blob/" + sha + "/621/20261219T101500Z-a1b2c3-scherm%20%C3%A9%C3%A9n%20%231%3F.png?raw=true"
	if got := imageLink(publishRepo, sha, path); got != want {
		t.Errorf("imageLink = %s, want %s", got, want)
	}
}
