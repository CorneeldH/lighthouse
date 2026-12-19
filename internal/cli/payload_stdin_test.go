package cli

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/prompt"
)

// runWithFile runs the root command with a file as stdin, so the terminal check applies.
func runWithFile(t *testing.T, in *os.File, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	root := NewRoot(in, &out, &errOut)
	root.SetArgs(args)
	code = execute(root, &errOut)
	return code, out.String(), errOut.String()
}

func TestProtocolParseHeaderDevNull(t *testing.T) {
	in, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = in.Close() })
	code, out, errOut := runWithFile(t, in, "protocol", "parse-header")
	if code != 0 || out != "null\n" || errOut != "" {
		t.Errorf("got code %d, out %q, err %q; want 0, \"null\\n\", \"\"", code, out, errOut)
	}
}

func TestPayloadCommandsRejectTerminal(t *testing.T) {
	defer prompt.SetTerminalCheck(func(int) bool { return true })()
	in, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = in.Close() })
	tests := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"hook", []string{"hook", "main-commit-gate"}, 2},
		{"protocol parse-header", []string{"protocol", "parse-header"}, 2},
		{"turn-roots", []string{"turn-roots"}, 2},
		{"pr-body-gate", []string{"pr-body-gate", "."}, 64},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			code, out, errOut := runWithFile(t, in, tc.args...)
			want := "lighthouse: " + tc.name + ": expects a payload on stdin, not a terminal"
			if code != tc.wantCode || out != "" || !strings.Contains(errOut, want) {
				t.Errorf("got code %d, out %q, err %q; want code %d and %q", code, out, errOut, tc.wantCode, want)
			}
		})
	}
}
