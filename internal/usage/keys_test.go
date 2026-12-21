package usage

import (
	"maps"
	"os"
	"path/filepath"
	"testing"
)

// A new field in the [usage] struct of LoadConfig changes ConfigKeys, so this literal goes red
// until the settings inventory knows the key too.
func TestConfigKeysMatchLoader(t *testing.T) {
	want := map[string]string{
		"usage.halt_pct_session":  "int",
		"usage.halt_pct_week":     "int",
		"usage.cache_ttl_seconds": "int",
	}
	if got := ConfigKeys(); !maps.Equal(got, want) {
		t.Errorf("ConfigKeys() = %v, want %v", got, want)
	}
}

func TestCheckConfigRanges(t *testing.T) {
	cases := []struct {
		text string
		ok   bool
	}{
		{"[usage]\nhalt_pct_session = 1\nhalt_pct_week = 100\ncache_ttl_seconds = 0\n", true},
		{"", true},
		{"[usage]\nhalt_pct_session = 0\n", false},
		{"[usage]\nhalt_pct_session = 101\n", false},
		{"[usage]\nhalt_pct_week = 0\n", false},
		{"[usage]\nhalt_pct_week = 500\n", false},
		{"[usage]\ncache_ttl_seconds = -1\n", false},
		{"[usage]\ncache_ttl_seconds = \"x\"\n", false},
	}
	for _, c := range cases {
		path := filepath.Join(t.TempDir(), "host.toml")
		if err := os.WriteFile(path, []byte(c.text), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := CheckConfig(path); (err == nil) != c.ok {
			t.Errorf("CheckConfig(%q) = %v, want ok=%v", c.text, err, c.ok)
		}
	}
}
