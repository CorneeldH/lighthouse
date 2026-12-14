package versionskew

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCompare(t *testing.T) {
	tests := []struct {
		name         string
		repo, binary string
		want         Relation
	}{
		{"equal", "v0.41.2", "v0.41.2", Same},
		{"repo older", "v0.40.0", "v0.41.2", RepoOlder},
		{"repo newer", "v0.43.0", "v0.41.2", RepoNewer},
		{"repo newer patch", "v0.41.3", "v0.41.2", RepoNewer},
		{"repo newer major", "v1.0.0", "v0.99.99", RepoNewer},
		{"numeric not lexical", "v0.9.0", "v0.10.0", RepoOlder},
		{"dev on the left", "dev", "v0.41.2", Same},
		{"dev on the right", "v0.43.0", "dev", Same},
		{"both dev", "dev", "dev", Same},
		{"empty repo", "", "v0.41.2", Same},
		{"empty binary", "v0.41.2", "", Same},
		{"no v prefix", "0.43", "v0.41.2", Same},
		{"no v prefix on the right", "v0.43.0", "0.41.2", Same},
		{"invalid repo", "v0.43", "v0.41.2", Same},
		{"rc older than release", "v0.43.0-rc.1", "v0.43.0", RepoOlder},
		{"release newer than rc", "v0.43.0", "v0.43.0-rc.1", RepoNewer},
		{"dev older than release", "v0.43.0-dev.3", "v0.43.0", RepoOlder},
		{"dev older than rc", "v0.43.0-dev.9", "v0.43.0-rc.1", RepoOlder},
		{"rc newer than dev", "v0.43.0-rc.1", "v0.43.0-dev.9", RepoNewer},
		{"rc numeric order", "v0.43.0-rc.10", "v0.43.0-rc.2", RepoNewer},
		{"dev numeric order", "v0.43.0-dev.2", "v0.43.0-dev.10", RepoOlder},
		{"equal prerelease", "v0.43.0-rc.1", "v0.43.0-rc.1", Same},
		{"prerelease of newer core", "v0.44.0-dev.1", "v0.43.0", RepoNewer},
		{"unknown prerelease label", "v0.43.0-beta.1", "v0.41.2", Same},
		{"leading zero", "v0.043.0", "v0.41.2", Same},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Compare(tt.repo, tt.binary); got != tt.want {
				t.Errorf("Compare(%q, %q) = %v, want %v", tt.repo, tt.binary, got, tt.want)
			}
		})
	}
}

func TestRepoVersion(t *testing.T) {
	write := func(t *testing.T, content string) string {
		t.Helper()
		dir := t.TempDir()
		if err := os.MkdirAll(filepath.Join(dir, ".lighthouse"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, ".lighthouse", "manifest.toml"), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	tests := []struct {
		name string
		dir  func(t *testing.T) string
		want string
	}{
		{"valid", func(t *testing.T) string { return write(t, "version = \"v0.43.0\"\n") }, "v0.43.0"},
		{"extra unknown keys", func(t *testing.T) string {
			return write(t, "version = \"v0.43.0\"\nfuture = 1\n[[unit]]\nname = \"x\"\n")
		}, "v0.43.0"},
		{"missing file", func(t *testing.T) string { return t.TempDir() }, ""},
		{"broken toml", func(t *testing.T) string { return write(t, "version = \n[[") }, ""},
		{"no version", func(t *testing.T) string { return write(t, "other = 1\n") }, ""},
		{"version of wrong type", func(t *testing.T) string { return write(t, "version = 3\n") }, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := RepoVersion(tt.dir(t)); got != tt.want {
				t.Errorf("RepoVersion = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestMessage(t *testing.T) {
	got := Message("v0.43.0", "v0.41.2")
	want := "lighthouse.toml: repo draait v0.43.0, deze binary is v0.41.2: lighthouse self-update"
	if got != want {
		t.Errorf("Message = %q, want %q", got, want)
	}
}
