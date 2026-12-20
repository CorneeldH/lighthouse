package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

// Inventory machinery: one row per runnable command, the checks on the agent checklist and the
// renderer of cli-inventory.md in the docs directory. Everything is in a test file on purpose: nothing of it is
// production code. TestCLIInventory runs it on the real tree.

const (
	cellMissing = "MISSING"
	cellGroup   = "group"
)

// invRow is one line of the inventory table.
type invRow struct {
	Path                       string
	Hidden                     bool
	JSON, Example, Exit, Stdin string
}

// knownDeviations are the deviations from the exit code convention, as generated English text.
var knownDeviations = []string{
	"`COULD NOT CHECK` exits 3 everywhere, except that `checkpoint-scan` keeps exit 2 for a usage error (printed with a `COULD NOT CHECK` line, because its hook reads 1 as findings) and for limit outcomes, which print no such line: BLOCKED (volume or remote rule), an abort at the memory ceiling and a chunk whose `git push` failed → #993.",
	"`pr-body-gate` exits 64 for a usage error, the scan gates exit 0 or 10 and `triage` exits 2 for a panic: each follows the contract of its caller, so it stays.",
	"Cobra usage errors (an unknown flag, a wrong number of arguments) exit 2 in every command except `hook` (the harness reads 2 as a block) and `route-mark` (own flag parser, where 2 already means a config or token error); `board-start` and `pr-body-gate` have their own parser.",
}

// notTestable lists the checklist points the check cannot judge, each with its reason.
var notTestable = []string{
	"Errors on stderr that name the next step: each message needs a judgement, so no machine check applies.",
	"Stable fields: deferred to the command family issues that pin golden JSON.",
}

// rejectedPoints lists the points that were rejected, each with its reason.
var rejectedPoints = []string{
	"An open pipe without data: a harness that keeps stdin open and writes nothing blocks the command. That cannot be told apart from a slow writer without a timeout.",
}

// inventoryCommands walks the tree below root, depth first. The cobra commands help and
// completion are left out with their subtrees.
func inventoryCommands(root *cobra.Command) []*cobra.Command {
	var out []*cobra.Command
	var walk func(c *cobra.Command)
	walk = func(c *cobra.Command) {
		out = append(out, c)
		for _, sub := range c.Commands() {
			walk(sub)
		}
	}
	for _, top := range root.Commands() {
		if top.Name() == "help" || top.Name() == "completion" {
			continue
		}
		walk(top)
	}
	return out
}

func invPath(root, c *cobra.Command) string {
	return strings.TrimPrefix(c.CommandPath(), root.CommandPath()+" ")
}

func isGroup(c *cobra.Command) bool { return c.Run == nil && c.RunE == nil }

// jsonPoint says how a command meets the structured output point: "flag", "format", "default"
// or "" when it does not. The annotation agent.output only counts when no flag does.
func jsonPoint(c *cobra.Command) string {
	if c.Flags().Lookup("json") != nil {
		return "flag"
	}
	if f := c.Flags().Lookup("format"); f != nil &&
		(strings.Contains(strings.ToLower(f.Usage), "json") || strings.Contains(strings.ToLower(f.DefValue), "json")) {
		return "format"
	}
	if c.Annotations[annOutput] == "json" {
		return "default"
	}
	return ""
}

// reasonCell is the cell of a point the command does not meet: its annotation, or MISSING.
func reasonCell(c *cobra.Command, key string) string {
	if v, ok := c.Annotations[key]; ok {
		return v
	}
	return cellMissing
}

// pointCell is the cell of a point: the value it holds, else the annotation reason, else MISSING.
func pointCell(c *cobra.Command, holds, key string) string {
	if holds != "" {
		return holds
	}
	return reasonCell(c, key)
}

func hasExitLine(c *cobra.Command) bool {
	for _, line := range strings.Split(c.Long, "\n") {
		if strings.HasPrefix(line, "Exit:") {
			return true
		}
	}
	return false
}

func commandRow(root, c *cobra.Command) invRow {
	row := invRow{Path: invPath(root, c), Hidden: c.Hidden}
	if isGroup(c) {
		row.JSON, row.Example, row.Exit, row.Stdin = cellGroup, cellGroup, cellGroup, cellGroup
		return row
	}
	holdsExample, holdsExit := "", ""
	if c.Example != "" {
		holdsExample = "yes"
	}
	if hasExitLine(c) {
		holdsExit = "yes"
	}
	row.JSON = pointCell(c, jsonPoint(c), annJSON)
	row.Example = pointCell(c, holdsExample, annExample)
	row.Exit = pointCell(c, holdsExit, annExit)
	row.Stdin = "none"
	if v, ok := c.Annotations[annStdin]; ok {
		row.Stdin = v
	}
	return row
}

func inventoryRows(root *cobra.Command) []invRow {
	var rows []invRow
	for _, c := range inventoryCommands(root) {
		rows = append(rows, commandRow(root, c))
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Path < rows[j].Path })
	return rows
}

var invIssueRef = regexp.MustCompile(`^→ #\d+$`)

// reasonProblem reports why value is no reason: empty, without a space or a #, or an
// arrow that is not followed by an issue number. It returns "" for a valid reason.
func reasonProblem(value string) string {
	v := strings.TrimSpace(value)
	switch {
	case v == "":
		return "is empty"
	case strings.HasPrefix(v, "→") && !invIssueRef.MatchString(v):
		return fmt.Sprintf("%q is not of the form \"→ #N\"", value)
	case !strings.ContainsAny(v, " #"):
		return fmt.Sprintf("%q is not a reason (an English sentence or \"→ #N\")", value)
	}
	return ""
}

// annotationKeys are the agent.* keys a runnable command may carry.
var annotationKeys = map[string]bool{annJSON: true, annOutput: true, annExample: true, annExit: true, annStdin: true}

// problemFn records one problem on a command for a key.
type problemFn func(key, msg string)

// checkPoint holds one testable point: it takes no annotation when it holds, and a valid
// reason when it does not.
func checkPoint(c *cobra.Command, add problemFn, key string, holds bool) {
	v, ok := c.Annotations[key]
	switch {
	case holds && ok:
		add(key, "sits next to a point that already holds")
	case !holds && !ok:
		add(key, "is missing: add the point or a reason")
	case !holds:
		if why := reasonProblem(v); why != "" {
			add(key, why)
		}
	}
}

func checkOutput(c *cobra.Command, add problemFn) {
	v, ok := c.Annotations[annOutput]
	switch {
	case !ok:
	case v != "json":
		add(annOutput, fmt.Sprintf("is %q, only \"json\" is allowed", v))
	case c.Flags().Lookup("json") != nil || jsonPoint(c) == "format":
		add(annOutput, "sits next to a point that already holds")
	}
}

func checkStdin(c *cobra.Command, add problemFn) {
	v, ok := c.Annotations[annStdin]
	if !ok {
		return
	}
	switch v {
	case "payload", "prompt", "passthrough":
	default:
		add(annStdin, fmt.Sprintf("is %q, want payload, prompt or passthrough", v))
	}
}

// agentKeys returns the agent.* annotation keys of c in sorted order.
func agentKeys(c *cobra.Command) []string {
	var keys []string
	for key := range c.Annotations {
		if strings.HasPrefix(key, "agent.") {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	return keys
}

func checkCommand(c *cobra.Command, add problemFn) {
	for _, key := range agentKeys(c) {
		switch {
		case isGroup(c):
			add(key, "is not allowed on a group command")
		case !annotationKeys[key]:
			add(key, "is not a known annotation key")
		}
	}
	if isGroup(c) {
		return
	}
	checkPoint(c, add, annJSON, jsonPoint(c) != "")
	checkPoint(c, add, annExample, c.Example != "")
	checkPoint(c, add, annExit, hasExitLine(c))
	checkOutput(c, add)
	checkStdin(c, add)
}

func inventoryProblems(root *cobra.Command) []string {
	var problems []string
	for _, c := range inventoryCommands(root) {
		path := invPath(root, c)
		checkCommand(c, func(key, msg string) {
			problems = append(problems, fmt.Sprintf("%s: %s %s", path, key, msg))
		})
	}
	return problems
}

func escapeCell(s string) string { return strings.ReplaceAll(s, "|", "\\|") }

func renderInventory(rows []invRow) string {
	var b strings.Builder
	list := func(items []string) {
		for _, it := range items {
			b.WriteString("- " + it + "\n")
		}
		b.WriteString("\n")
	}
	b.WriteString("# CLI inventory\n\n")
	b.WriteString("Generated from the cobra tree by `TestCLIInventory`; do not edit by hand. " +
		"Each command is held against the agent checklist. " +
		"The conventions are in [the product architecture](architecture/product.md).\n\n")
	b.WriteString("## Known deviations\n\n")
	list(knownDeviations)
	b.WriteString("## Points that cannot be tested\n\n")
	list(notTestable)
	b.WriteString("## Rejected points\n\n")
	list(rejectedPoints)
	b.WriteString("## Commands\n\n")
	b.WriteString("| command | hidden | json | example | exit | stdin |\n")
	b.WriteString("|---|---|---|---|---|---|\n")
	for _, r := range rows {
		hidden := "no"
		if r.Hidden {
			hidden = "yes"
		}
		fmt.Fprintf(&b, "| `%s` | %s | %s | %s | %s | %s |\n", escapeCell(r.Path), hidden,
			escapeCell(r.JSON), escapeCell(r.Example), escapeCell(r.Exit), escapeCell(r.Stdin))
	}
	return b.String()
}

// synthRoot builds a small tree that touches every cell value.
func synthRoot() *cobra.Command {
	root := &cobra.Command{Use: "lighthouse"}
	run := func(*cobra.Command, []string) error { return nil }

	withFlag := &cobra.Command{Use: "withflag", RunE: run, Example: "lighthouse withflag"}
	withFlag.Flags().Bool("json", false, "print JSON")

	withFormat := &cobra.Command{Use: "withformat", RunE: run}
	withFormat.Flags().String("format", "text", "output format: text or json")

	always := &cobra.Command{Use: "always", RunE: run, Annotations: map[string]string{annOutput: "json"}}

	exits := &cobra.Command{Use: "exits", RunE: run, Long: "Does things.\nExit: 0 ok"}

	reasons := &cobra.Command{Use: "reasons", RunE: run, Annotations: map[string]string{
		annJSON: "writes files only", annExample: "→ #12", annExit: "hook contract: exit 2 blocks"}}

	group := &cobra.Command{Use: "grp"}
	child := &cobra.Command{Use: "child", RunE: run, Hidden: true,
		Annotations: map[string]string{annStdin: "payload"}}
	group.AddCommand(child)

	root.AddCommand(withFlag, withFormat, always, exits, reasons, group)
	root.InitDefaultHelpCmd()
	root.InitDefaultCompletionCmd()
	return root
}

func hasTopCommand(root *cobra.Command, name string) bool {
	for _, c := range root.Commands() {
		if c.Name() == name {
			return true
		}
	}
	return false
}

func isOutsideInventory(path string) bool {
	for _, p := range []string{"help", "completion", "lighthouse"} {
		if strings.HasPrefix(path, p) {
			return true
		}
	}
	return false
}

func TestInventoryRowsCells(t *testing.T) {
	root := synthRoot()
	for _, name := range []string{"help", "completion"} {
		if !hasTopCommand(root, name) {
			t.Fatalf("synthetic tree lacks %s", name)
		}
	}

	rows := inventoryRows(root)
	got := map[string]invRow{}
	var paths []string
	for _, r := range rows {
		got[r.Path] = r
		paths = append(paths, r.Path)
	}
	if !sort.StringsAreSorted(paths) {
		t.Errorf("rows are not sorted: %v", paths)
	}
	for _, p := range paths {
		if isOutsideInventory(p) {
			t.Errorf("row %q must not be in the inventory", p)
		}
	}

	want := map[string]invRow{
		"withflag":   {Path: "withflag", JSON: "flag", Example: "yes", Exit: cellMissing, Stdin: "none"},
		"withformat": {Path: "withformat", JSON: "format", Example: cellMissing, Exit: cellMissing, Stdin: "none"},
		"always":     {Path: "always", JSON: "default", Example: cellMissing, Exit: cellMissing, Stdin: "none"},
		"exits":      {Path: "exits", JSON: cellMissing, Example: cellMissing, Exit: "yes", Stdin: "none"},
		"reasons": {Path: "reasons", JSON: "writes files only", Example: "→ #12",
			Exit: "hook contract: exit 2 blocks", Stdin: "none"},
		"grp":       {Path: "grp", JSON: cellGroup, Example: cellGroup, Exit: cellGroup, Stdin: cellGroup},
		"grp child": {Path: "grp child", Hidden: true, JSON: cellMissing, Example: cellMissing, Exit: cellMissing, Stdin: "payload"},
	}
	if len(got) != len(want) {
		t.Errorf("got %d rows %v, want %d", len(got), paths, len(want))
	}
	for p, w := range want {
		if got[p] != w {
			t.Errorf("row %q = %+v, want %+v", p, got[p], w)
		}
	}
}

// assertProblems wants no problem when want is nil, otherwise exactly one that holds every substring.
func assertProblems(t *testing.T, got, want []string) {
	t.Helper()
	if want == nil {
		if len(got) != 0 {
			t.Fatalf("want no problems, got %v", got)
		}
		return
	}
	if len(got) != 1 {
		t.Fatalf("want one problem, got %v", got)
	}
	for _, sub := range want {
		if !strings.Contains(got[0], sub) {
			t.Errorf("problem %q lacks %q", got[0], sub)
		}
	}
}

func TestInventoryProblems(t *testing.T) {
	run := func(*cobra.Command, []string) error { return nil }
	// ok is a command with all three testable points met, so only the case adds a problem.
	build := func(mutate func(c *cobra.Command)) *cobra.Command {
		root := &cobra.Command{Use: "lighthouse"}
		c := &cobra.Command{Use: "x", RunE: run, Example: "lighthouse x", Long: "Exit: 0 ok",
			Annotations: map[string]string{}}
		c.Flags().Bool("json", false, "print JSON")
		mutate(c)
		root.AddCommand(c)
		return root
	}
	drop := func(c *cobra.Command) { c.ResetFlags() }

	cases := []struct {
		name   string
		mutate func(c *cobra.Command)
		want   []string // substrings every problem line must jointly contain; nil means none
	}{
		{"complete", func(*cobra.Command) {}, nil},
		{"missing json annotation", func(c *cobra.Command) { drop(c) }, []string{"x: agent.json is missing"}},
		{"n/a reason", func(c *cobra.Command) { drop(c); c.Annotations[annJSON] = "n/a" }, []string{"x: agent.json", "n/a"}},
		{"no reason", func(c *cobra.Command) { drop(c); c.Annotations[annJSON] = "no" }, []string{"x: agent.json", "\"no\""}},
		{"empty reason", func(c *cobra.Command) { drop(c); c.Annotations[annJSON] = "" }, []string{"x: agent.json is empty"}},
		{"valid reason", func(c *cobra.Command) { drop(c); c.Annotations[annJSON] = "writes files only" }, nil},
		{"issue reference", func(c *cobra.Command) { drop(c); c.Annotations[annJSON] = "→ #12" }, nil},
		{"hash reason", func(c *cobra.Command) { drop(c); c.Annotations[annJSON] = "#12" }, nil},
		{"bad arrow", func(c *cobra.Command) { drop(c); c.Annotations[annJSON] = "→ later" }, []string{"x: agent.json"}},
		{"annotation next to flag", func(c *cobra.Command) { c.Annotations[annJSON] = "no output at all" },
			[]string{"x: agent.json sits next to a point that already holds"}},
		{"missing example", func(c *cobra.Command) { c.Example = "" }, []string{"x: agent.example is missing"}},
		{"example reason", func(c *cobra.Command) { c.Example = ""; c.Annotations[annExample] = "→ #7" }, nil},
		{"example next to example", func(c *cobra.Command) { c.Annotations[annExample] = "takes no arguments" },
			[]string{"x: agent.example sits next to"}},
		{"missing exit", func(c *cobra.Command) { c.Long = "no codes here" }, []string{"x: agent.exit is missing"}},
		{"indented exit line does not count", func(c *cobra.Command) { c.Long = "  Exit: 0" }, []string{"x: agent.exit is missing"}},
		{"exit next to exit", func(c *cobra.Command) { c.Annotations[annExit] = "hook contract: exit 2 blocks" },
			[]string{"x: agent.exit sits next to"}},
		{"output not json", func(c *cobra.Command) {
			drop(c)
			c.Annotations[annJSON] = "writes files only"
			c.Annotations[annOutput] = "text"
		},
			[]string{"x: agent.output", "only \"json\""}},
		{"output next to flag", func(c *cobra.Command) { c.Annotations[annOutput] = "json" },
			[]string{"x: agent.output sits next to"}},
		{"output json", func(c *cobra.Command) { drop(c); c.Annotations[annOutput] = "json" }, nil},
		{"unknown agent key", func(c *cobra.Command) { c.Annotations["agent.jsno"] = "typo in the key" },
			[]string{"x: agent.jsno", "not a known annotation key"}},
		{"stdin payload", func(c *cobra.Command) { c.Annotations[annStdin] = "payload" }, nil},
		{"stdin prompt", func(c *cobra.Command) { c.Annotations[annStdin] = "prompt" }, nil},
		{"stdin passthrough", func(c *cobra.Command) { c.Annotations[annStdin] = "passthrough" }, nil},
		{"stdin none", func(c *cobra.Command) { c.Annotations[annStdin] = "none" },
			[]string{"x: agent.stdin", "\"none\""}},
		{"stdin free text", func(c *cobra.Command) { c.Annotations[annStdin] = "reads a payload" },
			[]string{"x: agent.stdin"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) { assertProblems(t, inventoryProblems(build(tc.mutate)), tc.want) })
	}

	t.Run("group with annotation", func(t *testing.T) {
		root := &cobra.Command{Use: "lighthouse"}
		root.AddCommand(&cobra.Command{Use: "grp", Annotations: map[string]string{annJSON: "none at all"}})
		got := inventoryProblems(root)
		if len(got) != 1 || !strings.Contains(got[0], "grp: agent.json") {
			t.Fatalf("got %v", got)
		}
	})
	t.Run("group without annotation and help are fine", func(t *testing.T) {
		root := synthRoot()
		for _, p := range inventoryProblems(root) {
			if strings.HasPrefix(p, "help") || strings.HasPrefix(p, "completion") || strings.HasPrefix(p, "grp:") {
				t.Errorf("unexpected problem %q", p)
			}
		}
	})
}

// assertInOrder wants every mark in out, each after the one before it.
func assertInOrder(t *testing.T, out string, marks []string) {
	t.Helper()
	last := -1
	for _, m := range marks {
		i := strings.Index(out, m)
		if i < 0 {
			t.Fatalf("output lacks %q:\n%s", m, out)
		}
		if i <= last {
			t.Errorf("%q is out of order", m)
		}
		last = i
	}
}

func TestRenderInventorySections(t *testing.T) {
	rows := []invRow{
		{Path: "a", JSON: "flag", Example: "yes", Exit: "yes", Stdin: "none"},
		{Path: "grp", JSON: cellGroup, Example: cellGroup, Exit: cellGroup, Stdin: cellGroup},
		{Path: "grp b", Hidden: true, JSON: "needs | a pipe", Example: "→ #5", Exit: "yes", Stdin: "payload"},
	}
	out := renderInventory(rows)

	marks := []string{
		"# CLI inventory\n",
		"](architecture/product.md",
		"## Known deviations",
		"## Points that cannot be tested",
		"## Rejected points",
		"| command | hidden | json | example | exit | stdin |",
		"| `a` |",
	}
	assertInOrder(t, out, marks)
	for _, d := range knownDeviations {
		if !strings.Contains(out, d) {
			t.Errorf("known deviation missing: %q", d)
		}
	}
	for _, line := range []string{
		"| `a` | no | flag | yes | yes | none |",
		"| `grp` | no | group | group | group | group |",
		"| `grp b` | yes | needs \\| a pipe | → #5 | yes | payload |",
	} {
		if !strings.Contains(out, line+"\n") {
			t.Errorf("row line %q not found:\n%s", line, out)
		}
	}
	if strings.Index(out, "| `a` |") > strings.Index(out, "| `grp` |") {
		t.Error("rows are not in the given order")
	}
}

// inventoryDoc is the generated inventory; refresh it with
// go test ./internal/cli -run TestCLIInventory -update.
var inventoryDoc = filepath.Join("..", "..", "docs", "cli-inventory.md")

func TestCLIInventory(t *testing.T) {
	root := NewRoot(strings.NewReader(""), io.Discard, io.Discard)
	if problems := inventoryProblems(root); len(problems) > 0 {
		t.Fatalf("%d commands miss a checklist point without a reason:\n%s",
			len(problems), strings.Join(problems, "\n"))
	}
	got := renderInventory(inventoryRows(root))
	if *update {
		if err := os.WriteFile(inventoryDoc, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(inventoryDoc)
	if err != nil {
		t.Fatalf("%v; generate it with go test ./internal/cli -run TestCLIInventory -update", err)
	}
	if string(want) != got {
		t.Errorf("%s is stale; regenerate it with go test ./internal/cli -run TestCLIInventory -update", inventoryDoc)
	}
}
