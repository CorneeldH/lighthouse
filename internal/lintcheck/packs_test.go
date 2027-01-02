package lintcheck

import (
	"os"
	"slices"
	"testing"
)

// Classification: fails when a pack directory under pack/ is in neither packsWithoutLanguage nor
// languagePacks, so that a new pack can no longer be skipped silently by lint check.
func TestEveryPackDirIsKnown(t *testing.T) {
	entries, err := os.ReadDir("../../pack")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		name := e.Name()
		if !slices.Contains(packsWithoutLanguage, name) && !slices.Contains(languagePacks, name) {
			t.Errorf("pack %q is in neither packsWithoutLanguage nor languagePacks", name)
		}
	}
}
