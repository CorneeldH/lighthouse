package cli

import (
	"bytes"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/web"
)

func runVersion(args ...string) (string, string, int) {
	var out, errOut bytes.Buffer
	root := NewRoot(strings.NewReader(""), &out, &errOut)
	root.SetArgs(args)
	code := execute(root, &errOut)
	return out.String(), errOut.String(), code
}

func TestVersionCompare(t *testing.T) {
	cases := []struct{ a, b, want string }{
		{"v0.28.0-rc.1", "v0.28.0", "-1\n"},
		{"0.29.0", "v0.29.0-rc.2", "1\n"},
		{"0.28.0", "v0.28.0", "0\n"},
		{"v0.28.0", "v0.28.0", "0\n"},
	}
	for _, tc := range cases {
		t.Run(tc.a+" "+tc.b, func(t *testing.T) {
			out, errOut, code := runVersion("version", "compare", tc.a, tc.b)
			if code != 0 || out != tc.want || errOut != "" {
				t.Errorf("code=%d out=%q err=%q, want 0 %q", code, out, errOut, tc.want)
			}
		})
	}
}

func TestVersionCompareRejectsInvalid(t *testing.T) {
	for _, bad := range []string{"dev", "1.2"} {
		t.Run(bad, func(t *testing.T) {
			out, errOut, code := runVersion("version", "compare", bad, "v0.28.0")
			if code != 1 || out != "" || !strings.Contains(errOut, `not a release tag: "v`+bad+`"`) {
				t.Errorf("code=%d out=%q err=%q, want exit 1 naming %q", code, out, errOut, bad)
			}
			_, errOut, code = runVersion("version", "compare", "v0.28.0", bad)
			if code != 1 || !strings.Contains(errOut, `not a release tag: "v`+bad+`"`) {
				t.Errorf("second arg: code=%d err=%q", code, errOut)
			}
		})
	}
}

func TestVersionStillPrintsVersion(t *testing.T) {
	out, _, code := runVersion("version")
	if code != 0 || out != "lighthouse dev\n" {
		t.Errorf("code=%d out=%q", code, out)
	}
}

func TestVersionFlagMatchesSubcommand(t *testing.T) {
	want, _, code := runVersion("version")
	if code != 0 || want == "" {
		t.Fatalf("version: code=%d out=%q", code, want)
	}
	out, errOut, code := runVersion("--version")
	if code != 0 || out != want || errOut != "" {
		t.Errorf("--version: code=%d out=%q err=%q, want 0 %q", code, out, errOut, want)
	}
}

func TestRootHelpMentionsVersionFlag(t *testing.T) {
	out, _, code := runVersion("--help")
	if code != 0 || !strings.Contains(out, "--version") {
		t.Errorf("--help: code=%d, want 0 and a mention of --version in %q", code, out)
	}
}

func TestVersionPrintsUICommit(t *testing.T) {
	cases := []struct {
		name string
		info web.Info
		want string
	}{
		{"stamp", web.Info{Commit: "0123456789abcdef", Status: web.StatusStale}, "lighthouse dev\nui: 0123456 (stale)\n"},
		{"no stamp", web.Info{Status: web.StatusUnknown}, "lighthouse dev\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			cmd := newVersionCommand(func() web.Info { return tc.info })
			cmd.SetOut(&out)
			cmd.SetArgs(nil)
			if err := cmd.Execute(); err != nil || out.String() != tc.want {
				t.Errorf("err=%v out=%q, want %q", err, out.String(), tc.want)
			}
		})
	}
}
