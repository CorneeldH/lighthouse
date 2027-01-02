package cli

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/CorneeldH/lighthouse/internal/direction"
	"github.com/CorneeldH/lighthouse/internal/server"
)

const (
	showArg       = "show"
	showSlug      = "o/x"
	showTOML      = "[forge]\nrepo = \"o/x\"\n\n" + directionLabelsTOML
	showBadTOML   = "[[[\n"
	showStrategy  = "# S\n\n## Diagnosis\n\nFirst thing. Second thing.\n\n## For whom\n\n1. A maintainer <of> one & two.\n\n## Guiding policy\n\n- Small steps. Then more.\n\n## Deliberately not\n\n- **S1** No second database. Really none.\n\n## Deliberately open\n\n- **O1** x\n\n## Roadmap\n\nx\n"
	showArea      = "# A\n\n## Crux\n\nThe hard part. The rest.\n\n## Guiding policy\n\n- x\n\n## Deliberately not\n\n- **N1** No queue. Not now.\n"
	showLabels    = "| Label | Kleur | Betekenis |\n|---|---|---|\n| `2-area:core` | `4C1D95` | core |\n"
	showLevelsBad = "\n[[schedule]]\nbogus = 1\n"
)

// showFiles is a filled direction of repo o/x, with toml as its lighthouse.toml.
func showFiles(toml string) map[string]string {
	return map[string]string{refsTOMLName: toml, "labels.md": showLabels, "s.md": showStrategy,
		"t.md": directionTenets, "areas/core.md": showArea}
}

// Classification: cli-output. Fails when --json stops printing the Direction.
func TestDirectionShowJSON(t *testing.T) {
	directionRepo(t, showFiles(showTOML))
	code, out, errOut := runDirectionJSON(t, showArg, dirJSONFlag)
	if code != 0 || errOut != "" {
		t.Fatalf(refsGot, code, out, errOut)
	}
	var d direction.Direction
	if err := json.Unmarshal([]byte(out), &d); err != nil {
		t.Fatal(err)
	}
	if !d.Configured || d.Strategy == nil || len(d.Areas) != 1 || d.Areas[0].Name != "core" {
		t.Errorf("direction = %s", out)
	}
}

// Classification: cli-output. Fails when the readable form loses a heading, the first sentence or
// an item with its ID, or stops cutting the diagnosis and crux at the first sentence.
func TestDirectionShowText(t *testing.T) {
	directionRepo(t, showFiles(showTOML))
	code, out, errOut := runDirectionJSON(t, showArg)
	if code != 0 || errOut != "" {
		t.Fatalf(refsGot, code, out, errOut)
	}
	for _, want := range []string{"Strategy (s.md)\n", "  Diagnosis: First thing.\n", "    - A maintainer <of> one & two.\n",
		"    - Small steps. Then more.\n", "    S1 No second database. Really none.\n", "Area core (areas/core.md)\n",
		"  Crux: The hard part.\n", "    N1 No queue. Not now.\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	for _, bad := range []string{"Second thing", "The rest"} {
		if strings.Contains(out, bad) {
			t.Errorf("output has %q:\n%s", bad, out)
		}
	}
}

// Classification: cli-output. Fails when a repo without direction paths stops saying how to turn
// them on with exit 0.
func TestDirectionShowNotConfigured(t *testing.T) {
	directionRepo(t, map[string]string{refsTOMLName: refsNLProj})
	code, out, errOut := runDirectionJSON(t, showArg)
	if code != 0 || errOut != "" || !strings.Contains(out, "lighthouse init --direction") {
		t.Errorf(refsGot, code, out, errOut)
	}
}

// Classification: cli-output. Fails when an unreadable lighthouse.toml or a missing repo root
// stops giving exit 3 with the envelope of `direction check`.
func TestDirectionShowCouldNot(t *testing.T) {
	noRoot := func(t *testing.T) {
		checkInstructionsEnv(t)
		plain := t.TempDir()
		t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(plain))
		t.Chdir(plain)
	}
	badTOML := func(t *testing.T) { directionRepo(t, map[string]string{refsTOMLName: showBadTOML}) }
	for name, setup := range map[string]func(*testing.T){"no root": noRoot, "bad toml": badTOML} {
		t.Run(name, func(t *testing.T) {
			setup(t)
			code, out, errOut := runDirectionJSON(t, showArg, dirJSONFlag)
			if code != exitCouldNotCheck || !strings.Contains(errOut, "direction show: COULD NOT CHECK") {
				t.Fatalf(refsGot, code, out, errOut)
			}
			var env struct {
				Status string `json:"status"`
			}
			if err := json.Unmarshal([]byte(out), &env); err != nil || env.Status != "could_not_check" {
				t.Errorf("envelope %q: %v", out, err)
			}
		})
	}
}

// Classification: cli-output. Fails when `direction show --help` loses its example.
func TestDirectionShowHelpExample(t *testing.T) {
	_, out, _ := runDirectionJSON(t, showArg, "--help")
	if !strings.Contains(out, "Examples:") || !strings.Contains(out, "lighthouse direction show --json") {
		t.Errorf("help = %q", out)
	}
}

func directionStatus(d server.DirectionReader, slug string) (int, string) {
	h := server.New(fstest.MapFS{}, server.Deps{Direction: d})
	rec := serveRequest(h, http.MethodGet, "/api/direction?repo="+slug, "")
	return rec.Code, rec.Body.String()
}

// checkUnavailable wants ErrLevelUnavailable with exactly reason.
func checkUnavailable(t *testing.T, d server.DirectionReader, slug, reason string) {
	t.Helper()
	_, err := d(context.Background(), slug)
	if !errors.Is(err, server.ErrLevelUnavailable) || !strings.HasSuffix(err.Error(), ": "+reason) {
		t.Errorf("err = %v, want unavailable %q", err, reason)
	}
}

// checkReadError wants a plain error that the endpoint answers with 500.
func checkReadError(t *testing.T, d server.DirectionReader, slug, want string) {
	t.Helper()
	_, err := d(context.Background(), slug)
	if err == nil || errors.Is(err, server.ErrLevelUnavailable) || !strings.Contains(err.Error(), want) {
		t.Errorf("err = %v, want a plain error with %q", err, want)
	}
	if code, body := directionStatus(d, slug); code != http.StatusInternalServerError {
		t.Errorf("status %d %s, want 500", code, body)
	}
}

func checkReads(t *testing.T, d server.DirectionReader, slug string) {
	t.Helper()
	got, err := d(context.Background(), slug)
	if err != nil || !got.Configured {
		t.Errorf("direction %+v, err %v, want a configured one", got, err)
	}
}

func cwd(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(".")
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// Classification: integration. Fails when --repo without [dispatch] repos stops reading the
// working directory for that slug only, in any letter case.
func TestDirectionReaderRepoMode(t *testing.T) {
	directionRepo(t, showFiles(showTOML))
	checkReads(t, directionReader(nil, showSlug), "O/X")
	checkUnavailable(t, directionReader(nil, showSlug), "o/y", "no checkout of o/y on this machine")
	checkUnavailable(t, directionReader(nil, ""), showSlug, "no checkout of o/x on this machine")
}

// Classification: integration. Fails when a checkout of another repo is read for the slug.
func TestDirectionReaderOtherRepo(t *testing.T) {
	directionRepo(t, showFiles(strings.Replace(showTOML, showSlug, "o/other", 1)))
	checkUnavailable(t, directionReader(nil, showSlug), showSlug, "checkout at "+cwd(t)+" is o/other, not o/x")
}

// Classification: integration. Fails when an unparsable lighthouse.toml of the working directory
// becomes "another repo" instead of the error of Read.
func TestDirectionReaderRepoModeBadTOML(t *testing.T) {
	directionRepo(t, map[string]string{refsTOMLName: showBadTOML})
	checkReadError(t, directionReader(nil, showSlug), showSlug, "toml")
}

// Classification: integration. Fails when the [dispatch] checkouts stop being matched by slug,
// also when the strict load fails, when an entry that cannot name itself is hidden behind
// "no checkout", or when a removed checkout turns "no checkout" into an error.
func TestDirectionReaderDirs(t *testing.T) {
	pkg := cwd(t)
	directionRepo(t, showFiles(showTOML+showLevelsBad))
	strict := cwd(t)
	checkReads(t, directionReader([]string{strict}, ""), "O/X")
	checkUnavailable(t, directionReader([]string{strict}, ""), "o/y", "no checkout of o/y on this machine")

	t.Chdir(pkg) // directionRepo reads the headings relative to the package
	directionRepo(t, map[string]string{refsTOMLName: showBadTOML})
	bad := cwd(t)
	d := directionReader([]string{bad, strict}, "")
	checkReads(t, d, showSlug)
	checkReadError(t, d, "o/y", bad)

	gone := filepath.Join(bad, "removed")
	checkUnavailable(t, directionReader([]string{gone, strict}, ""), "o/y", "no checkout of o/y on this machine")
}

// Classification: integration. Fails when serve stops wiring the direction reader of --repo.
func TestServeDirection(t *testing.T) {
	directionRepo(t, showFiles(showTOML))
	noHostToml(t)
	t.Setenv("GH_TOKEN", "")
	t.Setenv("GITHUB_TOKEN", "")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	errOut := &syncBuf{}
	root := NewRoot(strings.NewReader(""), io.Discard, errOut)
	root.SetArgs([]string{"serve", "--addr", "127.0.0.1:0", "--db", filepath.Join(t.TempDir(), "l.db"), "--repo", showSlug})
	done := make(chan error, 1)
	go func() { done <- root.ExecuteContext(ctx) }()
	addr := waitListening(t, errOut, done)
	resp, err := http.Get("http://" + addr + "/api/direction?repo=" + showSlug)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if err != nil || resp.StatusCode != http.StatusOK || !strings.Contains(string(body), `"available":true`) {
		t.Errorf("%d %s %v", resp.StatusCode, body, err)
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("serve = %v", err)
		}
	case <-time.After(11 * time.Second):
		t.Fatal("serve did not stop")
	}
}
