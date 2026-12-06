package fixturesetup

import (
	"encoding/json"
	"path/filepath"
	"testing"
)

func TestFillRootIsSlashForm(t *testing.T) {
	root := t.TempDir()

	got := Fill(t, "{root}/x", root)

	if want := filepath.ToSlash(root) + "/x"; got != want {
		t.Errorf("Fill = %q, want %q", got, want)
	}
}

func TestJSONString(t *testing.T) {
	in := `C:\Users\x"y`

	got := JSONString(in)

	if want := `"C:\\Users\\x\"y"`; got != want {
		t.Errorf("JSONString = %s, want %s", got, want)
	}
	var back string
	if err := json.Unmarshal([]byte(got), &back); err != nil || back != in {
		t.Errorf("Unmarshal = %q, %v; want %q", back, err, in)
	}
}
