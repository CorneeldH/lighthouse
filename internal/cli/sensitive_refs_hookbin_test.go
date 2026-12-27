package cli

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
)

// The lighthouse binary of the pre-push tests (sensitive_refs_hook_test.go), outside their unix
// build tag so TestMain can remove it on every platform.

var (
	hookBuildOnce sync.Once
	hookBuildDir  string
	hookBuildErr  error
)

// hookBinDir builds the lighthouse binary once per test run, for the `_lh_bin` lookup on the PATH,
// and returns its directory; TestMain removes it (removeHookBin).
func hookBinDir(t *testing.T) string {
	t.Helper()
	hookBuildOnce.Do(func() {
		dir, err := os.MkdirTemp("", "lh-bin-")
		if err != nil {
			hookBuildErr = err
			return
		}
		hookBuildDir = dir
		out, err := exec.Command("go", "build", "-o", filepath.Join(dir, "lighthouse"), "github.com/CorneeldH/lighthouse/cmd/lighthouse").CombinedOutput()
		if err != nil {
			hookBuildErr = errors.New(err.Error() + "\n" + string(out))
		}
	})
	if hookBuildErr != nil {
		t.Fatalf("go build: %v", hookBuildErr)
	}
	return hookBuildDir
}

// removeHookBin removes the binary hookBinDir built, if any.
func removeHookBin() {
	if hookBuildDir != "" {
		_ = os.RemoveAll(hookBuildDir)
	}
}
