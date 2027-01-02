package designmetrics

import (
	"os"
	"path/filepath"
	"testing"
)

// TestOwnConfigHasImportContracts guards the import contracts of lighthouse's own lighthouse.toml:
// at least one contract is declared and every path it names is a directory in the repo.
func TestOwnConfigHasImportContracts(t *testing.T) {
	root := filepath.Join("..", "..")
	cfg, err := LoadConfig(root)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if len(cfg.Contracts) < 1 {
		t.Fatalf("contracts = %d, want at least 1", len(cfg.Contracts))
	}
	for _, c := range cfg.Contracts {
		var paths []string
		paths = append(paths, c.Layers...)
		paths = append(paths, c.From...)
		paths = append(paths, c.To...)
		for _, p := range paths {
			info, err := os.Stat(filepath.Join(root, p))
			if err != nil || !info.IsDir() {
				t.Errorf("contract %q: path %q is not a directory (%v)", c.Name, p, err)
			}
		}
	}
}
