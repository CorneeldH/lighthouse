package settingspr

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"

	"github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/flock"
	"github.com/CorneeldH/lighthouse/internal/worktreeroot"
)

// worktreeDir is the directory of the settings worktree under worktree.root.
const worktreeDir = "settings-serve"

// location is where the settings round of one checkout lives.
type location struct {
	root          string // the main checkout
	defaultBranch string // [forge] default_branch
	wt            string // the settings worktree
	lock          string // the lock of every mutation, beside the worktree, not in it
}

// locate reads [forge] default_branch and worktree.root from the lighthouse.toml of the main
// checkout of root: from a linked worktree too, so every checkout of one repository shares one
// settings worktree and one lock.
func locate(dir string) (location, error) {
	root, err := worktreeroot.MainCheckout(dir)
	if err != nil {
		return location{}, errorf(http.StatusConflict, "%v", err)
	}
	c, err := config.Load(filepath.Join(root, "lighthouse.toml"))
	if err != nil {
		return location{}, errorf(http.StatusConflict, "lighthouse.toml of %s does not load: %v", root, err)
	}
	branch, err := lookupStr(c, "forge.default_branch")
	if err != nil {
		return location{}, err
	}
	value, err := config.Lookup(c, "worktree.root")
	if err != nil {
		return location{}, errorf(http.StatusConflict, "worktree.root: %v", err)
	}
	text, _ := value.(string)
	wtRoot := worktreeroot.Resolve(root, text)
	return location{
		root: root, defaultBranch: branch,
		wt: filepath.Join(wtRoot, worktreeDir), lock: filepath.Join(wtRoot, worktreeDir+".lock"),
	}, nil
}

func lookupStr(c *config.Config, key string) (string, error) {
	v, err := config.Lookup(c, key)
	if err != nil {
		return "", errorf(http.StatusConflict, "%s: %v", key, err)
	}
	s, ok := v.(string)
	if !ok || s == "" {
		return "", errorf(http.StatusConflict, "%s is not a text", key)
	}
	return s, nil
}

// lockRepo takes the lock of the repository at loc without waiting: a held lock is a 409.
func lockRepo(loc location) (*os.File, error) {
	if err := checkWritable(loc); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(loc.lock), 0o755); err != nil {
		return nil, err
	}
	f, err := flock.TryLock(loc.lock)
	if errors.Is(err, flock.ErrHeld) {
		return nil, errorf(http.StatusConflict, "%v", ErrBusy)
	}
	return f, err
}
