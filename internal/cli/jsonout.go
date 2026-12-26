package cli

import (
	"encoding/json"
	"io"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/checkjson"
)

// writeJSON prints v as one line of JSON plus a newline. It does not escape <, > and &, so the
// output is byte-equal to the server endpoints (huma does not escape them either).
func writeJSON(out io.Writer, v any) error {
	enc := json.NewEncoder(out)
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}

// addCheckJSONFlag registers the --json flag of a check command. It sets no annotation: the
// inventory refuses an agent.json annotation next to a --json flag.
func addCheckJSONFlag(cmd *cobra.Command, asJSON *bool) {
	cmd.Flags().BoolVar(asJSON, "json", false, "Print the findings as JSON (one shared shape)")
}

// writeCheckJSON prints the envelope of a check to the stdout of the command.
func writeCheckJSON(cmd *cobra.Command, env checkjson.Envelope) error {
	return writeJSON(cmd.OutOrStdout(), env)
}
