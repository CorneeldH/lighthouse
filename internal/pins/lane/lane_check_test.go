package lane

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/forge"
)

// checkItems returns the integration check issues of key on the forge, any author.
func checkItems(t *testing.T, f forge.Forge, key string) []forge.Item {
	t.Helper()
	got, err := f.FindByMarker(context.Background(), checkFindPrefix(key))
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// onlyCheck fails unless exactly one check issue of key exists, and returns it with its marker.
func onlyCheck(t *testing.T, f forge.Forge, key string) (it forge.Item, from, to string) {
	t.Helper()
	got := checkItems(t, f, key)
	if len(got) != 1 {
		t.Fatalf("pin %s: %d check issues, want 1: %+v", key, len(got), got)
	}
	_, from, to, ok := ParseCheckMarker(got[0].Body)
	if !ok || got[0].IsPR {
		t.Fatalf("pin %s: check item %+v is no issue with a check marker", key, got[0])
	}
	return got[0], from, to
}

// toolPR fails unless exactly one lane PR of mytool exists, and returns it with its target.
func toolPR(t *testing.T, f forge.Forge) (forge.Item, string) {
	t.Helper()
	pr, kind, target := only(t, f, "mytool")
	if !pr.IsPR || kind != KindPR {
		t.Fatalf("mytool: %+v (kind %s), want a draft PR", pr, kind)
	}
	return pr, target
}

// withIntegrationCheck sets integration_check = true on the mytool pin on origin's main; the
// pin's block is the last one of lighthouse.toml.
func withIntegrationCheck(t *testing.T, r *laneRepo) {
	t.Helper()
	toml, err := os.ReadFile(filepath.Join(r.root, "lighthouse.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(string(toml), toolToml) {
		t.Fatalf("mytool is not the last block of lighthouse.toml:\n%s", toml)
	}
	writeT(t, r.root, "lighthouse.toml", string(toml)+"integration_check = true\n")
	gitT(t, r.root, "commit", "-qam", "integration check")
	gitT(t, r.root, "push", "-q", "origin", "main")
}

// checkRepo is toolRepo with integration_check on.
func checkRepo(t *testing.T) *laneRepo {
	t.Helper()
	r := toolRepo(t)
	withIntegrationCheck(t, r)
	return r
}

func runOK(t *testing.T, env Env) {
	t.Helper()
	if err := Run(context.Background(), env); err != nil {
		t.Fatalf("Run: %v", err)
	}
}

func wantRefs(t *testing.T, pr forge.Item, issue int) {
	t.Helper()
	if want := fmt.Sprintf("Refs #%d — ", issue); !strings.HasPrefix(pr.Body, want) {
		t.Errorf("PR #%d body does not begin with %q: %.120q", pr.Number, want, pr.Body)
	}
}

// Fails when a pin with integration_check gets no check issue next to its draft PR, a second
// one, an issue that does not name the PR, the versions, the compare link or the recipe, or a
// PR body that does not refer to the issue.
func TestToolCheckIssueCreatedBesideDraftPR(t *testing.T) {
	r := checkRepo(t)
	srv, f := newFake(t)
	var log bytes.Buffer
	env := runEnv(r.root, r.up, f, toolReleases)
	env.Log = &log
	runOK(t, env)

	pr, target := toolPR(t, f)
	if target != "1.1.0" || pr.State != "open" {
		t.Fatalf("PR %+v target %s, want an open PR on 1.1.0", pr, target)
	}
	is, from, to := onlyCheck(t, f, "mytool")
	if from != "1.0.0" || to != "1.1.0" || is.State != "open" || is.Author != laneBot {
		t.Fatalf("check issue %+v from %s to %s, want an open lane issue from 1.0.0 to 1.1.0", is, from, to)
	}
	if title := issueTitle(t, srv, is.Number); title != "pins: mytool 1.0.0 naar 1.1.0 nalopen" {
		t.Errorf("check title %q", title)
	}
	for _, want := range []string{fmt.Sprintf("Pull request #%d ", pr.Number), "Vorige controle: 1.0.0", "Naar: 1.1.0",
		"https://github.com/o/mytool/compare/v1.0.0...v1.1.0", "Een pin-integratie nalopen"} {
		if !strings.Contains(is.Body, want) {
			t.Errorf("check body lacks %q: %s", want, is.Body)
		}
	}
	wantRefs(t, pr, is.Number)
	if !strings.Contains(log.String(), "mytool: check, create check") {
		t.Errorf("log does not name the check track: %q", log.String())
	}
}

// Fails when a second run for the same target writes anything: a second issue, or a rewrite of
// the issue or PR body.
func TestToolCheckSecondRunSameTargetNoSecondIssue(t *testing.T) {
	r := checkRepo(t)
	srv, f := newFake(t)
	runOK(t, runEnv(r.root, r.up, f, toolReleases))
	first, _, _ := onlyCheck(t, f, "mytool")
	writes := len(srv.Posts)

	runOK(t, runEnv(r.root, r.up, f, toolReleases))
	if is, _, _ := onlyCheck(t, f, "mytool"); is.Number != first.Number {
		t.Errorf("check issue #%d replaced by #%d", first.Number, is.Number)
	}
	if extra := srv.Posts[writes:]; len(extra) != 0 {
		t.Errorf("second run wrote %d times: %+v", len(extra), extra)
	}
}

// Fails when a newer target opens a second check issue instead of updating the open one, when the
// update loses the from-version, or when title or body keep the old target.
func TestToolCheckNewerTargetUpdatesOpenIssue(t *testing.T) {
	r := checkRepo(t)
	srv, f := newFake(t)
	runOK(t, runEnv(r.root, r.up, f, toolReleases))
	first, _, _ := onlyCheck(t, f, "mytool")

	runOK(t, runEnv(r.root, r.up, f, toolReleasesTo12))
	is, from, to := onlyCheck(t, f, "mytool")
	if is.Number != first.Number || from != "1.0.0" || to != "1.2.0" {
		t.Fatalf("check issue #%d from %s to %s, want #%d from 1.0.0 to 1.2.0", is.Number, from, to, first.Number)
	}
	if title := issueTitle(t, srv, is.Number); title != "pins: mytool 1.0.0 naar 1.2.0 nalopen" {
		t.Errorf("check title %q, want it to follow the target 1.2.0", title)
	}
	if !strings.Contains(is.Body, "compare/v1.0.0...v1.2.0") || !strings.Contains(is.Body, "Naar: 1.2.0") {
		t.Errorf("check body keeps the old target: %s", is.Body)
	}
	pr, target := toolPR(t, f)
	if target != "1.2.0" {
		t.Fatalf("PR target %s, want 1.2.0", target)
	}
	wantRefs(t, pr, is.Number)
}

// Fails when a pin without integration_check gets a check issue, or its PR body changes shape.
func TestToolWithoutKeyOnlyDraftPR(t *testing.T) {
	r := toolRepo(t)
	_, f := newFake(t)
	runOK(t, runEnv(r.root, r.up, f, toolReleases))
	pr, _ := toolPR(t, f)
	if !strings.HasPrefix(pr.Body, "No issue:") {
		t.Errorf("PR body does not begin with No issue: %.120q", pr.Body)
	}
	if got := checkItems(t, f, "mytool"); len(got) != 0 {
		t.Errorf("check issues without the key: %+v", got)
	}
}

// Fails when a check issue a human closed comes back for the same target, or when that close
// also silences a newer target (whose new issue starts at the version of lighthouse.toml).
func TestToolCheckHumanClosedIssueDoesNotReturn(t *testing.T) {
	r := checkRepo(t)
	_, f := newFake(t)
	runOK(t, runEnv(r.root, r.up, f, toolReleases))
	first, _, _ := onlyCheck(t, f, "mytool")
	if err := f.CloseIssue(context.Background(), first.Number, "nagelopen"); err != nil {
		t.Fatal(err)
	}

	runOK(t, runEnv(r.root, r.up, f, toolReleases))
	if got := checkItems(t, f, "mytool"); len(got) != 1 || got[0].State != "closed" {
		t.Fatalf("after a human close: %+v, want only the closed issue", got)
	}

	runOK(t, runEnv(r.root, r.up, f, toolReleasesTo12))
	var open []forge.Item
	for _, it := range checkItems(t, f, "mytool") {
		if it.State == "open" {
			open = append(open, it)
		}
	}
	if len(open) != 1 {
		t.Fatalf("after a newer release: open check issues %+v, want one", open)
	}
	if _, from, to, _ := ParseCheckMarker(open[0].Body); from != "1.0.0" || to != "1.2.0" {
		t.Errorf("new check issue from %s to %s, want 1.0.0 to 1.2.0", from, to)
	}
	pr, _ := toolPR(t, f)
	wantRefs(t, pr, open[0].Number)
}

// Fails when a pin whose PR a human closed for the target still gets a check issue.
func TestToolCheckHumanClosedPRNoIssue(t *testing.T) {
	r := toolRepo(t)
	_, f := newFake(t)
	runOK(t, runEnv(r.root, r.up, f, toolReleases))
	pr, _ := toolPR(t, f)
	if err := f.ClosePR(context.Background(), pr.Number, "niet nu"); err != nil {
		t.Fatal(err)
	}
	withIntegrationCheck(t, r)

	runOK(t, runEnv(r.root, r.up, f, toolReleases))
	if got := checkItems(t, f, "mytool"); len(got) != 0 {
		t.Errorf("check issue for a PR a human closed: %+v", got)
	}
}

// failPRBodyOnce fails the first UpdatePRBody whose body carries a pin marker of key.
type failPRBodyOnce struct {
	forge.Forge
	key    string
	mu     sync.Mutex
	failed bool
}

func (f *failPRBodyOnce) UpdatePRBody(ctx context.Context, n int, body string) error {
	f.mu.Lock()
	fail := !f.failed && strings.Contains(body, keyMarker(f.key))
	f.failed = f.failed || fail
	f.mu.Unlock()
	if fail {
		return errors.New("injected: PR body not written")
	}
	return f.Forge.UpdatePRBody(ctx, n, body)
}

// Fails when the backlink in the PR body is written only right after the Create: a failed write
// would then leave the PR without its Refs for good, or a later run would open a second issue.
func TestToolCheckBacklinkRepairedAfterFailedWrite(t *testing.T) {
	r := checkRepo(t)
	_, f := newFake(t)
	failing := &failPRBodyOnce{Forge: f, key: "mytool"}
	if err := Run(context.Background(), runEnv(r.root, r.up, failing, toolReleases)); err == nil {
		t.Fatal("Run ended green although the backlink was not written")
	}
	if !failing.failed {
		t.Fatal("the backlink write was never attempted")
	}
	pr, _ := toolPR(t, f)
	if !strings.HasPrefix(pr.Body, "No issue:") {
		t.Fatalf("PR body already refers to an issue: %.120q", pr.Body)
	}
	first, _, _ := onlyCheck(t, f, "mytool")

	runOK(t, runEnv(r.root, r.up, f, toolReleases))
	is, _, _ := onlyCheck(t, f, "mytool")
	if is.Number != first.Number {
		t.Errorf("check issue #%d replaced by #%d", first.Number, is.Number)
	}
	pr, _ = toolPR(t, f)
	wantRefs(t, pr, is.Number)
}

// Fails when a check issue with our marker that another account opened counts as the lane's:
// the lane would update it, or skip its own issue.
func TestToolCheckIgnoresMarkerOfOtherAuthor(t *testing.T) {
	r := checkRepo(t)
	srv, f := newFake(t)
	forged := forgeItem(srv, "mallory", "open", CheckMarker("mytool", "0.1.0", "9.9.9")+"\n\nforged", false)
	body := srv.Issues[forged]["body"]

	runOK(t, runEnv(r.root, r.up, f, toolReleases))
	if srv.Issues[forged]["body"] != body || srv.Issues[forged]["state"] != "open" || srv.Issues[forged]["title"] != "forged" {
		t.Errorf("the lane changed the forged issue: %+v", srv.Issues[forged])
	}
	for _, p := range srv.Posts {
		if strings.Contains(p.Path, fmt.Sprintf("/%d", forged)) {
			t.Errorf("the lane wrote to the forged issue: %s %s", p.Method, p.Path)
		}
	}
	var own []forge.Item
	for _, it := range checkItems(t, f, "mytool") {
		if it.Author == laneBot {
			own = append(own, it)
		}
	}
	if len(own) != 1 {
		t.Fatalf("own check issues %+v, want one next to the forged one", own)
	}
	if _, from, to, _ := ParseCheckMarker(own[0].Body); from != "1.0.0" || to != "1.1.0" {
		t.Errorf("own check issue from %s to %s: the forged marker leaked in", from, to)
	}
	pr, _ := toolPR(t, f)
	wantRefs(t, pr, own[0].Number)
}

// Fails when a PR the lane leaves alone (its branch holds a foreign commit) drops the check track,
// when the issue names the newer upstream target instead of the PR's own, when the lane writes the
// PR body (no push, no new body) or when a later run writes anything.
func TestToolCheckPRHeldByForeignCommitsStillChecked(t *testing.T) {
	r := toolRepo(t)
	srv, f := newFake(t)
	runOK(t, runEnv(r.root, r.up, f, toolReleases))
	pr, _ := toolPR(t, f)
	work := t.TempDir()
	gitT(t, work, "clone", "-q", "--branch", "pins/mytool", r.origin, ".")
	writeT(t, work, "review.txt", "naar aanleiding van de review\n")
	gitT(t, work, "add", "review.txt")
	gitT(t, work, "commit", "-qm", "review fix")
	gitT(t, work, "push", "-q", "origin", "HEAD:refs/heads/pins/mytool")
	withIntegrationCheck(t, r)
	before := writesTo(srv, pr.Number)

	runOK(t, runEnv(r.root, r.up, f, toolReleasesTo12)) // newer target: the PR stays on 1.1.0
	if n := writesTo(srv, pr.Number) - before; n != 0 {
		t.Errorf("the PR was written %d times although its branch was left alone", n)
	}
	got, target := toolPR(t, f)
	if target != "1.1.0" || got.Body != pr.Body {
		t.Errorf("PR changed: target %s", target)
	}
	is, from, to := onlyCheck(t, f, "mytool")
	if from != "1.0.0" || to != "1.1.0" {
		t.Errorf("check issue from %s to %s, want the PR's own target 1.1.0", from, to)
	}
	if title := issueTitle(t, srv, is.Number); title != "pins: mytool 1.0.0 naar 1.1.0 nalopen" {
		t.Errorf("check title %q, want the PR's own target", title)
	}
	for _, want := range []string{fmt.Sprintf("Pull request #%d ", pr.Number), "compare/v1.0.0...v1.1.0"} {
		if !strings.Contains(is.Body, want) {
			t.Errorf("check body lacks %q: %s", want, is.Body)
		}
	}

	writes := len(srv.Posts)
	runOK(t, runEnv(r.root, r.up, f, toolReleasesTo12))
	if extra := srv.Posts[writes:]; len(extra) != 0 {
		t.Errorf("a later run wrote %d times: %+v", len(extra), extra)
	}
}
