package cli

import (
	"encoding/json"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/protocol"
)

// headerJSON is the output of `protocol parse-header`; the keys are a contract with skills.
type headerJSON struct {
	Kind    string            `json:"kind"`
	Fields  map[string]string `json:"fields"`
	Session *string           `json:"session"`
}

// newProtocolCommand is `lighthouse protocol`, the shell-facing part of the protocol package.
func newProtocolCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "protocol",
		Short: "Read and print parts of the lighthouse protocol",
	}
	cmd.AddCommand(&cobra.Command{
		Annotations: agentNotes(annJSON, "it prints one fixed line, the robot that opens a protocol comment"),
		Example:     "  lighthouse protocol robot",
		Use:         "robot",
		Short:       "Print the robot that opens every protocol comment",
		Long: "Print the robot that opens every protocol comment, as one fixed line.\n\n" +
			"Exit: 0 printed | 2 wrong usage.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			_, err := fmt.Fprintln(cmd.OutOrStdout(), protocol.Robot)
			return err
		},
	}, &cobra.Command{
		Use:         "parse-header",
		Annotations: agentNotes(annStdin, "payload", annOutput, "json"),
		Short:       "Read a comment body on stdin; print its kind, fields and session as JSON, or null",
		Long: "Read a comment body on stdin; print its kind, fields and session as JSON, or null for a\n" +
			"body without a protocol header.\n\n" +
			"Exit: 0 printed, also null | 1 stdin cannot be read | 2 stdin is a terminal, or wrong usage (cobra).",
		Example: "  lighthouse forge issue view 771 --field body | lighthouse protocol parse-header",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := requirePayload(cmd, "protocol parse-header", 2); err != nil {
				return err
			}
			body, err := io.ReadAll(cmd.InOrStdin())
			if err != nil {
				return err
			}
			var out any
			if header, ok := protocol.ParseHeader(string(body)); ok {
				result := headerJSON{Kind: string(header.Kind), Fields: header.Fields}
				if header.Session != "" {
					result.Session = &header.Session
				}
				out = result
			}
			enc := json.NewEncoder(cmd.OutOrStdout())
			enc.SetEscapeHTML(false)
			return enc.Encode(out)
		},
	})
	return usageExit(cmd)
}
