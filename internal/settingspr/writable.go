package settingspr

import (
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"syscall"
)

// checkWritable refuses a checkout that serve cannot write to: a fetch and `git worktree add`
// write into the .git of the main checkout, and the round writes the lock and the worktree
// under the worktree root. Under a hardened service unit (ProtectHome=read-only) neither is
// possible; the answer is a 409 that names the directory and the fix, not a 500 or a git
// failure on every refresh.
func checkWritable(loc location) error {
	dirs := []string{filepath.Join(loc.root, ".git"), nearestExisting(filepath.Dir(loc.lock))}
	for _, dir := range dirs {
		if err := probeWrite(dir); err != nil {
			if !errors.Is(err, fs.ErrPermission) && !errors.Is(err, syscall.EROFS) {
				return err // a full disk or an I/O error is no matter of ReadWritePaths=
			}
			var pe *fs.PathError
			if errors.As(err, &pe) {
				err = pe.Err // the reason alone: the probe file name is random
			}
			return errorf(http.StatusConflict,
				"%s is not writable for serve (%v): the settings round needs it. Under systemd add it to "+
					"ReadWritePaths= of a drop-in of lighthouse.service and restart the service (docs/install.md, "+
					"*Let serve write the settings round*)", dir, err)
		}
	}
	return nil
}

// nearestExisting is dir, or its closest ancestor that exists: the directory the round would
// create it in.
func nearestExisting(dir string) string {
	for {
		if _, err := os.Stat(dir); err == nil || !errors.Is(err, fs.ErrNotExist) {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return dir
		}
		dir = parent
	}
}

// probeWrite creates and removes a temporary file in dir: the only check that sees a read-only
// mount namespace, which a mode bit does not show.
func probeWrite(dir string) error {
	f, err := os.CreateTemp(dir, ".lighthouse-write-probe-*")
	if err != nil {
		return err
	}
	name := f.Name()
	_ = f.Close()
	_ = os.Remove(name)
	return nil
}
