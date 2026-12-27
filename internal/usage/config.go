package usage

import (
	"errors"
	"fmt"
	"io/fs"
	"time"

	"github.com/BurntSushi/toml"

	"github.com/CorneeldH/lighthouse/internal/hostconfig"
)

// Config holds the alarm thresholds and the cache lifetime.
type Config struct {
	HaltPctSession int           // session percentage at which the alarm goes up
	HaltPctWeek    int           // week percentage at which the alarm goes up
	TTL            time.Duration // age after which the cache is stale
}

// DefaultConfig returns the built-in thresholds: 85, 95 and 300 s.
func DefaultConfig() Config {
	return Config{HaltPctSession: 85, HaltPctWeek: 95, TTL: 300 * time.Second}
}

// rawConfig is the [usage] table of host.toml as decoded.
type rawConfig struct {
	HaltPctSession  *int `toml:"halt_pct_session"`
	HaltPctWeek     *int `toml:"halt_pct_week"`
	CacheTTLSeconds *int `toml:"cache_ttl_seconds"`
}

// ConfigKeys is every key of [usage] that LoadConfig decodes, with its kind, read from the
// struct LoadConfig decodes into.
func ConfigKeys() map[string]string { return hostconfig.TableKeys[rawConfig]("usage") }

// validPct is the range of a threshold: 1-100.
func validPct(v int) bool { return v >= 1 && v <= 100 }

// validTTL is the range of cache_ttl_seconds: at least 0.
func validTTL(v int) bool { return v >= 0 }

// LoadConfig reads the [usage] table of the host.toml at path. A missing file, an empty
// path or a missing key gives the default. A key outside its range (threshold 1-100,
// TTL >= 0) falls back to its own default, not the whole table. A TOML parse error
// gives DefaultConfig and the error.
func LoadConfig(path string) (Config, error) {
	cfg := DefaultConfig()
	u, err := decodeConfig(path)
	if err != nil {
		return cfg, err
	}
	if v := u.HaltPctSession; v != nil && validPct(*v) {
		cfg.HaltPctSession = *v
	}
	if v := u.HaltPctWeek; v != nil && validPct(*v) {
		cfg.HaltPctWeek = *v
	}
	if v := u.CacheTTLSeconds; v != nil && validTTL(*v) {
		cfg.TTL = time.Duration(*v) * time.Second
	}
	return cfg, nil
}

// CheckConfig reports the first key of [usage] in the host.toml at path that LoadConfig would
// pass over for its default because it is out of range, or the parse error. A missing file or
// an empty path is fine. A writer of host.toml calls it, so a value is refused rather than
// silently ignored.
func CheckConfig(path string) error {
	u, err := decodeConfig(path)
	if err != nil {
		return err
	}
	for _, f := range []struct {
		key   string
		v     *int
		valid func(int) bool
		shape string
	}{
		{"halt_pct_session", u.HaltPctSession, validPct, "1-100"},
		{"halt_pct_week", u.HaltPctWeek, validPct, "1-100"},
		{"cache_ttl_seconds", u.CacheTTLSeconds, validTTL, "at least 0"},
	} {
		if f.v != nil && !f.valid(*f.v) {
			return fmt.Errorf("usage.%s: %d is not %s", f.key, *f.v, f.shape)
		}
	}
	return nil
}

// decodeConfig is the [usage] table of the host.toml at path; empty for an empty path or a
// missing file.
func decodeConfig(path string) (rawConfig, error) {
	if path == "" {
		return rawConfig{}, nil
	}
	var raw struct {
		Usage rawConfig `toml:"usage"`
	}
	if _, err := toml.DecodeFile(path, &raw); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return rawConfig{}, nil
		}
		return rawConfig{}, err
	}
	return raw.Usage, nil
}
