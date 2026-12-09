package vulnscan

import (
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
)

// Accept is one accepted advisory: it does not fail the scan until the end of Until.
type Accept struct {
	ID, Reason string
	Until      time.Time
}

// Config is the [vuln_scan] table of lighthouse.toml.
type Config struct {
	Exclude []string
	Accept  []Accept
}

type rawAccept struct {
	ID     string `toml:"id"`
	Reason string `toml:"reason"`
	Until  string `toml:"until"`
}

type rawConfig struct {
	VulnScan struct {
		Exclude []string    `toml:"exclude"`
		Accept  []rawAccept `toml:"accept"`
	} `toml:"vuln_scan"`
}

// ParseConfig reads only the [vuln_scan] table; a missing table is an empty Config. A rule without
// id, reason or until, or with an until that is not YYYY-MM-DD, is an error naming the rule.
func ParseConfig(lighthouseTOML []byte) (Config, error) {
	var raw rawConfig
	if _, err := toml.Decode(string(lighthouseTOML), &raw); err != nil {
		return Config{}, fmt.Errorf("lighthouse.toml: %w", err)
	}
	c := Config{Exclude: raw.VulnScan.Exclude}
	for i, r := range raw.VulnScan.Accept {
		a, err := r.parse()
		if err != nil {
			return Config{}, fmt.Errorf("lighthouse.toml: vuln_scan.accept[%d]: %w", i, err)
		}
		c.Accept = append(c.Accept, a)
	}
	return c, nil
}

func (r rawAccept) parse() (Accept, error) {
	for _, f := range []struct{ name, val string }{{"id", r.ID}, {"reason", r.Reason}, {"until", r.Until}} {
		if strings.TrimSpace(f.val) == "" {
			return Accept{}, fmt.Errorf("%s is required", f.name)
		}
	}
	until, err := time.Parse("2006-01-02", r.Until)
	if err != nil {
		return Accept{}, fmt.Errorf("until %q is not a YYYY-MM-DD date", r.Until)
	}
	return Accept{ID: r.ID, Reason: r.Reason, Until: until}, nil
}

// ConfigAt reads lighthouse.toml as committed at ref in the repo at toplevel, never the worktree. A
// ref without that file gives an empty Config; a ref that does not exist is an error.
func ConfigAt(toplevel, ref string) (Config, error) {
	if out, err := git(toplevel, "rev-parse", "--verify", "--quiet", ref+"^{commit}"); err != nil {
		return Config{}, fmt.Errorf("ref %s: %w: %s", ref, err, strings.TrimSpace(out))
	}
	if _, err := git(toplevel, "cat-file", "-e", ref+":lighthouse.toml"); err != nil {
		return Config{}, nil
	}
	out, err := git(toplevel, "show", ref+":lighthouse.toml")
	if err != nil {
		return Config{}, fmt.Errorf("git show %s:lighthouse.toml: %w: %s", ref, err, strings.TrimSpace(out))
	}
	return ParseConfig([]byte(out))
}

// git gives the stdout of git; stderr (a warning git writes while it succeeds) never mixes into it and comes back
// only in place of the output when git fails.
func git(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	if ee, ok := err.(*exec.ExitError); ok {
		return string(ee.Stderr), err
	}
	return string(out), err
}

// Active returns the rules whose Until is on or after today.
func (c Config) Active(today time.Time) []Accept {
	var out []Accept
	for _, a := range c.Accept {
		if !a.Until.Before(today) {
			out = append(out, a)
		}
	}
	return out
}
