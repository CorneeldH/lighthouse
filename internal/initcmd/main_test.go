package initcmd

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// realClaudeDir is ~/.claude of the user running the tests, resolved before TestMain points
// CLAUDE_CONFIG_DIR away from it.
var realClaudeDir string

// TestMain points CLAUDE_CONFIG_DIR at an empty temporary directory for the whole package: a test
// that leaves Options.UserSettings nil then reads and writes there, never the real ~/.claude.
func TestMain(m *testing.M) {
	if home, err := os.UserHomeDir(); err == nil {
		realClaudeDir = filepath.Join(home, ".claude")
	}
	dir, err := os.MkdirTemp("", "initcmd-claude-")
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := os.Setenv("CLAUDE_CONFIG_DIR", dir); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

// underRealClaude reports whether path lies in the real ~/.claude.
func underRealClaude(path string) bool {
	if realClaudeDir == "" {
		return false
	}
	rel, err := filepath.Rel(realClaudeDir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// Red when the default user settings path of a test run resolves into the real ~/.claude: then a
// test that leaves Options.UserSettings nil would touch the user's own settings.
func TestUserSettingsPath_neverRealHomeInTests(t *testing.T) {
	path, err := userSettingsPath(Options{})
	if err != nil {
		t.Fatal(err)
	}
	if underRealClaude(path) {
		t.Fatalf("user settings resolve to %s, under the real %s", path, realClaudeDir)
	}
	if want := filepath.Join(os.Getenv("CLAUDE_CONFIG_DIR"), "settings.json"); path != want {
		t.Errorf("path = %s, want %s", path, want)
	}
}
