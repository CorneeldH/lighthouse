//go:build windows

package shellcmd

import (
	"os/exec"
	"syscall"
)

// setCmdLine hands the shell the command line as given, instead of Go's own quoting.
func setCmdLine(cmd *exec.Cmd, line string) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.CmdLine = line
}
