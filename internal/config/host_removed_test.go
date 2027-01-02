package config

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func writeHostToml(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "host.toml")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadHostRecordsRemovedSwapKey(t *testing.T) {
	h, err := LoadHost(writeHostToml(t, "[host]\nname = \"box\"\ngate_min_swap_free_gb = 4\n"))
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"gate_min_swap_free_gb"}; !slices.Equal(h.RemovedKeys, want) {
		t.Errorf("RemovedKeys = %v, want %v", h.RemovedKeys, want)
	}
}

func TestLoadHostRemovedSwapKeyAnyValue(t *testing.T) {
	for _, v := range []string{"-1", `"x"`, "0"} {
		h, err := LoadHost(writeHostToml(t, "[host]\nname = \"box\"\ngate_min_swap_free_gb = "+v+"\n"))
		if err != nil {
			t.Errorf("value %s: %v", v, err)
			continue
		}
		if len(h.RemovedKeys) != 1 {
			t.Errorf("value %s: RemovedKeys = %v", v, h.RemovedKeys)
		}
	}
}

func TestLoadHostWithoutRemovedKey(t *testing.T) {
	h, err := LoadHost(writeHostToml(t, "[host]\nname = \"box\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(h.RemovedKeys) != 0 {
		t.Errorf("RemovedKeys = %v, want none", h.RemovedKeys)
	}
}

func TestHostRemovedKeysWithoutHostToml(t *testing.T) {
	t.Setenv("LIGHTHOUSE_HOST_TOML", filepath.Join(t.TempDir(), "absent.toml"))
	got, err := HostRemovedKeys()
	if got != nil || err != nil {
		t.Errorf("HostRemovedKeys() = %v, %v; want nil, nil", got, err)
	}
}

func TestHostRemovedKeysReadsHostToml(t *testing.T) {
	t.Setenv("LIGHTHOUSE_HOST_TOML", writeHostToml(t, "[host]\nname = \"box\"\ngate_min_swap_free_gb = 2\n"))
	got, err := HostRemovedKeys()
	if err != nil || !slices.Equal(got, []string{"gate_min_swap_free_gb"}) {
		t.Errorf("HostRemovedKeys() = %v, %v", got, err)
	}
}

func TestHostValueSwapKeyIsUnknown(t *testing.T) {
	if IsKnownKey("host.gate_min_swap_free_gb") {
		t.Error("host.gate_min_swap_free_gb is still a known key")
	}
}
