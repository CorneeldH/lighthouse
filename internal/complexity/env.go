package complexity

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"time"
)

// Env holds what a measurement needs from its surroundings; the zero value of a field gets a default.
type Env struct {
	Root     string
	Stdout   io.Writer
	Stderr   io.Writer
	Exec     func(dir string, argv []string, extraEnv []string) (stdout, stderr []byte, code int, err error)
	LookPath func(string) (string, error)

	// CacheDir is the lighthouse cache root; empty means ${XDG_CACHE_HOME:-$HOME/.cache}/lighthouse.
	CacheDir string

	// Sink, when set, keeps what Run and Show print, as data for the JSON form; nil keeps nothing.
	Sink *Sink

	// deadline ends the whole run: every external command of the default Exec stops there, so
	// several Node roots in a row stay below the timeout of the Stop hook. Zero means no deadline.
	deadline time.Time
}

// UncheckedError says that a language or an axis could not be measured. An empty Axis means
// that both axes are not measurable.
type UncheckedError struct {
	Lang   Lang // lighthouse: allow-language
	Axis   Axis
	Reason string
}

func (e UncheckedError) Error() string {
	s := string(e.Lang)
	if e.Axis != "" {
		s += " " + string(e.Axis)
	}
	return s + ": " + e.Reason
}

func (env Env) withDefaults(root string) Env {
	if env.Root == "" {
		env.Root = root
	}
	if env.Stdout == nil {
		env.Stdout = io.Discard
	}
	if env.Stderr == nil {
		env.Stderr = io.Discard
	}
	if env.LookPath == nil {
		env.LookPath = exec.LookPath
	}
	return env
}

// execTimeout bounds one external command, and a whole run, below the 120 s timeout of the Stop
// hooks: a hanging eslint then ends as COULD NOT CHECK instead of a hook killed without a word.
var execTimeout = 100 * time.Second

// exec runs argv with the injected Exec, or else with defaultExec until the deadline of the run.
func (env Env) exec(dir string, argv []string, extraEnv []string) ([]byte, []byte, int, error) {
	if env.Exec != nil {
		return env.Exec(dir, argv, extraEnv)
	}
	timeout := execTimeout
	if !env.deadline.IsZero() {
		timeout = min(timeout, time.Until(env.deadline))
	}
	return defaultExec(timeout, dir, argv, extraEnv)
}

func defaultExec(timeout time.Duration, dir string, argv []string, extraEnv []string) ([]byte, []byte, int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Dir = dir
	cmd.Env = append(cmd.Environ(), extraEnv...)
	// A child that npx started can hold stdout open after the kill; WaitDelay stops waiting for it.
	cmd.WaitDelay = 2 * time.Second
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	if ctx.Err() != nil {
		return nil, nil, 0, fmt.Errorf("%s timed out after %v", argv[0], timeout.Round(time.Millisecond))
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return out.Bytes(), errb.Bytes(), ee.ExitCode(), nil
	}
	if err != nil {
		return nil, nil, 0, err
	}
	return out.Bytes(), errb.Bytes(), 0, nil
}
