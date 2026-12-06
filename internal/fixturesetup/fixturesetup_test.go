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

func TestFillJSONEscapesTheRoot(t *testing.T) {
	root := `/tmp/a b\x"q`
	var got map[string]string
	if err := json.Unmarshal([]byte(FillJSON(t, `{"p": "{root}/f"}`, root)), &got); err != nil {
		t.Fatalf("FillJSON is not valid JSON: %v", err)
	}
	if got["p"] != filepath.ToSlash(root)+"/f" {
		t.Errorf("p = %q, want %q", got["p"], filepath.ToSlash(root)+"/f")
	}
}
