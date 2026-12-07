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
	if env.Exec == nil {
		env.Exec = defaultExec
	}
	if env.LookPath == nil {
		env.LookPath = exec.LookPath
	}
	return env
}

// execTimeout bounds one external command, below the 120 s timeout of the Stop hooks: a hanging
// eslint then ends as COULD NOT CHECK instead of a hook killed without a word.
var execTimeout = 100 * time.Second

func defaultExec(dir string, argv []string, extraEnv []string) ([]byte, []byte, int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), execTimeout)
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
		return nil, nil, 0, fmt.Errorf("%s timed out after %v", argv[0], execTimeout)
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
