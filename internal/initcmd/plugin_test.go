package initcmd

import (
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/settings"
)

const pluginKey = "enabledPlugins." + settings.SuperpowersPlugin

func settingsHasPlugin(t *testing.T, root, want string) {
	t.Helper()
	got := read(t, root, ".claude/settings.json")
	if !strings.Contains(got, `"`+settings.SuperpowersPlugin+`": `+want) {
		t.Errorf("settings.json lacks %s: %s:\n%s", settings.SuperpowersPlugin, want, got)
	}
}

// Red if init stops enabling superpowers in a fresh repo or does not record the key.
func TestInitEnablesSuperpowers(t *testing.T) {
	isolateMemory(t)
	root := newRepo(t)
	if r := initMemory(t, root, "light", nil); r.code != 0 {
		t.Fatalf("code %d: %s %s", r.code, r.out, r.err)
	}
	settingsHasPlugin(t, root, "true")
	if got := read(t, root, ".lighthouse/created.toml"); !strings.Contains(got, pluginKey) {
		t.Errorf("created.toml lacks %s:\n%s", pluginKey, got)
	}
}

// Red if --upgrade no longer adds the plugin to a settings.json that has no enabledPlugins.
func TestUpgradeAddsSuperpowers(t *testing.T) {
	isolateMemory(t)
	root := newRepo(t)
	if r := initMemory(t, root, "light", nil); r.code != 0 {
		t.Fatalf("init: code %d: %s %s", r.code, r.out, r.err)
	}
	// Drop only the plugin, so the hook units stay as they were installed.
	was := read(t, root, ".claude/settings.json")
	gone := strings.Replace(was, `"`+settings.SuperpowersPlugin+`": true`, ``, 1)
	if gone == was {
		t.Fatalf("init wrote no plugin:\n%s", was)
	}
	write(t, root, ".claude/settings.json", gone)
	r := initMemory(t, root, "light", func(o *Options) { o.Upgrade = true })
	if r.code != 0 {
		t.Fatalf("code %d: %s %s", r.code, r.out, r.err)
	}
	settingsHasPlugin(t, root, "true")
}

// Red if init overrides a choice the project made, or records a key it did not add.
func TestUpgradeKeepsExistingPluginValue(t *testing.T) {
	isolateMemory(t)
	root := newRepo(t)
	write(t, root, ".claude/settings.json", `{"enabledPlugins": {"`+settings.SuperpowersPlugin+`": false}}`+"\n")
	r := initMemory(t, root, "light", nil)
	if r.code != 0 {
		t.Fatalf("code %d: %s %s", r.code, r.out, r.err)
	}
	settingsHasPlugin(t, root, "false")
	if got := read(t, root, ".lighthouse/created.toml"); strings.Contains(got, pluginKey) {
		t.Errorf("created.toml names %s although it existed:\n%s", pluginKey, got)
	}
}

// Red if a second init run changes anything.
func TestInitIdempotent(t *testing.T) {
	isolateMemory(t)
	root := newRepo(t)
	if r := initMemory(t, root, "light", nil); r.code != 0 {
		t.Fatalf("code %d: %s %s", r.code, r.out, r.err)
	}
	r := initMemory(t, root, "light", func(o *Options) { o.Upgrade = true })
	if r.code != 0 || r.out != "No changes.\n" {
		t.Errorf("second run: rc %d\n%s\n%s", r.code, r.out, r.err)
	}
}
