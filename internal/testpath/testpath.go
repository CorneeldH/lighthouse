// Package testpath holds helpers for tests that need an absolute path or a
// home directory that behaves the same on every platform. It imports no
// production code, so any _test.go file may import it without creating a cycle.
package testpath

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// Abs joins the platform root and elem into an absolute, cleaned path: "/" on
// Linux and macOS, `C:\` (the volume of the temp dir) on Windows. It touches no
// file system and needs no *testing.T, so it works in table literals.
func Abs(elem ...string) string {
	root := filepath.VolumeName(os.TempDir()) + string(filepath.Separator)
	return filepath.Join(append([]string{root}, elem...)...)
}

// SetHome points both HOME and USERPROFILE at dir for the duration of the
// test, because os.UserHomeDir reads HOME on Unix and USERPROFILE on Windows.
func SetHome(t testing.TB, dir string) {
	t.Helper()
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
}

// SkipOnWindowsPOSIXAbs skips the test on Windows, where a POSIX absolute path
// such as /abs is not absolute.
func SkipOnWindowsPOSIXAbs(t testing.TB) {
	t.Helper()
	if filepath.Separator == '\\' {
		t.Skip("a POSIX path such as /abs is not absolute on Windows")
	}
}

// RealTempDir is t.TempDir() with its symlinks resolved. Git and the code under
// test report the resolved path, and the temp dir may lie under a symlink (/var
// on macOS, a TMPDIR that is a link). It fails the test on an error.
func RealTempDir(t testing.TB) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

// RunWithTempCache runs m with XDG_CACHE_HOME in a temporary directory and returns its exit code,
// so a test that launches a run never makes the scratchpad directory in the real home.
func RunWithTempCache(m *testing.M) int {
	dir, err := os.MkdirTemp("", "cache-home-")
	if err != nil {
		fmt.Fprintln(os.Stderr, "testpath:", err)
		return 1
	}
	defer func() { _ = os.RemoveAll(dir) }()
	if err := os.Setenv(cacheEnv, dir); err != nil {
		fmt.Fprintln(os.Stderr, "testpath:", err)
		return 1
	}
	return m.Run()
}

const cacheEnv = "XDG_CACHE_HOME"

// IsolateCache points XDG_CACHE_HOME at a temporary directory for the test.
func IsolateCache(t *testing.T) {
	t.Helper()
	t.Setenv(cacheEnv, t.TempDir())
}
