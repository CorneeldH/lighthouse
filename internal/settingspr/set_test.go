package settingspr

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/flock"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/initcmd"
)

const (
	roundA = "settings/serve-20261221T101112-abcd"
	roundB = "settings/serve-20261221T101112-bcde"
	roundO = "settings/serve-20261221T101112-beef" // the round of another machine
)

var branchRe = regexp.MustCompile(`^settings/serve-\d{8}T\d{6}-[0-9a-f]{4}$`)

// code is the HTTP code of a settingspr error, 0 for nil and -1 for another error.
func code(err error) int {
	if err == nil {
		return 0
	}
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	return -1
}

func mustSet(t *testing.T, f *fixture, layer Layer, key string, value any) Settings {
	t.Helper()
	s, err := Set(context.Background(), f.deps, f.repo, layer, key, value, false)
	if err != nil {
		t.Fatalf("Set %s: %v", key, err)
	}
	return s
}

// firstRound makes round A with one commit (project.language = "nl").
func firstRound(t *testing.T, f *fixture) {
	t.Helper()
	f.rands = append([]string{"abcd"}, f.rands...)
	mustSet(t, f, LayerProject, "project.language", "nl")
}

// refused runs set after a first round and checks that it fails with wantCode and wantMsg,
// that the round branch keeps its commit and that the worktree is clean.
func refused(t *testing.T, f *fixture, wantCode int, wantMsg string, set func() error) {
	t.Helper()
	firstRound(t, f)
	before := f.sha("refs/heads/" + roundA)
	err := set()
	if code(err) != wantCode {
		t.Fatalf("err = %v (code %d), want code %d", err, code(err), wantCode)
	}
	if !strings.Contains(err.Error(), wantMsg) {
		t.Errorf("err = %q, want it to contain %q", err, wantMsg)
	}
	if after := f.sha("refs/heads/" + roundA); after != before {
		t.Errorf("branch moved from %s to %s", before, after)
	}
	f.mustBeClean(f.wt())
}

func (f *fixture) set(layer Layer, key string, value any, unset bool) func() error {
	return func() error {
		_, err := Set(context.Background(), f.deps, f.repo, layer, key, value, unset)
		return err
	}
}

// mustCommits checks the number of commits of branch beyond origin/main.
func (f *fixture) mustCommits(branch, want string) {
	f.t.Helper()
	if got := f.git(f.root, "rev-list", "--count", "origin/main.."+branch); got != want {
		f.t.Errorf("commits of %s beyond origin/main = %s, want %s", branch, got, want)
	}
}

// Red when Set pushes, commits without the trailer, leaves out the init output, writes the main
// checkout or names the branch otherwise.
func TestSetCreatesBranchWorktreeNoPush(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.rands = []string{"abcd"}
	s := mustSet(t, f, LayerProject, "project.language", "nl")
	if s.Branch.Name != roundA || !branchRe.MatchString(s.Branch.Name) || !s.Branch.Exists {
		t.Errorf("Branch = %+v, want %s", s.Branch, roundA)
	}
	if got := f.wtBranch(); got != roundA {
		t.Errorf("worktree branch = %s, want %s", got, roundA)
	}
	f.mustCommits(roundA, "1")
	mustCommit(t, f, "chore(settings): project.language = \"nl\"", "Lighthouse-Setting: lighthouse.toml project.language=\"nl\"", "lighthouse.toml", ".claude/settings.json")
	if !strings.Contains(readRel(t, f.wt(), "lighthouse.toml"), `language = "nl"`) {
		t.Error("worktree lighthouse.toml lacks language = \"nl\"")
	}
	if strings.Contains(readRel(t, f.root, "lighthouse.toml"), `language = "nl"`) {
		t.Error("the main checkout was written")
	}
	if f.originHas(roundA) {
		t.Error("origin has the branch: Set pushed without an open PR")
	}
	f.mustBeClean(f.wt())
	if c, ok := f.deps.Status.Get("owner/repo"); !ok || !c.PackOK {
		t.Errorf("status cache = %+v, %v; want PackOK", c, ok)
	}
}

// mustCommit checks the subject and trailer of the last commit of the worktree, and that it
// holds every path of files.
func mustCommit(t *testing.T, f *fixture, subject, trailer string, files ...string) {
	t.Helper()
	msg := f.git(f.wt(), "log", "-1", "--format=%B")
	if !strings.HasPrefix(msg, subject+"\n") || !strings.Contains(msg, trailer) {
		t.Errorf("commit message:\n%s\nwant subject %q and trailer %q", msg, subject, trailer)
	}
	got := strings.Split(f.git(f.wt(), "show", "--name-only", "--format=", "HEAD"), "\n")
	for _, want := range files {
		if !slices.Contains(got, want) {
			t.Errorf("commit files %v lack %s", got, want)
		}
	}
}

// Red when a second Set starts a new round or amends the first commit.
func TestTwoSetsOneBranchTwoCommits(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	firstRound(t, f)
	mustSet(t, f, LayerProject, "controller.spec_review", true)
	if got := f.wtBranch(); got != roundA {
		t.Errorf("branch = %s, want %s", got, roundA)
	}
	f.mustCommits(roundA, "2")
	trailers := f.git(f.wt(), "log", "--format=%(trailers:key=Lighthouse-Setting,valueonly)", "origin/main..HEAD")
	want := "lighthouse.toml controller.spec_review=true\n\nlighthouse.toml project.language=\"nl\""
	if trailers != want {
		t.Errorf("trailers = %q, want %q", trailers, want)
	}
}

// Red when Set lets a key without a kind reach the branch.
func TestSetRejectsUnknownKey(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	refused(t, f, 422, "project.bogus", f.set(LayerProject, "project.bogus", "x", false))
}

// Red when Set skips config.Parse (test_gate.slots) or repoconfig.ValidateController
// (controller.spec_review) on the changed text: init never runs on a refused text.
func TestSetRejectsWrongKind(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ key, value string }{
		{"test_gate.slots", "many"},
		{"controller.spec_review", "yes"},
	} {
		t.Run(tc.key, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			var changedRuns atomic.Int32
			refused(t, f, 422, tc.key, func() error {
				f.deps.initRun = func(o initcmd.Options) int {
					if out, _ := exec.Command("git", "-C", o.Dir, "status", "--porcelain").Output(); len(out) != 0 {
						changedRuns.Add(1)
					}
					return initcmd.Run(o)
				}
				return f.set(LayerProject, tc.key, tc.value, false)()
			})
			if n := changedRuns.Load(); n != 0 {
				t.Errorf("init ran %d times on the refused text, want 0", n)
			}
		})
	}
}

// Red when Set accepts a key [controller] does not know.
func TestSetRejectsUnknownControllerKey(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	refused(t, f, 422, "controller.bogus", f.set(LayerProject, "controller.bogus", true, false))
}

// Red when Set writes into an owned read-only table.
func TestSetRejectsVulnScanKey(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	refused(t, f, 422, "Edit lighthouse.toml in a PR", f.set(LayerProject, "vuln_scan.enabled", true, false))
}

// Red when an unset without a match succeeds silently.
func TestSetUnsetNoMatchIs422(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	refused(t, f, 422, "controller.plan_review", f.set(LayerProject, "controller.plan_review", nil, true))
}

// Review Focus 1: a component key that needs quotes is written once, found again, and unset;
// an unset of it while it is absent is refused.
func TestUnsetComponentQuotedKey(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	const key = "components.skill:review-spec"
	refused(t, f, 422, key, f.set(LayerStand, key, nil, true))
	mustSet(t, f, LayerStand, key, "off")
	mustSet(t, f, LayerStand, key, "on")
	text := readRel(t, f.wt(), "lighthouse.toml")
	if n := strings.Count(text, `"skill:review-spec"`); n != 1 || !strings.Contains(text, `"skill:review-spec" = "on"`) {
		t.Errorf("want one line \"skill:review-spec\" = \"on\", got %d in:\n%s", n, text)
	}
	if _, err := Set(context.Background(), f.deps, f.repo, LayerStand, key, nil, true); err != nil {
		t.Fatal(err)
	}
	if text := readRel(t, f.wt(), "lighthouse.toml"); strings.Contains(text, "skill:review-spec") {
		t.Errorf("unset left the key:\n%s", text)
	}
	f.mustCommits(roundA, "4")
	f.mustBeClean(f.wt())
}

// Review Focus 4: an init that fails after writing files leaves no trace, also of a new round.
func TestSetRollsBackUntrackedOnInitFailure(t *testing.T) {
	t.Parallel()
	sabotage := func(o initcmd.Options) int {
		// The proof runs on a clean tree; the run after the change finds lighthouse.toml changed.
		if out, _ := exec.Command("git", "-C", o.Dir, "status", "--porcelain").Output(); len(out) == 0 {
			return initcmd.Run(o)
		}
		_ = os.WriteFile(filepath.Join(o.Dir, "stray.txt"), []byte("half"), 0o644)
		_ = os.WriteFile(filepath.Join(o.Dir, "AGENTS.md"), []byte("half"), 0o644)
		_, _ = o.Err.Write([]byte("lighthouse init: boom\n"))
		return 1
	}
	t.Run("existing round", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		refused(t, f, 422, "boom", func() error {
			f.deps.initRun = sabotage
			return f.set(LayerProject, "controller.spec_review", true, false)()
		})
	})
	t.Run("new round", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		f.rands = []string{"abcd"}
		f.deps.initRun = sabotage
		if err := f.set(LayerProject, "controller.spec_review", true, false)(); code(err) != 422 {
			t.Fatalf("err = %v, want 422", err)
		}
		if f.sha("refs/heads/"+roundA) != "" {
			t.Error("the failed new round left its branch")
		}
		if _, err := os.Stat(f.wt()); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("the failed new round left its worktree: %v", err)
		}
	})
}

// Red when Set commits while this binary's pack differs from the branch's.
func TestSetPackProofRefusesDifferingPack(t *testing.T) {
	t.Parallel()
	t.Run("existing round", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		refused(t, f, 409, "/lighthouse-upgrade", func() error {
			f.deps.Packs = differingPacks(t)
			return f.set(LayerProject, "controller.spec_review", true, false)()
		})
		if c, ok := f.deps.Status.Get("owner/repo"); !ok || c.PackOK || c.PackReason == "" {
			t.Errorf("status cache = %+v, %v; want PackOK false with a reason", c, ok)
		}
	})
	t.Run("new round", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		f.rands = []string{"abcd"}
		f.deps.Packs = differingPacks(t)
		if err := f.set(LayerProject, "controller.spec_review", true, false)(); code(err) != 409 {
			t.Fatalf("err = %v, want 409", err)
		}
		if f.sha("refs/heads/"+roundA) != "" {
			t.Error("the refused new round left its branch")
		}
	})
}

// Red when the init of Set writes the pre-push hook of the shared git dir: at level standard the
// fixture's hook holds the secret-scan block that light removes.
func TestSetLeavesPrePushHookByteEqual(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	hook := filepath.Join(f.root, ".git", "hooks", "pre-push")
	before, err := os.ReadFile(hook)
	if err != nil {
		t.Fatalf("fixture has no pre-push hook: %v", err)
	}
	f.rands = []string{"abcd"}
	mustSet(t, f, LayerStand, "level", "light")
	after, err := os.ReadFile(hook)
	if err != nil || string(after) != string(before) {
		t.Errorf("pre-push changed (err %v):\nbefore:\n%s\nafter:\n%s", err, before, after)
	}
}

// Review Focus 3: a Set while another Set of the repo runs gets 409 and leaves the first whole.
func TestSetConcurrentSecondGets409(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.rands = []string{"abcd"}
	entered, release := make(chan struct{}), make(chan struct{})
	f.deps.initRun = func(o initcmd.Options) int {
		if out, _ := exec.Command("git", "-C", o.Dir, "status", "--porcelain").Output(); len(out) != 0 {
			close(entered)
			<-release
		}
		return initcmd.Run(o)
	}
	first := make(chan error, 1)
	go func() { first <- f.set(LayerProject, "project.language", "nl", false)() }()
	<-entered
	second := f.deps
	second.initRun = nil
	_, err := Set(context.Background(), second, f.repo, LayerProject, "controller.spec_review", true, false)
	close(release)
	if code(err) != 409 {
		t.Errorf("second Set: err = %v, want 409", err)
	}
	if err := <-first; err != nil {
		t.Fatalf("first Set: %v", err)
	}
	f.mustCommits(roundA, "1")
	f.mustBeClean(f.wt())
}

// otherRound makes a round with one commit in another clone and pushes it, as another machine.
func otherRound(t *testing.T, f *fixture) {
	t.Helper()
	other := f.clone()
	d := f.deps
	d.Forge = &fakeForge{}
	d.Rand = func() string { return "beef" }
	d.Status = &StatusCache{}
	if _, err := Set(context.Background(), d, Repo{Slug: "owner/repo", Root: other}, LayerProject, "controller.plan_review", true, false); err != nil {
		t.Fatal(err)
	}
	gitT(t, filepath.Join(other, ".claude", "worktrees", "settings-serve"), "push", "-q", "origin", roundO)
}

// remoteSHA is the commit of branch on origin.
func (f *fixture) remoteSHA(branch string) string {
	out := f.git(f.root, "ls-remote", "origin", "refs/heads/"+branch)
	sha, _, _ := strings.Cut(out, "\t")
	return sha
}

// Review Focus 2: an open settings PR of another machine is the round; with unpushed local
// commits Set refuses and names both branches.
func TestSetTakesOverOpenPRRound(t *testing.T) {
	t.Parallel()
	t.Run("no local round", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		otherRound(t, f)
		f.forge.setHeads(forge.PullHead{Number: 7, State: "OPEN", HeadRef: roundO})
		f.rands = []string{"abcd"}
		mustSet(t, f, LayerProject, "project.language", "nl")
		if got := f.wtBranch(); got != roundO {
			t.Errorf("branch = %s, want %s", got, roundO)
		}
		f.mustCommits(roundO, "2")
		if local, remote := f.sha("refs/heads/"+roundO), f.remoteSHA(roundO); local != remote {
			t.Errorf("local %s, origin %s: the commit on the open PR was not pushed", local, remote)
		}
	})
	t.Run("local round with unpushed commits", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		otherRound(t, f)
		refused(t, f, 409, roundO, func() error {
			f.forge.setHeads(forge.PullHead{Number: 7, State: "OPEN", HeadRef: roundO})
			err := f.set(LayerProject, "controller.spec_review", true, false)()
			if err != nil && !strings.Contains(err.Error(), roundA) {
				t.Errorf("err = %q, want it to name %s", err, roundA)
			}
			return err
		})
		if got := f.wtBranch(); got != roundA {
			t.Errorf("branch = %s, want %s", got, roundA)
		}
	})
}

// pushedOpenRound makes round A, pushes it and gives it an open PR.
func pushedOpenRound(t *testing.T, f *fixture) {
	t.Helper()
	firstRound(t, f)
	f.git(f.wt(), "push", "-q", "origin", roundA)
	f.forge.setHeads(forge.PullHead{Number: 5, State: "OPEN", HeadRef: roundA})
}

// Red when Set with an open PR does not fast-forward to origin first or does not push.
func TestSetWithOpenPRFastForwardsCommitsAndPushes(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	pushedOpenRound(t, f)
	other := f.clone()
	gitT(t, other, "checkout", "-q", roundA)
	if err := os.WriteFile(filepath.Join(other, "other.txt"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitT(t, other, "add", "other.txt")
	gitT(t, other, "commit", "-q", "-m", "elsewhere")
	gitT(t, other, "push", "-q", "origin", roundA)
	elsewhere := gitT(t, other, "rev-parse", "HEAD")
	mustSet(t, f, LayerProject, "controller.spec_review", true)
	local := f.sha("refs/heads/" + roundA)
	if remote := f.remoteSHA(roundA); remote != local {
		t.Errorf("origin %s, local %s: not pushed", remote, local)
	}
	if got := f.git(f.root, "rev-list", "--count", elsewhere+".."+roundA); got != "1" {
		t.Errorf("commits after the one from elsewhere = %s, want 1", got)
	}
	f.mustBeClean(f.wt())
}

// Red when a refused push leaves the commit on the branch or answers another code.
func TestSetPushFailureResetsAndReturns502(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	pushedOpenRound(t, f)
	hook := filepath.Join(f.origin, "hooks", "pre-receive")
	if err := os.WriteFile(hook, []byte("#!/bin/sh\necho refused >&2\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	before := f.sha("refs/heads/" + roundA)
	err := f.set(LayerProject, "controller.spec_review", true, false)()
	if code(err) != 502 {
		t.Fatalf("err = %v, want 502", err)
	}
	if local, remote := f.sha("refs/heads/"+roundA), f.remoteSHA(roundA); local != before || remote != before {
		t.Errorf("local %s, origin %s, want both %s", local, remote, before)
	}
	f.mustBeClean(f.wt())
}

// Red when a round whose PR merged is reused, or when its local branch stays.
func TestSetAfterMergeStartsNewRound(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	pushedOpenRound(t, f)
	f.forge.setHeads(forge.PullHead{Number: 5, State: "MERGED", HeadRef: roundA})
	f.rands = []string{"bcde"}
	mustSet(t, f, LayerProject, "controller.spec_review", true)
	if got := f.wtBranch(); got != roundB {
		t.Errorf("branch = %s, want %s", got, roundB)
	}
	if f.sha("refs/heads/"+roundA) != "" {
		t.Error("the merged round's local branch stays")
	}
	if !f.originHas(roundA) {
		t.Error("the remote branch of the merged round was deleted")
	}
	f.mustCommits(roundB, "1")
}

// Red when a merged round with commits that never reached origin is thrown away.
func TestSetAfterMergeRefusesWithUnpushedCommits(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	pushedOpenRound(t, f)
	f.forge.setHeads()
	mustSet(t, f, LayerProject, "controller.plan_review", true)
	unpushed := f.git(f.root, "rev-parse", "--short", roundA)
	f.forge.setHeads(forge.PullHead{Number: 5, State: "MERGED", HeadRef: roundA})
	before := f.sha("refs/heads/" + roundA)
	err := f.set(LayerProject, "controller.spec_review", true, false)()
	if code(err) != 409 || !strings.Contains(err.Error(), unpushed) {
		t.Fatalf("err = %v, want 409 naming %s", err, unpushed)
	}
	if f.sha("refs/heads/"+roundA) != before || f.wtBranch() != roundA {
		t.Error("the round with unpushed commits was touched")
	}
}

// Red when Set takes a branch name that is already in use locally or on origin.
func TestSetBranchNameCollisionPicksOther(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		occupy func(f *fixture)
	}{
		{"local", func(f *fixture) { f.git(f.root, "branch", roundA, "main") }},
		{"origin", func(f *fixture) { f.git(f.root, "push", "-q", "origin", "main:refs/heads/"+roundA) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			tc.occupy(f)
			f.rands = []string{"abcd", "bcde"}
			mustSet(t, f, LayerProject, "project.language", "nl")
			if got := f.wtBranch(); got != roundB {
				t.Errorf("branch = %s, want %s", got, roundB)
			}
		})
	}
}

// Red when Set on lighthouse.toml runs without a checkout.
func TestSetProjectWithoutCheckoutIs409(t *testing.T) {
	t.Parallel()
	d := Deps{Forge: &fakeForge{}}
	_, err := Set(context.Background(), d, Repo{Slug: "owner/repo"}, LayerProject, "project.language", "nl", false)
	if code(err) != 409 {
		t.Errorf("err = %v, want 409", err)
	}
}

const hostKeyOutsideAllowlist = "dispatch.transcript_url"

// Red when Set on host.toml needs a checkout.
func TestSetHostWithoutCheckout(t *testing.T) {
	t.Parallel()
	path := writeHost(t, 0o600)
	if _, err := Set(context.Background(), Deps{HostTOML: path}, Repo{Slug: "owner/repo"}, LayerHost, "dispatch.slots", 3, false); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, path); !strings.Contains(got, "slots = 3 # two") {
		t.Errorf("host.toml:\n%s", got)
	}
}

// Red when Set writes a key of host.toml the UI may not edit; SetHost alone would.
func TestSetHostRefusesKeyOutsideAllowlist(t *testing.T) {
	t.Parallel()
	const value = "https://x.example/{session}"
	if err := SetHost(writeHost(t, 0o600), hostKeyOutsideAllowlist, value, false); err != nil {
		t.Fatalf("control: SetHost refuses %s itself: %v", hostKeyOutsideAllowlist, err)
	}
	path := writeHost(t, 0o600)
	_, err := Set(context.Background(), Deps{HostTOML: path}, Repo{}, LayerHost, hostKeyOutsideAllowlist, value, false)
	if code(err) != 422 {
		t.Errorf("err = %v, want 422", err)
	}
	if got := readFile(t, path); got != hostText {
		t.Errorf("host.toml changed:\n%s", got)
	}
}

// Red when ErrInvalid of SetHost maps to another code.
func TestSetHostInvalidValueIs422(t *testing.T) {
	t.Parallel()
	path := writeHost(t, 0o600)
	_, err := Set(context.Background(), Deps{HostTOML: path}, Repo{}, LayerHost, "dispatch.slots", "many", false)
	if code(err) != 422 {
		t.Errorf("err = %v, want 422", err)
	}
}

// Red when ErrBusy of SetHost maps to another code.
func TestSetHostLockHeldIs409(t *testing.T) {
	t.Parallel()
	path := writeHost(t, 0o600)
	lock, err := flock.TryLock(hostLockPath(path))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = lock.Close() }()
	_, err = Set(context.Background(), Deps{HostTOML: path}, Repo{}, LayerHost, "dispatch.slots", 3, false)
	if code(err) != 409 {
		t.Errorf("err = %v, want 409", err)
	}
}

// Red when a failing forge is not a 502, or when Set goes on without knowing the open PRs.
func TestSetForgeFailureIs502(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.forge.headsErr = errors.New("forge down")
	if err := f.set(LayerProject, "project.language", "nl", false)(); code(err) != 502 {
		t.Fatalf("err = %v, want 502", err)
	}
	if _, err := os.Stat(f.wt()); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a worktree was made without the open PRs: %v", err)
	}
}

func TestInitErrorKeepsInitLines(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ in, want string }{
		{"note: x\nlighthouse init: boom\nwarning: y", "boom"},
		{"lighthouse init: a\nlighthouse init: b", "a; b"},
		{"plain failure", "plain failure"},
		{"", ""},
	} {
		if got := initError(tc.in); got != tc.want {
			t.Errorf("initError(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

// Red when Set with UIOnly writes a key the UI shows read-only (decision of #873: read-only in
// the UI, the CLI may set it), or names another reason than the row does. Without UIOnly the
// same keys pass the key check and reach the checkout check (409, no checkout).
func TestSetUIOnlyRefusesReadOnlyRows(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		key    string
		value  any
		reason string
	}{
		{"test_gate.command", "make test", "Not editable in the UI: runs a command"},
		{"evidence.ui_command", "npx playwright test", "Not editable in the UI: runs a command"},
		{"forge.repo", "a/b", "Not editable in the UI: identity of the repo"},
		{"forge.kind", "github", "Not editable in the UI: identity of the repo"},
		{"forge.board.project_number", int64(3), "Not editable in the UI: identity of the repo"},
		{"worktree_audit.protected_refs", []any{"main"}, "Not editable here"},
	} {
		t.Run(tc.key, func(t *testing.T) {
			t.Parallel()
			_, err := Set(context.Background(), Deps{UIOnly: true}, Repo{Slug: "o/r"}, LayerProject, tc.key, tc.value, false)
			if code(err) != 422 || err.Error() != tc.key+": "+tc.reason {
				t.Errorf("UIOnly: err = %v (code %d), want 422 %q", err, code(err), tc.key+": "+tc.reason)
			}
			_, err = Set(context.Background(), Deps{}, Repo{Slug: "o/r"}, LayerProject, tc.key, tc.value, false)
			if code(err) != 409 {
				t.Errorf("CLI: err = %v (code %d), want 409 no checkout", err, code(err))
			}
		})
	}
}
