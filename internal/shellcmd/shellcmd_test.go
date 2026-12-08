package shellcmd

import "testing"

func TestCommandLine(t *testing.T) {
	cases := []struct {
		name, shell, script, want string
	}{
		// #578: Go's own EscapeArg leaves this unquoted (no space), and msys bash then reads the
		// `\"` as a backslash and an open quote.
		{"quote without space", "bash", `"$CLAUDE_PROJECT_DIR"/.claude/hooks/lighthouse/gofmt-check.sh`,
			`bash -c "\"$CLAUDE_PROJECT_DIR\"/.claude/hooks/lighthouse/gofmt-check.sh"`},
		{"quote and space", "bash", `"$CLAUDE_PROJECT_DIR"/.claude/hooks/lighthouse/run.sh level-check`,
			`bash -c "\"$CLAUDE_PROJECT_DIR\"/.claude/hooks/lighthouse/run.sh level-check"`},
		{"plain", "bash", "true", `bash -c true`},
		{"empty script", "bash", "", `bash -c ""`},
		{"shell path with spaces", `C:\Program Files\Git\usr\bin\bash.exe`, "true",
			`"C:\Program Files\Git\usr\bin\bash.exe" -c true`},
		{"backslashes before a quote", "bash", `a\"b c`, `bash -c "a\\\"b c"`},
		{"trailing backslash", "bash", `a b\`, `bash -c "a b\\"`},
		{"tab", "bash", "a\tb", "bash -c \"a\tb\""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := CommandLine(tc.shell, tc.script); got != tc.want {
				t.Errorf("CommandLine(%q, %q) = %s, want %s", tc.shell, tc.script, got, tc.want)
			}
		})
	}
}
