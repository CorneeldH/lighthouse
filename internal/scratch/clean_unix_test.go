//go:build unix

package scratch

import (
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// lchtimes sets the mtime of a symlink itself, not of its target.
func lchtimes(t *testing.T, path string, ts time.Time) {
	t.Helper()
	tv := []unix.Timespec{unix.NsecToTimespec(ts.UnixNano()), unix.NsecToTimespec(ts.UnixNano())}
	if err := unix.UtimesNanoAt(unix.AT_FDCWD, path, tv, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		t.Fatal(err)
	}
}
