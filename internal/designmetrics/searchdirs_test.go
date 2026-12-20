package designmetrics

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	lhconfig "github.com/CorneeldH/lighthouse/internal/config"
)

func loadToml(t *testing.T, body string) *lhconfig.Config {
	t.Helper()
	path := filepath.Join(t.TempDir(), "lighthouse.toml")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := lhconfig.Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return c
}

// Classification: config. Fails if SearchDirs ignores paths.search_dirs or loses its default ".".
func TestSearchDirsValues(t *testing.T) {
	for name, tt := range map[string]struct {
		toml string
		want []string
	}{
		"default": {"", []string{"."}},
		"set":     {"[paths]\nsearch_dirs = [\"internal\", \"cmd\"]\n", []string{"internal", "cmd"}},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := SearchDirs(loadToml(t, tt.toml))
			if err != nil || !slices.Equal(got, tt.want) {
				t.Errorf("SearchDirs = %v, %v; want %v", got, err, tt.want)
			}
		})
	}
}

// Classification: config. Fails if a directory that leaves the repo or is not clean is accepted.
func TestSearchDirsRejectsEscapes(t *testing.T) {
	for _, d := range []string{"../x", "/abs", "a/../b", "a//b"} {
		t.Run(d, func(t *testing.T) {
			_, err := SearchDirs(loadToml(t, "[paths]\nsearch_dirs = [\""+d+"\"]\n"))
			if err == nil || !strings.Contains(err.Error(), "paths.search_dirs") {
				t.Errorf("err = %v, want one naming paths.search_dirs", err)
			}
		})
	}
}
