package config

import (
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestHostKeysKinds(t *testing.T) {
	want := map[string]string{
		"host.name":                      "str",
		"host.tailscale_ip":              "str",
		"host.controller":                "bool",
		"host.gate_slice":                "str",
		"host.scan_memory_max":           "str",
		"host.scan_cpu_quota":            "str",
		"host.gate_slots":                "int",
		"host.gate_min_mem_available_gb": "float",
	}
	if got := HostKeys(); !maps.Equal(got, want) {
		t.Errorf("HostKeys() = %v, want %v", got, want)
	}
	if got := slices.Sorted(maps.Keys(HostKeys())); !slices.Equal(got, slices.Sorted(slices.Values(hostKeys))) {
		t.Errorf("HostKeys() names %v, hostKeys names %v", got, hostKeys)
	}
}

// TestHostKeysCoverLoadHost sets every key of HostKeys in one host.toml and requires every field
// of Host to be filled: a new field that LoadHost reads from a key outside HostKeys stays zero.
func TestHostKeysCoverLoadHost(t *testing.T) {
	samples := map[string]string{
		"host.name":                      `"box"`,
		"host.tailscale_ip":              `"100.64.0.1"`,
		"host.controller":                `true`,
		"host.gate_slice":                `"gate.slice"`,
		"host.scan_memory_max":           `"2G"`,
		"host.scan_cpu_quota":            `"200%"`,
		"host.gate_slots":                `2`,
		"host.gate_min_mem_available_gb": `1.5`,
	}
	var b strings.Builder
	b.WriteString("[host]\n")
	for key := range HostKeys() {
		v, ok := samples[key]
		if !ok {
			t.Fatalf("no sample value for %s", key)
		}
		b.WriteString(strings.TrimPrefix(key, "host.") + " = " + v + "\n")
	}
	path := filepath.Join(t.TempDir(), "host.toml")
	if err := os.WriteFile(path, []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	h, err := LoadHost(path)
	if err != nil {
		t.Fatal(err)
	}
	v := reflect.ValueOf(*h)
	for i := range v.NumField() {
		// RemovedKeys is filled from removedHostKeys, not from HostKeys: no key of HostKeys is removed.
		if v.Type().Field(i).Name == "RemovedKeys" {
			continue
		}
		if v.Field(i).IsZero() {
			t.Errorf("Host.%s stays zero: its key is missing from HostKeys", v.Type().Field(i).Name)
		}
	}
}

func TestHostPolicySource(t *testing.T) {
	body := "[host]\nname = \"box\"\n[policy]\nsource = \"github:acme/policy\"\n"
	path := writeHostToml(t, body)
	if _, err := LoadHost(path); err != nil {
		t.Fatal(err)
	}
	got, err := HostPolicySource(path)
	if err != nil || got != "github:acme/policy" {
		t.Errorf("HostPolicySource = %q, %v", got, err)
	}
	if got, err := HostPolicySource(writeHostToml(t, "[host]\nname = \"box\"\n")); err != nil || got != "" {
		t.Errorf("without [policy]: %q, %v", got, err)
	}
	if got, err := HostPolicySource(filepath.Join(t.TempDir(), "none.toml")); err != nil || got != "" {
		t.Errorf("missing file: %q, %v", got, err)
	}
}
