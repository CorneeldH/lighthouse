package initcmd

import (
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/manifest"
)

// localKey is the config key that marks a local install (#1065); keep the literal here for the
// config map.
const localKey = "init.local"

// localMode reports whether this run is a local install: the --local flag, or `[init] local =
// true` in lighthouse.toml, so that --upgrade follows the install without the flag.
func localMode(o Options, root string) (bool, error) {
	if o.Local {
		return true, nil
	}
	data, ok, err := readFile(root, configPath)
	if err != nil {
		return false, err
	}
	if !ok {
		return false, nil
	}
	cfg, err := config.ParseTolerant(data, configPath)
	if err != nil {
		return false, err
	}
	v, err := config.Lookup(cfg, localKey)
	if errors.Is(err, config.ErrNotSet) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	b, _ := v.(bool)
	return b, nil
}

// localTargets are the paths a local install writes that must not be tracked yet. Later
// parts of the local mode add their own targets here.
func localTargets() []string {
	return []string{configPath, "CLAUDE.local.md", ".claude/settings.local.json", manifest.Path}
}

// refuseTracked fails when git tracks any of paths: a local install writes them, and a
// tracked file would show in git status. The error names every tracked path.
func refuseTracked(root string, paths []string) error {
	args := append([]string{"-C", root, "ls-files", "-z", "--"}, paths...)
	var stderr bytes.Buffer
	cmd := exec.Command("git", args...)
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("git ls-files: %v: %s", err, strings.TrimSpace(stderr.String()))
	}
	var tracked []string
	for _, f := range strings.Split(string(out), "\x00") {
		if f != "" {
			tracked = append(tracked, f)
		}
	}
	if len(tracked) == 0 {
		return nil
	}
	return fmt.Errorf("--local would write paths git already tracks: %s; remove them from git first (git rm --cached), or install without --local", strings.Join(tracked, ", "))
}
