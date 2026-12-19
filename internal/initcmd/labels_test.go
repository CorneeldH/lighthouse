package initcmd

import (
	"context"
	"io"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/packs"
	"github.com/CorneeldH/lighthouse/internal/projectconfig"
	"github.com/CorneeldH/lighthouse/pack"
)

func labels(o *Options) { o.Labels = true }

func createLabels(o *Options) { o.CreateLabels = true }

// noSync keeps the tests that are not about the label step from calling gh.
func noSync(o *Options) {
	o.SyncLabels = func(string, bool, io.Writer, io.Writer) error { return nil }
}

const testTemplate = "# Labels\n\n| `blocked-issue` | x |\n"

func TestLabelsDryRunShowsTaxonomy(t *testing.T) {
	root := newRepo(t)
	before := snapshot(t, root)
	r := run(t, root, "", labels)
	if r.code != 1 {
		t.Fatalf("rc %d\n%s\n%s", r.code, r.out, r.err)
	}
	for _, want := range []string{projectconfig.DefaultLabelsPath, "[labels]", `blocked_issue = "blocked-issue"`, `labels = "` + projectconfig.DefaultLabelsPath + `"`} {
		if !strings.Contains(r.out, want) {
			t.Errorf("diff lacks %q:\n%s", want, r.out)
		}
	}
	if !sameSnapshot(before, snapshot(t, root)) {
		t.Fatal("a declined run wrote files")
	}
}

func TestLabelsOneYesApplies(t *testing.T) {
	root := newRepo(t)
	r := run(t, root, "y\n", all(labels, noSync, withTailscale("100.64.0.1")))
	if r.code != 0 {
		t.Fatalf("rc %d\n%s\n%s", r.code, r.out, r.err)
	}
	if got := read(t, root, projectconfig.DefaultLabelsPath); got != testTemplate {
		t.Fatalf("taxonomy = %q", got)
	}
	cfg := read(t, root, "lighthouse.toml")
	for _, want := range []string{"[paths]", `labels = "` + projectconfig.DefaultLabelsPath + `"`, "[labels]", `needs_session = "needs-session"`} {
		if !strings.Contains(cfg, want) {
			t.Errorf("lighthouse.toml lacks %q:\n%s", want, cfg)
		}
	}
	if strings.Contains(cfg, "area_prefix") {
		t.Errorf("lighthouse.toml sets area_prefix without area labels:\n%s", cfg)
	}
	if _, err := os.Stat(hostTOMLFor(t)); err == nil {
		t.Fatal("host.toml written on a single y")
	}
	if strings.Contains(read(t, root, ".lighthouse/manifest.toml"), "labels.md") {
		t.Fatal("taxonomy file in the manifest")
	}
}

func TestNoLabelsFlagNoTaxonomy(t *testing.T) {
	root := newRepo(t)
	initYes(t, root)
	if exists(root, projectconfig.DefaultLabelsPath) {
		t.Fatal("taxonomy written without --labels")
	}
	if strings.Contains(read(t, root, "lighthouse.toml"), "[labels]") {
		t.Fatal("[labels] proposed without --labels")
	}
}

func TestUpgradeKeepsEditedTaxonomy(t *testing.T) {
	root := newRepo(t)
	if r := run(t, root, "", all(labels, yes, noSync)); r.code != 0 {
		t.Fatalf("init: rc %d\n%s\n%s", r.code, r.out, r.err)
	}
	write(t, root, projectconfig.DefaultLabelsPath, "# mine\n")
	for name, mod := range map[string]func(*Options){"without": upgrade, "with": all(upgrade, labels, noSync)} {
		r := run(t, root, "", mod)
		if r.code != 0 || r.out != "No changes.\n" {
			t.Fatalf("upgrade %s --labels: rc %d\n%s\n%s", name, r.code, r.out, r.err)
		}
		if got := read(t, root, projectconfig.DefaultLabelsPath); got != "# mine\n" {
			t.Fatalf("upgrade %s --labels: taxonomy = %q", name, got)
		}
	}
}

func TestLabelsUsesConfiguredPath(t *testing.T) {
	root := newRepo(t)
	write(t, root, "lighthouse.toml", "[paths]\nlabels = \"meta/labels.md\"\n")
	if r := run(t, root, "", all(labels, yes, noSync)); r.code != 0 {
		t.Fatalf("rc %d\n%s\n%s", r.code, r.out, r.err)
	}
	if got := read(t, root, "meta/labels.md"); got != testTemplate {
		t.Fatalf("taxonomy = %q", got)
	}
	if exists(root, projectconfig.DefaultLabelsPath) {
		t.Fatal("default path written next to the configured one")
	}
}

func TestLabelsRejectsBadPath(t *testing.T) {
	for _, bad := range []string{"../x.md", "/etc/x.md", "a/../b.md", "a//b.md", "./x.md", ""} {
		root := newRepo(t)
		write(t, root, "lighthouse.toml", "[paths]\nlabels = \""+bad+"\"\n")
		before := snapshot(t, root)
		r := run(t, root, "", all(labels, yes, noSync))
		if r.code != 1 || !strings.Contains(r.err, "paths.labels") {
			t.Errorf("%q: rc %d, err %q", bad, r.code, r.err)
		}
		if !sameSnapshot(before, snapshot(t, root)) {
			t.Errorf("%q: files written", bad)
		}
	}
}

// AC 7: every label lighthouse.toml proposes is a row of the template.
func TestLabelTemplateHasEveryConfiguredLabel(t *testing.T) {
	sub, err := fs.Sub(pack.Files, "core")
	if err != nil {
		t.Fatal(err)
	}
	core, err := packs.Load(sub, "core", "dev")
	if err != nil {
		t.Fatal(err)
	}
	if core.LabelsTemplate == nil {
		t.Fatal("core has no templates/labels.md")
	}
	checked := 0
	for _, tb := range projectconfig.LabelTables(projectconfig.DefaultLabelsPath) {
		if tb.Name != "labels" {
			continue
		}
		for _, kv := range tb.Keys {
			if strings.HasSuffix(kv.Key, "_prefix") {
				continue
			}
			var value string
			if _, err := toml.Decode("v = "+kv.Value, &struct {
				V *string `toml:"v"`
			}{&value}); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(core.LabelsTemplate), "| `"+value+"` |") {
				t.Errorf("template has no row for %s = %q", kv.Key, value)
			}
			checked++
		}
	}
	if checked != 4 {
		t.Fatalf("checked %d labels, want 4", checked)
	}
}

type syncCall struct {
	root        string
	create      bool
	hadTaxonomy bool
}

func recordSync(calls *[]syncCall, ret error) func(*Options) {
	return func(o *Options) {
		o.SyncLabels = func(root string, create bool, _, _ io.Writer) error {
			*calls = append(*calls, syncCall{root, create, exists(root, projectconfig.DefaultLabelsPath)})
			return ret
		}
	}
}

func TestCreateLabelsNeedsLabels(t *testing.T) {
	root := newRepo(t)
	before := snapshot(t, root)
	r := run(t, root, "", all(createLabels, yes))
	if r.code != 1 || !strings.Contains(r.err, "--create-labels needs --labels") {
		t.Fatalf("rc %d, err %q", r.code, r.err)
	}
	if !sameSnapshot(before, snapshot(t, root)) {
		t.Fatal("files written")
	}
}

func TestLabelsSyncRunsOnceAfterApply(t *testing.T) {
	for _, create := range []bool{false, true} {
		root := newRepo(t)
		var calls []syncCall
		mods := []func(*Options){labels, yes, recordSync(&calls, nil)}
		if create {
			mods = append(mods, createLabels)
		}
		if r := run(t, root, "", all(mods...)); r.code != 0 {
			t.Fatalf("rc %d\n%s\n%s", r.code, r.out, r.err)
		}
		if len(calls) != 1 || calls[0].create != create || !calls[0].hadTaxonomy {
			t.Fatalf("create=%v: calls %+v", create, calls)
		}
	}
}

// Issue #680: --create-labels is the approval for the labels, so with the taxonomy already on
// disk it asks no diff question, creates the labels and leaves the upgrade diff unwritten.
func TestCreateLabelsSkipsUpgradeDiffQuestion(t *testing.T) {
	root := newRepo(t)
	if r := run(t, root, "", all(labels, yes, noSync)); r.code != 0 {
		t.Fatalf("init: rc %d\n%s\n%s", r.code, r.out, r.err)
	}
	var calls []syncCall
	r := run(t, root, "", all(upgrade, labels, createLabels, recordSync(&calls, nil), func(o *Options) { o.Version = "v2" }))
	if strings.Contains(r.out, "Apply these changes?") {
		t.Fatalf("--create-labels must not ask about the diff:\n%s", r.out)
	}
	if !strings.Contains(r.out, "Diff not applied") {
		t.Fatalf("expected a note that the diff was not applied:\n%s", r.out)
	}
	if r.code != 0 {
		t.Fatalf("rc %d, want 0\n%s", r.code, r.err)
	}
	if len(calls) != 1 || !calls[0].create || !calls[0].hadTaxonomy {
		t.Fatalf("calls %+v, want one create sync", calls)
	}
}

func TestDeclinedLabelsDoesNotSync(t *testing.T) {
	root := newRepo(t)
	var calls []syncCall
	r := run(t, root, "", all(labels, createLabels, recordSync(&calls, nil)))
	if r.code != 1 || len(calls) != 0 {
		t.Fatalf("rc %d, calls %+v", r.code, calls)
	}
}

func TestNoLabelsNoSync(t *testing.T) {
	root := newRepo(t)
	var calls []syncCall
	if r := run(t, root, "", all(yes, recordSync(&calls, nil))); r.code != 0 || len(calls) != 0 {
		t.Fatalf("rc %d, calls %+v", r.code, calls)
	}
}

func TestSyncFailureDoesNotFailInit(t *testing.T) {
	root := newRepo(t)
	var calls []syncCall
	r := run(t, root, "", all(labels, yes, recordSync(&calls, io.ErrUnexpectedEOF)))
	if r.code != 0 || !strings.Contains(r.err, "warning: labels:") {
		t.Fatalf("rc %d, err %q", r.code, r.err)
	}
}

func TestLabelsAddsNoQuestion(t *testing.T) {
	root := newRepo(t)
	var calls []syncCall
	r := run(t, root, "y\n", all(labels, createLabels, recordSync(&calls, nil), withTailscale("100.64.0.1")))
	if r.code != 0 || strings.Count(r.out, "[y/N]") != 2 {
		t.Fatalf("rc %d\n%s", r.code, r.out)
	}
	if _, err := os.Stat(hostTOMLFor(t)); err == nil {
		t.Fatal("host.toml written on a single y")
	}
}

func TestLabelsSyncRunsOnUpgradeWithoutChanges(t *testing.T) {
	root := newRepo(t)
	var calls []syncCall
	if r := run(t, root, "", all(labels, yes, recordSync(&calls, nil))); r.code != 0 {
		t.Fatalf("init: rc %d\n%s\n%s", r.code, r.out, r.err)
	}
	r := run(t, root, "", all(upgrade, labels, recordSync(&calls, nil)))
	if r.code != 0 || !strings.HasSuffix(r.out, "No changes.\n") || len(calls) != 2 {
		t.Fatalf("rc %d, calls %d\n%s", r.code, len(calls), r.out)
	}
}

// labelForge is a forge for the label step: it has these labels and records the creates; a
// method it does not define panics on the nil embedded interface.
type labelForge struct {
	forge.Forge
	have    []string
	created []string
	err     error
}

func (f *labelForge) Labels(context.Context) ([]string, error) { return f.have, f.err }

func (f *labelForge) CreateLabel(_ context.Context, name, _ string) error {
	f.created = append(f.created, name)
	return nil
}

func (f *labelForge) DeleteLabel(context.Context, string) error { return nil }

// withForge makes the label step use f (nil means the forge cannot be opened).
func withForge(f forge.Forge) func(*Options) {
	return func(o *Options) { o.LabelForge = func(string) forge.Forge { return f } }
}

func realCore(o *Options) { o.Packs = nil }

// Without a forge (no token) init prints the commands, on init and on --upgrade, and finishes.
func TestLabelsDefaultSyncUsesLabelsPackage(t *testing.T) {
	root := newRepo(t)
	r := run(t, root, "", all(realCore, labels, yes, withForge(nil)))
	if r.code != 0 || !strings.Contains(r.out, "lighthouse forge label create blocked-issue") || strings.Contains(r.out, "gh label") ||
		strings.Contains(r.err, "not synchronised") {
		t.Fatalf("rc %d\n%s\n%s", r.code, r.out, r.err)
	}
	r = run(t, root, "", all(realCore, upgrade, labels))
	if r.code != 0 || !strings.HasSuffix(r.out, "No changes.\n") || !strings.Contains(r.out, "lighthouse forge label create blocked-issue") {
		t.Fatalf("upgrade: rc %d\n%s\n%s", r.code, r.out, r.err)
	}
}

func TestCreateLabelsDefaultSyncCreates(t *testing.T) {
	f := &labelForge{have: []string{"needs-action"}}
	root := newRepo(t)
	write(t, root, "lighthouse.toml", "[forge]\nrepo = \"Owner/repo\"\n")
	r := run(t, root, "", all(realCore, labels, createLabels, yes, withForge(f)))
	if r.code != 0 {
		t.Fatalf("rc %d\n%s\n%s", r.code, r.out, r.err)
	}
	if len(f.created) != 3 || slices.Contains(f.created, "needs-action") {
		t.Fatalf("created %v, want the 3 missing labels", f.created)
	}
}

func TestUpgradeAdoptsLabels(t *testing.T) {
	root := newRepo(t)
	if r := run(t, root, "", all(yes, noSync)); r.code != 0 {
		t.Fatalf("init: rc %d\n%s\n%s", r.code, r.out, r.err)
	}
	if exists(root, projectconfig.DefaultLabelsPath) {
		t.Fatal("taxonomy written without --labels")
	}
	r := run(t, root, "", all(upgrade, labels, yes, noSync))
	if r.code != 0 {
		t.Fatalf("upgrade --labels: rc %d\n%s\n%s", r.code, r.out, r.err)
	}
	if got := read(t, root, projectconfig.DefaultLabelsPath); got != testTemplate {
		t.Fatalf("taxonomy = %q", got)
	}
	cfg := read(t, root, "lighthouse.toml")
	for _, want := range []string{"[labels]", "[paths]", `labels = "` + projectconfig.DefaultLabelsPath + `"`} {
		if !strings.Contains(cfg, want) {
			t.Errorf("lighthouse.toml lacks %q:\n%s", want, cfg)
		}
	}
}
