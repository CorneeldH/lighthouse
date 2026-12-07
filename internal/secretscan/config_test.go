package secretscan

import (
	"os"
	"path/filepath"
	"testing"
)

func TestConfigPathExistingFile(t *testing.T) {
	dir := t.TempDir()
	own := filepath.Join(dir, ".gitleaks.toml")
	if err := os.WriteFile(own, []byte("title = \"own\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	path, cleanup, err := ConfigPath(dir)
	if err != nil {
		t.Fatal(err)
	}
	if path != own {
		t.Fatalf("path = %q, want %q", path, own)
	}
	cleanup()
	if _, err := os.Stat(own); err != nil {
		t.Fatalf("cleanup removed the repo config: %v", err)
	}
}

func TestConfigPathMissingFileFallsBack(t *testing.T) {
	dir := t.TempDir()
	path, cleanup, err := ConfigPath(dir)
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != DefaultConfig {
		t.Fatalf("content = %q, want %q", got, DefaultConfig)
	}
	cleanup()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("temp file still present after cleanup: %v", err)
	}
}

func TestConfigPathDirectoryIsError(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, ".gitleaks.toml"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ConfigPath(dir); err == nil {
		t.Fatal("want an error for a directory named .gitleaks.toml")
	}
}
