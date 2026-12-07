//go:build e2e && !windows

package e2e

import "os/exec"

// bashC is `bash -c command` the way Claude Code starts a hook; see bashcmd_windows_test.go.
func bashC(command string) *exec.Cmd { return exec.Command("bash", "-c", command) }
