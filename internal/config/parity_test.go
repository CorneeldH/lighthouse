package config

import (
	"bytes"
	"encoding/json"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

const fixtureDir = "../../tests/pack/fixtures/config"

type expectation struct {
	Args         []string `json:"args"`
	RC           int      `json:"rc"`
	Stdout       string   `json:"stdout"`
	Stderr       *string  `json:"stderr"`
	StderrPrefix *string  `json:"stderr_prefix"`
}

// TestParityWithConfigPy runs the shared fixtures under tests/pack/fixtures/config
// against the reader. It fails when the Go port prints, exits or words an error differently.
func TestParityWithConfigPy(t *testing.T) {
	// The fixtures pin rendering of floats, datetimes and nested tables and cannot carry schema
	// keys, so Run reads them with the tolerant loader.
	old := loadForRun
	loadForRun = LoadTolerant
	t.Cleanup(func() { loadForRun = old })
	cases := runFixtureDirs(t, fixtureDir, "LIGHTHOUSE_HOST_TOML", "host.toml", Run)
	if cases < 100 {
		t.Fatalf("only %d fixture cases under %s", cases, fixtureDir)
	}
}

// runFixtureDirs runs every fixture directory under root as a subtest and returns how many
// there were. The fixture sets differ in the environment variable that names the second file
// and in the function they run.
func runFixtureDirs(t *testing.T, root, envKey, envFile string, run func([]string, io.Writer, io.Writer) int) int {
	t.Helper()
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	cases := 0
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		cases++
		dir, err := filepath.Abs(filepath.Join(root, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		t.Run(entry.Name(), func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join(dir, "expect.json"))
			if err != nil {
				t.Fatal(err)
			}
			var expects []expectation
			if err := json.Unmarshal(raw, &expects); err != nil {
				t.Fatal(err)
			}
			t.Chdir(dir)
			t.Setenv("LIGHTHOUSE_REPO_ROOT", "")
			t.Setenv("LIGHTHOUSE_TOML", "lighthouse.toml")
			t.Setenv(envKey, envFile)
			for _, want := range expects {
				checkExpectation(t, want, run)
			}
		})
	}
	return cases
}

// checkExpectation runs one expectation and compares rc, stdout and stderr.
func checkExpectation(t *testing.T, want expectation, run func([]string, io.Writer, io.Writer) int) {
	t.Helper()
	var out, errOut bytes.Buffer
	rc := run(want.Args, &out, &errOut)
	name := strings.Join(want.Args, " ")
	if rc != want.RC {
		t.Errorf("%s: rc = %d, want %d (stderr %q)", name, rc, want.RC, errOut.String())
	}
	if out.String() != want.Stdout {
		t.Errorf("%s: stdout = %q, want %q", name, out.String(), want.Stdout)
	}
	switch {
	case want.StderrPrefix != nil:
		if !strings.HasPrefix(errOut.String(), *want.StderrPrefix) {
			t.Errorf("%s: stderr = %q, want prefix %q", name, errOut.String(), *want.StderrPrefix)
		}
	case want.Stderr != nil:
		if errOut.String() != *want.Stderr {
			t.Errorf("%s: stderr = %q, want %q", name, errOut.String(), *want.Stderr)
		}
	default:
		t.Fatalf("%s: expect.json has neither stderr nor stderr_prefix", name)
	}
}

// TestFixturesCoverEveryKey fails when a key the reader knows (schema, defaults, base and host
// keys) is asked for by no fixture, or no fixture asks for a key under an option prefix.
func TestFixturesCoverEveryKey(t *testing.T) {
	covered := coveredKeys(t)
	known := knownKeys()
	var missing []string
	for key := range known {
		if !covered[key] {
			missing = append(missing, key)
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Errorf("no fixture under %s asks for %q", fixtureDir, missing)
	}
	for _, prefix := range optionPrefixes {
		found := false
		for key := range covered {
			if strings.HasPrefix(key, prefix) {
				found = true
			}
		}
		if !found {
			t.Errorf("no fixture asks for a key under %q", prefix)
		}
	}
}

// coveredKeys lists the keys (first arguments) the config fixtures ask for.
func coveredKeys(t *testing.T) map[string]bool {
	t.Helper()
	entries, err := os.ReadDir(fixtureDir)
	if err != nil {
		t.Fatal(err)
	}
	covered := map[string]bool{}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(fixtureDir, entry.Name(), "expect.json"))
		if err != nil {
			t.Fatal(err)
		}
		var expects []expectation
		if err := json.Unmarshal(raw, &expects); err != nil {
			t.Fatalf("%s: %v", entry.Name(), err)
		}
		for _, e := range expects {
			if len(e.Args) > 0 {
				covered[e.Args[0]] = true
			}
		}
	}
	return covered
}

// knownKeys lists the keys the reader knows: schema, defaults, base and host keys.
func knownKeys() map[string]bool {
	known := map[string]bool{}
	for _, s := range schema {
		known[s.key] = true
	}
	for key := range defaults {
		known[key] = true
	}
	for _, key := range append(append([]string{}, baseKeys...), hostKeys...) {
		known[key] = true
	}
	return known
}

func TestFormatFloat(t *testing.T) {
	tests := []struct {
		in   float64
		want string
	}{
		{123456789.0, "123456789.0"},
		{1e16, "1e+16"},
		{1e-5, "1e-05"},
		{math.Inf(1), "inf"},
		{math.Inf(-1), "-inf"},
		{math.NaN(), "nan"},
		{0.0001, "0.0001"},
		{1.5, "1.5"},
		{math.Copysign(0, -1), "-0.0"},
		{0, "0.0"},
		{100, "100.0"},
		{1e15, "1000000000000000.0"},
		{1.5e16, "1.5e+16"},
		{1.2345678901234568e17, "1.2345678901234568e+17"},
		{5e-324, "5e-324"},
		{0.00012345, "0.00012345"},
		{-2.5e-7, "-2.5e-07"},
		{1e100, "1e+100"},
	}
	for _, tt := range tests {
		if got := FormatFloat(tt.in); got != tt.want {
			t.Errorf("FormatFloat(%v) = %q, want %q", tt.in, got, tt.want)
		}
	}
}
