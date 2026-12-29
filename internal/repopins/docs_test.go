package repopins

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"

	"github.com/CorneeldH/lighthouse/internal/levels"
)

// section returns the text between `## <title>` and the next `## ` heading of doc, and fails
// the test when the heading is missing.
func section(t *testing.T, doc, title string) string {
	t.Helper()
	re := regexp.MustCompile(`(?ms)^## ` + regexp.QuoteMeta(title) + `\n(.*?)(?:^## |\z)`)
	m := re.FindStringSubmatch(doc)
	if m == nil {
		t.Fatalf("document lacks the heading '## %s'", title)
	}
	return m[1]
}

// initFlags returns the flags `lighthouse init` registers, read from the `Var(&o.x, "<flag>"`
// calls of internal/cli/init.go.
func initFlags(t *testing.T) map[string]bool {
	t.Helper()
	flags := map[string]bool{}
	for _, m := range regexp.MustCompile(`Var\(&o\.\w+, "([\w-]+)"`).FindAllStringSubmatch(read(t, "internal", "cli", "init.go"), -1) {
		flags[m[1]] = true
	}
	if len(flags) == 0 {
		t.Fatal("no init flags found in internal/cli/init.go")
	}
	return flags
}

// requiredTools returns the tools named by pack/*/requires.toml: the top-level tables, plus the
// tools in `forge.<kind>` tables. `forge` itself is not a tool.
func requiredTools(t *testing.T) map[string]bool {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(repoRoot(t), "pack", "*", "requires.toml"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("no pack/*/requires.toml found: %v", err)
	}
	tools := map[string]bool{}
	for _, p := range paths {
		var doc map[string]any
		if _, err := toml.DecodeFile(p, &doc); err != nil {
			t.Fatalf("parse %s: %v", p, err)
		}
		for key, val := range doc {
			if key != "forge" {
				tools[key] = true
				continue
			}
			kinds, _ := val.(map[string]any)
			for _, kind := range kinds {
				for tool := range kind.(map[string]any) {
					tools[tool] = true
				}
			}
		}
	}
	return tools
}

func codeSpans(text string) []string {
	var out []string
	for _, m := range regexp.MustCompile("`([^`\n]+)`").FindAllStringSubmatch(text, -1) {
		out = append(out, m[1])
	}
	return out
}

const fence = "(?ms)^[ \t]*```[^\n]*\n(.*?)^[ \t]*```"

// fencedBlocks returns the fenced blocks of text, also those indented under a list item.
func fencedBlocks(text string) []string {
	var out []string
	for _, m := range regexp.MustCompile(fence).FindAllStringSubmatch(text, -1) {
		out = append(out, m[1])
	}
	return out
}

// codeSpansOutsideFences returns the inline spans of text, outside its fenced blocks.
func codeSpansOutsideFences(text string) []string {
	return codeSpans(regexp.MustCompile(fence).ReplaceAllString(text, ""))
}

// firstCells returns the first cell of every body row of the first markdown table in text.
func firstCells(text string) []string {
	var out []string
	inTable := 0
	for _, line := range strings.Split(text, "\n") {
		if !strings.HasPrefix(line, "|") {
			inTable = 0
			continue
		}
		inTable++
		if inTable > 2 {
			cells := strings.Split(strings.Trim(strings.TrimSpace(line), "|"), "|")
			out = append(out, strings.TrimSpace(cells[0]))
		}
	}
	return out
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func gettingStarted(t *testing.T) string { return read(t, "docs", "getting-started.md") }
func agentGuide(t *testing.T) string     { return read(t, "docs", "site", "agents", "install.md") }

// tablesNamedInRequirements returns the tools in backticks in the first column of the
// Requirements table.
func tablesNamedInRequirements(t *testing.T) map[string]bool {
	t.Helper()
	named := map[string]bool{}
	for _, cell := range firstCells(section(t, gettingStarted(t), "Requirements")) {
		for _, span := range codeSpans(cell) {
			named[span] = true
		}
	}
	return named
}

// A production change that fails this test: adding a tool to a pack/*/requires.toml without
// adding it to the Requirements table of docs/getting-started.md.
func TestRequirementsTableNamesEveryTool(t *testing.T) {
	named := tablesNamedInRequirements(t)
	for _, tool := range sortedKeys(requiredTools(t)) {
		if !named[tool] {
			t.Errorf("docs/getting-started.md Requirements lacks %q", tool)
		}
	}
}

// A production change that fails this test: removing or renaming a tool in a
// pack/*/requires.toml while the Requirements table still names it.
func TestRequirementsMatchCodeSpansExactly(t *testing.T) {
	required := requiredTools(t)
	for _, tool := range sortedKeys(tablesNamedInRequirements(t)) {
		if !required[tool] {
			t.Errorf("Requirements names %q, which no requires.toml has", tool)
		}
	}
}

// A production change that fails this test: changing the question `lighthouse init` asks in
// initcmd.go (`Apply these changes? [y/N]`) without updating the guide that quotes it.
func TestInitPromptMatchesTheBinary(t *testing.T) {
	m := regexp.MustCompile(`in\.Confirm\(o\.Out, "([^"]+)"\)`).FindStringSubmatch(read(t, "internal", "initcmd", "initcmd.go"))
	if m == nil {
		t.Fatal("initcmd.go has no in.Confirm(o.Out, \"…\") call")
	}
	prompt := strings.TrimSpace(m[1])
	if !strings.Contains(section(t, gettingStarted(t), "Run lighthouse init"), prompt) {
		t.Errorf("Run lighthouse init does not quote the prompt %q", prompt)
	}
}

var flagInSpan = regexp.MustCompile(`--(\w[\w-]*)`)

// A production change that fails this test: removing or renaming an `init` flag that
// docs/getting-started.md tells the reader to use.
func TestGettingStartedInitFlagsExist(t *testing.T) {
	used := map[string]bool{}
	for _, span := range codeSpans(section(t, gettingStarted(t), "Run lighthouse init")) {
		for _, m := range flagInSpan.FindAllStringSubmatch(span, -1) {
			used[m[1]] = true
		}
	}
	if !used["yes"] || !used["upgrade"] {
		t.Errorf("Run lighthouse init no longer names --yes and --upgrade: %v", sortedKeys(used))
	}
	known := initFlags(t)
	for _, flag := range sortedKeys(used) {
		if !known[flag] {
			t.Errorf("guide names unknown init flag --%s", flag)
		}
	}
}

var skillRef = regexp.MustCompile(`/lighthouse-([\w-]+)`)

// A production change that fails this test: renaming or removing a skill under pack/*/skills/
// while "Your first issue" still tells the reader to type it.
func TestFirstIssueNamesOnlyExistingSkills(t *testing.T) {
	dirs, err := filepath.Glob(filepath.Join(repoRoot(t), "pack", "*", "skills", "*"))
	if err != nil {
		t.Fatal(err)
	}
	skills := map[string]bool{}
	for _, d := range dirs {
		skills[filepath.Base(d)] = true
	}
	named := skillRef.FindAllStringSubmatch(section(t, gettingStarted(t), "Your first issue"), -1)
	if len(named) == 0 {
		t.Fatal("Your first issue names no skills")
	}
	for _, m := range named {
		if !skills[m[1]] {
			t.Errorf("Your first issue names /lighthouse-%s, which is no skill", m[1])
		}
	}
}

// A production change that fails this test: a change to the chain (issue, start, PR) that
// reorders or drops a step in the guide's walk-through.
func TestFirstIssueWalksTheChainInOrder(t *testing.T) {
	text := section(t, gettingStarted(t), "Your first issue")
	last := -1
	for _, cmd := range []string{"/lighthouse-write-issue", "/lighthouse-start-issue", "/lighthouse-write-pr"} {
		loc := regexp.MustCompile(regexp.QuoteMeta(cmd) + `(?:[^\w-]|$)`).FindStringIndex(text)
		if loc == nil {
			t.Fatalf("Your first issue lacks %s", cmd)
		}
		if loc[0] <= last {
			t.Errorf("%s comes before the previous step of the chain", cmd)
		}
		last = loc[0]
	}
}

func agentSection(t *testing.T, title string) string {
	t.Helper()
	return section(t, agentGuide(t), title)
}

var agentInstallBinary = regexp.MustCompile(`(?ms)^## Install the binary\n.*?^## `)

// The History section runs `lighthouse history`, whose flags are not init flags.
var agentHistory = regexp.MustCompile(`(?ms)^## History\n.*?^## `)

// A production change that fails this test: removing or renaming an `init` flag that the
// agent guide tells the agent to run (outside the download blocks); --help is cobra's own.
func TestAgentGuideInitFlagsExist(t *testing.T) {
	text := agentInstallBinary.ReplaceAllString(agentGuide(t), "## ")
	text = agentHistory.ReplaceAllString(text, "## ")
	chunks := append(codeSpansOutsideFences(text), fencedBlocks(text)...)
	flagRe := regexp.MustCompile(`(?:^|[^\w-])--(\w[\w-]*)`)
	used := map[string]bool{}
	for _, chunk := range chunks {
		for _, m := range flagRe.FindAllStringSubmatch(chunk, -1) {
			used[m[1]] = true
		}
	}
	for _, want := range []string{"pack", "no-pack", "upgrade"} {
		if !used[want] {
			t.Errorf("agent guide no longer names --%s", want)
		}
	}
	known := initFlags(t)
	known["help"] = true
	for _, flag := range sortedKeys(used) {
		if !known[flag] {
			t.Errorf("agent guide names unknown init flag --%s", flag)
		}
	}
}

// A production change that fails this test: adding or removing a superpowers entry in
// pack/core/requires.toml without updating the count in the agent guide's Choices.
func TestAgentGuideSuperpowersCount(t *testing.T) {
	var needs struct {
		Superpowers []string `toml:"superpowers"`
	}
	if _, err := toml.Decode(read(t, "pack", "core", "requires.toml"), &needs); err != nil {
		t.Fatal(err)
	}
	var named []string
	for _, m := range regexp.MustCompile(`Without Superpowers, (\d+) lighthouse skills`).FindAllStringSubmatch(agentSection(t, "Choices"), -1) {
		named = append(named, m[1])
	}
	want := strconv.Itoa(len(needs.Superpowers))
	if len(named) != 1 || named[0] != want {
		t.Errorf("Choices names %v skills without Superpowers; pack/core/requires.toml has %s", named, want)
	}
}

// A production change that fails this test: adding a tool to a pack/*/requires.toml without
// naming it in the agent guide's "Look first" step.
func TestAgentGuideNamesEveryRequiredTool(t *testing.T) {
	named := map[string]bool{}
	for _, span := range codeSpansOutsideFences(agentSection(t, "Look first")) {
		named[span] = true
	}
	for _, tool := range sortedKeys(requiredTools(t)) {
		if !named[tool] {
			t.Errorf("Look first lacks %q", tool)
		}
	}
}

// levelChoice is a guide choice that serves one level-dependent part: components that must be
// on for the choice to mean anything, or a flag that must be false.
type levelChoice struct {
	num        string
	name       string
	components []string
	flag       string
}

var levelChoices = []levelChoice{
	{num: "7", name: "Codex", components: []string{"skill:review-spec", "skill:review-plan"}},
	{num: "8", name: "test gate", components: []string{"commit-test-gate"}},
	{num: "9", name: "labels", flag: "labels"},
}

// resolvedLevels returns the level order of pack/core/levels.toml and the stands per level,
// read with the levels package.
func resolvedLevels(t *testing.T) ([]string, map[string]levels.Resolved) {
	t.Helper()
	f, err := levels.Parse([]byte(read(t, "pack", "core", "levels.toml")))
	if err != nil {
		t.Fatalf("parse levels.toml: %v", err)
	}
	byLevel := map[string]levels.Resolved{}
	for _, lvl := range f.Order {
		r, err := levels.Resolve([]levels.File{f}, lvl, nil)
		if err != nil {
			t.Fatalf("resolve level %s: %v", lvl, err)
		}
		byLevel[lvl] = r
	}
	return f.Order, byLevel
}

// choiceNotes returns the Notes cell of the Choices row with number num.
func choiceNotes(t *testing.T, num string) string {
	t.Helper()
	for _, line := range strings.Split(agentSection(t, "Choices"), "\n") {
		cells := strings.Split(strings.Trim(strings.TrimSpace(line), "|"), "|")
		if len(cells) >= 4 && strings.TrimSpace(cells[0]) == num {
			return cells[len(cells)-1]
		}
	}
	t.Fatalf("Choices has no row %s", num)
	return ""
}

func componentsOn(r levels.Resolved, components []string) bool {
	for _, c := range components {
		if r.Stand(c) == levels.StandOff {
			return false
		}
	}
	return true
}

// minimumLevel returns the lowest level at which every component is not off, and an error when
// a level above it turns one off again (then "or higher" would be wrong).
func minimumLevel(order []string, byLevel map[string]levels.Resolved, components []string) (string, error) {
	min := ""
	for _, lvl := range order {
		on := componentsOn(byLevel[lvl], components)
		if on && min == "" {
			min = lvl
		}
		if !on && min != "" {
			return "", fmt.Errorf("%v is off at %s, above its minimum level %s", components, lvl, min)
		}
	}
	if min == "" {
		return "", fmt.Errorf("%v is off at every level", components)
	}
	return min, nil
}

// expectedLevelPhrase is what the Notes of the choice must say: "Ask only at level X or higher"
// for components, "Ask only at level X" (X the levels where the flag is false) for a flag.
func expectedLevelPhrase(order []string, byLevel map[string]levels.Resolved, c levelChoice) (string, error) {
	if c.flag == "" {
		min, err := minimumLevel(order, byLevel, c.components)
		return "Ask only at level " + min + " or higher", err
	}
	var off []string
	for _, lvl := range order {
		if !byLevel[lvl].Flags[c.flag] {
			off = append(off, lvl)
		}
	}
	if len(off) == 0 {
		return "", fmt.Errorf("flag %s is true at every level", c.flag)
	}
	return "Ask only at level " + strings.Join(off, " or "), nil
}

var askOnlyAtLevel = regexp.MustCompile(`Ask only at level \w+(?: or higher)?`)

// A production change that fails this test: switching a component of a choice on or off at
// another level in pack/core/levels.toml (or moving the flag `labels`) without the Notes of
// that choice in the agent guide naming the new level.
func TestAgentGuideAsksNothingTheLevelTurnsOff(t *testing.T) {
	order, byLevel := resolvedLevels(t)
	for _, c := range levelChoices {
		want, err := expectedLevelPhrase(order, byLevel, c)
		if err != nil {
			t.Errorf("choice %s (%s): levels.toml: %v", c.num, c.name, err)
			continue
		}
		got := askOnlyAtLevel.FindString(choiceNotes(t, c.num))
		if got != want {
			t.Errorf("choice %s (%s): Notes say %q, levels.toml gives %q (levels %v)", c.num, c.name, got, want, order)
		}
	}
}

var languagesVar = regexp.MustCompile(`var languages = \[\]string\{([^}]*)\}`)

// A production change that fails this test: adding or removing a language in `languages` of
// internal/config/config.go without updating the languages the agent guide offers.
func TestAgentGuideLanguagesAreTheConfigLanguages(t *testing.T) {
	m := languagesVar.FindStringSubmatch(read(t, "internal", "config", "config.go"))
	if m == nil {
		t.Fatal("internal/config/config.go has no `var languages = []string{…}`")
	}
	want := map[string]bool{}
	for _, l := range regexp.MustCompile(`"([a-z]{2})"`).FindAllStringSubmatch(m[1], -1) {
		want[l[1]] = true
	}
	var lines []string
	for _, line := range strings.Split(agentSection(t, "Choices"), "\n") {
		if strings.Contains(line, "`[project] language`") {
			lines = append(lines, line)
		}
	}
	if len(lines) != 1 {
		t.Fatalf("want one Choices line on `[project] language`, got %d", len(lines))
	}
	offered := map[string]bool{}
	for _, l := range regexp.MustCompile("`([a-z]{2})`").FindAllStringSubmatch(lines[0], -1) {
		offered[l[1]] = true
	}
	if strings.Join(sortedKeys(offered), ",") != strings.Join(sortedKeys(want), ",") {
		t.Errorf("guide offers languages %v, config accepts %v", sortedKeys(offered), sortedKeys(want))
	}
}

// failureMessages returns the message that opens each item of "When something fails": the
// code span after the `- ` bullet, which may be delimited by a longer run of backticks.
func failureMessages(t *testing.T) []string {
	t.Helper()
	var out []string
	for _, line := range strings.Split(agentSection(t, "When something fails"), "\n") {
		rest, ok := strings.CutPrefix(line, "- `")
		if !ok {
			continue
		}
		open := "`" + rest[:len(rest)-len(strings.TrimLeft(rest, "`"))]
		rest = strings.TrimPrefix(rest, strings.TrimPrefix(open, "`"))
		end := strings.Index(rest, open)
		if end < 0 {
			t.Fatalf("unterminated code span in %q", line)
		}
		out = append(out, strings.TrimSpace(rest[:end]))
	}
	if len(out) == 0 {
		t.Fatal("When something fails quotes no message")
	}
	return out
}

// nonTestGoSource returns the concatenated text of every non-test .go file under internal/.
func nonTestGoSource(t *testing.T) string {
	t.Helper()
	root := filepath.Join(repoRoot(t), "internal")
	var sb strings.Builder
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		b, err := os.ReadFile(path)
		sb.Write(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return sb.String()
}

// A production change that fails this test: rewording a message lighthouse prints, or its
// prefix, while the agent guide still tells the agent to expect the old text.
func TestAgentGuideFailureMessagesArePrinted(t *testing.T) {
	// Printed by cobra through `lighthouse: %v` in internal/cli/root.go, not by lighthouse itself.
	cobra := map[string]bool{"unknown flag: --<name>": true}
	prefixes := []struct{ prefix, file, printf string }{
		{"lighthouse init: ", "initcmd/initcmd.go", `"lighthouse init: %v\n"`},
		{"lighthouse: ", "cli/root.go", `"lighthouse: %v\n"`},
	}
	src := nonTestGoSource(t)
	placeholder := regexp.MustCompile(`<[^>]*>|…`)
	for _, message := range failureMessages(t) {
		t.Run(message, func(t *testing.T) {
			for _, p := range prefixes {
				if strings.HasPrefix(message, p.prefix) {
					if !strings.Contains(read(t, "internal", p.file), p.printf) {
						t.Errorf("internal/%s lacks %s", p.file, p.printf)
					}
					message = strings.TrimPrefix(message, p.prefix)
					break
				}
			}
			if cobra[message] {
				return
			}
			checkMessagePiecesPrinted(t, src, message, placeholder)
		})
	}
}

// checkMessagePiecesPrinted reports each fixed piece of message (the text between placeholders)
// that src does not contain.
func checkMessagePiecesPrinted(t *testing.T, src, message string, placeholder *regexp.Regexp) {
	t.Helper()
	for _, piece := range placeholder.Split(message, -1) {
		if strings.Trim(piece, " ()") == "" {
			continue
		}
		if !strings.Contains(src, piece) {
			t.Errorf("lighthouse prints no %q", piece)
		}
	}
}

// A production change that fails this test: removing or rewording the upgrade notes
// (`note: host.toml is missing`, `fits this repository (found `) in internal/initcmd while the
// guide still lists them as expected on a healthy install.
func TestAgentGuideUpgradeNotesAreNamed(t *testing.T) {
	var src strings.Builder
	files, err := filepath.Glob(filepath.Join(repoRoot(t), "internal", "initcmd", "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		src.Write(b)
	}
	text := agentSection(t, "When something fails")
	for _, note := range []string{"note: host.toml is missing", "fits this repository (found "} {
		if !strings.Contains(src.String(), note) {
			t.Errorf("init no longer prints %q", note)
		}
		if !strings.Contains(text, note) {
			t.Errorf("When something fails lacks %q", note)
		}
	}
}

// A production change that fails this test: changing what an up-to-date `init --upgrade`
// prints to stdout, so the guide's "Stdout must be exactly `No changes.`" check breaks.
func TestAgentGuideNoChangesIsWhatInitPrints(t *testing.T) {
	if !strings.Contains(agentSection(t, "Check"), "No changes.") {
		t.Error("Check does not name `No changes.`")
	}
	if !strings.Contains(read(t, "internal", "initcmd", "initcmd.go"), `Fprintln(o.Out, "No changes.")`) {
		t.Error("init no longer prints `No changes.` on stdout")
	}
}

// A production change that fails this test: rewording the CLAUDE.md import warning of `init`,
// or a guide that no longer asks for the `@AGENTS.md` line before it goes on to Check.
func TestAgentGuideClaudeMDImportIsAsked(t *testing.T) {
	const warning = "warning: CLAUDE.md does not import AGENTS.md"
	if !strings.Contains(read(t, "internal", "initcmd", "initcmd.go"), warning) {
		t.Fatalf("init no longer prints %q", warning)
	}
	run := agentSection(t, "Run lighthouse init")
	i := strings.Index(run, warning)
	if i < 0 {
		t.Fatalf("Run lighthouse init lacks %q", warning)
	}
	step := run[i:]
	if !strings.Contains(step, "`@AGENTS.md`") || !strings.Contains(step, "recommended") {
		t.Error("the step after the warning does not ask for `@AGENTS.md` with a recommendation")
	}
	if strings.Index(step, "`@AGENTS.md`") > strings.Index(step, "[Check](#check)") {
		t.Error("the guide goes on to Check before it asks for `@AGENTS.md`")
	}
	if !strings.Contains(agentSection(t, "Ground rules"), "`@AGENTS.md`") {
		t.Error("Ground rules does not name the `@AGENTS.md` exception")
	}
}

// A production change that fails this test: adding a goos/goarch matrix entry, or renaming the
// `lighthouse_${GOOS}_${GOARCH}` asset name, in .github/workflows/build.yml without the download
// blocks of the agent guide following (removing an entry stays green). The Windows block is not required (removing it stays green); WSL stays named as the alternative.
func TestAgentGuideBinaryBlocks(t *testing.T) {
	const download = "https://github.com/CorneeldH/lighthouse/releases/latest/download/"
	build := read(t, ".github", "workflows", "build.yml")
	if !strings.Contains(build, `NAME="lighthouse_${GOOS}_${GOARCH}"`) {
		t.Fatal("build.yml no longer names its assets lighthouse_${GOOS}_${GOARCH}")
	}
	pairs := regexp.MustCompile(`- goos: (\w+)\n\s+goarch: (\w+)`).FindAllStringSubmatch(build, -1)
	if len(pairs) < 4 {
		t.Fatalf("build.yml matrix has %d goos/goarch pairs, want at least 4", len(pairs))
	}
	assets := []string{"SHA256SUMS"}
	for _, p := range pairs {
		if p[1] != "windows" {
			assets = append(assets, "lighthouse_"+p[1]+"_"+p[2])
		}
	}
	text := agentSection(t, "Install the binary")
	for _, asset := range assets {
		if !strings.Contains(text, download+asset) {
			t.Errorf("Install the binary lacks %s%s", download, asset)
		}
	}
	for _, needle := range []string{"sha256sum --check", "shasum -a 256 -c", "WSL"} {
		if !strings.Contains(text, needle) {
			t.Errorf("Install the binary lacks %q", needle)
		}
	}
}

// A production change that fails this test: deleting the `## Your setup` section of the agent
// guide, or dropping from it one of the setups (Linux server, Windows over SSH, VS Code Remote
// or WSL), the Tailscale-less host.toml advice, a package manager per OS, or one of the three
// links (getting-started anchors, host-assumptions.md) that carry the details.
func TestAgentGuideHasYourSetup(t *testing.T) {
	text := agentSection(t, "Your setup")
	for _, needle := range []string{
		"Linux server", "Windows", "SSH", "VS Code Remote", "WSL", "Tailscale", "host.toml",
		"host-assumptions.md", "apt", "brew", "winget",
		"getting-started.md#install-the-core-tools",
		"getting-started.md#a-hosttoml-without-tailscale",
	} {
		if !strings.Contains(text, needle) {
			t.Errorf("Your setup lacks %q", needle)
		}
	}
}

// A production change that fails this test: putting back the sentence that calls the Windows
// route "not proven yet" in docs/install.md.
func TestInstallNoLongerCallsWindowsUnproven(t *testing.T) {
	if strings.Contains(read(t, "docs", "install.md"), "not proven yet") {
		t.Error("docs/install.md still says the Windows route is not proven yet")
	}
}

// A production change that fails this test: removing the label route from the agent guide, that
// is `--labels` or `--create-labels` from the Choices table, or the single-`y` approval command
// from the Run lighthouse init section (TestAgentGuideInitFlagsExist checks that the flags exist).
func TestAgentGuideLabelsRoute(t *testing.T) {
	choices := agentSection(t, "Choices")
	for _, needle := range []string{"--labels", "--create-labels"} {
		if !strings.Contains(choices, needle) {
			t.Errorf("Choices lacks %q", needle)
		}
	}
	if run := agentSection(t, "Run lighthouse init"); !strings.Contains(run, "printf 'y\\n'") {
		t.Errorf("Run lighthouse init lacks the single-y approval command")
	}
}

// A production change that fails this test: removing the agent guide link from the install
// page or the home page, the paste line from the install page's agent block, or the
// `.agent-prompt` selector from the addCopyButtons call in download.js.
func TestAgentGuideIsLinkedFromInstallPage(t *testing.T) {
	const paste = "Read https://corneeldh.github.io/lighthouse/agents/install.md and install lighthouse in this repo."
	install := read(t, "docs", "site", "install.html")
	for name, page := range map[string]string{"install.html": install, "index.html": read(t, "docs", "site", "index.html")} {
		if !strings.Contains(page, `href="agents/install.md"`) {
			t.Errorf("%s does not link agents/install.md", name)
		}
	}
	start := strings.Index(install, `id="agent"`)
	if start < 0 {
		t.Fatal(`install.html has no element with id="agent"`)
	}
	end := strings.Index(install[start:], "</section>")
	if end < 0 {
		t.Fatal(`the id="agent" block of install.html is not closed`)
	}
	block := install[start : start+end]
	if !strings.Contains(block, paste) {
		t.Errorf("the id=\"agent\" block of install.html lacks the paste line %q", paste)
	}
	if !strings.Contains(block, `href="agents/install.md"`) {
		t.Error("the id=\"agent\" block of install.html does not link the agent guide")
	}
	if !regexp.MustCompile(`addCopyButtons\(\[[^\]]*\.agent-prompt`).MatchString(read(t, "docs", "site", "download.js")) {
		t.Error("download.js does not add a copy button to .agent-prompt")
	}
}

func TestGettingStartedNamesUninstall(t *testing.T) {
	doc := gettingStarted(t)
	body := section(t, doc, "Remove lighthouse")
	for _, want := range []string{"lighthouse uninstall", "--yes", "--force"} {
		if !strings.Contains(body, want) {
			t.Errorf("section 'Remove lighthouse' does not name %s", want)
		}
	}
}

// A production change that fails this test: removing the `## Your setup` section of
// getting-started.md, dropping one of its three subsections, or dropping the SSH, VS Code
// Remote, WSL or Git Bash route, the link to host-assumptions.md, the no-`host.toml` sentence
// or the gate_slots example.
func TestGettingStartedHasYourSetup(t *testing.T) {
	body := section(t, gettingStarted(t), "Your setup")
	for _, want := range []string{
		"### Linux server", "### Windows", "### Without Tailscale, kenn-forge or dispatcher",
		"SSH", "VS Code Remote", "WSL", "Git Bash", "host-assumptions.md", "gate_slots",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("section 'Your setup' does not name %s", want)
		}
	}
	if !strings.Contains(strings.ToLower(body), "works without a `host.toml`") {
		t.Error("section 'Your setup' does not say the chain works without a `host.toml`")
	}
}

// A production change that fails this test: renaming or removing a heading that other pages
// link to by anchor (getting-started.md#requirements, #install, #windows, ...), or changing
// the literal text of `A host.toml without Tailscale`, which the init warning quotes.
func TestGettingStartedKeepsLinkedAnchors(t *testing.T) {
	doc := gettingStarted(t)
	for _, title := range []string{
		"Requirements", "Install", "Windows", "Run lighthouse init",
		"A host.toml without Tailscale", "Configure lighthouse.toml",
		"Where the worktrees live", "Your first issue",
	} {
		if !regexp.MustCompile(`(?m)^#{2,4} ` + regexp.QuoteMeta(title) + `$`).MatchString(doc) {
			t.Errorf("getting-started.md has no heading %q", title)
		}
	}
}

// A production change that fails this test: removing the per-OS install commands (apt, brew,
// winget) or the `uv python install 3.11` line from the Requirements section.
func TestGettingStartedInstallCommandsPerOS(t *testing.T) {
	body := section(t, gettingStarted(t), "Requirements")
	for _, want := range []string{"apt", "brew", "winget", "uv python install 3.11"} {
		if !strings.Contains(body, want) {
			t.Errorf("section 'Requirements' does not contain %q", want)
		}
	}
}

// installTableRows returns the rows of the table in text as cells per tool, keyed by the tool
// name without its backticks. The header and separator rows are skipped.
func installTableRows(text string) map[string][]string {
	rows := map[string][]string{}
	n := 0
	for _, line := range strings.Split(text, "\n") {
		if !strings.HasPrefix(line, "|") {
			n = 0
			continue
		}
		n++
		if n <= 2 {
			continue
		}
		cells := strings.Split(strings.Trim(strings.TrimSpace(line), "|"), "|")
		for i := range cells {
			cells[i] = strings.TrimSpace(cells[i])
		}
		rows[strings.Trim(cells[0], "`")] = cells[1:]
	}
	return rows
}

// A production change that fails this test: adding a tool to a pack/*/requires.toml without a
// row in the "Install the core tools" table of getting-started.md, or leaving an OS cell of
// such a row empty.
func TestEveryRequiredToolHasInstallPerOS(t *testing.T) {
	doc := gettingStarted(t)
	body := regexp.MustCompile(`(?ms)^### Install the core tools\n(.*?)(?:^##+ |\z)`).FindStringSubmatch(doc)
	if body == nil {
		t.Fatal("getting-started.md lacks the heading '### Install the core tools'")
	}
	rows := installTableRows(body[1])
	if len(rows) == 0 {
		t.Fatal("no table rows found under 'Install the core tools'")
	}
	for _, tool := range sortedKeys(requiredTools(t)) {
		cells, ok := rows[tool]
		if !ok {
			t.Errorf("tool %s: no row in the install table", tool)
			continue
		}
		for i, osName := range []string{"Linux", "macOS", "Windows"} {
			if i >= len(cells) || cells[i] == "" {
				t.Errorf("tool %s: no %s install command", tool, osName)
			}
		}
	}
}

// TestInstallHasUnblockLaneSection guards the heading that the "not installed" message of
// internal/initcmd/workflows.go names as the place to read about the ci.bot_* keys.
func TestInstallHasUnblockLaneSection(t *testing.T) {
	section(t, read(t, "docs", "install.md"), "Opt-in: the unblock lane")
}

// TestInstallNamesAgentsviewSources guards the agentsview section of docs/install.md: it names the
// sources agentsview has to read for Codex and OpenCode (#1085).
func TestInstallNamesAgentsviewSources(t *testing.T) {
	body := read(t, "docs", "install.md")
	for _, want := range []string{"~/.codex", "~/.codex-specreview", "$CODEX_SPECREVIEW_HOME", "OpenCode"} {
		if !strings.Contains(body, want) {
			t.Errorf("docs/install.md does not name the agentsview source %q", want)
		}
	}
}

// TestInstallExplainsCheckHooksTimedOut guards the `timed out after` row of the check-hooks table
// of docs/install.md: it names the Claude Code version that blocks a gate that is too late.
func TestInstallExplainsCheckHooksTimedOut(t *testing.T) {
	body := section(t, read(t, "docs", "install.md"), "Check the hooks")
	for _, want := range []string{"`timed out after", "2.1.295"} {
		if !strings.Contains(body, want) {
			t.Errorf("the check-hooks section of docs/install.md lacks %q", want)
		}
	}
}
