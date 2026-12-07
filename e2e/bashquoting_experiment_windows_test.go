//go:build e2e

package e2e

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
)

// TestBashQuotingExperiment measures (#578) why runPackHook broke `bash -c` quoting on native
// Windows: it runs exec.Command("bash", "-c", `"$X"/y`) with the PATH of a toolDir, with and
// without a symlink to bash in it. It only reports (t.Log, rows `EXPERIMENT #578 ...` in the
// go-e2e.txt of the windows-measure job) and never fails: it is a measurement, not a gate.
func TestBashQuotingExperiment(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("measures the Windows quoting of bash -c")
	}
	realBash, err := exec.LookPath("bash")
	if err != nil {
		t.Skipf("no bash on the PATH: %v", err)
	}
	t.Logf("EXPERIMENT #578 bash=%s", realBash)

	target := t.TempDir()
	if err := os.WriteFile(filepath.Join(target, "y"), []byte("#!/bin/bash\necho ran-y\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	variant := func(name string, makeDir func(dir string) error, bashArg, rawArgs string) {
		dir := t.TempDir()
		setup := "ok"
		if makeDir != nil {
			if err := makeDir(dir); err != nil {
				setup = "setup failed: " + err.Error()
			}
		}
		path := dir + string(os.PathListSeparator) + os.Getenv("PATH")
		cmd := exec.Command(bashArg, "-c", `"$X"/y`)
		if rawArgs != "" {
			cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `"` + bashArg + `" ` + rawArgs}
		}
		cmd.Env = append(os.Environ(), "CMD="+`"$X"/y`, "X="+target, "PATH="+path)
		var out, errb bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &errb
		runErr := cmd.Run()
		exit := 0
		if e, ok := runErr.(*exec.ExitError); ok {
			exit = e.ExitCode()
		} else if runErr != nil {
			exit = -1
		}
		t.Logf("EXPERIMENT #578 %-22s setup=%s exit=%d err=%v stdout=%q stderr=%q",
			name, setup, exit, runErr, strings.TrimSpace(out.String()), strings.TrimSpace(errb.String()))
	}

	variant("plain-path", nil, "bash", "")
	variant("symlink-bash-in-path", func(dir string) error {
		return os.Symlink(realBash, filepath.Join(dir, "bash.exe"))
	}, "bash", "")
	variant("copy-bash-in-path", func(dir string) error {
		data, err := os.ReadFile(realBash)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dir, "bash.exe"), data, 0o755)
	}, "bash", "")
	variant("symlink-abs-bash", func(dir string) error {
		return os.Symlink(realBash, filepath.Join(dir, "bash.exe"))
	}, realBash, "")

	// Raw command lines, as Claude Code's own spawn would build them.
	variant("raw-go-escaping", nil, "bash", `-c "\"$X\"/y"`)
	variant("raw-single-quotes", nil, "bash", `-c '"$X"/y'`)
	variant("raw-doubled-quotes", nil, "bash", `-c """$X""/y"`)
	variant("raw-abs-path-argv0", nil, realBash, `-c "\"$X\"/y"`)
	// The raw command line together with what toolDir puts in front of the PATH.
	raw := `-c "\"$X\"/y"`
	symlinkBash := func(dir string) error { return os.Symlink(realBash, filepath.Join(dir, "bash.exe")) }
	variant("raw+symlink-bash", symlinkBash, "bash", raw)
	variant("raw+symlink-noext", func(dir string) error { return os.Symlink(realBash, filepath.Join(dir, "bash")) }, "bash", raw)
	variant("raw+copy-bash", func(dir string) error {
		data, err := os.ReadFile(realBash)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dir, "bash.exe"), data, 0o755)
	}, "bash", raw)
	variant("raw+symlink-jq-git", func(dir string) error {
		for _, tool := range []string{"jq", "git", "cat"} {
			if p, err := exec.LookPath(tool); err == nil {
				if err := os.Symlink(p, filepath.Join(dir, tool+filepath.Ext(p))); err != nil {
					return err
				}
			}
		}
		return nil
	}, "bash", raw)
	variant("raw-eval-env", nil, "bash", `-c 'eval "$CMD"'`)
}
