package settingspr

import (
	"bytes"
	"context"
	"io/fs"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/initcmd"
	"github.com/CorneeldH/lighthouse/internal/workplace"
)

// upgradeBase lands a pack change on origin/main from another clone: `init --upgrade` with packs,
// committed and pushed, as /lighthouse-upgrade does after a new release.
func upgradeBase(t *testing.T, f *fixture, packs fs.FS) {
	t.Helper()
	other := f.clone()
	var out, errOut bytes.Buffer
	if code := initcmd.Run(initOptions(Deps{Packs: packs}, other, &out, &errOut)); code != 0 {
		t.Fatalf("init --upgrade of the base: rc %d\n%s\n%s", code, out.String(), errOut.String())
	}
	gitT(t, other, "add", "-A")
	gitT(t, other, "commit", "-q", "-m", "chore: upgrade lighthouse")
	gitT(t, other, "push", "-q", "origin", "main")
}

// holdsOriginMain reports whether branch contains origin/main of the main checkout.
func (f *fixture) holdsOriginMain(branch string) bool {
	f.t.Helper()
	_, code, _ := workplace.ExecRunner()(context.Background(), time.Minute, "git", "-C", f.root, "merge-base", "--is-ancestor", "origin/main", branch)
	return code == 0
}

// Red when Set judges the pack of a round that is only behind origin/<default>: after the pack
// change landed on main, the binary of that new pack must still change a setting of the old
// round, which then holds the new base.
func TestSetAfterPackChangeOnMainCatchesUp(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	firstRound(t, f)
	packs := differingPacks(t)
	upgradeBase(t, f, packs)
	f.deps.Packs = packs

	mustSet(t, f, LayerProject, "controller.spec_review", true)
	if c, _ := f.deps.Status.Get("owner/repo"); !c.PackOK || c.PackReason != "" {
		t.Errorf("status cache = %+v, want PackOK", c)
	}
	f.git(f.root, "fetch", "-q", "origin")
	if !f.holdsOriginMain(roundA) {
		t.Error("the round does not hold the upgraded origin/main")
	}
	trailers := f.git(f.wt(), "log", "--reverse", "--format=%(trailers:key=Lighthouse-Setting,valueonly)", "origin/main..HEAD")
	if want := "lighthouse.toml project.language=\"nl\"\n\nlighthouse.toml controller.spec_review=true"; trailers != want {
		t.Errorf("trailers = %q, want %q", trailers, want)
	}
	f.mustBeClean(f.wt())
}

// Red when the refresher reports a round that is only behind an upgraded origin/<default> as a
// failed pack proof (the UI then blocks Make PR), or changes the round while it proves.
func TestRefreshRoundBehindUpgradedBaseIsNoPackFailure(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	firstRound(t, f)
	before := f.sha("refs/heads/" + roundA)
	packs := differingPacks(t)
	upgradeBase(t, f, packs)
	f.deps.Packs = packs

	if err := Refresh(context.Background(), f.deps, f.repo); err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	if c, _ := f.deps.Status.Get("owner/repo"); !c.PackOK || c.PackReason != "" {
		t.Errorf("status cache = %+v, want PackOK", c)
	}
	if after := f.sha("refs/heads/" + roundA); after != before {
		t.Errorf("the proof moved the round from %s to %s", before, after)
	}
	if f.wtBranch() != roundA {
		t.Error("the worktree left its branch")
	}
	f.mustBeClean(f.wt())
}

// Red when a base whose pack differs from this binary passes for a round that is behind it.
func TestRefreshRoundBehindBaseWithOtherPackFails(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	firstRound(t, f)
	upgradeBase(t, f, differingPacks(t))

	if err := Refresh(context.Background(), f.deps, f.repo); err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	if c, _ := f.deps.Status.Get("owner/repo"); c.PackOK || c.PackReason == "" {
		t.Errorf("status cache = %+v, want a failed proof", c)
	}
	f.mustBeClean(f.wt())
}
