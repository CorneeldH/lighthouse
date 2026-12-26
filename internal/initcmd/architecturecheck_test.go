package initcmd

import (
	"os"
	"path/filepath"
	"testing"
)

// Classification: fails when the component architecture-check is not off at light and on at
// standard and strict: the workflow file is then installed (or not) at the wrong level.
func TestInitInstallsArchitectureCheckPerLevel(t *testing.T) {
	const wf = ".github/workflows/lighthouse-architecture-check.yml"
	for _, tc := range []struct {
		level string
		want  bool
	}{{"light", false}, {"standard", true}, {"strict", true}} {
		t.Run(tc.level, func(t *testing.T) {
			root := newRepo(t)
			r := run(t, root, "", all(realCore, yes, func(o *Options) { o.Level = tc.level }))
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
