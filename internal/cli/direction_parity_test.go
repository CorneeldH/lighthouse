package cli

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/CorneeldH/lighthouse/internal/server"
)

// Classification: cli-output against the HTTP endpoint. Fails when `direction show --json` prints
// another direction than GET /api/direction for the same checkout, links included.
func TestDirectionShowCommandMatchesEndpoint(t *testing.T) {
	directionRepo(t, showFiles(strings.Replace(showTOML, "[forge]\n", "[forge]\ndefault_branch = \"main\"\n", 1)))
	isolateGit(t)
	root := cwd(t)
	mustGit(t, root, "add", ".")
	mustGit(t, root, "commit", "-q", "-m", "init")
	mustGit(t, root, "update-ref", "refs/remotes/origin/main", "HEAD")

	h := server.New(fstest.MapFS{}, server.Deps{Direction: directionReader(nil, showSlug)})
	rec := serveRequest(h, http.MethodGet, "/api/direction?repo="+showSlug, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("endpoint status %d: %s", rec.Code, rec.Body)
	}
	var body struct {
		Direction json.RawMessage `json:"direction"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := runDirectionJSON(t, showArg, dirJSONFlag)
	if code != 0 {
		t.Fatalf(refsGot, code, out, errOut)
	}
	got, want := mustCompactJSON(t, out), mustCompactJSON(t, string(body.Direction))
	if got != want {
		t.Errorf("command %s\nendpoint %s", got, want)
	}
	if !strings.Contains(want, `"url":"https://github.com/o/x/blob/`) {
		t.Errorf("no links in %s", want)
	}
}
