package complexity

import (
	"bytes"
	"errors"
	"io"
	"os/exec"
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

func defaultExec(dir string, argv []string, extraEnv []string) ([]byte, []byte, int, error) {
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir = dir
	cmd.Env = append(cmd.Environ(), extraEnv...)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return out.Bytes(), errb.Bytes(), ee.ExitCode(), nil
	}
	if err != nil {
		return nil, nil, 0, err
	}
	return out.Bytes(), errb.Bytes(), 0, nil
}
