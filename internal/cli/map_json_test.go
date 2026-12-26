package cli

import (
	"bytes"
	"strings"
	"testing"
)

// runMapJSON runs `lighthouse map check [--json]` in the temp repo.
func runMapJSON(t *testing.T, args ...string) (code int, out, errOut string) {
	t.Helper()
	var o, e bytes.Buffer
	root := NewRoot(strings.NewReader(""), &o, &e)
	root.SetArgs(append([]string{"map", "check"}, args...))
	code = execute(root, &e)
	return code, o.String(), e.String()
}

type mapJSONCase struct {
	name, golden, toml, catalog string
	wantCode                    int
	wantStderr                  string
}

var mapJSONCases = []mapJSONCase{
	{dirFindings, "map_check.json", mapTOML, `{"items":[]}`, 1, ""},
	{dirClean, "map_check_clean.json", mapTOML, `{"items":[` + mapItem + `]}`, 0, ""},
	{dirCouldNot, "map_check_could_not_check.json", mapTOML, `{"items":[`, exitCouldNotCheck, "COULD NOT CHECK"},
	{"off", "map_check_off.json", mapBase, "", 0, "off:"},
}

// Red when `map check --json` changes its bytes, its exit code, or prints text on stdout.
func TestMapCheckJSON_Golden(t *testing.T) {
	for _, tc := range mapJSONCases {
		var out string
		t.Run(tc.name, func(t *testing.T) {
			mapRepo(t, tc.toml, tc.catalog)
			code, o, errOut := runMapJSON(t, "--json")
			if code != tc.wantCode || !strings.Contains(errOut, tc.wantStderr) || strings.Count(o, "\n") != 1 {
				t.Fatalf(outFmt, code, o, errOut)
			}
			out = o
		})
		if !t.Failed() {
			compareGolden(t, tc.golden, out)
		}
	}
}

// Red when `--json` changes the exit code of `map check`.
func TestMapCheckJSONExitCodesUnchanged(t *testing.T) {
	for _, tc := range mapJSONCases {
		t.Run(tc.name, func(t *testing.T) {
			mapRepo(t, tc.toml, tc.catalog)
			plain, _, _ := runMapJSON(t)
			withJSON, _, _ := runMapJSON(t, "--json")
			if plain != tc.wantCode || withJSON != tc.wantCode {
				t.Errorf("exit without --json %d, with %d, want %d", plain, withJSON, tc.wantCode)
			}
		})
	}
}
