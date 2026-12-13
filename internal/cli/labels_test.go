package cli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/dispatch"
	"github.com/CorneeldH/lighthouse/internal/flock"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/park"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

// labelsFake is an in-memory forge: a label list and the labels of issues, which a rename
// carries along. It counts its write calls and its label listings.
type labelsFake struct {
	forge.Forge
	labels   []string
	issues   map[int][]string
	writes   int
	listings int
	// failRename is the 1-based RenameLabel call that fails without renaming; 0 is never.
	failRename, renames int
	// onLabels runs after the nth Labels call has returned its list.
	onLabels func(n int, f *labelsFake)
}

func (f *labelsFake) Labels(context.Context) ([]string, error) {
	f.listings++
	out := slices.Clone(f.labels)
	if f.onLabels != nil {
		f.onLabels(f.listings, f)
	}
	return out, nil
}

func (f *labelsFake) RenameLabel(_ context.Context, old, new string) error {
	f.renames++
	if f.renames == f.failRename {
		return errors.New("rename refused")
	}
	f.writes++
	i := slices.Index(f.labels, old)
	if i < 0 {
		return errors.New("404 Not Found")
	}
	f.labels[i] = new
	for n, ls := range f.issues {
		if j := slices.Index(ls, old); j >= 0 {
			f.issues[n][j] = new
		}
	}
	return nil
}

func newLabelsFake() *labelsFake {
	return &labelsFake{
		labels: []string{"3-needs-mind", "3-needs-hands", "bug"},
		issues: map[int][]string{1: {"3-needs-mind", "bug"}, 2: {"3-needs-hands"}},
	}
}

// labelsHarness is a repo directory with an old-style lighthouse.toml, a pause flag and a
// runtime directory; runs and haveDB can be changed before run.
type labelsHarness struct {
	t      *testing.T
	dir    string
	toml   string
	fake   *labelsFake
	runs   []dispatch.RunView
	haveDB bool
	env    map[string]string
}

const oldTaxonomy = "| As | Label | Kleur |\n|---|---|---|\n| denken | `3-needs-mind` | `FBCA04` |\n| doen | `3-needs-hands` | `FBCA04` |\n"

func newLabelsHarness(t *testing.T, paused bool) *labelsHarness {
	t.Helper()
	dir := t.TempDir()
	h := &labelsHarness{t: t, dir: dir, toml: filepath.Join(dir, "lighthouse.toml"), fake: newLabelsFake(), haveDB: true,
		env: map[string]string{"XDG_RUNTIME_DIR": t.TempDir(), "LIGHTHOUSE_CONTROLLER_STATE": t.TempDir()}}
	h.writeToml("[forge]\nrepo = \"Owner/repo\"\n\n[paths]\nlabels = \"labels.md\"\n\n[labels]\nblocked_issue = \"3-blocked-issue\"\nneeds_mind = \"3-needs-mind\"\nneeds_hands = \"3-needs-hands\"\n")
	if err := os.WriteFile(filepath.Join(dir, "labels.md"), []byte(oldTaxonomy), 0o600); err != nil {
		t.Fatal(err)
	}
	if paused {
		if err := park.WritePause(filepath.Join(h.env["LIGHTHOUSE_CONTROLLER_STATE"], "PAUSE"), time.Now().Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	return h
}

func (h *labelsHarness) writeToml(text string) {
	h.t.Helper()
	if err := os.WriteFile(h.toml, []byte(text), 0o600); err != nil {
		h.t.Fatal(err)
	}
}

func (h *labelsHarness) readToml() string {
	h.t.Helper()
	b, err := os.ReadFile(h.toml)
	if err != nil {
		h.t.Fatal(err)
	}
	return string(b)
}

func (h *labelsHarness) readTaxonomy() string {
	h.t.Helper()
	b, err := os.ReadFile(filepath.Join(h.dir, "labels.md"))
	if err != nil {
		h.t.Fatal(err)
	}
	return string(b)
}

func (h *labelsHarness) run(stdin string, args ...string) (int, string) {
	h.t.Helper()
	env := labelsEnv{
		Getenv:   func(k string) string { return h.env[k] },
		TomlPath: func() (string, error) { return h.toml, nil },
		Open:     func(context.Context, repoconfig.Repo) (forge.Forge, error) { return h.fake, nil },
		Runs: func(context.Context, string) ([]dispatch.RunView, bool, error) {
			return h.runs, h.haveDB, nil
		},
	}
	cmd := newLabelsCommandWith(env)
	cmd.SilenceUsage, cmd.SilenceErrors = true, true
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetIn(strings.NewReader(stdin))
	cmd.SetArgs(append([]string{"migrate"}, args...))
	code := execute(cmd, &out)
	return code, out.String()
}

func TestLabelsMigrateRefusesWithoutPause(t *testing.T) {
	h := newLabelsHarness(t, false)
	code, out := h.run("y\n", "--stage", "forge", "--yes")
	if code != 1 || !strings.Contains(out, "lighthouse pause") {
		t.Fatalf("code=%d out=%q, want 1 naming lighthouse pause", code, out)
	}
	if h.fake.writes != 0 {
		t.Fatalf("%d forge writes, want none", h.fake.writes)
	}
}

func TestLabelsMigrateRefusesHeldLock(t *testing.T) {
	h := newLabelsHarness(t, true)
	lockPath, err := tickLockPath(func(k string) string { return h.env[k] })
	if err != nil {
		t.Fatal(err)
	}
	lock, err := flock.TryLock(lockPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = lock.Close() }()
	code, out := h.run("", "--stage", "forge", "--yes")
	if code != 1 || !strings.Contains(out, "tick is running") || h.fake.writes != 0 {
		t.Fatalf("code=%d out=%q writes=%d, want 1, tick is running, no writes", code, out, h.fake.writes)
	}
}

// An open run on the old binary could put the old label back after the rename with state
// return, so it stops the migration although no plan step touches a run.
func TestMigrateRefusesOpenRun(t *testing.T) {
	h := newLabelsHarness(t, true)
	h.runs = []dispatch.RunView{{Repo: "Owner/repo", Issue: 9, State: "open"}, {Repo: "Owner/repo", Issue: 4, State: "parked"}}
	code, out := h.run("", "--stage", "forge", "--yes")
	if code != 1 || !strings.Contains(out, "run of #9 is open") || h.fake.writes != 0 {
		t.Fatalf("code=%d out=%q writes=%d, want 1 naming run of #9 is open, no writes", code, out, h.fake.writes)
	}
	// A parked run alone does not stop it.
	h.runs = h.runs[1:]
	if code, out := h.run("", "--stage", "forge", "--yes"); code != 0 {
		t.Fatalf("with only a parked run: code=%d out=%q, want 0", code, out)
	}
}

func TestLabelsMigrateAbortsOnNo(t *testing.T) {
	h := newLabelsHarness(t, true)
	code, out := h.run("n\n", "--stage", "forge")
	if code != 1 || h.fake.writes != 0 {
		t.Fatalf("code=%d writes=%d out=%q, want 1 and no writes", code, h.fake.writes, out)
	}
	if !strings.Contains(out, "rename 3-needs-mind -> 3-needs-session") {
		t.Fatalf("out = %q, want the preview before the question", out)
	}
}

func TestLabelsMigrateForgeRenamesInPlace(t *testing.T) {
	h := newLabelsHarness(t, true)
	code, out := h.run("", "--stage", "forge", "--yes")
	if code != 0 {
		t.Fatalf("code=%d out=%q", code, out)
	}
	if want := []string{"3-needs-session", "3-needs-action", "bug"}; !slices.Equal(h.fake.labels, want) {
		t.Fatalf("forge labels = %v, want %v", h.fake.labels, want)
	}
	if !slices.Equal(h.fake.issues[1], []string{"3-needs-session", "bug"}) {
		t.Fatalf("issue 1 labels = %v, want the label kept under its new name", h.fake.issues[1])
	}
	if h.readToml() == "" || !strings.Contains(h.readToml(), "needs_mind") {
		t.Fatalf("stage forge wrote lighthouse.toml:\n%s", h.readToml())
	}
	// A repeated run is a no-op.
	writes := h.fake.writes
	code, out = h.run("", "--stage", "forge", "--yes")
	if code != 0 || !strings.Contains(out, "forge: nothing to do") || h.fake.writes != writes {
		t.Fatalf("rerun code=%d out=%q writes=%d, want 0, nothing to do, no writes", code, out, h.fake.writes-writes)
	}
}

func TestLabelsMigrateStopsWhenBothNamesExist(t *testing.T) {
	h := newLabelsHarness(t, true)
	h.fake.labels = append(h.fake.labels, "3-needs-action") // init's create line was followed
	code, out := h.run("", "--yes")
	if code != 1 || h.fake.writes != 0 {
		t.Fatalf("code=%d writes=%d out=%q, want 1 and no writes", code, h.fake.writes, out)
	}
	if !strings.Contains(out, "3-needs-hands") || !strings.Contains(out, "3-needs-action") {
		t.Fatalf("out = %q, want both names", out)
	}
	if !strings.Contains(h.readToml(), "needs_mind") {
		t.Fatalf("stage all wrote the files although the forge stopped:\n%s", h.readToml())
	}
}

func TestLabelsMigrateNeitherNameExists(t *testing.T) {
	h := newLabelsHarness(t, true)
	code, out := h.run("", "--stage", "forge", "--yes", "--old", "needs_mind=3-needs-mnd")
	if code != 1 || h.fake.writes != 0 || !strings.Contains(out, "3-needs-mnd") {
		t.Fatalf("code=%d writes=%d out=%q, want 1 naming the typo, no writes", code, h.fake.writes, out)
	}
}

func TestLabelsMigrateRereadsAfterConfirm(t *testing.T) {
	h := newLabelsHarness(t, true)
	h.fake.onLabels = func(n int, f *labelsFake) {
		if n == 1 { // the preview has read; someone creates a new name before the second read
			f.labels = append(f.labels, "3-needs-session")
		}
	}
	code, out := h.run("y\n", "--stage", "forge")
	if code != 1 || h.fake.writes != 0 || !strings.Contains(out, "3-needs-session") {
		t.Fatalf("code=%d writes=%d out=%q, want the second read to stop before any write", code, h.fake.writes, out)
	}
}

func TestLabelsMigrateReadsOldToml(t *testing.T) {
	h := newLabelsHarness(t, false)
	if _, err := config.Load(h.toml); err == nil || !strings.Contains(err.Error(), "labels migrate") {
		t.Fatalf("config.Load err = %v, want the refusal naming labels migrate", err)
	}
	code, out := h.run("", "--stage", "files")
	if code != 0 {
		t.Fatalf("code=%d out=%q, want 0", code, out)
	}
	if _, err := config.Load(h.toml); err != nil {
		t.Fatalf("config.Load after migrate: %v", err)
	}
}

func TestLabelsMigrateFilesStage(t *testing.T) {
	h := newLabelsHarness(t, false) // no pause: files needs none
	code, out := h.run("", "--stage", "files")
	if code != 0 {
		t.Fatalf("code=%d out=%q", code, out)
	}
	toml := h.readToml()
	if !strings.Contains(toml, `needs_session = "3-needs-session"`) || !strings.Contains(toml, `needs_action = "3-needs-action"`) || strings.Contains(toml, "needs_mind") {
		t.Fatalf("lighthouse.toml:\n%s", toml)
	}
	if want := strings.NewReplacer("3-needs-mind", "3-needs-session", "3-needs-hands", "3-needs-action").Replace(oldTaxonomy); h.readTaxonomy() != want {
		t.Fatalf("taxonomy:\n%s\nwant:\n%s", h.readTaxonomy(), want)
	}
	if h.fake.writes != 0 || h.fake.listings != 0 {
		t.Fatalf("forge touched: writes=%d listings=%d", h.fake.writes, h.fake.listings)
	}
	if !strings.Contains(out, "lighthouse init") || !strings.Contains(out, "before the merge") {
		t.Fatalf("out = %q, want the warning about init's missing labels", out)
	}
}

// Keys renamed by hand with the old values (as Task 4 left this repo): stage files moves the
// values, and stage forge takes the old names from them.
func TestLabelsMigrateStaleNewKeys(t *testing.T) {
	h := newLabelsHarness(t, true)
	h.writeToml("[forge]\nrepo = \"Owner/repo\"\n\n[paths]\nlabels = \"labels.md\"\n\n[labels]\nneeds_session = \"3-needs-mind\"\nneeds_action = \"3-needs-hands\"\n")
	if code, out := h.run("", "--yes"); code != 0 {
		t.Fatalf("code=%d out=%q", code, out)
	}
	if want := []string{"3-needs-session", "3-needs-action", "bug"}; !slices.Equal(h.fake.labels, want) {
		t.Fatalf("forge labels = %v, want %v", h.fake.labels, want)
	}
	if toml := h.readToml(); !strings.Contains(toml, `needs_session = "3-needs-session"`) || !strings.Contains(toml, `needs_action = "3-needs-action"`) {
		t.Fatalf("lighthouse.toml:\n%s", toml)
	}
}

func TestLabelsMigrateFilesStageWithoutLabelsTable(t *testing.T) {
	h := newLabelsHarness(t, false)
	text := "[forge]\nrepo = \"Owner/repo\"\n\n[paths]\nlabels = \"labels.md\"\n"
	h.writeToml(text)
	if err := os.WriteFile(filepath.Join(h.dir, "labels.md"), []byte("| Label | Colour |\n|---|---|\n| `needs-mind` | `FBCA04` |\n| `needs-hands` | `FBCA04` |\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, out := h.run("", "--stage", "files")
	if code != 0 {
		t.Fatalf("code=%d out=%q, want 0", code, out)
	}
	if got := h.readToml(); got != text {
		t.Fatalf("lighthouse.toml changed:\n%s", got)
	}
	if tax := h.readTaxonomy(); !strings.Contains(tax, "`needs-session`") || !strings.Contains(tax, "`needs-action`") {
		t.Fatalf("taxonomy:\n%s", tax)
	}
}

func TestLabelsMigrateOtherValueKeepsName(t *testing.T) {
	h := newLabelsHarness(t, true)
	h.writeToml("[forge]\nrepo = \"Owner/repo\"\n\n[labels]\nneeds_mind = \"think\"\nneeds_hands = \"3-needs-hands\"\n")
	h.fake.labels = []string{"think", "3-needs-hands"}
	if code, out := h.run("", "--yes"); code != 0 {
		t.Fatalf("code=%d out=%q", code, out)
	}
	if want := []string{"think", "3-needs-action"}; !slices.Equal(h.fake.labels, want) {
		t.Fatalf("forge labels = %v, want %v", h.fake.labels, want)
	}
	if toml := h.readToml(); !strings.Contains(toml, `needs_session = "think"`) {
		t.Fatalf("lighthouse.toml:\n%s", toml)
	}
}

func TestLabelsMigrateStageAll(t *testing.T) {
	h := newLabelsHarness(t, true)
	code, out := h.run("", "--yes")
	if code != 0 {
		t.Fatalf("code=%d out=%q", code, out)
	}
	if want := []string{"3-needs-session", "3-needs-action", "bug"}; !slices.Equal(h.fake.labels, want) {
		t.Fatalf("forge labels = %v, want %v", h.fake.labels, want)
	}
	if toml := h.readToml(); !strings.Contains(toml, `needs_session = "3-needs-session"`) || strings.Contains(toml, "needs_mind") {
		t.Fatalf("lighthouse.toml:\n%s", toml)
	}
	if strings.Contains(out, "before the merge") {
		t.Fatalf("out = %q: stage all renamed the forge already, no init warning", out)
	}
}

func TestLabelsMigrateStageAllForgeFailureKeepsFiles(t *testing.T) {
	h := newLabelsHarness(t, true)
	h.fake.failRename = 2
	code, out := h.run("", "--yes")
	if code != 1 || !strings.Contains(out, "rename refused") {
		t.Fatalf("code=%d out=%q, want 1", code, out)
	}
	if !strings.Contains(h.readToml(), "needs_mind") {
		t.Fatalf("files written although the forge failed:\n%s", h.readToml())
	}
	// The rerun finds one pair done and renames the other.
	if code, out := h.run("", "--yes"); code != 0 {
		t.Fatalf("rerun code=%d out=%q", code, out)
	}
	if want := []string{"3-needs-session", "3-needs-action", "bug"}; !slices.Equal(h.fake.labels, want) {
		t.Fatalf("forge labels = %v, want %v", h.fake.labels, want)
	}
}

func TestLabelsMigrateWarnsAboutBuiltInOldNames(t *testing.T) {
	h := newLabelsHarness(t, true)
	h.writeToml("[forge]\nrepo = \"Owner/repo\"\n\n[labels]\nneeds_session = \"3-needs-session\"\nneeds_action = \"3-needs-action\"\n")
	h.fake.labels = []string{"3-needs-session", "3-needs-action"}
	code, out := h.run("", "--stage", "forge", "--yes")
	if code != 0 || !strings.Contains(out, "nothing to do") || !strings.Contains(out, "--old needs_mind=") || !strings.Contains(out, "built-in") {
		t.Fatalf("code=%d out=%q, want nothing to do with a warning naming --old needs_mind=", code, out)
	}
	code, out = h.run("", "--stage", "forge", "--yes", "--old", "needs_mind=3-needs-mind", "--old", "needs_hands=3-needs-hands")
	if code != 0 || strings.Contains(out, "built-in") {
		t.Fatalf("with --old code=%d out=%q, want 0 and no warning", code, out)
	}
}

func TestLabelsMigrateOldFlagErrors(t *testing.T) {
	h := newLabelsHarness(t, true)
	for _, bad := range []string{"needs_mind", "needs_mind=", "needs_shaping=x", "bogus=x"} {
		code, out := h.run("", "--stage", "forge", "--yes", "--old", bad)
		if code != 2 || h.fake.writes != 0 {
			t.Fatalf("--old %q: code=%d out=%q writes=%d, want 2 and no writes", bad, code, out, h.fake.writes)
		}
	}
}

func TestLabelsMigrateOldFlagOverridesToml(t *testing.T) {
	h := newLabelsHarness(t, true)
	h.fake.labels = []string{"legacy-mind", "3-needs-hands"}
	code, out := h.run("", "--stage", "forge", "--yes", "--old", "needs_mind=legacy-mind")
	if code != 0 || !slices.Equal(h.fake.labels, []string{"3-needs-session", "3-needs-action"}) {
		t.Fatalf("code=%d out=%q labels=%v", code, out, h.fake.labels)
	}
}

func TestLabelsMigrateHelpNamesOldFlag(t *testing.T) {
	h := newLabelsHarness(t, false)
	_, out := h.run("", "--help")
	if !strings.Contains(out, "--old needs_mind=<name>") || strings.Contains(out, "needs_shaping") {
		t.Fatalf("help = %q, want --old needs_mind=<name> and no #588 keys", out)
	}
}
