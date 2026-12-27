package initcmd

import (
	"os"
	"path/filepath"
	"testing"
)

// Classification: fails when the workflow of sensitive-refs is installed while the component is off
// (every level), or not installed once [components] turns it on.
func TestInitInstallsSensitiveRefsWorkflowOnlyWhenOn(t *testing.T) {
	const wf = ".github/workflows/lighthouse-sensitive-refs.yml"
	for _, tc := range []struct {
		name, level, config string
		want                bool
	}{
		{"light", "light", "", false},
		{"standard", "standard", "", false},
		{"strict", "strict", "", false},
		{"on", "light", "[components]\nsensitive-refs = \"on\"\n", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := newRepo(t)
			if tc.config != "" {
				write(t, root, "lighthouse.toml", tc.config)
			}
			r := run(t, root, "", all(realCore, yes, level(tc.level)))
			if r.code != 0 {
				t.Fatalf("rc %d\n%s\n%s", r.code, r.out, r.err)
			}
			_, err := os.Stat(filepath.Join(root, wf))
			if got := err == nil; got != tc.want {
				t.Errorf("%s installed = %v, want %v\n%s", wf, got, tc.want, r.out)
			}
		})
	}
}
