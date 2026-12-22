package packcontract

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

var (
	// A [controller] table followed by a key in backticks, the way the skills write it.
	controllerKeyRe = regexp.MustCompile("`\\[controller\\]`\\s+`([a-z_]+)`")
	// A subtable header in an example toml.
	controllerSubtableRe = regexp.MustCompile(`(?m)^\[controller\.([a-z_]+)\]`)
)

// A production change that fails this test: a pack file names a [controller] key that the
// repoconfig loader rejects (a skill tells the user to set a key that does not exist).
func TestPackNamesOnlyKnownControllerKeys(t *testing.T) {
	allowed := map[string]bool{"triage": true, "locations": true}
	for key := range repoconfig.ControllerKeys() {
		allowed[key] = true
	}
	err := filepath.WalkDir(packRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(packRoot, path)
		if err != nil {
			return err
		}
		for _, re := range []*regexp.Regexp{controllerKeyRe, controllerSubtableRe} {
			for _, m := range re.FindAllStringSubmatch(string(data), -1) {
				if !allowed[m[1]] {
					t.Errorf("%s names [controller] key %q, which repoconfig rejects", filepath.ToSlash(rel), m[1])
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
