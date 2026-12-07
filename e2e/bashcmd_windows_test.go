//go:build e2e

package e2e

import (
	"os/exec"
	"syscall"
)

// bashC is `bash -c command` the way Claude Code starts a hook. On native Windows Go's own
// command line (`bash -c "\"$X\"/y"`, argv[0] unquoted) reaches the msys bash with its inner
// quotes lost: `unexpected EOF while looking for matching '"'` (#578, measured in run
// 47819389381). The same line with a quoted argv[0] `"bash"` arrives intact; a quoted full path
// (`"C:\Program Files\Git\usr\bin\bash.exe"`) did not (run 47833736983), so name it `bash`.
func bashC(command string) *exec.Cmd {
	path, err := exec.LookPath("bash")
	if err != nil {
		path = "bash"
	}
	cmd := exec.Command(path, "-c", command)
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `"bash" -c ` + syscall.EscapeArg(command)}
	return cmd
}
