//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package flock

import (
	"path/filepath"
	"syscall"
	"testing"
)

// A child process that forks while the lock is held shares its open file description until it
// execs. Red when Release only closes: the copy then keeps the lock.
func TestReleaseFreesALockAnotherDescriptorShares(t *testing.T) {
	path := filepath.Join(t.TempDir(), "slot")
	f, err := TryLock(path)
	if err != nil {
		t.Fatal(err)
	}
	dup, err := syscall.Dup(int(f.Fd()))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = syscall.Close(dup) }()
	if err := Release(f); err != nil {
		t.Fatal(err)
	}
	again, err := TryLock(path)
	if err != nil {
		t.Fatalf("TryLock after Release: %v", err)
	}
	_ = again.Close()
}
