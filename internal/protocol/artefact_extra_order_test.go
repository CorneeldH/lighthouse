package protocol

import (
	"reflect"
	"strings"
	"testing"
)

// TestParseArtefactMetaKeepsExtraOrder pins that unknown fields come back in the order of the
// line, also when a legacy key renames a fixed field in between.
func TestParseArtefactMetaKeepsExtraOrder(t *testing.T) {
	body := `<!-- lighthouse: {"zeta":1,"soort":"spec","versie":1,"part":1,"parts":1,` +
		`"bestand":"a.md","mid":2,"commit":"` + strings.Repeat("a", 40) + `","hash":"` +
		strings.Repeat("b", 12) + `","replaces":null,"alpha":3,"Beta":4} -->`
	m, ok := ParseArtefactMeta(body)
	if !ok {
		t.Fatal("ParseArtefactMeta rejected a valid line")
	}
	if m.Extra == nil {
		t.Fatal("Extra is nil")
	}
	want := []string{"zeta", "mid", "alpha", "Beta"}
	if got := m.Extra.Keys(); !reflect.DeepEqual(got, want) {
		t.Errorf("Extra keys = %v, want %v", got, want)
	}
}
