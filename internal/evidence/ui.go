package evidence

import (
	"errors"
	"fmt"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/config"
)

// uiConfig is the UI form of a Command cell, from `[evidence] ui_command`, `ui_test_dir` and
// `ui_setup`: the test command, the directory its test files live in and the setup commands.
type uiConfig struct {
	Command []string
	TestDir string
	Setup   [][]string
}

// uiFunc loads the UI form; (nil, nil) when `evidence.ui_command` is not set. It is called only
// for a cell the built-in forms refuse.
type uiFunc func() (*uiConfig, error)

// optionalString is the value of key, or "" when it is not set.
func optionalString(c *config.Config, key string) (string, error) {
	v, err := config.Lookup(c, key)
	if errors.Is(err, config.ErrNotSet) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(fmt.Sprint(v)), nil
}

// splitConfigured splits one configured command line into argv.
func splitConfigured(key, line string) ([]string, error) {
	argv, reason := SplitCommand(line)
	if reason != "" {
		return nil, fmt.Errorf("%s: %s", key, reason)
	}
	return argv, nil
}

// loadSetup reads `evidence.ui_setup` as one argv per entry.
func loadSetup(c *config.Config) ([][]string, error) {
	v, err := config.Lookup(c, "evidence.ui_setup")
	if errors.Is(err, config.ErrNotSet) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	items, _ := v.([]any)
	var setup [][]string
	for _, item := range items {
		argv, err := splitConfigured("evidence.ui_setup", fmt.Sprint(item))
		if err != nil {
			return nil, err
		}
		setup = append(setup, argv)
	}
	return setup, nil
}

// loadUI reads `[evidence]` from the repo's lighthouse.toml.
func loadUI() (*uiConfig, error) {
	path, err := config.Path()
	if err != nil {
		return nil, err
	}
	c, err := config.Load(path)
	if err != nil {
		return nil, err
	}
	line, err := optionalString(c, "evidence.ui_command")
	if err != nil || line == "" {
		return nil, err
	}
	command, err := splitConfigured("evidence.ui_command", line)
	if err != nil {
		return nil, err
	}
	dir, err := optionalString(c, "evidence.ui_test_dir")
	if err != nil {
		return nil, err
	}
	if dir == "" {
		return nil, errors.New("evidence.ui_command needs evidence.ui_test_dir")
	}
	setup, err := loadSetup(c)
	if err != nil {
		return nil, err
	}
	return &uiConfig{Command: command, TestDir: dir, Setup: setup}, nil
}

// underDir reports whether arg, without a `:<line>` suffix, is a relative path under dir.
func underDir(arg, dir string) bool {
	file := arg
	if i := strings.LastIndex(arg, ":"); i >= 0 && i < len(arg)-1 && allDigits(arg[i+1:]) {
		file = arg[:i]
	}
	if strings.HasPrefix(file, "/") || strings.Contains(file, `\`) {
		return false
	}
	n := pyNormpath(file)
	if n == ".." || strings.HasPrefix(n, "../") {
		return false
	}
	return strings.HasPrefix(n, pyNormpath(dir)+"/")
}

func allDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return s != ""
}

// match is "", true when argv is the UI command followed by one or more paths under TestDir, and
// otherwise the reason it is not.
func (u *uiConfig) match(argv []string) (string, bool) {
	n := len(u.Command)
	if len(argv) <= n || strings.Join(argv[:n], "\x00") != strings.Join(u.Command, "\x00") {
		return "not the UI command `" + strings.Join(u.Command, " ") + "` with a path", false
	}
	for _, arg := range argv[n:] {
		if !underDir(arg, u.TestDir) {
			return "`" + arg + "` is not a path under `" + pyNormpath(u.TestDir) + "/`", false
		}
	}
	return "", true
}
