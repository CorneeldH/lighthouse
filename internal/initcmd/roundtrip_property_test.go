package initcmd

import (
	"fmt"
	"math/rand"
	"slices"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/levels"
)

const (
	roundTripSeed = 856
	roundTripSets = 10
)

// roundTripLevels reads the level and component names from levelsToml, sorted, so the
// property follows the fixture.
func roundTripLevels(t *testing.T) (levelNames, components []string) {
	t.Helper()
	f, err := levels.Parse([]byte(levelsToml))
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for name, tbl := range f.Levels {
		levelNames = append(levelNames, name)
		for c := range tbl.Components {
			seen[c] = true
		}
	}
	for _, c := range f.On {
		seen[c] = true
	}
	for c := range seen {
		components = append(components, c)
	}
	slices.Sort(levelNames)
	slices.Sort(components)
	return levelNames, components
}

// genOverrides picks per component on, off or omitted, each with chance 1/3, and returns
// the [components] block of a lighthouse.toml ("" when nothing is picked).
func genOverrides(r *rand.Rand, components []string) string {
	var b strings.Builder
	for _, c := range components {
		if stand := []string{"on", "off", ""}[r.Intn(3)]; stand != "" {
			fmt.Fprintf(&b, "%q = %q\n", c, stand)
		}
	}
	if b.Len() == 0 {
		return ""
	}
	return "\n[components]\n" + b.String()
}

// writeOwnContent gives the repo the project content of TestUninstallRoundTripWithOwnContent.
func writeOwnContent(t *testing.T, root string) {
	t.Helper()
	write(t, root, "AGENTS.md", "# Mine\n\nOwn text.\n")
	write(t, root, ".claude/settings.json", ownSettings)
	write(t, root, ".gitattributes", "*.png binary\n")
}

// roundTripCase is one generated input: the toml and whether the project has own content.
type roundTripCase struct {
	toml       string
	ownContent bool
}

// newRoundTripRepo makes a repo with the case's own content and lighthouse.toml, and
// returns it with the tree before init.
func newRoundTripRepo(t *testing.T, c roundTripCase) (string, map[string]string) {
	t.Helper()
	root := newRepo(t)
	if c.ownContent {
		writeOwnContent(t, root)
	}
	write(t, root, "lighthouse.toml", c.toml)
	return root, treeSnapshot(t, root)
}

// assertUpgradeNoChanges runs init and then init --upgrade, which must change nothing.
func assertUpgradeNoChanges(t *testing.T, c roundTripCase) {
	t.Helper()
	root, _ := newRoundTripRepo(t, c)
	if r := initLevels(t, root, "", nil); r.code != 0 {
		t.Fatalf("init: rc %d\n%s%s\ntoml:\n%s", r.code, r.out, r.err, c.toml)
	}
	r := initLevels(t, root, "", func(o *Options) { o.Upgrade = true })
	if r.code != 0 || r.out != "No changes.\n" {
		t.Errorf("upgrade: rc %d, out %q\n%s\ntoml:\n%s", r.code, r.out, r.err, c.toml)
	}
}

// assertUninstallRestores runs init and uninstall, which must restore the tree except
// for the lighthouse.toml that existed before init.
func assertUninstallRestores(t *testing.T, c roundTripCase) {
	t.Helper()
	root, before := newRoundTripRepo(t, c)
	if r := initLevels(t, root, "", nil); r.code != 0 {
		t.Fatalf("init: rc %d\n%s%s\ntoml:\n%s", r.code, r.out, r.err, c.toml)
	}
	r := runUninstall(t, root, func(o *Options) { o.Packs = levelPacks() })
	if r.code != 0 {
		t.Fatalf("uninstall: rc %d\n%s%s\ntoml:\n%s", r.code, r.out, r.err, c.toml)
	}
	for _, p := range diffSnapshots(before, treeSnapshot(t, root), "lighthouse.toml") {
		t.Errorf("differs: %s\ntoml:\n%s", p, c.toml)
	}
	assertTomlLeft(t, root, c, r)
}

// assertTomlLeft checks that a lighthouse.toml of before init stays, keeps its own text
// and is reported.
func assertTomlLeft(t *testing.T, root string, c roundTripCase, r result) {
	t.Helper()
	if !exists(root, "lighthouse.toml") || !strings.HasPrefix(read(t, root, "lighthouse.toml"), c.toml) {
		t.Errorf("lighthouse.toml gone or its own text changed\ntoml:\n%s", c.toml)
	}
	if want := "left: lighthouse.toml — init may have added keys to it"; !strings.Contains(r.err, want) {
		t.Errorf("no %q in:\n%s\ntoml:\n%s", want, r.err, c.toml)
	}
}

// assertLocalRoundTrip runs a local init, its upgrade (no changes) and uninstall: the tree and
// info/exclude come back as before init, the tracked files are never touched.
func assertLocalRoundTrip(t *testing.T, c roundTripCase) {
	t.Helper()
	root, before := newRoundTripRepo(t, c)
	exBefore := excludeText(t, root)
	if r := initLevels(t, root, "", localOpt); r.code != 0 {
		t.Fatalf("init --local: rc %d\n%s%s\ntoml:\n%s", r.code, r.out, r.err, c.toml)
	}
	r := initLevels(t, root, "", func(o *Options) { o.Upgrade = true })
	if r.code != 0 || r.out != "No changes.\n" {
		t.Errorf("upgrade: rc %d, out %q\n%s\ntoml:\n%s", r.code, r.out, r.err, c.toml)
	}
	r = runUninstall(t, root, func(o *Options) { o.Packs = levelPacks() })
	if r.code != 0 {
		t.Fatalf("uninstall: rc %d\n%s%s\ntoml:\n%s", r.code, r.out, r.err, c.toml)
	}
	for _, p := range diffSnapshots(before, treeSnapshot(t, root), "lighthouse.toml") {
		t.Errorf("differs: %s\ntoml:\n%s", p, c.toml)
	}
	if got := excludeText(t, root); got != exBefore {
		t.Errorf("info/exclude = %q, want %q\ntoml:\n%s", got, exBefore, c.toml)
	}
}

// Red if a local install leaves a file, key or exclude line after uninstall, or touches a tracked
// file, for any level and component overrides.
func TestPropertyLocalRoundTrip(t *testing.T) {
	levelNames, components := roundTripLevels(t)
	r := rand.New(rand.NewSource(roundTripSeed))
	for _, level := range levelNames {
		for i := 0; i < roundTripSets; i++ {
			c := roundTripCase{
				toml:       fmt.Sprintf("level = %q\n", level) + genOverrides(r, components),
				ownContent: r.Intn(2) == 0,
			}
			t.Run(fmt.Sprintf("%s/%d", level, i), func(t *testing.T) { assertLocalRoundTrip(t, c) })
		}
	}
}

// Red if `init --upgrade` rewrites a file init just wrote, or if uninstall leaves a unit,
// removes project content or leaves a directory, for any level and component overrides.
// A lighthouse.toml that existed before init stays outside the round trip: init adds
// keys to it and uninstall leaves it (TestUninstallReportsPreExistingLighthouseToml).
func TestPropertyInitRoundTrip(t *testing.T) {
	levelNames, components := roundTripLevels(t)
	r := rand.New(rand.NewSource(roundTripSeed))
	t.Logf("seed %d", roundTripSeed)
	for _, level := range levelNames {
		for i := 0; i < roundTripSets; i++ {
			c := roundTripCase{
				toml:       fmt.Sprintf("level = %q\n", level) + genOverrides(r, components),
				ownContent: r.Intn(2) == 0,
			}
			t.Run(fmt.Sprintf("%s/%d", level, i), func(t *testing.T) {
				assertUpgradeNoChanges(t, c)
				assertUninstallRestores(t, c)
			})
		}
	}
}
