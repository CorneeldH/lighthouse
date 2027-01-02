package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/fixturesetup"
	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/hubsync"
	"github.com/CorneeldH/lighthouse/internal/levellog"
	"github.com/CorneeldH/lighthouse/internal/levelreport"
	"github.com/CorneeldH/lighthouse/internal/levels"
	"github.com/CorneeldH/lighthouse/internal/manifest"
	"github.com/CorneeldH/lighthouse/internal/store"
)

// levelRepo is a git repository with the given components.toml and lighthouse.toml (either
// may be empty: then the file is absent). The state directory is private to the test.
func levelRepo(t *testing.T, installed *levels.Installed, lighthouseTOML string) string {
	t.Helper()
	root := t.TempDir()
	if out, err := exec.Command("git", "-C", root, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}
	t.Setenv("LIGHTHOUSE_REPO_ROOT", root)
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("LIGHTHOUSE_HOST_TOML", filepath.Join(t.TempDir(), "absent.toml")) // never the host's own
	if installed != nil {
		p := filepath.Join(root, levels.InstalledPath)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, installed.Marshal(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if lighthouseTOML != "" {
		if err := os.WriteFile(filepath.Join(root, "lighthouse.toml"), []byte(lighthouseTOML), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func runLevel(t *testing.T) (stdout, stderr string, code int) {
	t.Helper()
	return runLevelArgs(t)
}

func runLevelArgs(t *testing.T, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	var out, errOut bytes.Buffer
	root := NewRoot(bytes.NewReader(nil), &out, &errOut)
	root.SetArgs(append([]string{"level"}, args...))
	code = execute(root, &errOut)
	return out.String(), errOut.String(), code
}

func lightInstalled() *levels.Installed {
	return &levels.Installed{
		Level: "light",
		Since: "2026-03-01T10:00:00Z",
		Components: map[string]levels.Stand{
			"commit-test-gate": levels.StandOff,
			"gofmt-check":      levels.StandOff,
			"md-link-check":    levels.StandLog,
			"skill:fix-pr":     levels.StandOff,
		},
	}
}

// Classification: a cli-output change; the surface is the stdout of `lighthouse level`. It fails
// when the command drops the level line, a row, the count of the on components or the count of a
// log component, or when it counts the entries from before since.
func TestLevelShowsStandsAndCounts(t *testing.T) {
	root := levelRepo(t, lightInstalled(), "")
	since := time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)
	for _, at := range []time.Time{since.Add(-time.Hour), since.Add(time.Hour), since.Add(2 * time.Hour)} {
		if err := levellog.Append(root, "md-link-check", "broken link", at); err != nil {
			t.Fatal(err)
		}
	}
	out, errOut, code := runLevel(t)
	if code != 0 || errOut != "" {
		t.Fatalf("code %d stderr %q", code, errOut)
	}
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	want := []string{
		"level: light (since 2026-03-01)",
		"commit-test-gate  off",
		"gofmt-check  off",
		"md-link-check  log",
		"skill:fix-pr  off",
	}
	if len(lines) < len(want)+2 {
		t.Fatalf("stdout too short:\n%s", out)
	}
	for i, w := range want {
		if lines[i] != w {
			t.Errorf("line %d = %q, want %q", i, lines[i], w)
		}
	}
	if !regexp.MustCompile(`^\d+ components on$`).MatchString(lines[len(want)]) {
		t.Errorf("line %d = %q, want a count of the components that are on", len(want), lines[len(want)])
	}
	if got, w := lines[len(want)+1], "md-link-check  would have reported 2× since 2026-03-01"; got != w {
		t.Errorf("line %d = %q, want %q", len(want)+1, got, w)
	}
}

// Classification: a cli-output change; the surface is the section "not measured at this level".
// It fails when the section lists nothing, lists a component that is not off, lists a skill, or
// reads the wrong next level.
func TestLevelListsUnmeasuredComponentsOfNextLevel(t *testing.T) {
	levelRepo(t, lightInstalled(), "")
	out, _, code := runLevel(t)
	if code != 0 {
		t.Fatalf("code %d", code)
	}
	_, section, found := strings.Cut(out, "not measured at this level\n")
	if !found {
		t.Fatalf("no section in:\n%s", out)
	}
	got := strings.Fields(section)
	want := []string{"commit-test-gate", "gofmt-check"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("section lists %v, want %v (never a skill, never a log component)", got, want)
	}
}

// Classification: a cli-output change; the surface is that no line ever claims readiness. It fails
// when the command prints a verdict about moving to the next level.
func TestLevelNeverClaimsReadiness(t *testing.T) {
	root := levelRepo(t, lightInstalled(), "")
	for range 3 {
		_ = levellog.Append(root, "md-link-check", "x", time.Now())
	}
	for _, name := range []string{"with counts", "without counts"} {
		out, _, _ := runLevel(t)
		if strings.Contains(strings.ToLower(out), "ready") {
			t.Errorf("%s: a line claims readiness:\n%s", name, out)
		}
		_ = os.RemoveAll(os.Getenv("XDG_STATE_HOME"))
	}
}

// Classification: a cli-output change; the surface is the warning per disabled core gate, with the
// words of init, after the rows. It fails when the warning is dropped, worded differently, comes
// before the rows, or when an enabled gate is warned about.
func TestLevelWarnsPerDisabledCoreGate(t *testing.T) {
	i := lightInstalled()
	i.Components["worktree-check"] = levels.StandOff
	i.Components["pr-create-gate"] = levels.StandLog
	levelRepo(t, i, "")
	out, _, code := runLevel(t)
	if code != 0 {
		t.Fatalf("code %d", code)
	}
	w1 := "lighthouse: worktree-check is off — this repo works outside the chain"
	w2 := "lighthouse: pr-create-gate is log — this repo works outside the chain"
	if !strings.HasSuffix(out, w1+"\n"+w2+"\n") && !strings.HasSuffix(out, w2+"\n"+w1+"\n") {
		t.Errorf("the warnings are not the last lines:\n%s", out)
	}
	if strings.Count(out, "works outside the chain") != 2 {
		t.Errorf("want exactly two warnings:\n%s", out)
	}
}

// Classification: a cli-output change; the surface is a repo that init never levelled. It fails
// when the command errors on the missing components.toml or prints another first line.
func TestLevelWithoutComponentsFile(t *testing.T) {
	levelRepo(t, nil, "")
	out, errOut, code := runLevel(t)
	if code != 0 || errOut != "" || out != "level: strict (no level set)\n" {
		t.Errorf("code %d out %q err %q", code, out, errOut)
	}
}

// Classification: a cli-output change; the surface is the first line when lighthouse.toml sets a
// level but components.toml is absent. It fails when the command claims "no level set" while the
// file names one, or does not point to init --upgrade.
func TestLevelFromTomlWithoutComponentsFile(t *testing.T) {
	levelRepo(t, nil, "level = \"standard\"\n")
	out, errOut, code := runLevel(t)
	want := "level: standard (not installed yet; run lighthouse init --upgrade)\n"
	if code != 0 || errOut != "" || out != want {
		t.Errorf("code %d out %q err %q, want %q", code, out, errOut, want)
	}
}

// Classification: a cli-output change; the surface is the exit code and the message for an unknown
// level in lighthouse.toml. It fails when the command does not validate with init's validate (no
// list of valid names) or exits 0.
func TestLevelBogusLevelFails(t *testing.T) {
	levelRepo(t, lightInstalled(), "level = \"bogus\"\n")
	out, errOut, code := runLevel(t)
	if code != 1 || out != "" {
		t.Errorf("code %d out %q", code, out)
	}
	if !strings.Contains(errOut, `unknown level "bogus" (known: light, standard, strict)`) {
		t.Errorf("stderr %q does not name the valid levels", errOut)
	}
}

// coreOnlyManifest gives root a manifest that lists the core package alone.
func coreOnlyManifest(t *testing.T, root string) {
	t.Helper()
	p := filepath.Join(root, manifest.Path)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, manifest.Encode(manifest.Manifest{Version: "dev", Packages: []string{"core"}}), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Classification: a cli-output change; the surface is the count line. It fails when the count
// takes the components of packs the repo did not install (every pack of the binary) instead of
// the packages of the manifest: a core-only repo then counts the go, python and node hooks as on.
func TestLevelCountsOnlyInstalledPackages(t *testing.T) {
	for _, tc := range []struct {
		name string
		in   *levels.Installed
		want string
	}{
		{"light", func() *levels.Installed {
			in := lightInstalled()
			in.Components = map[string]levels.Stand{"commit-test-gate": levels.StandOff, "md-link-check": levels.StandLog,
				"code-language-check": levels.StandLog, "memory-gate": levels.StandLog, "test-weakening-check": levels.StandLog, "secret-scan": levels.StandOff, "vuln-scan": levels.StandOff, "sensitive-refs": levels.StandOff, "architecture-check": levels.StandOff, "glossary": levels.StandOff}
			for _, s := range []string{"write-issue", "fix-pr", "audit-worktrees", "audit-agent-config", "test-standard", "review-spec", "review-plan", "map-planned", "architecture-scan", "issue-contradictions", "security-sweep", "reflect", "gsd-map-codebase"} {
				in.Components["skill:"+s] = levels.StandOff
			}
			return in
		}(), "13"},
		// A real strict install holds sensitive-refs off (levels.toml sets it off at every level).
		{"strict", &levels.Installed{Level: "strict", Since: "2026-03-01T10:00:00Z", Components: map[string]levels.Stand{"sensitive-refs": levels.StandOff}}, "35"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := levelRepo(t, tc.in, "")
			coreOnlyManifest(t, root)
			out, errOut, code := runLevel(t)
			if code != 0 || errOut != "" {
				t.Fatalf("code %d stderr %q", code, errOut)
			}
			if !strings.Contains(out, "\n"+tc.want+" components on\n") {
				t.Errorf("stdout lacks %q components on:\n%s", tc.want, out)
			}
		})
	}
}

// pusherRepo is levelRepo with a [forge] repo, so the repo has a slug, and a host.toml
// (LIGHTHOUSE_HOST_TOML) with the given body; the repos line is added by the caller.
func pusherRepo(t *testing.T, hostBody string) (root, host string) {
	t.Helper()
	root = levelRepo(t, lightInstalled(), "[forge]\nrepo = \"acme/widgets\"\n")
	host = filepath.Join(t.TempDir(), "host.toml")
	if hostBody != "" {
		if err := os.WriteFile(host, []byte(hostBody), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("LIGHTHOUSE_HOST_TOML", host)
	return root, host
}

const pusherBare = "[dispatch.workflow_push]\ntoken_file = \"/run/t\"\n"

func hostWith(repo, body string) string {
	return "[dispatch]\nrepos = [" + fixturesetup.JSONString(repo) + "]\n" + body
}

// Classification: a cli-output change; the surface is the stdout of `lighthouse level`. It fails
// when the note is dropped, or does not name both the missing reviewers and the missing intent.
func TestLevelNotesPusherWithoutReviewers(t *testing.T) {
	root, host := pusherRepo(t, "")
	if err := os.WriteFile(host, []byte(hostWith(root, pusherBare)), 0o644); err != nil {
		t.Fatal(err)
	}
	stdout, _, code := runLevel(t)
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	var notes []string
	for _, l := range strings.Split(stdout, "\n") {
		if strings.Contains(l, "reviewers") {
			notes = append(notes, l)
		}
	}
	if len(notes) != 1 || !strings.Contains(notes[0], "intent") {
		t.Errorf("want one line naming reviewers and intent, got %q in:\n%s", notes, stdout)
	}
}

// Classification: same surface; it fails when the note says the same for every missing part,
// or claims the pusher never pushes before the merge while the intent check or the security
// review still can.
func TestLevelPusherNoteSaysWhatTheMissingPartMeans(t *testing.T) {
	reviewers := "[[dispatch.workflow_push.reviewers]]\ntopic = \"secrets\"\ncommand = [\"a\"]\n" +
		"[[dispatch.workflow_push.reviewers]]\ntopic = \"injection\"\ncommand = [\"a\"]\n"
	intent := "[dispatch.workflow_push.intent]\ncommand = [\"b\"]\n"
	for name, tc := range map[string]struct{ body, want string }{
		"neither": {pusherBare, " sets no reviewers ([[dispatch.workflow_push.reviewers]]) and no intent " +
			"([dispatch.workflow_push.intent]), so the pusher never pushes a pre-merge workflow change itself: " +
			"each one becomes a question"},
		"no reviewers": {pusherBare + intent, " sets no reviewers ([[dispatch.workflow_push.reviewers]]), so the " +
			"pusher pushes a pre-merge workflow change itself only when the intent check approves it"},
		"no intent": {pusherBare + reviewers, " sets no intent ([dispatch.workflow_push.intent]), so every " +
			"pre-merge workflow change goes to the security review, which pushes only on an approve with " +
			"review = \"enforce\""},
	} {
		t.Run(name, func(t *testing.T) {
			root, host := pusherRepo(t, "")
			if err := os.WriteFile(host, []byte(hostWith(root, tc.body)), 0o644); err != nil {
				t.Fatal(err)
			}
			stdout, _, code := runLevel(t)
			if code != 0 || !strings.Contains(stdout, "workflow pusher: "+host+tc.want) {
				t.Errorf("exit %d, want %q in:\n%s", code, tc.want, stdout)
			}
			if strings.Contains(stdout, "before the merge") {
				t.Errorf("note still says the pusher never pushes before the merge:\n%s", stdout)
			}
		})
	}
}

// Classification: same surface; it fails when the note is also written for a worktree path, the
// slug being the key: a worktree of a listed repo is that repo.
func TestLevelNotesPusherFromWorktree(t *testing.T) {
	root, host := pusherRepo(t, "")
	other := t.TempDir()
	if err := os.WriteFile(filepath.Join(other, "lighthouse.toml"), []byte("[forge]\nrepo = \"acme/widgets\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// host.toml lists another checkout of the same slug; the current root is a different path.
	if err := os.WriteFile(host, []byte(hostWith(other, pusherBare)), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = root
	stdout, _, _ := runLevel(t)
	if !strings.Contains(stdout, "reviewers") {
		t.Errorf("no note for a path with the listed slug:\n%s", stdout)
	}
}

// Classification: same surface; it fails when the note is written without a host.toml.
func TestLevelNoNoteWithoutHostToml(t *testing.T) {
	pusherRepo(t, "")
	stdout, _, code := runLevel(t)
	if code != 0 || strings.Contains(stdout, "reviewers") {
		t.Errorf("exit %d, stdout:\n%s", code, stdout)
	}
}

// Classification: same surface; it fails when the note ignores whether the repo is listed.
func TestLevelNoNoteWhenRepoNotListed(t *testing.T) {
	_, host := pusherRepo(t, "")
	other := t.TempDir()
	if err := os.WriteFile(filepath.Join(other, "lighthouse.toml"), []byte("[forge]\nrepo = \"acme/other\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(host, []byte(hostWith(other, pusherBare)), 0o644); err != nil {
		t.Fatal(err)
	}
	stdout, _, _ := runLevel(t)
	if strings.Contains(stdout, "reviewers") {
		t.Errorf("note for an unlisted repo:\n%s", stdout)
	}
}

// Classification: same surface; it fails when the note is written for a complete config.
func TestLevelNoNoteWhenComplete(t *testing.T) {
	root, host := pusherRepo(t, "")
	body := pusherBare + "[[dispatch.workflow_push.reviewers]]\ntopic = \"secrets\"\ncommand = [\"a\"]\n" +
		"[[dispatch.workflow_push.reviewers]]\ntopic = \"injection\"\ncommand = [\"a\"]\n" +
		"[dispatch.workflow_push.intent]\ncommand = [\"b\"]\n"
	if err := os.WriteFile(host, []byte(hostWith(root, body)), 0o644); err != nil {
		t.Fatal(err)
	}
	stdout, _, _ := runLevel(t)
	if strings.Contains(stdout, "reviewers") {
		t.Errorf("note for a complete config:\n%s", stdout)
	}
}

// Classification: same surface; it fails when a host.toml that does not parse makes level exit
// non-zero, or is passed over in silence.
func TestLevelBrokenHostTomlIsOneNote(t *testing.T) {
	_, host := pusherRepo(t, "")
	if err := os.WriteFile(host, []byte("[dispatch\nrepos = "), 0o644); err != nil {
		t.Fatal(err)
	}
	stdout, _, code := runLevel(t)
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	if n := strings.Count(stdout, "workflow pusher: cannot check"); n != 1 || !strings.Contains(stdout, "host.toml") {
		t.Errorf("want one note about host.toml, got %d:\n%s", n, stdout)
	}
}

const (
	flagJSON      = "--json"
	flagSince     = "--since"
	compA         = "md-link-check"
	compB         = "gofmt-check"
	logLineBroken = "broken link"
)

// Classification: a cli-output change; the surface is the stdout of `level --json`. It fails when
// the JSON differs from what levelreport.Build gives for the same repo.
func TestLevelJSONMatchesBuild(t *testing.T) {
	root := levelRepo(t, lightInstalled(), "")
	if err := levellog.Append(root, compA, logLineBroken, time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	out, errOut, code := runLevelArgs(t, flagJSON)
	if code != 0 || errOut != "" {
		t.Fatalf("code %d stderr %q", code, errOut)
	}
	if strings.Count(out, "\n") != 1 {
		t.Errorf("level --json = %q, want one compact line", out)
	}
	var got levelreport.LevelReport
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, out)
	}
	want, err := levelreport.Build(root, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	want.Prevents = nil // no part of the JSON
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

// Classification: a cli-output change; the surface is stdout in JSON mode. It fails when the
// pusher note is written next to the JSON document.
func TestLevelJSONHasNoPusherNote(t *testing.T) {
	root, host := pusherRepo(t, "")
	if err := os.WriteFile(host, []byte(hostWith(root, pusherBare)), 0o644); err != nil {
		t.Fatal(err)
	}
	if text, _, _ := runLevel(t); !strings.Contains(text, "workflow pusher:") {
		t.Fatalf("text mode shows no pusher note, the test proves nothing:\n%s", text)
	}
	out, _, code := runLevelArgs(t, flagJSON)
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	dec := json.NewDecoder(strings.NewReader(out))
	var doc map[string]any
	if err := dec.Decode(&doc); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, out)
	}
	rest, _ := io.ReadAll(dec.Buffered())
	if strings.TrimSpace(string(rest)) != "" {
		t.Errorf("trailing bytes after the document: %q", rest)
	}
}

// Classification: a cli-output change; the surface is the count line. It fails when --since is
// ignored by the count, or when it moves the since of the level line.
func TestLevelSinceChangesCount(t *testing.T) {
	root := levelRepo(t, lightInstalled(), "")
	for _, h := range []int{1, 5} {
		at := time.Date(2026, 3, 1, 10+h, 0, 0, 0, time.UTC)
		if err := levellog.Append(root, compA, logLineBroken, at); err != nil {
			t.Fatal(err)
		}
	}
	out, errOut, code := runLevelArgs(t, flagSince, "2026-03-01T13:00:00Z")
	if code != 0 || errOut != "" {
		t.Fatalf("code %d stderr %q", code, errOut)
	}
	if !strings.Contains(out, "would have reported 1× since 2026-03-01") {
		t.Errorf("count line missing:\n%s", out)
	}
	if !strings.HasPrefix(out, "level: light (since 2026-03-01)\n") {
		t.Errorf("level line changed:\n%s", out)
	}
}

func logTwoComponents(t *testing.T) {
	t.Helper()
	root := levelRepo(t, lightInstalled(), "")
	at := time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC)
	if err := levellog.Append(root, compA, "line a", at); err != nil {
		t.Fatal(err)
	}
	if err := levellog.Append(root, compB, "line b", at.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
}

// Classification: a cli-output change; the surface is the lines of `level log`. It fails when
// --component is ignored, or when the line layout is not at, component, line.
func TestLevelLogFiltersByComponent(t *testing.T) {
	logTwoComponents(t)
	out, errOut, code := runLevelArgs(t, "log", "--component", compA)
	if code != 0 || errOut != "" {
		t.Fatalf("code %d stderr %q", code, errOut)
	}
	if want := "2026-03-02T00:00:00Z  md-link-check  line a\n"; out != want {
		t.Errorf("got %q, want %q", out, want)
	}
}

// Classification: a cli-output change; the surface is stdout of `level log --json` and of an empty
// text run. It fails when an empty result is null instead of [], or the text stays silent.
func TestLevelLogEmpty(t *testing.T) {
	levelRepo(t, lightInstalled(), "")
	out, _, code := runLevelArgs(t, "log", flagJSON)
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	var doc map[string]any
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatal(err)
	}
	if got, ok := doc["entries"].([]any); !ok || len(got) != 0 || doc["total"] != float64(0) {
		t.Errorf("got %s", out)
	}
	if text, _, _ := runLevelArgs(t, "log"); text != "no entries\n" {
		t.Errorf("text = %q", text)
	}
}

// Classification: a cli-output change; the surface is --limit and the total. It fails when the
// limit does not cut or the total is the cut count.
func TestLevelLogLimitKeepsTotal(t *testing.T) {
	logTwoComponents(t)
	out, _, code := runLevelArgs(t, "log", "--limit", "1", flagJSON)
	if strings.Count(out, "\n") != 1 {
		t.Errorf("level log --json = %q, want one compact line", out)
	}
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	var doc struct {
		Entries []levellog.Entry `json:"entries"`
		Total   int              `json:"total"`
	}
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Entries) != 1 || doc.Total != 2 || doc.Entries[0].Component != compB {
		t.Errorf("got %+v", doc)
	}
}

// Classification: a cli-output change; the surface is the exit code and stderr. It fails when a
// period that ends before it starts is accepted, or the error omits a value.
func TestLevelLogRejectsSinceAfterUntil(t *testing.T) {
	levelRepo(t, lightInstalled(), "")
	_, errOut, code := runLevelArgs(t, "log", flagSince, "2026-03-05", "--until", "2026-03-01")
	if code == 0 || !strings.Contains(errOut, "2026-03-05") || !strings.Contains(errOut, "2026-03-01") {
		t.Errorf("code %d stderr %q", code, errOut)
	}
}

// Classification: a cli-output change; the surface is the exit code and stderr. It fails when a
// non-moment is accepted or the error does not name it.
func TestLevelLogRejectsBadMoment(t *testing.T) {
	levelRepo(t, lightInstalled(), "")
	_, errOut, code := runLevelArgs(t, "log", flagSince, "gisteren")
	if code == 0 || !strings.Contains(errOut, "gisteren") {
		t.Errorf("code %d stderr %q", code, errOut)
	}
}

// Classification: a cli-output change; the surface is --until. It fails when a date --until
// excludes its own day.
func TestLevelLogUntilCoversWholeDay(t *testing.T) {
	logTwoComponents(t)
	out, _, _ := runLevelArgs(t, "log", "--until", "2026-03-02")
	if strings.Count(out, "\n") != 2 {
		t.Errorf("want both lines of 2026-03-02:\n%s", out)
	}
}

// Classification: a cli-output change; the surface is the --limit validation. It fails when a
// negative limit silently means "all".
func TestLevelLogRejectsNegativeLimit(t *testing.T) {
	logTwoComponents(t)
	_, errOut, code := runLevelArgs(t, "log", "--limit", "-3")
	if code == 0 || !strings.Contains(errOut, "-3") {
		t.Errorf("code %d, stderr %q; want an error naming -3", code, errOut)
	}
}

// Classification: a parity change; the surface is the hub level endpoint against `lighthouse
// level`, with lines forwarded by another machine. It fails when the endpoint counts the own log
// differently from the command (another since, another repo root, or no own count at all), or
// when the command does not merge the forwarded lines the endpoint reports.
func TestHubLevelEndpointMatchesCLI(t *testing.T) {
	root := hubLevelRepo(t, 2)
	if err := levellog.Append(root, logComponent, "before since", time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	forwardLevel(t, hubRepoSlug, logComponent, 5)
	out, _, code := runLevel(t)
	if code != 0 {
		t.Fatalf("level exit %d", code)
	}
	path, err := store.DefaultPath()
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.OpenReadOnly(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	rep, err := hubLevelFunc(st.DB, hubWithMachines(), map[string]string{hubRepoSlug: root})(context.Background(), hubRepoSlug)
	if err != nil {
		t.Fatal(err)
	}
	got := rep.Counts[logComponent]
	want := fmt.Sprintf("%s  would have reported %d× since 2026-03-01\n  hub %d · laptop %d (last sent",
		logComponent, got[defaultHubName]+got[laptopName], got[defaultHubName], got[laptopName])
	if got[defaultHubName] != 2 || got[laptopName] != 5 || !strings.Contains(out, want) {
		t.Errorf("endpoint counts %v, CLI output %q: want hub 2 and laptop 5 in both", rep.Counts, out)
	}
}

func hubWithMachines() hostconfig.Hub {
	return hostconfig.Hub{Machine: defaultHubName, Machines: map[string]hostconfig.HubMachine{laptopName: {TokenFile: "x"}}}
}

func openHubDB(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.OpenShared(context.Background(), filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

// Classification: a data-selection change; the surface is the hub level reader per slug. It fails
// when the reader takes the own log or since of another repo than the one asked for, or when an
// unknown slug is given the since or the log of the working directory.
func TestHubLevelPerRepoRoot(t *testing.T) {
	const component = "md-link-check"
	rootA := levelRepo(t, lightInstalled(), "")
	later := lightInstalled()
	later.Since = "2026-03-05T10:00:00Z"
	rootB := levelRepo(t, later, "") // the state directory of this call serves both roots
	at := func(day int) time.Time { return time.Date(2026, 3, day, 12, 0, 0, 0, time.UTC) }
	for _, e := range []struct {
		root string
		day  int
	}{{rootA, 2}, {rootA, 3}, {rootA, 6}, {rootB, 2}, {rootB, 6}} {
		if err := levellog.Append(e.root, component, "x", at(e.day)); err != nil {
			t.Fatal(err)
		}
	}
	st := openHubDB(t)
	if _, err := st.DB.Exec(`INSERT INTO hub_levellog (machine, repo, file_key, byte_offset, component, at, line)
		VALUES (?, ?, 'k', 1, ?, ?, 'x')`, laptopName, unknownSlug, component, at(1).Format(time.RFC3339)); err != nil {
		t.Fatal(err)
	}
	read := hubLevelFunc(st.DB, hubWithMachines(), map[string]string{"o/a": rootA, "o/b": rootB})
	for slug, want := range map[string]int{"o/a": 3, "O/B": 1, unknownSlug: 0} {
		rep, err := read(context.Background(), slug)
		if err != nil {
			t.Fatal(err)
		}
		if got := rep.Counts[component][defaultHubName]; got != want {
			t.Errorf("%s: own count = %d, want %d", slug, got, want)
		}
	}
	rep, _ := read(context.Background(), unknownSlug)
	if got := rep.Counts[component][laptopName]; got != 1 {
		t.Errorf("unknown slug: forwarded count = %d, want 1 (since is the zero time)", got)
	}
}

const (
	laptopName  = "laptop"
	unknownSlug = "o/unknown"
)

const (
	logComponent = "md-link-check"
	hubRepoTOML  = "[forge]\nrepo = \"" + hubRepoSlug + "\"\n"
)

// lastSent is the moment the laptop of the level tests last sent to the hub.
var lastSent = time.Date(2026, 12, 18, 9, 12, 0, 0, time.UTC)

// hubLevelRepo is a level repo on the hub: logged own lines of logComponent after since, and a
// host.toml whose [hub] has no url but lists the laptop.
func hubLevelRepo(t *testing.T, own int) string {
	t.Helper()
	root := levelRepo(t, lightInstalled(), hubRepoTOML)
	since := time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)
	for i := range own {
		if err := levellog.Append(root, logComponent, "broken link", since.Add(time.Duration(i+1)*time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	host := filepath.Join(t.TempDir(), "host.toml")
	body := "[hub]\nmachine = \"" + defaultHubName + "\"\n[hub.machines." + laptopName + "]\ntoken_file = \"/run/t\"\n"
	if err := os.WriteFile(host, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LIGHTHOUSE_HOST_TOML", host)
	return root
}

// forwardLevel stores n log lines of component in repo as the laptop sent them, in the hub database
// of the state directory, at lastSent.
func forwardLevel(t *testing.T, repo, component string, n int) {
	t.Helper()
	path, err := store.DefaultPath()
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.OpenShared(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	req := hubsync.Request{Protocol: hubsync.ProtocolVersion, Machine: laptopName}
	for i := range n {
		req.Log = append(req.Log, hubsync.LogLine{FileKey: "k", Offset: int64(i), Repo: repo, Component: component,
			At: time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC), Line: "x"})
	}
	if _, err := hubsync.Ingest(context.Background(), st.DB, laptopName, req, lastSent); err != nil {
		t.Fatal(err)
	}
}

// Classification: cli-output; the surface is the count of a log component in `lighthouse level`
// on the hub. It fails when the forwarded lines are not added, the breakdown per machine is
// missing or wrong, or last sent is not the laptop's.
func TestLevelShowsPerMachine(t *testing.T) {
	hubLevelRepo(t, 2)
	forwardLevel(t, hubRepoSlug, logComponent, 5)
	out, _, code := runLevel(t)
	want := logComponent + "  would have reported 7× since 2026-03-01\n  hub 2 · laptop 5 (last sent 2026-12-18 09:12)\n"
	if code != 0 || !strings.Contains(out, want) {
		t.Errorf("exit %d, want %q in:\n%s", code, want, out)
	}
}

// Classification: cli-output; the surface is the whole output of `lighthouse level` on the hub.
// It fails when a hub without forwarded lines of this repo prints anything else than a host
// without [hub].
func TestLevelUnchangedWithoutOtherMachines(t *testing.T) {
	root := hubLevelRepo(t, 2)
	forwardLevel(t, unknownSlug, logComponent, 3) // another repo's lines do not count here
	with, _, code := runLevel(t)
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	t.Setenv("LIGHTHOUSE_HOST_TOML", filepath.Join(root, "absent.toml"))
	without, _, _ := runLevel(t)
	if with != without {
		t.Errorf("with the hub:\n%s\nwant as without:\n%s", with, without)
	}
}

// Classification: cli-output; the surface is the line after the count on a work machine. It
// fails when a recorded refusal is not shown, or shown without status, detail or the pointer.
func TestLevelReportsRefusal(t *testing.T) {
	levelRepo(t, lightInstalled(), hubRepoTOML)
	state := t.TempDir()
	t.Setenv("LIGHTHOUSE_STATE_DIR", state)
	host := filepath.Join(t.TempDir(), "host.toml")
	body := "[hub]\nurl = \"https://hub.test\"\nmachine = \"" + laptopName + "\"\ntoken_file = \"/run/t\"\n"
	if err := os.WriteFile(host, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LIGHTHOUSE_HOST_TOML", host)
	out, _, _ := runLevel(t)
	if strings.Contains(out, "hub weigert") {
		t.Fatalf("a refusal without refused.json:\n%s", out)
	}
	if err := (hubsync.State{Dir: filepath.Join(state, "hub")}).SetRefusal(hubsync.Refusal{Status: 403, Detail: hubRefusal, At: lastSent}); err != nil {
		t.Fatal(err)
	}
	out, _, code := runLevel(t)
	want := logComponent + "  would have reported 0× since 2026-03-01\nhub weigert: 403 " + hubRefusal + " (zie lighthouse hub send)\n"
	if code != 0 || !strings.Contains(out, want) {
		t.Errorf("exit %d, want %q in:\n%s", code, want, out)
	}
}

// Classification: cli-output; the surface is `lighthouse level` with a host.toml that does not
// load. It fails when a file that does not parse at all gets a hub line (the output must stay as
// before [hub] existed), or when a broken [hub] is passed over or takes more than one line.
func TestLevelBrokenHostToml(t *testing.T) {
	_, host := pusherRepo(t, "[dispatch\nrepos = ")
	out, _, code := runLevel(t)
	if code != 0 || strings.Contains("\n"+out, "\nhub") {
		t.Errorf("exit %d, a hub line for a host.toml that does not parse:\n%s", code, out)
	}
	if err := os.WriteFile(host, []byte("[hub]\nbogus = 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, _, code = runLevel(t)
	want := "\nhub: [hub] in host.toml is onbruikbaar: hub.bogus: unknown key in " + host + "\n"
	if code != 0 || !strings.Contains(out, want) || strings.Count("\n"+out, "\nhub") != 1 {
		t.Errorf("exit %d, want the one line %q in:\n%s", code, want, out)
	}
}

// Classification: cli-output; the surface is `lighthouse level` on the hub with a hub database
// that exists but cannot be read. It fails when level exits non-zero, drops the own count, or
// says nothing about the database.
func TestLevelUnreadableHubDB(t *testing.T) {
	hubLevelRepo(t, 2)
	path, err := store.DefaultPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("not a database, just text that is long enough to read"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, stderr, code := runLevel(t)
	want := logComponent + "  would have reported 2× since 2026-03-01\nhub: hub database unreadable, own count only: "
	if code != 0 || !strings.Contains(out, want) {
		t.Errorf("exit %d (stderr %q), want %q in:\n%s", code, stderr, want, out)
	}
}
