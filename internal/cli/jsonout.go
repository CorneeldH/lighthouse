package cli

import (
	"encoding/json"
	"io"
)

// writeJSON prints v as one line of JSON plus a newline. It does not escape <, > and &, so the
// output is byte-equal to the server endpoints (huma does not escape them either).
func writeJSON(out io.Writer, v any) error {
	enc := json.NewEncoder(out)
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}
