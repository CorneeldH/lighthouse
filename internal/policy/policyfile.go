package policy

import (
	"fmt"
	"path/filepath"

	"github.com/BurntSushi/toml"
)

// supportedFormat is the only policy.toml format this version reads.
const supportedFormat = 1

// File is the part of policy.toml this version understands. Unknown keys and tables are ignored.
type File struct {
	Format int
}

// Read parses dir/policy.toml and checks its format.
func Read(dir string) (File, error) {
	path := filepath.Join(dir, "policy.toml")
	var f File
	if _, err := toml.DecodeFile(path, &f); err != nil {
		return File{}, fmt.Errorf("policy.toml in %s: %w", dir, err)
	}
	if f.Format != supportedFormat {
		return File{}, fmt.Errorf("policy.toml in %s: format %d is not supported, want format = %d", dir, f.Format, supportedFormat)
	}
	return f, nil
}
