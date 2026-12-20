package cli

import (
	"os"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/store"
	"github.com/CorneeldH/lighthouse/internal/web"
)

// TestMain points the state directory at a temporary one: a forge opened with os.Getenv opens
// the forge cache there, and a test must never write into the real one.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "lighthouse-test-state-")
	if err != nil {
		panic(err)
	}
	_ = os.Setenv("XDG_STATE_HOME", dir)
	inspectUI = func() web.Info { return web.Info{Status: web.StatusUnknown} } // no local dist stamp
	store.FreshFromTemplate = true
	forge.RetryBackoff = 0 // a read that gets a 502 retries at once
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}
