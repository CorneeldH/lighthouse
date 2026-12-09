package lane

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/forge/forgetest"
	"github.com/CorneeldH/lighthouse/internal/pins"
)

// releaseStub serves fixed releases per repo.
type releaseStub map[string][]forge.Release

func (s releaseStub) Releases(_ context.Context, repo string) ([]forge.Release, error) {
	return s[repo], nil
}

const (
	clashFile = "pack/core/scripts/clash.py"
	goneFile  = "pack/core/scripts/gone.py"
)

// fixtureSources is the SOURCES.toml of the end-to-end fixture: the demo skill, a file pin
// whose merge conflicts and a file pin whose upstream path vanished.
func fixtureSources(pin string) string {
	return `[[file]]
path = "pack/core/hooks/g.sh"
new = true

[[file]]
path = "pack/core/skills/demo/SKILL.md"
pin = "core/skills/demo"

[[file]]
path = "pack/core/skills/demo/ref.md"
pin = "core/skills/demo"

[[file]]
path = "` + clashFile + `"
source_repo = "o/r"
source_sha = "` + pin + `"
source_path = "lib/clash.py"

[[file]]
path = "` + goneFile + `"
source_repo = "o/r"
source_sha = "` + pin + `"
source_path = "lib/gone.py"
`
}

const toolToml = "[pins.mytool]\nkind = \"tool\"\nrepo = \"o/mytool\"\nversion = \"1.0.0\"\n"

var toolReleases = releaseStub{"o/mytool": {
	{Tag: "v1.1.0", Name: "1.1", Body: "new @someone Fixes #9", URL: "https://github.com/o/mytool/releases/v1.1.0"},
	{Tag: "v1.0.0", Name: "1.0", Body: "old"},
}}

// e2eRepo is a repository with four pins behind upstream, each ending differently: the demo
// skill merges cleanly, clash.py conflicts, gone.py vanished upstream and mytool has a release.
func e2eRepo(t *testing.T) (root, origin string, up *upstream, head string) {
	t.Helper()
	isolateGit(t)
	up = newUpstream(t)
	pin := up.commit(map[string]string{
		"skills/demo/SKILL.md": upSkillBase,
		"skills/demo/ref.md":   "a\nb\nc\n",
		"lib/clash.py":         "a = 1\n",
		"lib/gone.py":          "g\n",
	})
	head = up.commit(map[string]string{
		"skills/demo/SKILL.md": upSkillHead,
		"lib/clash.py":         "a = 2\n",
		"lib/gone.py":          "",
	})
	root, origin = initRepo(t, map[string]string{
		"lighthouse.toml":                  toolToml,
		"pack/SOURCES.toml":                fixtureSources(pin),
		"pack/core/hooks/g.sh":             "#!/bin/bash\necho g\n",
		"pack/core/hooks/hooks.json":       `{"hooks": {}}`,
		"pack/core/instructions/AGENTS.md": "## core\n\n- rule\n",
		demoSkill:                          localSkill(pin, localBody),
		"pack/core/skills/demo/ref.md":     "a\nb\nc\n",
		clashFile:                          "a = 3\n",
		goneFile:                           "g\n",
	})
	return root, origin, up, head
}

func runEnv(root string, up *upstream, f forge.Forge, rels forge.ReleaseReader) Env {
	return Env{
		Root: root,
		Git: pins.NewGitSourceAt(func(repo string) string {
			return fileURL(filepath.Join(up.root, filepath.FromSlash(repo)))
		}),
		Releases: rels,
		Forge:    f,
		BotLogin: laneBot,
	}
}

// items returns the lane items of key on the fake forge.
func items(t *testing.T, f forge.Forge, key string) []forge.Item {
	t.Helper()
	got, err := f.FindByMarker(context.Background(), keyMarker(key))
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// only fails unless exactly one item of key exists, and returns it with its marker kind.
func only(t *testing.T, f forge.Forge, key string) (forge.Item, ItemKind, string) {
	t.Helper()
	got := items(t, f, key)
	if len(got) != 1 {
		t.Fatalf("pin %s: %d items, want 1: %+v", key, len(got), got)
	}
	_, kind, target, _ := ParseMarker(got[0].Body)
	return got[0], kind, target
}

func pull(t *testing.T, srv *forgetest.Server, number int) map[string]any {
	t.Helper()
	for _, p := range srv.Pulls {
		if p["number"] == number {
			return p
		}
	}
	t.Fatalf("no pull request %d", number)
	return nil
}

func issueTitle(t *testing.T, srv *forgetest.Server, number int) string {
	t.Helper()
	it, ok := srv.Issues[number]
	if !ok {
		t.Fatalf("no item %d", number)
	}
	return it["title"].(string)
}

// Fails when a clean merge does not become one draft PR on its pushed branch, a conflict not an
// issue, a vanished path not an error issue, a tool behind not a draft PR on pins/<name> (and not
// a behind issue again), when a second run duplicates an item, or when the lane merges anything.
func TestRun_endToEndFixtures(t *testing.T) {
	root, origin, up, head := e2eRepo(t)
	srv, f := newFake(t)
	env := runEnv(root, up, f, toolReleases)
	var log bytes.Buffer
	env.Log = &log

	wantVanishedPinError(t, Run(context.Background(), env))
	pr := wantDemoPR(t, srv, f, origin, head)
	clash, tool := wantClashAndToolPR(t, srv, f, origin, head)
	wantTitlesWithoutTarget(t, srv, head, pr, clash)
	if !strings.Contains(log.String(), "core/skills/demo") {
		t.Errorf("log names no pin: %q", log.String())
	}

	// Without the branch, a second run that pushed anyway would bring it back: an open PR for
	// the same target asks for nothing, so nothing is pushed.
	gitT(t, origin, "update-ref", "-d", "refs/heads/pins/core-skills-demo")
	gitT(t, origin, "update-ref", "-d", "refs/heads/pins/mytool")
	wantQuietSecondRun(t, env, srv, f, root, origin, clash, tool)
}

// wantVanishedPinError fails unless err is the error of the vanished pin and of no other pin.
func wantVanishedPinError(t *testing.T, err error) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), goneFile) {
		t.Fatalf("Run: %v, want the error of the vanished pin", err)
	}
	for _, key := range []string{"core/skills/demo", clashFile, "mytool"} {
		if strings.Contains(err.Error(), key) {
			t.Errorf("error names %s, which did not fail: %v", key, err)
		}
	}
}

// wantDemoPR fails unless the demo skill has one draft PR on its pushed branch, and returns it.
func wantDemoPR(t *testing.T, srv *forgetest.Server, f *countingForge, origin, head string) forge.Item {
	t.Helper()
	pr, kind, target := only(t, f, "core/skills/demo")
	if !pr.IsPR || kind != KindPR || target != head {
		t.Fatalf("demo: %+v kind %s target %s, want a PR for %s", pr, kind, target, head)
	}
	wantDemoPRShape(t, pull(t, srv, pr.Number), pr)
	if got := gitT(t, origin, "show", "refs/heads/pins/core-skills-demo:"+demoSkill); !strings.Contains(got, "upstream-commit: "+head) {
		t.Fatalf("pushed branch does not raise the pin:\n%s", got)
	}
	return pr
}

// wantDemoPRShape checks the draft state, base, head and body of the demo PR.
func wantDemoPRShape(t *testing.T, p map[string]any, pr forge.Item) {
	t.Helper()
	if p["draft"] != true || p["base"].(map[string]any)["ref"] != "main" || pr.HeadRef != "pins/core-skills-demo" {
		t.Fatalf("demo PR: draft %v base %v head %s", p["draft"], p["base"], pr.HeadRef)
	}
	if !strings.HasPrefix(pr.Body, "No issue: ") || strings.Contains(pr.Body, "Closes") {
		t.Fatalf("demo PR body: %q", pr.Body)
	}
	if !strings.Contains(pr.Body, "SKILL.md") {
		t.Errorf("demo PR body lacks the diffstat: %q", pr.Body)
	}
}

// wantClashAndToolPR fails unless the clash and the vanished path each have the issue they should,
// the tool has one draft PR on pins/mytool, and only the demo and tool branches are pushed. It
// returns the clash issue and the tool PR.
func wantClashAndToolPR(t *testing.T, srv *forgetest.Server, f *countingForge, origin, head string) (clash, tool forge.Item) {
	t.Helper()
	clash, kind, target := only(t, f, clashFile)
	if clash.IsPR || kind != KindConflict || target != head || !strings.Contains(clash.Body, clashFile) {
		t.Fatalf("clash: %+v kind %s target %s, want a conflict issue naming the file", clash, kind, target)
	}
	gone, kind, _ := only(t, f, goneFile)
	if gone.IsPR || kind != KindError || !strings.Contains(gone.Body, "no longer exists upstream") {
		t.Fatalf("gone: %+v kind %s, want an error issue with the reason", gone, kind)
	}
	tool, kind, target = only(t, f, "mytool")
	if !tool.IsPR || kind != KindPR || target != "1.1.0" || tool.State != "open" {
		t.Fatalf("mytool: %+v kind %s target %s, want an open PR for 1.1.0", tool, kind, target)
	}
	if p := pull(t, srv, tool.Number); p["draft"] != true || tool.HeadRef != "pins/mytool" {
		t.Fatalf("mytool PR: draft %v head %s", p["draft"], tool.HeadRef)
	}
	if !strings.HasPrefix(tool.Body, "No issue: ") || !strings.Contains(tool.Body, "v1.1.0") || strings.Contains(tool.Body, "Closes") {
		t.Fatalf("mytool PR body: %q", tool.Body)
	}
	if title := issueTitle(t, srv, tool.Number); title != "pins: mytool 1.0.0 naar 1.1.0" {
		t.Errorf("mytool PR title %q", title)
	}
	want := "refs/heads/pins/core-skills-demo\nrefs/heads/pins/mytool"
	if branches := gitT(t, origin, "for-each-ref", "--format=%(refname)", "refs/heads/pins/"); branches != want {
		t.Fatalf("pins branches on origin: %q, want the demo and tool branches", branches)
	}
	return clash, tool
}

// wantTitlesWithoutTarget fails when the title of an item names its target: an Update replaces
// only the body, so a title must hold nothing that a newer target changes. The tool PR is not
// among these: its title names the versions and follows the target (TestToolTitleFollowsTarget).
func wantTitlesWithoutTarget(t *testing.T, srv *forgetest.Server, head string, its ...forge.Item) {
	t.Helper()
	for _, it := range its {
		title := issueTitle(t, srv, it.Number)
		if strings.Contains(title, head[:7]) || strings.Contains(title, "1.1.0") {
			t.Errorf("title %q of #%d names the target", title, it.Number)
		}
	}
}

// wantQuietSecondRun runs again and fails unless nothing is duplicated, posted, merged, pushed
// or changed in the checkout.
func wantQuietSecondRun(t *testing.T, env Env, srv *forgetest.Server, f *countingForge, root, origin string, clash, tool forge.Item) {
	t.Helper()
	posts := len(onlyPosts(srv))
	if err := Run(context.Background(), env); err == nil {
		t.Fatalf("second run: no error for the vanished pin")
	}
	for _, key := range []string{"core/skills/demo", clashFile, goneFile, "mytool"} {
		if n := len(items(t, f, key)); n != 1 {
			t.Errorf("after two runs pin %s has %d items, want 1", key, n)
		}
	}
	// The open error issue of the vanished pin gets its body rewritten (a PATCH); nothing is created.
	if got := onlyPosts(srv); len(got) != posts {
		t.Errorf("second run posted %d times: %+v", len(got)-posts, got[posts:])
	}
	for _, it := range []forge.Item{clash, tool} { // same kind, same target: not even a body update
		if n := writesTo(srv, it.Number); n != 0 {
			t.Errorf("second run wrote to #%d %d times", it.Number, n)
		}
	}
	if n := f.merges.Load(); n != 0 {
		t.Fatalf("the lane merged %d times", n)
	}
	if b := gitT(t, origin, "for-each-ref", "refs/heads/pins/"); b != "" {
		t.Errorf("second run pushed although nothing changed: %s", b)
	}
	if s := gitT(t, root, "status", "--porcelain"); s != "" {
		t.Errorf("the run changed the checkout:\n%s", s)
	}
}

// Fails when a pin whose result reaches .github/workflows/ (through init --upgrade) becomes a
// PR or pushes a branch instead of becoming a conflict issue, or stops the other pins.
func TestRun_workflowsTouchingMergeBecomesIssue(t *testing.T) {
	r := newLaneRepo(t)
	_, f := newFake(t)
	if err := Run(context.Background(), runEnv(r.root, r.up, f, releaseStub{})); err != nil {
		t.Fatalf("Run: %v", err)
	}
	ci, kind, target := only(t, f, ciFile)
	if ci.IsPR || kind != KindConflict || target != r.head {
		t.Fatalf("ci: %+v kind %s, want a conflict issue", ci, kind)
	}
	if !strings.Contains(ci.Body, ".github/workflows/") {
		t.Errorf("ci issue does not say why: %q", ci.Body)
	}
	for _, key := range []string{"core/skills/demo", toolFile} {
		if it, kind, _ := only(t, f, key); !it.IsPR || kind != KindPR {
			t.Errorf("%s: %+v kind %s, want a PR", key, it, kind)
		}
	}
	if got := r.pinBranches(t); !slices.Equal(got, []string{"refs/heads/pins/core-skills-demo", "refs/heads/pins/pack-core-scripts-tool.py"}) {
		t.Fatalf("pins branches %v: the workflows pin pushed, or another did not", got)
	}
}

// Fails when one failing pin stops the pins after it, or when the run does not end in an error
// that names the failed pin (and only that one).
func TestRun_exitOneButContinuesAfterPinFailure(t *testing.T) {
	r := newLaneRepo(t)
	srv, f := newFake(t)
	srv.FailFirst = map[string]int{"POST /repos/o/r/pulls": 502} // the first pin's PR: core/skills/demo
	err := Run(context.Background(), runEnv(r.root, r.up, f, releaseStub{}))
	if err == nil || !strings.Contains(err.Error(), "core/skills/demo") {
		t.Fatalf("Run: %v, want an error naming core/skills/demo", err)
	}
	if strings.Contains(err.Error(), toolFile) || strings.Contains(err.Error(), ciFile) {
		t.Fatalf("error names a pin that did not fail: %v", err)
	}
	if got := items(t, f, "core/skills/demo"); len(got) != 0 {
		t.Fatalf("demo: %+v, want nothing after the failed create", got)
	}
	if it, kind, _ := only(t, f, toolFile); !it.IsPR || kind != KindPR {
		t.Fatalf("tool.py after the failed pin: %+v kind %s, want a PR", it, kind)
	}
	if _, kind, _ := only(t, f, ciFile); kind != KindConflict {
		t.Fatalf("ci.yml after the failed pin: kind %s, want a conflict issue", kind)
	}

	// The next run finishes the failed pin without duplicating the others.
	if err := Run(context.Background(), runEnv(r.root, r.up, f, releaseStub{})); err != nil {
		t.Fatalf("second run: %v", err)
	}
	for _, key := range []string{"core/skills/demo", toolFile, ciFile} {
		only(t, f, key)
	}
}

// Fails when a pin that is current again does not get its open error issue closed by the lane.
func TestRun_measurableAgainClosesErrorIssue(t *testing.T) {
	r := newLaneRepo(t)
	_, f := newFake(t)
	toml, err := os.ReadFile(filepath.Join(r.root, "lighthouse.toml"))
	if err != nil {
		t.Fatal(err)
	}
	writeT(t, r.root, "lighthouse.toml", string(toml)+"\n"+toolToml)
	gitT(t, r.root, "commit", "-qam", "tool pin")
	gitT(t, r.root, "push", "-q", "origin", "main")

	broken := runEnv(r.root, r.up, f, releaseStub{}) // no release of o/mytool: not measurable
	if err := Run(context.Background(), broken); err == nil || !strings.Contains(err.Error(), "mytool") {
		t.Fatalf("Run without releases: %v, want an error for mytool", err)
	}
	if _, kind, _ := only(t, f, "mytool"); kind != KindError {
		t.Fatalf("mytool kind %s, want error", kind)
	}
	current := runEnv(r.root, r.up, f, releaseStub{"o/mytool": {{Tag: "v1.0.0"}}})
	if err := Run(context.Background(), current); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if it, kind, _ := only(t, f, "mytool"); kind != KindError || it.State != "closed" || !strings.Contains(it.Body, LaneClosedMarker) {
		t.Fatalf("mytool %+v, want the error issue closed by the lane", it)
	}
}

// Fails when a pin whose branch cannot be pushed (a deterministic failure that would recur
// every week) ends only in a red run instead of an error issue, when the run then exits 0, or
// when the pins after it stop.
func TestRun_pushFailureBecomesErrorIssue(t *testing.T) {
	r := newLaneRepo(t)
	// A branch named "pins" on origin makes every push to refs/heads/pins/<key> fail.
	gitT(t, r.origin, "update-ref", "refs/heads/pins", gitT(t, r.origin, "rev-parse", "main"))
	_, f := newFake(t)
	err := Run(context.Background(), runEnv(r.root, r.up, f, releaseStub{}))
	if err == nil || !strings.Contains(err.Error(), "core/skills/demo") {
		t.Fatalf("Run: %v, want an error naming core/skills/demo", err)
	}
	for _, key := range []string{"core/skills/demo", toolFile} {
		if it, kind, _ := only(t, f, key); it.IsPR || kind != KindError || it.State != "open" {
			t.Errorf("%s: %+v kind %s, want an open error issue", key, it, kind)
		}
	}
	if _, kind, _ := only(t, f, ciFile); kind != KindConflict {
		t.Fatalf("ci.yml after the failed pins: kind %s, want a conflict issue", kind)
	}
}

// withToolPin adds the mytool pin (version 1.0.0) to lighthouse.toml on origin's main.
func withToolPin(t *testing.T, r *laneRepo) {
	t.Helper()
	toml, err := os.ReadFile(filepath.Join(r.root, "lighthouse.toml"))
	if err != nil {
		t.Fatal(err)
	}
	writeT(t, r.root, "lighthouse.toml", string(toml)+"\n"+toolToml)
	gitT(t, r.root, "commit", "-qam", "tool pin")
	gitT(t, r.root, "push", "-q", "origin", "main")
}

// forge adds an issue (or, with pr, a pull request) by author to the fake forge, as someone
// other than the lane would open it, and returns its number.
func forgeItem(srv *forgetest.Server, author, state, body string, pr bool) int {
	n := 100 + len(srv.Issues)
	it := map[string]any{"number": n, "node_id": fmt.Sprintf("I_%d", n), "title": "forged", "body": body,
		"state": state, "html_url": fmt.Sprintf("https://github.com/o/r/issues/%d", n),
		"user": map[string]any{"login": author}, "labels": []any{}}
	if pr {
		it["pull_request"] = map[string]any{"url": fmt.Sprintf("https://github.com/o/r/pull/%d", n)}
		srv.Pulls = append(srv.Pulls, map[string]any{"number": n, "state": state, "body": body,
			"head": map[string]any{"ref": "evil", "sha": "x"}, "user": map[string]any{"login": author}})
	}
	if srv.Issues == nil {
		srv.Issues = map[int]map[string]any{}
	}
	srv.Issues[n] = it
	return n
}

// Fails when an item with a pin marker that someone other than the lane's bot opened counts as
// a lane item: an open forged issue would be updated or closed by the lane instead of the lane
// writing its own PR, and a forged item closed "by a human" would silence a release.
func TestRun_ignoresMarkersOfOtherAuthors(t *testing.T) {
	r := newLaneRepo(t)
	withToolPin(t, r)

	srv, f := newFake(t)
	open := forgeItem(srv, "mallory", "open", RenderErrorBody(Marker("core/skills/demo", KindConflict, "x"), "core/skills/demo", "forged"), false)
	closed := forgeItem(srv, "mallory", "closed", "forged\n"+Marker("mytool", KindPR, "1.1.0"), true)
	before := map[int]string{open: srv.Issues[open]["body"].(string), closed: srv.Issues[closed]["body"].(string)}

	if err := Run(context.Background(), runEnv(r.root, r.up, f, toolReleases)); err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantForgedItemsUntouched(t, srv, open, closed, before)
	wantOwnItemsOnly(t, f)
}

// wantForgedItemsUntouched fails when the lane changed, rewrote or posted to a forged item.
func wantForgedItemsUntouched(t *testing.T, srv *forgetest.Server, open, closed int, before map[int]string) {
	t.Helper()
	if srv.Issues[open]["state"] != "open" || srv.Issues[closed]["state"] != "closed" {
		t.Errorf("forged items changed state: #%d %v, #%d %v", open, srv.Issues[open]["state"], closed, srv.Issues[closed]["state"])
	}
	for n, body := range before {
		if srv.Issues[n]["body"] != body {
			t.Errorf("the lane rewrote the body of forged item #%d: %q", n, srv.Issues[n]["body"])
		}
	}
	for _, p := range srv.Posts {
		if strings.Contains(p.Path, fmt.Sprintf("/%d/", open)) || strings.Contains(p.Path, fmt.Sprintf("/%d/", closed)) {
			t.Errorf("the lane posted to a forged item: %s", p.Path)
		}
	}
}

// wantOwnItemsOnly fails unless the lane wrote its own demo PR and tool PR next to the forged items.
func wantOwnItemsOnly(t *testing.T, f *countingForge) {
	t.Helper()
	var demoPR, toolPR bool
	for _, it := range items(t, f, "core/skills/demo") {
		demoPR = demoPR || (it.IsPR && it.Author == laneBot && it.State == "open")
	}
	for _, it := range items(t, f, "mytool") {
		_, kind, target, _ := ParseMarker(it.Body)
		toolPR = toolPR || (it.Author == laneBot && it.IsPR && kind == KindPR && target == "1.1.0" && it.State == "open")
	}
	if !demoPR {
		t.Errorf("demo: no draft PR by the lane next to the forged issue: %+v", items(t, f, "core/skills/demo"))
	}
	if !toolPR {
		t.Errorf("mytool: the forged closed item silenced the release: %+v", items(t, f, "mytool"))
	}
}

// Fails when the lane targets the upstream HEAD instead of the newest commit that touched the
// path: an unrelated upstream commit would then update (and force-push) the open PR, recreate a
// PR a human closed, or raise the pin to a commit that measures anything but current; and when a
// commit on the path does not give a new target.
func TestRun_targetIsNewestCommitOnThePath(t *testing.T) {
	r := newLaneRepo(t)
	srv, f := newFake(t)
	env := runEnv(r.root, r.up, f, releaseStub{})
	if err := Run(context.Background(), env); err != nil {
		t.Fatalf("Run: %v", err)
	}
	pr, _, target := only(t, f, toolFile)
	if target != r.head {
		t.Fatalf("target %s, want %s", target, r.head)
	}
	branch := "refs/heads/" + BranchName(toolFile)
	pushed := gitT(t, r.origin, "rev-parse", branch)

	r.up.commit(map[string]string{"unrelated.txt": "x\n"})
	posts := len(srv.Posts)
	if err := Run(context.Background(), env); err != nil {
		t.Fatalf("second Run: %v", err)
	}
	if it, _, got := only(t, f, toolFile); got != r.head || it.Body != pr.Body {
		t.Errorf("after an unrelated upstream commit: target %s, body changed %v; want %s, unchanged", got, it.Body != pr.Body, r.head)
	}
	if got := gitT(t, r.origin, "rev-parse", branch); got != pushed {
		t.Errorf("an unrelated upstream commit force-pushed %s: %s -> %s", branch, pushed, got)
	}
	if len(srv.Posts) != posts {
		t.Errorf("an unrelated upstream commit posted: %+v", srv.Posts[posts:])
	}
	// The pin raised to the target measures current although HEAD moved on.
	raised := r.toolPin()
	raised.Commit = target
	if res := pins.MeasureSource(context.Background(), env.Git, raised); res.Status != pins.StatusCurrent {
		t.Errorf("pin raised to %s measures %s (%s), want current", target, res.Status, res.Detail)
	}

	// A human closes the PR; another unrelated commit brings it back neither.
	if err := f.ClosePR(context.Background(), pr.Number, "niet nu"); err != nil {
		t.Fatal(err)
	}
	r.up.commit(map[string]string{"unrelated.txt": "y\n"})
	if err := Run(context.Background(), env); err != nil {
		t.Fatalf("third Run: %v", err)
	}
	if got := items(t, f, toolFile); len(got) != 1 || got[0].State != "closed" {
		t.Fatalf("after a human close and an unrelated commit: %+v, want only the closed PR", got)
	}

	// A commit on the path is a new target: a new PR.
	next := r.up.commit(map[string]string{"lib/tool.py": "x = 11\ny = 2\nz = 3\nv = 4\nw = 5\n"})
	if err := Run(context.Background(), env); err != nil {
		t.Fatalf("fourth Run: %v", err)
	}
	var open []string
	for _, it := range items(t, f, toolFile) {
		if it.State == "open" {
			_, _, tg, _ := ParseMarker(it.Body)
			open = append(open, tg)
		}
	}
	if len(open) != 1 || open[0] != next {
		t.Fatalf("after a commit on the path: open targets %v, want [%s]", open, next)
	}
}

// Fails when the lane force-pushes over commits a person added to the branch of its open PR
// (the steps in the PR body invite them), rewrites that PR's body, or ends the run red for it;
// and, as the positive control, when the lane stops updating a branch that holds only its own
// commit.
func TestRun_leavesBranchWithHumanCommitsAlone(t *testing.T) {
	r := newLaneRepo(t)
	srv, f := newFake(t)
	env := runEnv(r.root, r.up, f, releaseStub{})
	if err := Run(context.Background(), env); err != nil {
		t.Fatalf("Run: %v", err)
	}
	demo, _, _ := only(t, f, "core/skills/demo")
	tool, _, _ := only(t, f, toolFile)
	// A stale error issue of the tool pin, by the lane: the next run must still close it.
	stale, err := f.CreateIssue(context.Background(), forge.NewIssue{Title: "pins: " + toolFile + " is niet te meten",
		Body: RenderErrorBody(Marker(toolFile, KindError, "old"), toolFile, "old")})
	if err != nil {
		t.Fatal(err)
	}

	// A person adds a commit to the tool pin's branch.
	toolBranch := BranchName(toolFile)
	work := t.TempDir()
	gitT(t, work, "clone", "-q", "--branch", toolBranch, r.origin, ".")
	writeT(t, work, toolFile, "x = 10\ny = 2\nz = 3\nv = 4\nw = 5 local, reviewed\n")
	gitT(t, work, "commit", "-qam", "review fix")
	gitT(t, work, "push", "-q", "origin", "HEAD:refs/heads/"+toolBranch)
	human := gitT(t, r.origin, "rev-parse", "refs/heads/"+toolBranch)
	demoTip := gitT(t, r.origin, "rev-parse", "refs/heads/"+BranchName("core/skills/demo"))

	// Upstream moves both paths: both pins get a new target.
	r.up.commit(map[string]string{
		"lib/tool.py":        "x = 11\ny = 2\nz = 3\nv = 4\nw = 5\n",
		"skills/demo/ref.md": "a\nb\nc upstream again\n",
	})
	var log bytes.Buffer
	env.Log = &log
	if err := Run(context.Background(), env); err != nil {
		t.Fatalf("second Run: %v", err)
	}
	if got := gitT(t, r.origin, "rev-parse", "refs/heads/"+toolBranch); got != human {
		t.Errorf("the lane overwrote the human commit on %s: %s -> %s", toolBranch, human, got)
	}
	if it := srv.Issues[tool.Number]; it["body"] != tool.Body || it["state"] != "open" {
		t.Errorf("tool PR #%d changed although its branch was left alone: %v", tool.Number, it)
	}
	if it := srv.Issues[stale.Number]; it["state"] != "closed" || !strings.Contains(it["body"].(string), LaneClosedMarker) {
		t.Errorf("stale error issue #%d not closed by the lane while its PR was left alone: %v", stale.Number, it["state"])
	}
	if !strings.Contains(log.String(), toolFile+": pr, #") || !strings.Contains(log.String(), "left alone") {
		t.Errorf("log does not say the tool PR was left alone: %q", log.String())
	}
	if got := gitT(t, r.origin, "rev-parse", "refs/heads/"+BranchName("core/skills/demo")); got == demoTip {
		t.Errorf("the demo branch, with only the lane's commit, was not updated to the new target")
	}
	if it := srv.Issues[demo.Number]; it["body"] == demo.Body {
		t.Errorf("demo PR #%d body not updated to the new target", demo.Number)
	}
}

// Fails when the human-commit guard depends on history depth: in the workflow's shallow
// checkout, after main moved on, the lane's own branch must still count as the lane's and its
// open PR must still follow a new target.
func TestRun_shallowCheckoutStillUpdatesOwnPR(t *testing.T) {
	r := newLaneRepo(t)
	srv, f := newFake(t)
	if err := Run(context.Background(), runEnv(r.root, r.up, f, releaseStub{})); err != nil {
		t.Fatalf("Run: %v", err)
	}
	tool, _, _ := only(t, f, toolFile)
	toolBranch := "refs/heads/" + BranchName(toolFile)
	before := gitT(t, r.origin, "rev-parse", toolBranch)

	// Main moves on after the lane's push, by someone else.
	writeT(t, r.root, "README.md", "moved on\n")
	gitT(t, r.root, "add", "README.md")
	gitT(t, r.root, "commit", "-qm", "main moves on")
	gitT(t, r.root, "push", "-q", "origin", "main")

	shallow, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	gitT(t, shallow, "clone", "-q", "--depth", "1", fileURL(r.origin), ".")
	if got := gitT(t, shallow, "rev-parse", "--is-shallow-repository"); got != "true" {
		t.Fatalf("checkout is not shallow: %s", got)
	}
	r.up.commit(map[string]string{"lib/tool.py": "x = 12\ny = 2\nz = 3\nv = 4\nw = 5\n"})
	var log bytes.Buffer
	env := runEnv(shallow, r.up, f, releaseStub{})
	env.Log = &log
	if err := Run(context.Background(), env); err != nil {
		t.Fatalf("shallow Run: %v", err)
	}
	if got := gitT(t, r.origin, "rev-parse", toolBranch); got == before {
		t.Errorf("the lane left its own branch alone in a shallow checkout; log %q", log.String())
	}
	if srv.Issues[tool.Number]["body"] == tool.Body {
		t.Errorf("tool PR #%d body not updated to the new target; log %q", tool.Number, log.String())
	}
}

// Fails when the lane compares its bot login case-sensitively: GitHub logins ignore case, so a
// bot_login written in another case would make the lane disown its own items and duplicate them.
func TestRun_botLoginIgnoresCase(t *testing.T) {
	r := newLaneRepo(t)
	_, f := newFake(t)
	env := runEnv(r.root, r.up, f, releaseStub{})
	env.BotLogin = strings.ToUpper(laneBot)
	for i := 0; i < 2; i++ {
		if err := Run(context.Background(), env); err != nil {
			t.Fatalf("Run %d: %v", i, err)
		}
	}
	for _, key := range []string{"core/skills/demo", toolFile, ciFile} {
		only(t, f, key)
	}
}

var toolReleasesTo12 = releaseStub{"o/mytool": append([]forge.Release{{Tag: "v1.2.0", Name: "1.2"}}, toolReleases["o/mytool"]...)}

// toolRepo is newLaneRepo with the mytool pin behind by 1.1.0.
func toolRepo(t *testing.T) *laneRepo {
	t.Helper()
	r := newLaneRepo(t)
	withToolPin(t, r)
	return r
}

// Fails when the title of an open tool PR does not follow a newer target (an Update replaced only
// the body), when its body does not follow, or when the new target opens a second PR.
func TestToolTitleFollowsTarget(t *testing.T) {
	r := toolRepo(t)
	srv, f := newFake(t)
	if err := Run(context.Background(), runEnv(r.root, r.up, f, toolReleases)); err != nil {
		t.Fatalf("Run: %v", err)
	}
	pr, _, _ := only(t, f, "mytool")
	if title := issueTitle(t, srv, pr.Number); title != "pins: mytool 1.0.0 naar 1.1.0" {
		t.Fatalf("title %q after the first run", title)
	}
	if err := Run(context.Background(), runEnv(r.root, r.up, f, toolReleasesTo12)); err != nil {
		t.Fatalf("second Run: %v", err)
	}
	got, kind, target := only(t, f, "mytool")
	if !got.IsPR || got.State != "open" || kind != KindPR || target != "1.2.0" || got.Number != pr.Number {
		t.Fatalf("after the second run: %+v kind %s target %s, want the same PR on 1.2.0", got, kind, target)
	}
	if title := issueTitle(t, srv, pr.Number); title != "pins: mytool 1.0.0 naar 1.2.0" {
		t.Errorf("title %q, want it to follow the target 1.2.0", title)
	}
	if !strings.Contains(got.Body, "v1.2.0") {
		t.Errorf("body not updated: %q", got.Body)
	}
}

// Fails when an open behind issue of a tool pin stays open next to the new PR, or when its closing
// comment does not name that PR.
func TestToolBehindIssueClosedByPR(t *testing.T) {
	r := toolRepo(t)
	srv, f := newFake(t)
	old, err := f.CreateIssue(context.Background(), forge.NewIssue{Title: "pins: mytool 1.0.0 staat achter upstream",
		Body: Marker("mytool", KindBehind, "1.1.0") + "\n\nachter"})
	if err != nil {
		t.Fatal(err)
	}
	if err := Run(context.Background(), runEnv(r.root, r.up, f, toolReleases)); err != nil {
		t.Fatalf("Run: %v", err)
	}
	var open []forge.Item
	for _, it := range items(t, f, "mytool") {
		if it.State == "open" {
			open = append(open, it)
		}
	}
	if len(open) != 1 || !open[0].IsPR {
		t.Fatalf("open items %+v, want exactly the PR", open)
	}
	if srv.Issues[old.Number]["state"] != "closed" {
		t.Fatalf("behind issue #%d not closed: %v", old.Number, srv.Issues[old.Number]["state"])
	}
	comments := srv.IssueComments(old.Number)
	if len(comments) == 0 || !strings.Contains(fmt.Sprint(comments[len(comments)-1]["body"]), fmt.Sprintf("#%d", open[0].Number)) {
		t.Errorf("closing comment %v does not name PR #%d", comments, open[0].Number)
	}
}

// Fails when a PR a human closed for 1.1.0 is opened again for 1.1.0, or when that mute also
// silences a later target 1.2.0.
func TestToolHumanClosedPRMutesTarget(t *testing.T) {
	r := toolRepo(t)
	_, f := newFake(t)
	if err := Run(context.Background(), runEnv(r.root, r.up, f, toolReleases)); err != nil {
		t.Fatalf("Run: %v", err)
	}
	pr, _, _ := only(t, f, "mytool")
	if err := f.ClosePR(context.Background(), pr.Number, "niet nu"); err != nil {
		t.Fatal(err)
	}
	if err := Run(context.Background(), runEnv(r.root, r.up, f, toolReleases)); err != nil {
		t.Fatalf("second Run: %v", err)
	}
	if got := items(t, f, "mytool"); len(got) != 1 || got[0].State != "closed" {
		t.Fatalf("after a human close: %+v, want only the closed PR", got)
	}
	if err := Run(context.Background(), runEnv(r.root, r.up, f, toolReleasesTo12)); err != nil {
		t.Fatalf("third Run: %v", err)
	}
	var open []string
	for _, it := range items(t, f, "mytool") {
		if it.State == "open" {
			_, _, tg, _ := ParseMarker(it.Body)
			open = append(open, tg)
		}
	}
	if len(open) != 1 || open[0] != "1.2.0" {
		t.Fatalf("after a newer release: open targets %v, want [1.2.0]", open)
	}
}

// Fails when the lane force-pushes over a commit a person added to pins/mytool, patches that PR
// (title or body) or ends the run red for it.
func TestToolPRWithForeignCommitIsLeftAlone(t *testing.T) {
	r := toolRepo(t)
	srv, f := newFake(t)
	if err := Run(context.Background(), runEnv(r.root, r.up, f, toolReleases)); err != nil {
		t.Fatalf("Run: %v", err)
	}
	pr, _, _ := only(t, f, "mytool")
	title := issueTitle(t, srv, pr.Number)
	work := t.TempDir()
	gitT(t, work, "clone", "-q", "--branch", "pins/mytool", r.origin, ".")
	writeT(t, work, "review.txt", "naar aanleiding van de review\n")
	gitT(t, work, "add", "review.txt")
	gitT(t, work, "commit", "-qm", "review fix")
	gitT(t, work, "push", "-q", "origin", "HEAD:refs/heads/pins/mytool")
	tip := gitT(t, r.origin, "rev-parse", "refs/heads/pins/mytool")
	before := writesTo(srv, pr.Number)

	var log bytes.Buffer
	env := runEnv(r.root, r.up, f, toolReleasesTo12) // a newer target: Decide asks for an update
	env.Log = &log
	if err := Run(context.Background(), env); err != nil {
		t.Fatalf("second Run: %v", err)
	}
	if got := gitT(t, r.origin, "rev-parse", "refs/heads/pins/mytool"); got != tip {
		t.Errorf("the lane overwrote the foreign commit: %s -> %s", tip, got)
	}
	if n := writesTo(srv, pr.Number) - before; n != 0 {
		t.Errorf("the PR was touched %d times although its branch was left alone", n)
	}
	got, _, target := only(t, f, "mytool")
	if target != "1.1.0" || got.Body != pr.Body || issueTitle(t, srv, pr.Number) != title {
		t.Errorf("PR changed: target %s, title %q", target, issueTitle(t, srv, pr.Number))
	}
	if !strings.Contains(log.String(), fmt.Sprintf("mytool: pr, #%d left alone", pr.Number)) {
		t.Errorf("log does not name the PR: %q", log.String())
	}
}

// writesTo counts the writes (anything but a GET) the fake recorded on issue or pull number n.
func writesTo(srv *forgetest.Server, n int) int {
	var c int
	for _, p := range srv.Posts {
		if strings.HasSuffix(p.Path, fmt.Sprintf("/issues/%d", n)) || strings.HasSuffix(p.Path, fmt.Sprintf("/pulls/%d", n)) {
			c++
		}
	}
	return c
}

// onlyPosts are the POST requests the fake recorded; its Posts also hold PATCH and DELETE.
func onlyPosts(srv *forgetest.Server) []forgetest.Post {
	var out []forgetest.Post
	for _, p := range srv.Posts {
		if p.Method == http.MethodPost {
			out = append(out, p)
		}
	}
	return out
}

// fileURL is the file:// URL of a local path: three slashes, and `/` also on Windows.
func fileURL(p string) string {
	return "file:///" + strings.TrimPrefix(filepath.ToSlash(p), "/")
}
