package settingspr

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/flock"
	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/projectconfig"
	"github.com/CorneeldH/lighthouse/internal/usage"
)

// ErrBusy reports that another change holds the lock: of host.toml, or of the repository.
var ErrBusy = errors.New("settings are being changed elsewhere; try again")

// ErrInvalid reports a key or value that is refused: unknown, never editable, or a text the
// readers of the file reject.
var ErrInvalid = errors.New("invalid setting")

// newHostMode is the mode of a host.toml that SetHost creates.
const newHostMode = 0o600

// SetHost sets key of the host.toml at path to value, or removes it with unset. It refuses a
// key no reader knows, a key that is never editable (commands, tokens and their paths) and a
// table. It holds a lock beside host.toml, follows a symlink to its target, keeps the mode,
// and replaces the file only after every reader of host.toml loads the new text: a refused
// change leaves the file as it was.
func SetHost(path, key string, value any, unset bool) error {
	kind, err := writableHostKey(key)
	if err != nil {
		return err
	}
	target, err := resolveHost(path)
	if err != nil {
		return err
	}
	lock, err := flock.TryLock(target + ".lock")
	if err != nil {
		if errors.Is(err, flock.ErrHeld) {
			return fmt.Errorf("%s: %w", target, ErrBusy)
		}
		return err
	}
	defer func() { _ = flock.Release(lock) }()
	src, mode, err := readHost(target)
	if err != nil {
		return err
	}
	next, err := editHost(src, key, kind, value, unset)
	if err != nil {
		return err
	}
	return replaceHost(target, next, mode)
}

// hostLockPath is the lock file SetHost takes for the host.toml at path.
func hostLockPath(path string) string {
	target, err := resolveHost(path)
	if err != nil {
		target = path
	}
	return target + ".lock"
}

// writableHostKey is the inventory kind of key, or ErrInvalid for a key no reader knows, a key
// that is never editable, or a table.
func writableHostKey(key string) (string, error) {
	kind, ok := hostInventory()[key]
	if !ok {
		return "", fmt.Errorf("%w: %s: %s", ErrInvalid, key, reasonUnknownHost)
	}
	if reason, forbidden := forbiddenReason(key); forbidden {
		return "", fmt.Errorf("%w: %s: %s", ErrInvalid, key, reason)
	}
	if kind == "table" {
		return "", fmt.Errorf("%w: %s: %s", ErrInvalid, key, reasonHostTable)
	}
	return kind, nil
}

// resolveHost is the file behind path: the target of a symlink, else path itself, also when
// it does not exist yet. A symlink that points nowhere is an error.
func resolveHost(path string) (string, error) {
	target, err := filepath.EvalSymlinks(path)
	if err == nil {
		return target, nil
	}
	if st, lerr := os.Lstat(path); lerr == nil && st.Mode()&fs.ModeSymlink != 0 {
		return "", fmt.Errorf("%s: symlink points nowhere: %w", path, err)
	}
	if errors.Is(err, fs.ErrNotExist) {
		return path, nil
	}
	return "", err
}

// readHost is the text and mode of target; a missing file is empty with newHostMode.
func readHost(target string) ([]byte, fs.FileMode, error) {
	st, err := os.Stat(target)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, newHostMode, nil
	}
	if err != nil {
		return nil, 0, err
	}
	src, err := os.ReadFile(target)
	return src, st.Mode().Perm(), err
}

// editHost is src with key set to value, or removed with unset, keeping every other byte.
func editHost(src []byte, key, kind string, value any, unset bool) ([]byte, error) {
	if unset {
		out, err := projectconfig.UnsetKey(src, key)
		if err != nil {
			return nil, fmt.Errorf("%w: %s: %w", ErrInvalid, key, err)
		}
		return out, nil
	}
	lit, err := tomlLiteral(kind, value)
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %w", ErrInvalid, key, err)
	}
	out, err := projectconfig.SetKey(src, key, lit)
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %w", ErrInvalid, key, err)
	}
	return out, nil
}

// tomlLiteral is value as a TOML literal. A whole float64 (a JSON number) for an int key
// becomes an integer.
func tomlLiteral(kind string, value any) (string, error) {
	if f, ok := value.(float64); ok && kind == "int" && f == float64(int64(f)) {
		value = int64(f)
	}
	var b bytes.Buffer
	if err := toml.NewEncoder(&b).Encode(map[string]any{"v": value}); err != nil {
		return "", err
	}
	lit, ok := strings.CutPrefix(b.String(), "v = ")
	if !ok {
		return "", fmt.Errorf("%v is not a single value", value)
	}
	return strings.TrimSuffix(lit, "\n"), nil
}

// replaceHost writes data beside target with mode, checks it with every reader of host.toml,
// and only then renames it over target. A refused text is removed again.
func replaceHost(target string, data []byte, mode fs.FileMode) (err error) {
	f, err := os.CreateTemp(filepath.Dir(target), ".host.toml-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer func() {
		if err != nil {
			_ = os.Remove(tmp)
		}
	}()
	_, err = f.Write(data)
	err = errors.Join(err, f.Chmod(mode), f.Close())
	if err != nil {
		return err
	}
	if err = validateHost(tmp); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	return os.Rename(tmp, target)
}

// hostReaders are the loaders of host.toml; each must accept a new text before it is written.
var hostReaders = []func(path string) error{
	func(p string) error { _, err := hostconfig.LoadDispatch(p); return err },
	func(p string) error { _, err := hostconfig.LoadHub(p); return err },
	func(p string) error { _, err := hostconfig.LoadTelemetry(p); return err },
	func(p string) error { _, err := hostconfig.LoadAgentsView(p); return err },
	func(p string) error { _, _, err := hostconfig.LoadNode(p); return err },
	usage.CheckConfig,
	loadHostTable,
}

// validateHost runs every reader of host.toml on the file at path.
func validateHost(path string) error {
	for _, read := range hostReaders {
		if err := read(path); err != nil {
			return err
		}
	}
	return nil
}

// loadHostTable runs config.LoadHost when the file has a [host] table; without one the file
// is still a valid host.toml for every other reader.
func loadHostTable(path string) error {
	var doc map[string]any
	if _, err := toml.DecodeFile(path, &doc); err != nil {
		return err
	}
	if _, ok := doc["host"]; !ok {
		return nil
	}
	_, err := config.LoadHost(path)
	return err
}
