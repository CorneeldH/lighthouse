package initcmd

import (
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path"
	"path/filepath"

	"github.com/CorneeldH/lighthouse/internal/packs"
)

// workPathKeys are the keys that name a work-file directory, with the value that is one.
var workPathKeys = []struct{ key, work string }{
	{"paths.specs", ".lighthouse/work/specs"},
	{"paths.plans", ".lighthouse/work/plans"},
}

// warnTrackedWorkPaths notes each of paths.specs and paths.plans whose directory git does not
// ignore: a work file there would end up in a commit. A missing key, a missing git, a check
// that cannot run and the work-file value itself stay silent.
func warnTrackedWorkPaths(w io.Writer, root string, lookup packs.Lookup) {
	for _, k := range workPathKeys {
		raw, ok, err := lookup(k.key)
		if err != nil || !ok || raw == "" {
			continue
		}
		dir := path.Clean(filepath.ToSlash(raw))
		if dir == k.work {
			continue
		}
		if notIgnored(root, dir) {
			_, _ = fmt.Fprintf(w, "note: %s = %q points to a directory git does not ignore; for a work file use %q\n", k.key, dir, k.work)
		}
	}
}

// notIgnored reports whether git says an imaginary file under dir is not ignored (exit 1).
func notIgnored(root, dir string) bool {
	err := exec.Command("git", "-C", root, "check-ignore", "-q", "--", path.Join(dir, "x")).Run()
	var ee *exec.ExitError
	return errors.As(err, &ee) && ee.ExitCode() == 1
}
