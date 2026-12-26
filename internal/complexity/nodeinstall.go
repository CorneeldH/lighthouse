package complexity

import (
	"crypto/sha256"
	_ "embed" // the measurement set manifest and lockfile
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// The files are not named package.json on purpose: a tracked package.json counts as a Node root.
var (
	//go:embed eslint/measure/measure-package.json
	measurePackage []byte
	//go:embed eslint/measure/measure-package-lock.json
	measureLock []byte
)

const completeMarker = ".complete"

// cacheRoot is the lighthouse cache directory: Env.CacheDir, else $XDG_CACHE_HOME/lighthouse,
// else $HOME/.cache/lighthouse. A relative XDG_CACHE_HOME is invalid by the XDG spec and ignored:
// it would put the cache in the working directory, often the user's repo.
func cacheRoot(env Env) (string, error) {
	if env.CacheDir != "" {
		return env.CacheDir, nil
	}
	if x := os.Getenv("XDG_CACHE_HOME"); filepath.IsAbs(x) {
		return filepath.Join(x, "lighthouse"), nil
	}
	if h := os.Getenv("HOME"); h != "" {
		return filepath.Join(h, ".cache", "lighthouse"), nil
	}
	return "", errors.New("no cache directory: set XDG_CACHE_HOME (an absolute path) or HOME")
}

// measureSetComplete says that dir holds a finished install, not only a marker.
func measureSetComplete(dir string) bool {
	for _, f := range []string{completeMarker, filepath.Join("node_modules", "eslint", "package.json")} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			return false
		}
	}
	return true
}

// ensureMeasureSet returns the directory with the node_modules of the embedded measurement set,
// installing it with npm ci on first use. The install runs in a sibling temp directory and is
// renamed into place, so a concurrent run never sees half an install.
func ensureMeasureSet(env Env) (string, error) {
	root, err := cacheRoot(env)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(measureLock)
	base := filepath.Join(root, "node-measure")
	dir := filepath.Join(base, hex.EncodeToString(sum[:])[:16])
	if measureSetComplete(dir) {
		return dir, nil
	}
	if _, err := env.LookPath("npm"); err != nil {
		return "", errors.New("npm is not on PATH, needed to install the measurement set; install Node.js")
	}
	if err := os.MkdirAll(base, 0o755); err != nil {
		return "", err
	}
	tmp, err := os.MkdirTemp(base, "install-")
	if err != nil {
		return "", err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	if err := installMeasureSet(env, tmp); err != nil {
		return "", err
	}
	if err := promoteMeasureSet(tmp, dir); err != nil {
		return "", err
	}
	if !measureSetComplete(dir) {
		return "", fmt.Errorf("the measurement set in %s is incomplete after npm ci; remove it and retry", dir)
	}
	return dir, nil
}

// promoteMeasureSet renames the finished install tmp to dir. An incomplete dir from an earlier
// run is replaced; a complete one from a concurrent run wins.
func promoteMeasureSet(tmp, dir string) error {
	if !measureSetComplete(dir) {
		if err := os.RemoveAll(dir); err != nil {
			return err
		}
	}
	if err := os.Rename(tmp, dir); err != nil && !measureSetComplete(dir) {
		return err
	}
	return nil
}

// installMeasureSet writes the manifest and lockfile into dir, runs npm ci there and, only after
// exit 0, writes the marker. --include=dev installs the pins, which are devDependencies, also under
// NODE_ENV=production or omit=dev in the user's npmrc.
func installMeasureSet(env Env, dir string) error {
	for name, data := range map[string][]byte{"package.json": measurePackage, "package-lock.json": measureLock} {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			return err
		}
	}
	_, stderr, code, err := env.exec(dir, []string{"npm", "ci", "--include=dev", "--ignore-scripts", "--no-audit", "--no-fund"}, nil)
	if err != nil {
		return fmt.Errorf("installing the measurement set: %w", err)
	}
	if code != 0 {
		first, _, _ := strings.Cut(strings.TrimSpace(string(stderr)), "\n")
		return fmt.Errorf("npm ci for the measurement set exited %d: %s", code, first)
	}
	return os.WriteFile(filepath.Join(dir, completeMarker), nil, 0o644)
}
