package usage

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/CorneeldH/lighthouse/internal/hostconfig"
)

// CodexLimitsFile is the name, in the state directory, of the file the tick writes with the
// host's [codex_usage] review limits.
const CodexLimitsFile = "codex-usage-limits.toml"

// CodexLimits are the review limits a host sets; nil is "not set".
type CodexLimits struct {
	Session, Week *int
}

// rawCodexTable is the [codex_usage] keys a host sets for the review limits.
type rawCodexTable struct {
	Session *int `toml:"review_pct_session"`
	Week    *int `toml:"review_pct_week"`
}

type rawCodexLimits struct {
	CodexUsage *rawCodexTable `toml:"codex_usage"`
}

// CodexLimitKeys is every key of [codex_usage] that LoadCodexLimits decodes, with its kind,
// read from the struct it decodes into.
func CodexLimitKeys() map[string]string { return hostconfig.TableKeys[rawCodexTable]("codex_usage") }

// LoadCodexLimits reads the [codex_usage] review limits of the TOML file at path. present is
// true when the table exists with at least one key. A missing file or an empty path is not
// present and no error; an unknown key in the table or a value outside 0-100 is an error.
func LoadCodexLimits(path string) (limits CodexLimits, present bool, err error) {
	return loadCodexLimits(path, false)
}

// LoadCodexLimitsFile is LoadCodexLimits for the state file: every unknown key, also outside
// [codex_usage], is an error.
func LoadCodexLimitsFile(path string) (CodexLimits, bool, error) {
	return loadCodexLimits(path, true)
}

func loadCodexLimits(path string, strict bool) (CodexLimits, bool, error) {
	if path == "" {
		return CodexLimits{}, false, nil
	}
	var raw rawCodexLimits
	md, err := toml.DecodeFile(path, &raw)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return CodexLimits{}, false, nil
		}
		return CodexLimits{}, false, fmt.Errorf("read %s: %w", path, err)
	}
	for _, key := range md.Undecoded() {
		if strict || key[0] == "codex_usage" {
			return CodexLimits{}, false, fmt.Errorf("%s: unknown key in %s", key, path)
		}
	}
	if raw.CodexUsage == nil {
		return CodexLimits{}, false, nil
	}
	l := CodexLimits{Session: raw.CodexUsage.Session, Week: raw.CodexUsage.Week}
	if err := l.validate(path); err != nil {
		return CodexLimits{}, false, err
	}
	return l, l.Session != nil || l.Week != nil, nil
}

func (l CodexLimits) validate(path string) error {
	for _, f := range []struct {
		key string
		v   *int
	}{{"review_pct_session", l.Session}, {"review_pct_week", l.Week}} {
		if f.v != nil && (*f.v < 0 || *f.v > 100) {
			return fmt.Errorf("%s: codex_usage.%s: %d is not 0-100", path, f.key, *f.v)
		}
	}
	return nil
}

// ResolveHostLimits picks the host limits: the host.toml when it exists, else the state file
// of the tick, else none.
func ResolveHostLimits(hostToml, stateDir string) (CodexLimits, bool, error) {
	if hostToml != "" {
		if _, err := os.Stat(hostToml); !errors.Is(err, fs.ErrNotExist) {
			return LoadCodexLimits(hostToml)
		}
	}
	if stateDir != "" {
		return LoadCodexLimitsFile(filepath.Join(stateDir, CodexLimitsFile))
	}
	return CodexLimits{}, false, nil
}

// RenderCodexLimits is the TOML of the state file for the set limits; nil when none is set.
func RenderCodexLimits(l CodexLimits) []byte {
	var b strings.Builder
	if l.Session != nil {
		b.WriteString("review_pct_session = " + strconv.Itoa(*l.Session) + "\n")
	}
	if l.Week != nil {
		b.WriteString("review_pct_week = " + strconv.Itoa(*l.Week) + "\n")
	}
	if b.Len() == 0 {
		return nil
	}
	return []byte("[codex_usage]\n" + b.String())
}
