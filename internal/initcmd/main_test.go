package initcmd

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// protectedClaudeDirs are the Claude config directories of the developer running the tests:
// ~/.claude and the CLAUDE_CONFIG_DIR set before TestMain points it away from them.
var protectedClaudeDirs []string

// originalClaudeConfigDir is CLAUDE_CONFIG_DIR as the developer set it, "" when unset.
var originalClaudeConfigDir = os.Getenv("CLAUDE_CONFIG_DIR")

// TestMain points CLAUDE_CONFIG_DIR at an empty temporary directory for the whole package: a test
// that leaves Options.UserSettings nil then reads and writes there, never the real ~/.claude.
func TestMain(m *testing.M) {
	if home, err := os.UserHomeDir(); err == nil {
		protectedClaudeDirs = append(protectedClaudeDirs, filepath.Join(home, ".claude"))
	}
	if originalClaudeConfigDir != "" {
		protectedClaudeDirs = append(protectedClaudeDirs, originalClaudeConfigDir)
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

// underRealClaude reports whether path lies in a protected Claude config directory.
func underRealClaude(path string) bool {
	for _, dir := range protectedClaudeDirs {
		if within(dir, path) {
			return true
		}
	}
	return false
}

func within(dir, path string) bool {
	rel, err := filepath.Rel(dir, path)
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
		t.Fatalf("user settings resolve to %s, under one of %v", path, protectedClaudeDirs)
	}
	if want := filepath.Join(os.Getenv("CLAUDE_CONFIG_DIR"), "settings.json"); path != want {
		t.Errorf("path = %s, want %s", path, want)
	}
}

// Red when the developer's own CLAUDE_CONFIG_DIR, or ~/.claude, is not guarded.
func TestUnderRealClaude_guardsTheDevelopersDirs(t *testing.T) {
	if originalClaudeConfigDir != "" && !underRealClaude(filepath.Join(originalClaudeConfigDir, "settings.json")) {
		t.Errorf("the original CLAUDE_CONFIG_DIR %s is not protected", originalClaudeConfigDir)
	}
	if home, err := os.UserHomeDir(); err == nil && !underRealClaude(filepath.Join(home, ".claude", "settings.json")) {
		t.Error("~/.claude is not protected")
	}
	if underRealClaude(filepath.Join(os.TempDir(), "elsewhere", "settings.json")) {
		t.Error("a path outside the protected dirs counts as protected")
	}
}
