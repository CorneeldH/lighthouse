package usage

import (
	"maps"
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
