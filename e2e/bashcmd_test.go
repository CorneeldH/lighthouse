//go:build e2e

package e2e

import (
	"context"
	"os/exec"

	"github.com/CorneeldH/lighthouse/internal/shellcmd"
)

// bashC is `bash -c command` the way Claude Code starts a hook (shellcmd, #578).
func bashC(command string) *exec.Cmd {
	return shellcmd.Command(context.Background(), "bash", command)
}
