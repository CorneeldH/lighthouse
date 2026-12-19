package config

import (
	"os"
	"testing"
)

const fuzzGitHubBoard = `[forge]
kind = "github"
repo = "acme/widgets"
[forge.board]
project_number = 7
project_id = "PVT_x"
status_field_id = "PVTSSF_s"
[forge.board.status_options]
"To do" = "a1"
"In progress" = "a2"
Done = "a3"
`

// FuzzParse: Parse never panics on any lighthouse.toml text, and an accepted text yields a non-nil
// Config. Red if Parse returns a nil Config with a nil error (every seed that loads then fails), or
// if a type assertion or lookup on a wrong-typed table panics (the seeds "forge = 1" and
// "[forge]\nkind = 7" reach those paths).
func FuzzParse(f *testing.F) {
	own, err := os.ReadFile("../../lighthouse.toml")
	if err != nil {
		f.Fatalf("read lighthouse.toml: %v", err)
	}
	for _, seed := range []string{
		string(own), fuzzGitHubBoard, gitlabBoard, "", "[labels", "forge = 1", "[forge]\nkind = 7\n",
		"[project]\nlanguage = \"nl\"\n", "[report]\nenabled = \"true\"\n", "\xff\xfe",
	} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		c, err := Parse(data, "lighthouse.toml")
		if err == nil && c == nil {
			t.Fatalf("Parse(%q) returned a nil Config and a nil error", data)
		}
	})
}
