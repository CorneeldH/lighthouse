package cli

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/forge/forgetest"
	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/telemetry/collect"
)

func TestPackBehind(t *testing.T) {
	// A stub that always returns false, nil fails the true rows and the error row;
	// an always-true implementation fails the false rows.
	tests := []struct {
		manifest, binary string
		behind           bool
		wantErr          bool
	}{
		{"v0.9.0", "v0.22.0", true, false},
		{"v0.22.0", "v0.22.0", false, false},
		{"v0.22.0", "v0.22.3", false, false},
		{"v0.22.0", "v0.23.0-rc.1", true, false},
		{"dev", "v0.22.0", false, false},
		{"v0.22.0", "dev", false, false},
		{"v0.23.0", "v0.22.0", false, false},
		{"v0.9.0", "v1.0.0", true, false},
		{"nonsense", "v0.22.0", false, true},
		{"v0.22.0", "nonsense", false, true},
	}
	for _, tc := range tests {
		t.Run(tc.manifest+"_"+tc.binary, func(t *testing.T) {
			got, err := packBehind(tc.manifest, tc.binary)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
			if got != tc.behind {
				t.Errorf("packBehind(%q, %q) = %v, want %v", tc.manifest, tc.binary, got, tc.behind)
			}
		})
	}
}

const testAC = "Acceptance criteria"

// criteriaSection is the text from the criteria heading to the first machine line.
func criteriaSection(t *testing.T, body string) string {
	t.Helper()
	i := strings.Index(body, "### "+testAC)
	j := strings.Index(body, packBehindMarker)
	if i < 0 || j < i {
		t.Fatalf("no criteria section in %q", body)
	}
	return body[i:j]
}

func TestPackIssueTextNL(t *testing.T) {
	// Fails with a stub returning empty strings; each ordered fragment fails when its
	// part of the body is dropped (the skill paths and `## Controller run` fail when the
	// controller-mode check is dropped or names another file or heading); the version check
	// fails if a version leaks into a criterion.
	title, body := packIssueText("nl", testAC, "v0.9.0", "v0.22.0")
	if title != "Pakket loopt achter: v0.9.0 → v0.22.0" {
		t.Errorf("title = %q", title)
	}
	pos := 0
	for _, frag := range []string{
		"v0.9.0", "v0.22.0",
		"Controller", "/lighthouse-upgrade",
		"lighthouse init --upgrade",
		"`.claude/skills/lighthouse-upgrade/SKILL.md`", "`.agents/skills/lighthouse-upgrade/SKILL.md`",
		"`## Controller run`",
		"### " + testAC,
		packBehindMarker, packFromMarker("v0.9.0"), packTargetMarker("v0.22.0"),
	} {
		i := strings.Index(body[pos:], frag)
		if i < 0 {
			t.Fatalf("fragment %q missing or out of order after offset %d in:\n%s", frag, pos, body)
		}
		pos += i + len(frag)
	}
	for _, tag := range []string{"releases/tag/v0.9.0", "releases/tag/v0.22.0"} {
		if !strings.Contains(body, tag) {
			t.Errorf("body lacks release link %q", tag)
		}
	}
	ac := criteriaSection(t, body)
	if strings.Contains(ac, "v0.") || strings.Contains(ac, "0.22") {
		t.Errorf("criteria name a version: %q", ac)
	}
	if n := strings.Count(ac, "- [ ] "); n != 3 {
		t.Errorf("checkboxes = %d, want 3", n)
	}
}

func TestPackIssueTextEN(t *testing.T) {
	title, body := packIssueText("en", testAC, "v0.9.0", "v0.22.0")
	if title != "Pack is behind: v0.9.0 → v0.22.0" {
		t.Errorf("title = %q", title)
	}
	if strings.Contains(body, "Pakket") {
		t.Errorf("English body holds Dutch text: %s", body)
	}
	// Fails when the English controller-mode check is dropped or names another file or heading.
	for _, frag := range []string{
		"`.claude/skills/lighthouse-upgrade/SKILL.md`", "`.agents/skills/lighthouse-upgrade/SKILL.md`",
		"has a `## Controller run` section",
	} {
		if !strings.Contains(body, frag) {
			t.Errorf("body lacks %q:\n%s", frag, body)
		}
	}
	if n := strings.Count(criteriaSection(t, body), "- [ ] "); n != 3 {
		t.Errorf("checkboxes = %d, want 3", n)
	}
}

func TestPackMarkerValue(t *testing.T) {
	body := "text\n" + packBehindMarker + "\n" + packFromMarker("v0.9.0") + "\n" + packTargetMarker("v0.22.0") + "\n"
	if v, ok := packMarkerValue(body, "from"); !ok || v != "v0.9.0" {
		t.Errorf("from = %q, %v", v, ok)
	}
	if v, ok := packMarkerValue(body, "target"); !ok || v != "v0.22.0" {
		t.Errorf("target = %q, %v", v, ok)
	}
	// A shorter version is not found as a prefix of a longer one.
	if v, _ := packMarkerValue("<!-- lighthouse-pack-target: v0.22.0 -->", "target"); v == "v0.2.0" || v != "v0.22.0" {
		t.Errorf("target = %q", v)
	}
	if _, ok := packMarkerValue("no markers here", "from"); ok {
		t.Error("ok = true without a line")
	}
}

func TestPackRefreshKeepsCriteriaAndFrom(t *testing.T) {
	_, body := packIssueText("nl", testAC, "v0.9.0", "v0.22.0")
	body = strings.Replace(body, "- [ ] ", "- [x] ", 1)
	title, nb := packRefresh("nl", testAC, body, "v0.23.0")
	if title != "Pakket loopt achter: v0.9.0 → v0.23.0" {
		t.Errorf("title = %q", title)
	}
	if criteriaSection(t, nb) != criteriaSection(t, body) {
		t.Errorf("criteria changed:\n%s\nvs\n%s", criteriaSection(t, nb), criteriaSection(t, body))
	}
	if v, _ := packMarkerValue(nb, "from"); v != "v0.9.0" {
		t.Errorf("from = %q", v)
	}
	if v, _ := packMarkerValue(nb, "target"); v != "v0.23.0" {
		t.Errorf("target = %q", v)
	}
	if !strings.Contains(nb, "releases/tag/v0.23.0") || strings.Contains(nb, "v0.22.0") {
		t.Errorf("text not refreshed: %s", nb)
	}
}

func TestPackRefreshWithoutHeading(t *testing.T) {
	body := "my own notes\n" + packBehindMarker + "\n" + packFromMarker("v0.9.0") + "\n" + packTargetMarker("v0.22.0") + "\nmore\n"
	title, nb := packRefresh("en", testAC, body, "v0.23.0")
	want := strings.Replace(body, packTargetMarker("v0.22.0"), packTargetMarker("v0.23.0"), 1)
	if nb != want {
		t.Errorf("body = %q, want %q", nb, want)
	}
	if title != "Pack is behind: v0.9.0 → v0.23.0" {
		t.Errorf("title = %q", title)
	}
}

func TestPackRefreshWithoutFrom(t *testing.T) {
	// Fails if packRefresh ignores the missing from line (title "v -> ..." or a rewritten
	// body with `pack-from: v` and a release link ending in /tag/v).
	_, fresh := packIssueText("nl", testAC, "v0.9.0", "v0.22.0")
	body := strings.Replace(fresh, packFromMarker("v0.9.0")+"\n", "", 1)
	title, nb := packRefresh("nl", testAC, body, "v0.23.0")
	if title != "" {
		t.Errorf("title = %q, want empty (unchanged)", title)
	}
	want := strings.Replace(body, packTargetMarker("v0.22.0"), packTargetMarker("v0.23.0"), 1)
	if nb != want {
		t.Errorf("body = %q, want %q", nb, want)
	}
}

// packManifest is a manifest.toml with version v.
func packManifest(v string) string {
	return fmt.Sprintf("version = %q\npackages = [\"core\"]\n", v)
}

// packClone is a clone of a new bare origin; when manifest is not "" its main carries it as
// .lighthouse/manifest.toml, else main has only a README. It returns the clone and the origin.
func packClone(t *testing.T, manifest string) (dir, origin string) {
	t.Helper()
	root := t.TempDir()
	origin, dir = filepath.Join(root, "origin.git"), filepath.Join(root, "work")
	mustGit(t, root, "init", "-q", "--bare", "-b", "main", origin)
	mustGit(t, root, "clone", "-q", origin, dir)
	packCommit(t, dir, "README.md", "x\n")
	if manifest != "" {
		packCommit(t, dir, ".lighthouse/manifest.toml", manifest)
	}
	mustGit(t, dir, "push", "-q", "origin", "HEAD:main")
	return dir, origin
}

// packCommit writes content to name in dir and commits it.
func packCommit(t *testing.T, dir, name, content string) {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	mustGit(t, dir, "add", name)
	mustGit(t, dir, "commit", "-q", "-m", "c")
}

// packFixture is a proposeFixture whose repos o/r, o/r2, … each have a clone of their own origin,
// a board with the To do option, and a binary at v0.22.0.
type packFixture struct {
	*proposeFixture
}

// newPackFixture has one repo per manifest text ("" is a repo without a manifest).
func newPackFixture(t *testing.T, language string, manifests ...string) *packFixture {
	t.Helper()
	isolateGit(t)
	f := &packFixture{newProposeFixture(t, language)}
	f.repos, f.tick = nil, map[string]forge.Forge{}
	for i, m := range manifests {
		slug := "o/r"
		if i > 0 {
			slug = fmt.Sprintf("o/r%d", i+1)
		}
		dir, _ := packClone(t, m)
		repo := repoconfig.Repo{Slug: slug, Language: language, Dir: dir, DefaultBranch: "main",
			Board: &repoconfig.Board{ProjectNumber: 3, ProjectID: "PVT_x", StatusFieldID: "SF",
				StatusOptions: map[string]string{"To do": "t1", "Controller": "c1"}}}
		f.repos = append(f.repos, repo)
		f.tick[slug] = botForge(t, f.env, repo).Forge
	}
	f.env.BinaryVersion = func() string { return "v0.22.0" }
	return f
}

func (f *packFixture) run() (bool, string) {
	f.t.Helper()
	var errOut bytes.Buffer
	failed := proposePackUpgrades(context.Background(), f.env, f.repos, f.tick, &errOut)
	return failed, errOut.String()
}

// writes are the writes to the forge, in order: "create <title>", "edit <n> <field>…",
// "add <n>" (to the board) and "status <option>".
func (f *packFixture) writes() []string {
	var out []string
	for _, p := range f.srv.Posts {
		if w := describeWrite(p); w != "" {
			out = append(out, w)
		}
	}
	return out
}

// describeWrite names one write to the forge as writes lists it; "" is a graphql call.
func describeWrite(p forgetest.Post) string {
	parts := strings.Split(p.Path, "/")
	switch {
	case p.Path == "/graphql":
		return ""
	case len(parts) >= 5 && parts[3] == "projectsV2":
		return describeBoardWrite(p, parts)
	case len(parts) >= 5 && parts[4] == "issues":
		return describeIssueWrite(p, parts)
	}
	return p.Method + " " + p.Path
}

// describeIssueWrite is the create or edit of an issue; any other issue write is "<method> <path>".
func describeIssueWrite(p forgetest.Post, parts []string) string {
	if p.Method == "POST" && len(parts) == 5 { // /repos/o/r/issues
		return fmt.Sprintf("create %v", p.Body["title"])
	}
	if p.Method == "PATCH" && len(parts) == 6 {
		return describeEdit(parts[5], p.Body)
	}
	return p.Method + " " + p.Path
}

// describeBoardWrite is the add of an item to the board or the set of its status.
func describeBoardWrite(p forgetest.Post, parts []string) string {
	if p.Method == "POST" && len(parts) == 6 {
		return fmt.Sprintf("add %v", p.Body["number"])
	}
	if p.Method == "PATCH" && len(parts) == 7 {
		fields, _ := p.Body["fields"].([]any)
		field, _ := fields[0].(map[string]any)
		return fmt.Sprintf("status %v", field["value"])
	}
	return p.Method + " " + p.Path
}

// describeEdit is "edit <n>" followed by the title and body fields the edit carries.
func describeEdit(n string, body map[string]any) string {
	w := "edit " + n
	for _, k := range []string{"title", "body"} {
		if _, ok := body[k]; ok {
			w += " " + k
		}
	}
	return w
}

func (f *packFixture) wantWrites(want ...string) {
	f.t.Helper()
	got := f.writes()
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		f.t.Errorf("writes = %q, want %q", got, want)
	}
}

// packBody is the body of an issue the tick made for from → target.
func packBody(from, target string) string {
	_, body := packIssueText("en", testAC, from, target)
	return body
}

func TestPackUpgradeCreatesIssue(t *testing.T) {
	// Fails without CreateIssue, AddToBoard or SetStatus("To do"), or with another status.
	f := newPackFixture(t, "en", packManifest("0.9.0"))
	if failed, out := f.run(); failed || out != "" {
		t.Fatalf("failed = %v, log = %q", failed, out)
	}
	f.wantWrites("create Pack is behind: v0.9.0 → v0.22.0", "add 1", "status t1")
	body := fmt.Sprint(f.srv.Issues[1]["body"])
	want := packBehindMarker + "\n" + packFromMarker("v0.9.0") + "\n" + packTargetMarker("v0.22.0") + "\n"
	if !strings.HasSuffix(body, want) {
		t.Errorf("body does not end in the three machine lines:\n%s", body)
	}
}

func TestPackUpgradeUpdatesLowerTarget(t *testing.T) {
	// Fails when an open issue with a lower target is left alone, or a new one is made, or
	// the checked criterion or from is lost.
	f := newPackFixture(t, "en", packManifest("0.9.0"))
	old := strings.Replace(packBody("v0.9.0", "v0.20.0"), "- [ ] `lighthouse check-instructions`", "- [x] `lighthouse check-instructions`", 1)
	f.existing(1, "open", old)
	if failed, out := f.run(); failed || out != "" {
		t.Fatalf("failed = %v, log = %q", failed, out)
	}
	f.wantWrites("edit 1 title body")
	it := f.srv.Issues[1]
	if it["title"] != "Pack is behind: v0.9.0 → v0.22.0" {
		t.Errorf("title = %v", it["title"])
	}
	body := fmt.Sprint(it["body"])
	for _, want := range []string{"- [x] `lighthouse check-instructions`", packFromMarker("v0.9.0"), packTargetMarker("v0.22.0")} {
		if !strings.Contains(body, want) {
			t.Errorf("body lacks %q:\n%s", want, body)
		}
	}
}

func TestPackUpgradeUpdatesWithoutFromKeepsTitle(t *testing.T) {
	// Fails when the caller passes packRefresh's empty title on to EditIssue.
	f := newPackFixture(t, "en", packManifest("0.9.0"))
	f.existing(1, "open", "hand made\n"+packBehindMarker+"\n"+packTargetMarker("v0.20.0")+"\n")
	if failed, out := f.run(); failed || out != "" {
		t.Fatalf("failed = %v, log = %q", failed, out)
	}
	f.wantWrites("edit 1 body")
	if got := f.srv.Issues[1]["title"]; got != "old" {
		t.Errorf("title = %v, want the old one", got)
	}
	if body := fmt.Sprint(f.srv.Issues[1]["body"]); !strings.Contains(body, packTargetMarker("v0.22.0")) {
		t.Errorf("body = %q, want the new target", body)
	}
}

func TestPackUpgradeSameTargetNoWrite(t *testing.T) {
	// Fails when an open issue on the binary's minor is rewritten (or a patch target counts as lower).
	f := newPackFixture(t, "en", packManifest("0.9.0"))
	f.existing(1, "open", packBody("v0.9.0", "v0.22.0"))
	f.existing(2, "open", "other\n")
	f.env.BinaryVersion = func() string { return "v0.22.4" }
	if failed, out := f.run(); failed || out != "" {
		t.Fatalf("failed = %v, log = %q", failed, out)
	}
	f.wantWrites()
}

func TestPackUpgradeClosedBlocks(t *testing.T) {
	// Fails when a closed issue (no state_reason) on the same from and target does not hold a new one.
	f := newPackFixture(t, "en", packManifest("0.9.0"))
	f.existing(1, "closed", packBody("v0.9.0", "v0.22.0"))
	if failed, out := f.run(); failed || out != "" {
		t.Fatalf("failed = %v, log = %q", failed, out)
	}
	f.wantWrites()
}

func TestPackUpgradeClosedLowerTargetCreates(t *testing.T) {
	// Fails when the target condition of the closed-issue rule is dropped.
	f := newPackFixture(t, "en", packManifest("0.9.0"))
	f.existing(1, "closed", packBody("v0.9.0", "v0.21.0"))
	f.run()
	f.wantWrites("create Pack is behind: v0.9.0 → v0.22.0", "add 2", "status t1")
}

func TestPackUpgradeClosedPartialUpgradeCreates(t *testing.T) {
	// Fails when the from condition of the closed-issue rule is dropped.
	f := newPackFixture(t, "en", packManifest("0.15.0"))
	f.existing(1, "closed", packBody("v0.9.0", "v0.22.0"))
	f.run()
	f.wantWrites("create Pack is behind: v0.15.0 → v0.22.0", "add 2", "status t1")
}

func TestPackUpgradeClosedWithoutMarkersBlocksNothing(t *testing.T) {
	// Fails when a closed issue without from or target holds a new one, or panics.
	f := newPackFixture(t, "en", packManifest("0.9.0"))
	f.existing(1, "closed", packBehindMarker+"\n"+packTargetMarker("v0.22.0")+"\n")
	f.existing(2, "closed", packBehindMarker+"\n"+packFromMarker("v0.9.0")+"\n")
	f.run()
	f.wantWrites("create Pack is behind: v0.9.0 → v0.22.0", "add 3", "status t1")
}

func TestPackUpgradeIgnoresPR(t *testing.T) {
	// Fails when a pull request with the marker counts as the open issue.
	f := newPackFixture(t, "en", packManifest("0.9.0"))
	body := packBody("v0.9.0", "v0.20.0")
	f.existing(1, "open", body)
	f.srv.Issues[1]["pull_request"] = map[string]any{}
	f.srv.Pulls = []map[string]any{{"number": 1, "title": "old", "body": body, "head": map[string]any{"ref": "b"}}}
	f.run()
	f.wantWrites("create Pack is behind: v0.9.0 → v0.22.0", "add 2", "status t1")
}

func TestPackUpgradeHighestOpenWins(t *testing.T) {
	// Fails when the lowest (or every) open marker issue is updated.
	f := newPackFixture(t, "en", packManifest("0.9.0"))
	f.existing(3, "open", packBody("v0.9.0", "v0.20.0"))
	f.existing(5, "open", packBody("v0.9.0", "v0.20.0"))
	f.run()
	f.wantWrites("edit 5 title body")
}

func TestPackUpgradeBodyCriteriaHaveNoVersion(t *testing.T) {
	// Fails when the created issue's criteria name a version.
	f := newPackFixture(t, "en", packManifest("0.9.0"))
	f.run()
	criteria := criteriaSection(t, fmt.Sprint(f.srv.Issues[1]["body"]))
	for _, v := range []string{"0.9", "0.22"} {
		if strings.Contains(criteria, v) {
			t.Errorf("criteria name %s:\n%s", v, criteria)
		}
	}
}

func TestPackUpgradeOncePerHour(t *testing.T) {
	// Fails without the time file gate.
	f := newPackFixture(t, "en", packManifest("0.9.0"))
	f.srv.Fail = map[string]int{"GET /repos/o/r/issues": 500}
	if failed, out := f.run(); !failed || strings.Count(out, "\n") != 1 {
		t.Fatalf("failed = %v, log = %q, want failed and one line", failed, out)
	}
	stateDir, err := collect.StateDir(f.env.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(stateDir, "telemetry", lastPackCheckFile)); err != nil {
		t.Errorf("time file after a failed look: %v", err)
	}
	calls := f.srv.Count("/repos/o/r/issues")
	f.now = t0.Add(59 * time.Minute)
	if failed, out := f.run(); failed || out != "" {
		t.Errorf("within the hour: failed = %v, log = %q", failed, out)
	}
	if got := f.srv.Count("/repos/o/r/issues"); got != calls {
		t.Errorf("forge calls within the hour: %d, want %d", got, calls)
	}
	f.now = t0.Add(61 * time.Minute)
	f.run()
	if got := f.srv.Count("/repos/o/r/issues"); got == calls {
		t.Error("no forge call after the hour")
	}
}

func TestPackUpgradeSkipsBadManifest(t *testing.T) {
	// Fails when a skip sets failed, makes an issue, or stops the next repo.
	for name, m := range map[string]string{
		"missing":     "",
		"dev":         packManifest("dev"),
		"no version":  "packages = [\"core\"]\n",
		"unparseable": "version = \n",
		"bad version": packManifest("nonsense"),
	} {
		t.Run(name, func(t *testing.T) {
			f := newPackFixture(t, "en", m, packManifest("0.9.0"))
			failed, out := f.run()
			if failed || strings.Count(out, "\n") != 1 || !strings.Contains(out, "o/r:") {
				t.Errorf("failed = %v, log = %q, want one line for o/r and no failure", failed, out)
			}
			f.wantWrites("create Pack is behind: v0.9.0 → v0.22.0", "add 1", "status t1")
		})
	}
}

func TestPackUpgradeOldStrictlyInvalidManifestStillCreates(t *testing.T) {
	// Fails when the origin manifest is read with manifest.Read's strict checks.
	old := "version = \"0.9.0\"\npackages = [\"core\"]\nlegacy = true\n\n[[unit]]\nkind = \"file\"\npath = \"../outside.txt\"\n" +
		"package = \"core\"\nversion = \"0.9.0\"\nsha256 = \"" + strings.Repeat("a", 64) + "\"\n"
	f := newPackFixture(t, "en", old)
	if failed, out := f.run(); failed || out != "" {
		t.Fatalf("failed = %v, log = %q", failed, out)
	}
	f.wantWrites("create Pack is behind: v0.9.0 → v0.22.0", "add 1", "status t1")
}

func TestPackUpgradeFetchFails(t *testing.T) {
	// Fails when a failed fetch is a silent skip (no failed) or stops the next repo.
	f := newPackFixture(t, "en", packManifest("0.9.0"), packManifest("0.9.0"))
	mustGit(t, f.repos[0].Dir, "remote", "set-url", "origin", filepath.Join(t.TempDir(), "gone.git"))
	failed, out := f.run()
	if !failed || strings.Count(out, "\n") != 1 || !strings.Contains(out, "o/r:") {
		t.Errorf("failed = %v, log = %q, want failed and one line for o/r", failed, out)
	}
	f.wantWrites("create Pack is behind: v0.9.0 → v0.22.0", "add 1", "status t1")
	if got := f.srv.Count("/repos/o/r/issues"); got != 0 {
		t.Errorf("forge of o/r asked %d times after a failed fetch", got)
	}
}

func TestPackUpgradeNoForgeFails(t *testing.T) {
	// Fails when a repo without a forge this tick is skipped silently or stops the next.
	f := newPackFixture(t, "en", packManifest("0.9.0"), packManifest("0.9.0"))
	delete(f.tick, "o/r")
	failed, out := f.run()
	if !failed || strings.Count(out, "\n") != 1 || !strings.Contains(out, "o/r ") {
		t.Errorf("failed = %v, log = %q, want failed and one line for o/r", failed, out)
	}
	f.wantWrites("create Pack is behind: v0.9.0 → v0.22.0", "add 1", "status t1")
}

func TestPackUpgradeReadsOriginNotWorktree(t *testing.T) {
	// Fails when the version comes from the worktree or a stale origin/main (no fetch).
	f := newPackFixture(t, "en", packManifest("0.9.0"))
	other := filepath.Join(t.TempDir(), "other")
	origin := mustGit(t, f.repos[0].Dir, "remote", "get-url", "origin")
	mustGit(t, t.TempDir(), "clone", "-q", origin, other)
	packCommit(t, other, ".lighthouse/manifest.toml", packManifest("0.22.0"))
	mustGit(t, other, "push", "-q", "origin", "HEAD:main")
	if failed, out := f.run(); failed || out != "" {
		t.Fatalf("failed = %v, log = %q", failed, out)
	}
	f.wantWrites()
}

func TestPackUpgradeDevBinaryIsSilent(t *testing.T) {
	// Fails when a dev binary logs, looks, or writes the time file.
	f := newPackFixture(t, "en", packManifest("0.9.0"))
	f.env.BinaryVersion = func() string { return "dev" }
	if failed, out := f.run(); failed || out != "" {
		t.Fatalf("failed = %v, log = %q", failed, out)
	}
	f.wantWrites()
	stateDir, err := collect.StateDir(f.env.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(stateDir, "telemetry", lastPackCheckFile)); !os.IsNotExist(err) {
		t.Errorf("time file with a dev binary: %v", err)
	}
}

func TestPackUpgradeBoardFailureKeepsIssue(t *testing.T) {
	// Fails when a board failure is silent, removes the issue, or the next look makes a second one.
	f := newPackFixture(t, "en", packManifest("0.9.0"))
	f.srv.Fail = map[string]int{"POST /users/o/projectsV2/3/items": 500}
	failed, out := f.run()
	if !failed || strings.Count(out, "\n") != 1 {
		t.Fatalf("failed = %v, log = %q, want failed and one line", failed, out)
	}
	f.srv.Fail = nil
	f.now = t0.Add(2 * time.Hour)
	if failed, out := f.run(); failed || out != "" {
		t.Fatalf("second look: failed = %v, log = %q", failed, out)
	}
	f.wantWrites("create Pack is behind: v0.9.0 → v0.22.0", "add 1")
	if n := len(f.issues()); n != 1 {
		t.Errorf("issues = %d, want 1", n)
	}
}

func TestPackUpgradeIgnoresCwdLighthouseToml(t *testing.T) {
	// Fails when the heading comes from the headings or lighthouse.toml in the working directory.
	f := newPackFixture(t, "nl", packManifest("0.9.0"))
	cwd := t.TempDir()
	if err := os.MkdirAll(filepath.Join(cwd, ".lighthouse"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cwd, ".lighthouse", "headings.toml"), []byte("[acceptance_criteria]\nnl = \"Verkeerd\"\nen = \"Wrong\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cwd, "lighthouse.toml"), []byte("[project]\nlanguage = \"en\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(cwd)
	f.run()
	body := fmt.Sprint(f.srv.Issues[1]["body"])
	if !strings.Contains(body, "### Acceptatiecriteria\n") || strings.Contains(body, "Verkeerd") {
		t.Errorf("body heading is not the embedded nl one:\n%s", body)
	}
}

func TestRunTickTailProposesPackUpgrade(t *testing.T) {
	// Fails when runTickTail does not call proposePackUpgrades with the loaded repos and ticked forges.
	f := newPackFixture(t, "en", packManifest("0.9.0"))
	loaded := []repoconfig.Loaded{{Repo: f.repos[0]}}
	var errOut bytes.Buffer
	if failed := runTickTail(context.Background(), f.env, f.db, hostconfig.Dispatch{}, loaded,
		tickGather{ticked: f.tick}, &errOut); failed {
		t.Fatalf("failed, log = %q", errOut.String())
	}
	f.wantWrites("create Pack is behind: v0.9.0 → v0.22.0", "add 1", "status t1")
}
