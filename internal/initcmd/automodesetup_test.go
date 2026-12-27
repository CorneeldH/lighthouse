package initcmd

import (
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/settings"
)

// Red if init stops turning the auto-mode-setup dialog off in a fresh repo or does not record the key.
func TestInitTurnsAutoModeSetupOff(t *testing.T) {
	isolateMemory(t)
	root := newRepo(t)
	if r := initMemory(t, root, "light", nil); r.code != 0 {
		t.Fatalf("code %d: %s %s", r.code, r.out, r.err)
	}
	if got := read(t, root, ".claude/settings.json"); !strings.Contains(got, `"`+settings.AutoModeSetupSkill+`": "off"`) {
		t.Errorf("settings.json lacks skillOverrides auto-mode-setup off:\n%s", got)
	}
	if got := read(t, root, ".lighthouse/created.toml"); !strings.Contains(got, autoModeSetupKey) {
		t.Errorf("created.toml lacks %s:\n%s", autoModeSetupKey, got)
	}
}

// Red if init overrides a value the project set for auto-mode-setup, drops another skill
// override, or records a key it did not add.
func TestInitKeepsAutoModeSetupChoiceAndOtherOverrides(t *testing.T) {
	isolateMemory(t)
	root := newRepo(t)
	write(t, root, ".claude/settings.json", `{"skillOverrides": {"auto-mode-setup": "on", "other": "off"}}`+"\n")
	if r := initMemory(t, root, "light", nil); r.code != 0 {
		t.Fatalf("code %d: %s %s", r.code, r.out, r.err)
	}
	got := read(t, root, ".claude/settings.json")
	for _, want := range []string{`"auto-mode-setup": "on"`, `"other": "off"`} {
		if !strings.Contains(got, want) {
			t.Errorf("settings.json lacks %s:\n%s", want, got)
		}
	}
	if c := read(t, root, ".lighthouse/created.toml"); strings.Contains(c, autoModeSetupKey) {
		t.Errorf("created.toml names %s although it existed:\n%s", autoModeSetupKey, c)
	}
}
