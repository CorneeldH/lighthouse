package fixturesetup

import (
	"encoding/json"
	"testing"
)

func TestFillJSONEscapesTheRoot(t *testing.T) {
	root := `/tmp/a b\x"q`
	var got map[string]string
	if err := json.Unmarshal([]byte(FillJSON(t, `{"p": "{root}/f"}`, root)), &got); err != nil {
		t.Fatalf("FillJSON is not valid JSON: %v", err)
	}
	if got["p"] != root+"/f" {
		t.Errorf("p = %q, want %q", got["p"], root+"/f")
	}
}
