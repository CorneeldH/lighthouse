package localinstall

import (
	"os"
	"path/filepath"
	"testing"
)

// Class: pure function over a file. At risk: a reader of the hook registrations looking in the
// wrong settings file, so a local install reads as one without hooks.
func TestSettingsPath(t *testing.T) {
	for _, tc := range []struct {
		name, toml string // "" toml: no lighthouse.toml
		want       string
		wantOn     bool
		wantErr    bool
	}{
		{"no lighthouse.toml", "", ".claude/settings.json", false, false},
		{"no init table", "[project]\nlanguage = \"en\"\n", ".claude/settings.json", false, false},
		{"local true", "[init]\nlocal = true\n", ".claude/settings.local.json", true, false},
		{"local false", "[init]\nlocal = false\n", ".claude/settings.json", false, false},
		{"broken toml", "[init\n", ".claude/settings.json", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			if tc.toml != "" {
				if err := os.WriteFile(filepath.Join(root, "lighthouse.toml"), []byte(tc.toml), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if got := SettingsPath(root); got != tc.want {
				t.Errorf("SettingsPath = %q, want %q", got, tc.want)
			}
			on, err := Enabled(root)
			if on != tc.wantOn || (err != nil) != tc.wantErr {
				t.Errorf("Enabled = %v, %v; want %v, error %v", on, err, tc.wantOn, tc.wantErr)
			}
		})
	}
}
