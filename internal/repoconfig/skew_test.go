package repoconfig

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/config"
)

func setBinary(t *testing.T, v string) {
	t.Helper()
	old := config.BinaryVersion
	config.BinaryVersion = func() string { return v }
	t.Cleanup(func() { config.BinaryVersion = old })
}

func writeManifest(t *testing.T, dir, version string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, ".lighthouse"), 0o755); err != nil {
		t.Fatal(err)
	}
	m := "version = \"" + version + "\"\n"
	if err := os.WriteFile(filepath.Join(dir, ".lighthouse", "manifest.toml"), []byte(m), 0o644); err != nil {
		t.Fatal(err)
	}
}

type skewCase struct {
	name, body string
	viaErr     bool // the error comes from Load; otherwise from TriageErr
	key        string
}

func skewCases() []skewCase {
	head := "[forge]\nrepo = \"o/r\"\n"
	return []skewCase{
		{"triage", head + "[controller]\n[controller.triage]\nmax_forward = 2\n", false, "controller.triage.max_forward"},
		{"experiment", head + experimentValid + "bogus = 1\n", true, "experiment.bogus"},
		{"schedule", head + "[[schedule]]\nname = \"a\"\njob = \"reflect\"\ncron = \"0 1 * * MON\"\nwekes = 2\n", true, "schedule.wekes"},
	}
}

func loadWithRepoVersion(t *testing.T, tt skewCase, repo string) (dir, msg string) {
	t.Helper()
	setBinary(t, "v0.41.2")
	dir = write(t, tt.body)
	writeManifest(t, dir, repo)
	r, err := Load(dir)
	if !tt.viaErr {
		err = r.TriageErr
	}
	if err == nil {
		t.Fatal("want an error")
	}
	return dir, err.Error()
}

// TestStrictReadersNameTheVersionSkew: a key the binary does not know in a repo that is newer
// than the binary gets the version message, not unknown key; with equal versions it is a typo.
func TestStrictReadersNameTheVersionSkew(t *testing.T) {
	for _, tt := range skewCases() {
		t.Run(tt.name+" newer", func(t *testing.T) {
			_, got := loadWithRepoVersion(t, tt, "v0.43.0")
			if !strings.Contains(got, "repo draait v0.43.0, deze binary is v0.41.2") || strings.Contains(got, "unknown key") {
				t.Errorf("error %q, want the version message", got)
			}
		})
		t.Run(tt.name+" equal", func(t *testing.T) {
			dir, got := loadWithRepoVersion(t, tt, "v0.41.2")
			want := filepath.Join(dir, "lighthouse.toml") + ": unknown key " + tt.key
			if !strings.Contains(got, want) {
				t.Errorf("error %q lacks %q", got, want)
			}
		})
	}
}
