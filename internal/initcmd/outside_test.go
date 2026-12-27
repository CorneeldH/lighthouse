package initcmd

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// worktreeOfInitialized is a linked worktree of a committed, initialized repository.
func worktreeOfInitialized(t *testing.T) (main, wt string) {
	t.Helper()
	main = newRepo(t)
	mustRun(t, main, all(yes, realPacks, level("light")))
	gitIn(t, main, "add", "-A")
	gitIn(t, main, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "init")
	wt = filepath.Join(t.TempDir(), "wt")
	gitIn(t, main, "worktree", "add", "-q", "-b", "side", wt)
	return main, wt
}

// Red when WorktreeOnly still lets reconcilePrePush rewrite the pre-push hook of the shared git
// dir; the control run proves that without the switch the same hook is rewritten.
func TestWorktreeOnlyLeavesPrePushHookAlone(t *testing.T) {
	for _, tc := range []struct {
		name         string
		worktreeOnly bool
		want         string
	}{
		{"with the switch the hook keeps its bytes", true, legacyHookContent},
		{"without the switch the legacy block is removed", false, entireHook},
	} {
		t.Run(tc.name, func(t *testing.T) {
			main, wt := worktreeOfInitialized(t)
			writeHook(t, main, legacyHookContent)
			mustRun(t, wt, all(realPacks, upgrade, yes, level("light"), func(o *Options) { o.WorktreeOnly = tc.worktreeOnly }))
			if got := readHook(t, main); got != tc.want {
				t.Errorf("pre-push = %q, want %q", got, tc.want)
			}
		})
	}
}

// Red when WorktreeOnly still writes host.toml in the home directory on a first init.
func TestWorktreeOnlyWritesNoHostTOML(t *testing.T) {
	for _, tc := range []struct {
		name         string
		worktreeOnly bool
		want         bool
	}{
		{"with the switch no host.toml", true, false},
		{"without the switch host.toml is written", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := newRepo(t)
			host := filepath.Join(t.TempDir(), "host.toml")
			mustRun(t, root, all(yes, realPacks, level("light"), func(o *Options) {
				o.HostTOML = host
				o.WorktreeOnly = tc.worktreeOnly
				o.TailscaleIP = func() (string, error) { return "100.64.0.1", nil }
				o.Hostname = func() (string, error) { return "box", nil }
			}))
			_, err := os.Stat(host)
			if got := !errors.Is(err, os.ErrNotExist); got != tc.want {
				t.Errorf("host.toml exists = %v, want %v", got, tc.want)
			}
		})
	}
}
