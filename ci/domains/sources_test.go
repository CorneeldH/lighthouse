package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

// selfFile holds the needles and the sample sources of the scans below as literals; a scan of
// itself would always fail, so it is the one whole-file exemption.
const selfFile = "ci/domains/sources_test.go"

func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate the source file")
	}
	return filepath.Join(filepath.Dir(file), "..", "..")
}

// goFiles lists the .go files of the repository the way git sees them (tracked or untracked,
// not ignored); a filesystem walk would also read .claude/worktrees/.
func goFiles(t *testing.T) (string, []string) {
	t.Helper()
	root := repoRoot(t)
	cmd := exec.Command("git", "ls-files", "-z", "--cached", "--others", "--exclude-standard", "--", "*.go")
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git ls-files: %v", err)
	}
	var files []string
	for _, f := range strings.Split(string(out), "\x00") {
		if f != "" {
			files = append(files, f)
		}
	}
	if len(files) == 0 {
		t.Fatal("git ls-files found no .go file")
	}
	return root, files
}

var defaultPathLine = regexp.MustCompile(`(?m)^\s*"paths\.(?:specs|plans)":.*$`)

// exemption blanks the needles in the text of the Go files it covers: the files named in exact, or
// those under prefix that end in suffix. The first exemption that covers a file is the only one
// applied to it.
type exemption struct {
	exact  []string
	prefix string
	suffix string
	strip  []string
}

func (e exemption) covers(rel string) bool {
	for _, x := range e.exact {
		if rel == x {
			return true
		}
	}
	return e.prefix != "" && strings.HasPrefix(rel, e.prefix) && strings.HasSuffix(rel, e.suffix)
}

// exemptions are replace-only, never a whole-file exemption (except selfFile, handled by the
// caller). The order is the order of precedence.
// docsPrefix is the path prefix the exemptions below strip from a Go source.
const docsPrefix = "docs/"

var exemptions = []exemption{
	// The size rule of roborev-gate classifies a changed path as code or not; it reads no file.
	{exact: []string{"internal/roborev/size.go"}, strip: []string{"docs/"}},
	// The lane writes a changelog fragment onto its own pins branch; Go reads none there.
	{exact: []string{"internal/pins/lane/branch.go", "internal/pins/lane/branch_test.go"}, strip: []string{"changelog.d"}},
	// docs/pins.md is text in an issue or PR body; Go reads no file there.
	{exact: []string{"internal/pins/lane/body.go", "internal/pins/lane/body_test.go"}, strip: []string{"docs/pins.md"}},
	// check_test.go reads docs/pins.md; classify keeps it in go (goDocs). check.go names it as a pointer in text.
	{exact: []string{"internal/pins/lane/check.go", "internal/pins/lane/check_test.go"}, strip: []string{"docs/pins.md"}},
	// docs/tasks/*.md is a pattern matched against paths in transcript commands; Go reads no file there.
	{exact: []string{"internal/history/worktracking.go", "internal/history/worktracking_test.go"}, strip: []string{"docs/"}},
	// docs/... are the configured paths of a fixture repo in t.TempDir(), never this repo's docs;
	// the real documents are classified as go by goDocs and goDocPrefixes.
	{exact: []string{"internal/direction/direction_test.go", "internal/direction/refs_test.go", "internal/direction/columns_test.go", "internal/direction/read_test.go", "internal/direction/readgit_test.go"}, strip: []string{"docs/"}},
	// docs/richting.md is a pointer printed in a finding and a note, never read from this repo;
	// docs/developer/strategie.md is a fixture file in the test's own temp repo.
	{exact: []string{"internal/direction/direction.go", "internal/initcmd/direction.go"}, strip: []string{"docs/richting.md"}},
	{exact: []string{"internal/initcmd/direction_test.go"}, strip: []string{"docs/richting.md", "docs/developer/strategie.md"}},
	// docs/t.md and docs/c.md are configured paths of a fixture config that is only parsed, never read.
	{exact: []string{"internal/config/unknown_test.go"}, strip: []string{"docs/t.md", "docs/c.md"}},
	// The architecture CLI tests use docs/ paths of a fixture repo in t.TempDir().
	{exact: []string{"internal/cli/architecture_test.go"}, strip: []string{"docs/"}},
	// TestInstallDocGitLabExampleParses reads docs/install.md; classify keeps that file in go.
	{exact: []string{"internal/config/config_test.go"}, strip: []string{"docs/install.md"}},
	// Check 15 reads docs/levels.md and docs/install.md; classify keeps both in go (goDocs).
	{exact: []string{"internal/checkinstr/lists.go", "internal/checkinstr/lists_test.go"}, strip: []string{"docs/levels.md", "docs/install.md"}},
	// They read docs/ and ci/literal-* files that classify keeps in go (goDocs, and the literal
	// lists left out of notGo), as internal/config/config_test.go does.
	{exact: []string{"e2e/literalgrep_test.go", "e2e/gettingstarted_test.go"}, prefix: "internal/repopins/", strip: []string{"docs/", "ci/literal-"}},
	// docs/tick.md is text that points a user at the review setup: a line of lighthouse level,
	// and the heading of the pusher's Vraag the test checks. Go reads no file there.
	{exact: []string{"internal/cli/level.go", "internal/pusher/pusher_test.go"}, strip: []string{"docs/tick.md"}},
	// A doc comment points at docs/workplace.md; Go reads no file there.
	{exact: []string{"internal/dispatch/apply_scheduled.go"}, strip: []string{"docs/workplace.md"}},
	// The map tests name docs/site/data/... as paths in a fixture repo in t.TempDir(), or as text in a
	// [[map]] block; Go reads no file there.
	{exact: []string{"internal/cli/map_test.go", "internal/maps/ref_test.go", "internal/repoconfig/maps_test.go"}, strip: []string{"docs/"}},
	// docs/map is the publish_dir of the map-refresh job: a path in a temp repo, never this repo.
	{exact: []string{"internal/scheduled/maprefresh/e2e_test.go", "internal/scheduled/maprefresh/maprefresh_test.go"}, strip: []string{"docs/"}},
	// ci/changelog reads changelog.d/ of the checkout only during check and release, in jobs
	// that run on every PR or release; its tests read only testdata/ and temporary repos.
	{prefix: "ci/changelog/", suffix: ".go", strip: []string{"changelog.d", "docs/releasing.md"}},
	// guidepin reads only the file its CLI arguments point at (a release checkout passed with
	// --source); the docs/ path in guidepin.go is a relative name inside that checkout, never this repo.
	{prefix: "ci/guidepin/", suffix: ".go", strip: []string{"docs/"}},
	// The tables that classify the paths hold these needles as literals; they read no file.
	{exact: []string{"ci/domains/domains.go"}, strip: []string{"docs/", "changelog.d", "ci/literal-"}},
	// The classify cases name the paths they classify; no file is read.
	{exact: []string{"ci/domains/domains_test.go"}, strip: []string{"docs/", "changelog.d", "ci/literal-"}},
	// The code and its tests name docs/site/data/loop.json and docs/developer/labels.md as
	// output text; the tests read a temporary map, never the repository's. loop-roadmap.yml
	// runs on every PR, so the exemption hides no missed CI run.
	{prefix: "ci/loop_roadmap/", suffix: ".go", strip: []string{"docs/"}},
	// docs/... are plan and spec paths of a review record in test data, and paths in a temporary
	// git repo: never read from this repo's docs.
	{exact: []string{"internal/review/derive_test.go", "internal/review/index_test.go", "internal/review/inventory_test.go"}, strip: []string{"docs/"}},
	// docs/... are plan paths in a ledger header: text stored in a row, never read from this repo.
	{exact: []string{"internal/review/ledger_test.go", "internal/cli/reviewindex_test.go"}, strip: []string{"docs/"}},
	// docs/doc.md and docs/spec.md are document arguments of a review run in test data: paths in
	// a temporary repo, never this repo's docs.
	{exact: []string{"internal/cli/reviewrun_test.go", "internal/review/runner_ports_test.go"}, strip: []string{"docs/"}},
	// docs/... are RecordPath values of a finding in test data: strings stored in a row.
	{exact: []string{"internal/telemetry/record_test.go"}, strip: []string{"docs/"}},
	// docs/developer/reflect is the output_dir of the reflect job, a path in the target repo
	// of the job (a temp repo in tests), never this repo's docs.
	{prefix: "internal/scheduled/reflect/", strip: []string{"docs/"}},
	// docs/** is a GitLab except:changes pattern inside a test string, never read from this repo.
	{exact: []string{"internal/lintcheck/ciflags_test.go"}, strip: []string{"docs/"}},
	// docs/developer/verslag is the expected Dir of the report in lighthouse.toml: a string
	// compared with the parsed value, never a path read from this repo's docs.
	{exact: []string{"internal/repoconfig/repo_own_report_test.go"}, strip: []string{"docs/"}},
	// docs/... are the Document paths of a labels document inside a test string, never read from this repo.
	{exact: []string{"internal/repoconfig/repoconfig_test.go"}, strip: []string{"docs/"}},
	// docs/p.md and docs/plan.md are doc paths inside test strings of RepoRelDoc, run against a temp
	// repo, never read from this repo.
	{exact: []string{"internal/review/record_test.go"}, strip: []string{"docs/"}},
	// docs/<file>.md is the pattern and the message of the test that forbids it in pack/; the test reads pack/, never this repo's docs.
	{exact: []string{"internal/packcontract/packfiles_test.go"}, strip: []string{docsPrefix}},
	// docs/ is asserted absent from the version-change issue body: a negative check, never a read.
	{exact: []string{"internal/cli/tick_versions_test.go"}, strip: []string{docsPrefix}},
	// docs/... is the spec path printed in the proposal issue as a pointer, never read from this repo.
	{exact: []string{"internal/cli/tick_versions.go"}, strip: []string{"docs/"}},
	// docs/install.md is a pointer printed in the stale-UI warning of serve, and asserted in its test, never read from this repo.
	{exact: []string{"internal/cli/serve.go", "internal/cli/serve_test.go"}, strip: []string{"docs/install.md"}},
	// docs/install.md is a pointer printed in the "not installed" message, never read from this repo.
	{exact: []string{"internal/initcmd/workflows.go", "internal/initcmd/initcmd_test.go"}, strip: []string{"docs/install.md"}},
	// docs/architecture and docs/developer/areas are fixture paths and doc paths inside test strings
	// of the tests. The production code does read this repo: it lists tracked files with git ls-files
	// and checks the tests/ and docs/ paths that the architecture docs name. CI runs
	// `architecture check` only in the go job, so a PR that touches only such a referenced path does
	// not trigger the go job (known gap, spec section 5.7).
	{prefix: "internal/architecture/", strip: []string{"docs/"}},
	// docs/... are map documents and changelog.d is the fragment directory of the target repo of
	// the job (a temp repo in tests), never this repo's.
	{prefix: "internal/scheduled/mapplanned/", strip: []string{"docs/", "changelog.d"}},
	// docs/install.md#send-to-a-hub is a pointer printed in the no-hub note of `lighthouse steer`; its
	// test only checks that the target exists, which goDocs already covers.
	{exact: []string{"internal/cli/steer.go", "internal/cli/steer_test.go"}, strip: []string{"docs/install.md"}},
	// docs/install.md is a pointer printed in the "not writable" message of the settings round, never
	// read from this repo.
	{exact: []string{"internal/settingspr/writable.go", "internal/settingspr/writable_test.go"}, strip: []string{"docs/install.md"}},
	// docs/site/data/catalog.json is the catalog the map-review job reviews in the work tree of its
	// run (a temp repo in tests), never this repo's.
	{prefix: "internal/scheduled/mapreview/", strip: []string{"docs/"}},
	// docs/architecture/x.md is a fixture file the test writes in its own temp repo, never this repo's.
	{exact: []string{"internal/cli/architecture_json_test.go"}, strip: []string{"docs/architecture/x.md"}},
	// docs/architecture/ and changelog.d/ are path prefixes that scopedrift matches diff paths
	// against to classify them as byproducts; it reads no file there.
	{prefix: "internal/scopedrift/", strip: []string{"docs/", "changelog.d"}},
	// docs/... are fixture files that the tests write in their own temp repo (the scan reads the
	// tracked files of the repo it runs in), never this repo's.
	{prefix: "internal/sensitiverefs/", strip: []string{"docs/"}},
	{prefix: "internal/cli/sensitive_refs", strip: []string{"docs/"}},
	// docs/... are direction documents that the tests write in their own temp repo (the backlog
	// judgment reads the paths of the repo it judges), never this repo's.
	{prefix: "internal/backlogjudge/", strip: []string{"docs/"}},
	{exact: []string{"internal/scheduled/backlogsuggest/backlogsuggest_test.go", "internal/cli/serve_backlog_test.go"}, strip: []string{"docs/"}},
	// changelog.d/ is the fragment prefix the coconut audit matches against the file names of a merged
	// PR on the forge; it reads no file there.
	{prefix: "internal/coconut/", strip: []string{"changelog.d"}},
	// changelog.d/ is the fragment prefix that the Recovered validation leaves out when it relates
	// commits by their file names; docs/x.md is a file name in its test data. No file is read.
	{exact: []string{"internal/telemetry/validation/evidence.go", "internal/telemetry/validation/evidence_test.go"}, strip: []string{"docs/", "changelog.d"}},
}

// withoutExemptions blanks the text that a Go file may name although classify keeps the path out
// of go: replace-only, never a whole-file exemption (except selfFile, handled by the caller).
func withoutExemptions(rel, text string) string {
	if rel == "internal/config/config.go" {
		// paths.specs and paths.plans default to a path under docs/: the value of an absent key,
		// handed to the caller as a string; Go reads nothing there.
		return defaultPathLine.ReplaceAllString(text, "")
	}
	for _, e := range exemptions {
		if e.covers(rel) {
			for _, needle := range e.strip {
				text = strings.ReplaceAll(text, needle, "")
			}
			return text
		}
	}
	return text
}

// TestGoSourcesDoNotReadNotGoPaths fails when Go code starts to read a path that classify keeps
// out of go.
func TestGoSourcesDoNotReadNotGoPaths(t *testing.T) {
	root, files := goFiles(t)
	var named []string
	for _, rel := range files {
		if rel == selfFile {
			continue
		}
		b, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		text := withoutExemptions(rel, string(b))
		for _, needle := range []string{"docs/", "changelog.d", "ci/literal-"} {
			if strings.Contains(text, needle) {
				named = append(named, rel+": "+needle)
			}
		}
	}
	if len(named) > 0 {
		t.Errorf("Go names a path outside the go domain in ci/domains: %v", named)
	}
}

const rootMD = `README\.md|CHANGELOG\.md|CONTRIBUTING\.md|SECURITY\.md|CLA\.md`

// A string literal that climbs out of its package (`../`, once or more) into tests/ or a loose
// root .md file. RE2 has no lookahead: the fixtures are filtered in repoReads.
var repoRead = regexp.MustCompile("[\"`]((?:\\.\\./)+(?:tests/[^\"`]*|" + rootMD + "))[\"`]")

// The same read built from parts, filepath.Join-style: `".."` parts, then a part that reaches
// tests/ or a loose root .md file.
var repoReadParts = regexp.MustCompile(`(?:"\.\."\s*,\s*)+"(?:tests"(?:\s*,\s*"pack"\s*,\s*"fixtures")?|tests/[^"]*"|(?:` + rootMD + `)")`)

// readsFixtures reports whether a read names one of the test directories Go may read.
func readsFixtures(s string) bool {
	return strings.Contains(s, "tests/pack/fixtures/") || strings.Contains(s, "tests/pack/python/testdata/ruff-format-check/")
}

var fixturePartsPrefix = regexp.MustCompile(`"tests"\s*,\s*"pack"\s*,\s*"fixtures"$`)

// repoReads returns the paths of this repo that Go source text reads from above its package
// directory, tests/pack/fixtures/ excepted.
func repoReads(text string) []string {
	var out []string
	for _, m := range repoRead.FindAllStringSubmatch(text, -1) {
		if !readsFixtures(m[1]) {
			out = append(out, m[1])
		}
	}
	for _, m := range repoReadParts.FindAllString(text, -1) {
		if fixturePartsPrefix.MatchString(m) || readsFixtures(m) {
			continue
		}
		out = append(out, m)
	}
	return out
}

func TestRepoReadsFindsAReadAboveThePackage(t *testing.T) {
	text := "os.ReadFile(\"../../tests/x.py\")\nos.ReadFile(`../README.md`)\n\"../../CHANGELOG.md\"\n" +
		"\"../../CONTRIBUTING.md\"\n`../SECURITY.md`\n\"../CLA.md\""
	want := []string{"../../tests/x.py", "../README.md", "../../CHANGELOG.md", "../../CONTRIBUTING.md", "../SECURITY.md", "../CLA.md"}
	if got := repoReads(text); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestRepoReadsSkipsFixturesTempReposAndInnerDotdot(t *testing.T) {
	text := "os.ReadFile(\"../../tests/pack/fixtures/protocol/headers.json\")\n" +
		"writeFile(t, repo, \"tests/test_x.py\", \"\")\n" +
		"filepath.Join(repo, \"README.md\")\n" +
		"unitText(\"file\", \".claude/hooks/lighthouse/../../../README.md\", \"\")\n"
	if got := repoReads(text); len(got) != 0 {
		t.Errorf("got %v, want none", got)
	}
}

func TestRepoReadsFindsAReadBuiltFromParts(t *testing.T) {
	text := "filepath.Join(\"..\", \"..\", \"README.md\")\n" +
		"filepath.Join(\"..\", \"..\", \"tests\", \"test_x.py\")\n" +
		"filepath.Join(\"..\", \"CHANGELOG.md\")\n" +
		"filepath.Join(\"..\", \"..\", \"tests/test_x.py\")\n"
	if got := repoReads(text); len(got) != 4 {
		t.Errorf("got %d reads %v, want 4", len(got), got)
	}
}

func TestRepoReadsPartsSkipFixturesAndOtherDirs(t *testing.T) {
	text := "filepath.Join(\"..\", \"..\", \"tests\", \"pack\", \"fixtures\", \"protocol\", \"headers.json\")\n" +
		"filepath.Join(\"..\", \"..\", \"tests/pack/fixtures/protocol/headers.json\")\n" +
		"filepath.Join(\"..\", \"dispatch\", \"testdata\", \"snapshot.json\")\n" +
		"filepath.Join(repo, \"tests\", \"test_x.py\")\n"
	if got := repoReads(text); len(got) != 0 {
		t.Errorf("got %v, want none", got)
	}
}

// TestGoSourcesDoNotReadTestsOrRootMD fails when Go code starts to read tests/ (outside the
// fixtures) or a loose root .md file. A path from a variable plus parts is not seen.
func TestGoSourcesDoNotReadTestsOrRootMD(t *testing.T) {
	root, files := goFiles(t)
	var reads []string
	for _, rel := range files {
		if rel == selfFile {
			continue
		}
		b, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		for _, p := range repoReads(string(b)) {
			reads = append(reads, rel+": "+p)
		}
	}
	if len(reads) > 0 {
		t.Errorf("Go reads a path outside the go domain in ci/domains: %v", reads)
	}
}
