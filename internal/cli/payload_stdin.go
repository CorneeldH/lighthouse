package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/prompt"
)

// requirePayload refuses a terminal as stdin of a command that reads a payload: it would hang
// on a read nobody feeds. The message goes to stderr; the exit code is code.
func requirePayload(cmd *cobra.Command, name string, code int) error {
	if err := prompt.Payload(cmd.InOrStdin()); err != nil {
		_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "lighthouse: %s: %v\n", name, err)
		return &exitError{code: code, err: errSilent}
	}
	return nil
}
