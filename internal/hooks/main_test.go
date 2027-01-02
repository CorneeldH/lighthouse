package hooks

import (
	"os"
	"testing"
)

// TestMain points the state directory at a temporary one and leaves any controller run: every
// hook run is recorded, and a test must never write into the real state or run directory.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "lighthouse-test-state-")
	if err != nil {
		panic(err)
	}
	_ = os.Setenv("XDG_STATE_HOME", dir)
	_ = os.Setenv("LIGHTHOUSE_STATE_DIR", "")
	_ = os.Setenv("LIGHTHOUSE_CONTROLLER_RUN", "")
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}
