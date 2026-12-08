//go:build !windows

package shellcmd

import "os/exec"

// setCmdLine does nothing here: outside Windows the arguments reach the shell as a list.
func setCmdLine(*exec.Cmd, string) {}
