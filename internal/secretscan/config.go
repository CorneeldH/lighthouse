package secretscan

import (
	"fmt"
	"os"
	"path/filepath"
)

// DefaultConfig is the gitleaks config used when the repository has no .gitleaks.toml.
const DefaultConfig = "[extend]\nuseDefault = true\n"

// ConfigPath returns the .gitleaks.toml of toplevel with a no-op cleanup, or, when it is absent, a temporary file
// holding DefaultConfig whose cleanup removes it. A .gitleaks.toml that is not a regular file is an error.
func ConfigPath(toplevel string) (string, func(), error) {
	own := filepath.Join(toplevel, ".gitleaks.toml")
	info, err := os.Stat(own)
	switch {
	case err == nil:
		if !info.Mode().IsRegular() {
			return "", nil, fmt.Errorf("%s is not a regular file", own)
		}
		return own, func() {}, nil
	case !os.IsNotExist(err):
		return "", nil, err
	}
	f, err := os.CreateTemp("", "gitleaks-*.toml")
	if err != nil {
		return "", nil, err
	}
	name := f.Name()
	_, werr := f.WriteString(DefaultConfig)
	cerr := f.Close()
	if werr != nil || cerr != nil {
		_ = os.Remove(name)
		if werr != nil {
			return "", nil, werr
		}
		return "", nil, cerr
	}
	return name, func() { _ = os.Remove(name) }, nil
}
