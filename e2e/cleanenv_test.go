//go:build e2e

package e2e

import (
	"strings"
	"testing"
)

// A production change that fails this test: cleanEnv passing CODEX_HOME through again.
func TestCleanEnvDropsCodexHome(t *testing.T) {
	t.Setenv("CODEX_HOME", t.TempDir())
	for _, kv := range cleanEnv() {
		if strings.HasPrefix(kv, "CODEX_HOME=") {
			t.Fatalf("cleanEnv keeps %q", kv)
		}
	}
}
