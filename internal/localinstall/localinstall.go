// Package localinstall knows the files of a local install (`lighthouse init --local`, #1065):
// lighthouse keeps git status clean there, so it writes the hook registrations and the
// instruction blocks to the files Claude Code reads but git does not track. Every reader of
// those files asks this package which one holds them in a repository.
package localinstall

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/CorneeldH/lighthouse/internal/config"
)

const (
	// Key is the lighthouse.toml key that marks a local install.
	Key = "init.local"
	// Settings is where a local install registers its hooks and permissions.
	Settings = ".claude/settings.local.json"
	// SharedSettings is where a normal install registers them: the settings file of the project.
	SharedSettings = ".claude/settings.json"
	// Instructions is where a local install puts its instruction blocks, in place of AGENTS.md.
	Instructions = "CLAUDE.local.md"
	configFile   = "lighthouse.toml"
)

// Enabled reports whether lighthouse.toml under root sets the local install key to true. A
// missing file or key is false with a nil error; a file that cannot be read or parsed is an
// error.
func Enabled(root string) (bool, error) {
	data, err := os.ReadFile(filepath.Join(root, configFile))
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	cfg, err := config.ParseTolerant(data, configFile)
	if err != nil {
		return false, err
	}
	v, err := config.Lookup(cfg, Key)
	if errors.Is(err, config.ErrNotSet) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	b, _ := v.(bool)
	return b, nil
}

// SettingsPath is the settings file, relative to root, that holds the lighthouse hooks of the
// repository: Settings for a local install, SharedSettings otherwise. A lighthouse.toml that
// cannot be read counts as a normal install; the readers of that file report it themselves.
func SettingsPath(root string) string {
	if on, err := Enabled(root); err == nil && on {
		return Settings
	}
	return SharedSettings
}
