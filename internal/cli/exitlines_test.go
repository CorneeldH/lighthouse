package cli

import (
	"fmt"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

// exitPin pins one command's Exit: line to a measured behavior: running args must end with exit
// code `code`, and the Exit: line of the command must name `code` with the meaning `word`
// (for example "2 wrong usage").
type exitPin struct {
	args []string
	code int
	word string
}

// exitPins is keyed by invPath ("forge issue view"). Pins must never touch the network, GitHub
// or the worktree. Failing input per command class, chosen so
// the run fails deterministically before any side effect:
//   - Flag-parsing command: args = [<path...>, "--no-such-flag"] gives the code of its family: 2 where
//     usageExit applies (see usageerrors.go), and the own code where a SetFlagErrorFunc says so:
//     forgeUsage (all forge rows, code 2), complexityUnchecked, imports.go, lint.go,
//     checkpoint_scan.go, evidence.go, ask.go, redcause.go and triage.go. The pin records the
//     measured code, not the class rule.
//   - gate go / gate node: ["gate","go"] and ["gate","node"] without "--" give 3
//     (internal/gate/gate.go); never with "--" and a child command, that starts a real process.
//   - DisableFlagParsing command: read the RunE and take the first validation that fails before
//     a side effect (for example a missing argument); record the measured code.
//   - Parent without subcommand: args = [<path...>]; measure.
var exitPins = map[string]exitPin{
	// forge: every row is 2, the forgeUsage exit (measured). A parent without subcommand and an
	// unknown flag (SetFlagErrorFunc of the forge command) both end in forgeUsage; forge api
	// parses its own flags by hand and rejects the unknown one the same way.
	"forge":                  {[]string{"forge"}, 2, "wrong usage"},
	"forge advisory":         {[]string{"forge", "advisory"}, 2, "wrong usage"},
	"forge advisory create":  {[]string{"forge", "advisory", "create", "--no-such-flag"}, 2, "wrong usage"},
	"forge api":              {[]string{"forge", "api", "--no-such-flag"}, 2, "wrong usage"},
	"forge issue":            {[]string{"forge", "issue"}, 2, "wrong usage"},
	"forge issue block":      {[]string{"forge", "issue", "block", "--no-such-flag"}, 2, "wrong usage"},
	"forge issue blockers":   {[]string{"forge", "issue", "blockers", "--no-such-flag"}, 2, "wrong usage"},
	"forge issue blocking":   {[]string{"forge", "issue", "blocking", "--no-such-flag"}, 2, "wrong usage"},
	"forge issue changes":    {[]string{"forge", "issue", "changes", "--no-such-flag"}, 2, "wrong usage"},
	"forge issue close":      {[]string{"forge", "issue", "close", "--no-such-flag"}, 2, "wrong usage"},
	"forge issue comment":    {[]string{"forge", "issue", "comment", "--no-such-flag"}, 2, "wrong usage"},
	"forge issue create":     {[]string{"forge", "issue", "create", "--no-such-flag"}, 2, "wrong usage"},
	"forge issue edit":       {[]string{"forge", "issue", "edit", "--no-such-flag"}, 2, "wrong usage"},
	"forge issue list":       {[]string{"forge", "issue", "list", "--no-such-flag"}, 2, "wrong usage"},
	"forge issue reopen":     {[]string{"forge", "issue", "reopen", "--no-such-flag"}, 2, "wrong usage"},
	"forge issue search":     {[]string{"forge", "issue", "search", "--no-such-flag"}, 2, "wrong usage"},
	"forge issue status":     {[]string{"forge", "issue", "status", "--no-such-flag"}, 2, "wrong usage"},
	"forge issue view":       {[]string{"forge", "issue", "view", "--no-such-flag"}, 2, "wrong usage"},
	"forge label":            {[]string{"forge", "label"}, 2, "wrong usage"},
	"forge label create":     {[]string{"forge", "label", "create", "--no-such-flag"}, 2, "wrong usage"},
	"forge label list":       {[]string{"forge", "label", "list", "--no-such-flag"}, 2, "wrong usage"},
	"forge milestone":        {[]string{"forge", "milestone"}, 2, "wrong usage"},
	"forge milestone create": {[]string{"forge", "milestone", "create", "--no-such-flag"}, 2, "wrong usage"},
	"forge milestone edit":   {[]string{"forge", "milestone", "edit", "--no-such-flag"}, 2, "wrong usage"},
	"forge milestone list":   {[]string{"forge", "milestone", "list", "--no-such-flag"}, 2, "wrong usage"},
	"forge milestone view":   {[]string{"forge", "milestone", "view", "--no-such-flag"}, 2, "wrong usage"},
	"forge pr":               {[]string{"forge", "pr"}, 2, "wrong usage"},
	"forge pr checks":        {[]string{"forge", "pr", "checks", "--no-such-flag"}, 2, "wrong usage"},
	"forge pr comment":       {[]string{"forge", "pr", "comment", "--no-such-flag"}, 2, "wrong usage"},
	"forge pr create":        {[]string{"forge", "pr", "create", "--no-such-flag"}, 2, "wrong usage"},
	"forge pr list":          {[]string{"forge", "pr", "list", "--no-such-flag"}, 2, "wrong usage"},
	"forge pr view":          {[]string{"forge", "pr", "view", "--no-such-flag"}, 2, "wrong usage"},
	"forge visibility":       {[]string{"forge", "visibility", "--no-such-flag"}, 2, "wrong usage"},

	// checks and gates. COULD NOT CHECK is 3 in complexity, evidence, gate, imports and lint, 2 in
	// checkpoint-scan; headings and memory scan fail with 2, pins lane with 1.
	"checkpoint-scan entire-remote":    {[]string{"checkpoint-scan", "entire-remote"}, 2, "COULD NOT CHECK"},
	"checkpoint-scan push":             {[]string{"checkpoint-scan", "push", "--no-such-flag"}, 2, "COULD NOT CHECK"},
	"checkpoint-scan remote-exclusion": {[]string{"checkpoint-scan", "remote-exclusion"}, 2, "COULD NOT CHECK"},
	"checkpoint-scan run-bounded":      {[]string{"checkpoint-scan", "run-bounded"}, 2, "COULD NOT CHECK"},
	"checkpoint-scan scan":             {[]string{"checkpoint-scan", "scan", "--no-such-flag"}, 2, "COULD NOT CHECK"},
	"complexity":                       {[]string{"complexity"}, 3, "COULD NOT CHECK"},
	"complexity check":                 {[]string{"complexity", "check", "--no-such-flag"}, 3, "COULD NOT CHECK"},
	"complexity roots":                 {[]string{"complexity", "roots"}, 3, "COULD NOT CHECK"},
	"complexity show":                  {[]string{"complexity", "show", "--no-such-flag"}, 3, "COULD NOT CHECK"},
	"complexity tighten":               {[]string{"complexity", "tighten", "--no-such-flag"}, 3, "COULD NOT CHECK"},
	"evidence":                         {[]string{"evidence"}, 2, "wrong usage"},
	"evidence check":                   {[]string{"evidence", "check"}, 2, "wrong usage"},
	"evidence publish":                 {[]string{"evidence", "publish"}, 2, "wrong usage"},
	"evidence run":                     {[]string{"evidence", "run"}, 2, "wrong usage"},
	"gate":                             {[]string{"gate"}, 3, "COULD NOT CHECK"},
	"gate go":                          {[]string{"gate", "go"}, 3, "COULD NOT CHECK"},
	"gate node":                        {[]string{"gate", "node"}, 3, "COULD NOT CHECK"},
	"headings":                         {[]string{"headings"}, 2, "wrong usage"},
	"imports":                          {[]string{"imports"}, 3, "COULD NOT CHECK"},
	"imports check":                    {[]string{"imports", "check", "--no-such-flag"}, 3, "COULD NOT CHECK"},
	"lint":                             {[]string{"lint"}, 3, "COULD NOT CHECK"},
	"lint check":                       {[]string{"lint", "check", "--no-such-flag"}, 3, "COULD NOT CHECK"},
	"memory scan":                      {[]string{"memory", "scan", "--format", "xml"}, 2, "error"},
	"pins lane":                        {[]string{"pins", "lane", "extra"}, 2, "wrong usage"},

	// dispatch and sessions. Every pin fails before a side effect: serve on a non-positive
	// overview interval, push-workflows on its missing flags, board-start and route-mark (raw
	// arguments) on a wrong argument list, tick and the rest on cobra or argument validation.
	"ask":                {[]string{"ask", "--no-such-flag"}, 2, "wrong usage"},
	"board-start":        {[]string{"board-start", "--reopen"}, 1, "--reopen failed"},
	"channel":            {[]string{"channel", "--no-such-flag"}, 2, "wrong usage"},
	"gather":             {[]string{"gather", "--no-such-flag"}, 2, "wrong usage"},
	"handle-return":      {[]string{"handle-return", "abc"}, 1, "wrong usage"},
	"pause":              {[]string{"pause", "bogus"}, 1, "wrong usage"},
	"push-workflows":     {[]string{"push-workflows"}, 1, "wrong usage"},
	"red-cause":          {[]string{"red-cause", "abc"}, 2, "wrong usage"},
	"route-mark":         {[]string{"route-mark"}, 1, "wrong usage"},
	"run":                {[]string{"run", "--no-such-flag"}, 2, "wrong usage"},
	"serve":              {[]string{"serve", "--overview-interval", "0s"}, 1, "wrong usage"},
	"tick":               {[]string{"tick", "--no-such-flag"}, 2, "wrong usage"},
	"triage":             {[]string{"triage", "--no-such-flag"}, 2, "wrong usage"},
	"unblock-dependents": {[]string{"unblock-dependents", "--no-such-flag"}, 2, "wrong usage"},

	// report and meta. Every pin fails before a side effect: unknown flags and extra arguments.
	"codex-usage":             {[]string{"codex-usage"}, 2, "wrong usage"},
	"codex-usage budget":      {[]string{"codex-usage", "budget", "--no-such-flag"}, 2, "wrong usage"},
	"codex-usage read":        {[]string{"codex-usage", "read", "--no-such-flag"}, 2, "wrong usage"},
	"compare-reviewers":       {[]string{"compare-reviewers", "extra"}, 2, "wrong usage"},
	"measure-fix-pr-kpi":      {[]string{"measure-fix-pr-kpi", "a", "b"}, 2, "unknown metric"},
	"measure-start-issue-kpi": {[]string{"measure-start-issue-kpi", "--no-such-flag"}, 2, "wrong flag"},
	"protocol robot":          {[]string{"protocol", "robot", "extra"}, 2, "wrong usage"},
	"releases":                {[]string{"releases", "extra"}, 2, "wrong usage"},
	"review-index":            {[]string{"review-index", "extra"}, 2, "wrong usage"},
	"self-update":             {[]string{"self-update", "--no-such-flag"}, 2, "wrong usage"},
	"usage alarm":             {[]string{"usage", "alarm", "extra"}, 2, "wrong usage"},
	"version":                 {[]string{"version", "extra"}, 2, "wrong usage"},
	"version compare":         {[]string{"version", "compare", "a"}, 2, "wrong usage"},
}

// issue992Commands are the commands that carried "→ #992" in the exit column of
// the CLI inventory before this issue; each one must keep a pin.
var issue992Commands = []string{
	"ask",
	"board-start",
	"channel",
	"checkpoint-scan entire-remote",
	"checkpoint-scan push",
	"checkpoint-scan remote-exclusion",
	"checkpoint-scan run-bounded",
	"checkpoint-scan scan",
	"codex-usage",
	"codex-usage budget",
	"codex-usage read",
	"compare-reviewers",
	"complexity",
	"complexity check",
	"complexity roots",
	"complexity show",
	"complexity tighten",
	"evidence",
	"evidence check",
	"evidence publish",
	"evidence run",
	"forge",
	"forge advisory",
	"forge advisory create",
	"forge api",
	"forge issue",
	"forge issue block",
	"forge issue blockers",
	"forge issue blocking",
	"forge issue changes",
	"forge issue close",
	"forge issue comment",
	"forge issue create",
	"forge issue edit",
	"forge issue list",
	"forge issue reopen",
	"forge issue search",
	"forge issue status",
	"forge issue view",
	"forge label",
	"forge label create",
	"forge label list",
	"forge milestone",
	"forge milestone create",
	"forge milestone edit",
	"forge milestone list",
	"forge milestone view",
	"forge pr",
	"forge pr checks",
	"forge pr comment",
	"forge pr create",
	"forge pr list",
	"forge pr view",
	"forge visibility",
	"gate",
	"gate go",
	"gate node",
	"gather",
	"handle-return",
	"headings",
	"imports",
	"imports check",
	"lint",
	"lint check",
	"measure-fix-pr-kpi",
	"measure-start-issue-kpi",
	"memory scan",
	"pause",
	"pins lane",
	"protocol robot",
	"push-workflows",
	"red-cause",
	"releases",
	"review-index",
	"route-mark",
	"run",
	"self-update",
	"serve",
	"tick",
	"triage",
	"unblock-dependents",
	"usage alarm",
	"version",
	"version compare",
}

// runPin runs the pinned args through execute on a fresh root and returns the exit code.
func runPin(t *testing.T, p exitPin) int {
	t.Helper()
	var out, errOut strings.Builder
	root := NewRoot(strings.NewReader(""), &out, &errOut)
	root.SetArgs(p.args)
	return execute(root, &errOut)
}

// exitLineHas reports whether an Exit: line of the command contains want.
func exitLineHas(c *cobra.Command, want string) bool {
	for _, line := range strings.Split(c.Long, "\n") {
		if strings.HasPrefix(line, "Exit:") && strings.Contains(line, want) {
			return true
		}
	}
	return false
}

// checkExitPin checks one pin against its command.
func checkExitPin(t *testing.T, c *cobra.Command, path string, p exitPin) {
	t.Helper()
	if !hasExitLine(c) {
		t.Fatalf("%s has no Exit: line", path)
	}
	got := runPin(t, p)
	if got == 0 || got != p.code {
		t.Fatalf("%s %v exited %d, pinned %d", path, p.args, got, p.code)
	}
	if want := fmt.Sprintf("%d %s", p.code, p.word); !exitLineHas(c, want) {
		t.Fatalf("%s: no Exit: line contains %q", path, want)
	}
}

func TestExitLinesPinned(t *testing.T) {
	root := NewRoot(strings.NewReader(""), &strings.Builder{}, &strings.Builder{})
	byPath := map[string]*cobra.Command{}
	for _, c := range inventoryCommands(root) {
		byPath[invPath(root, c)] = c
	}
	for path, p := range exitPins {
		t.Run(path, func(t *testing.T) {
			c, ok := byPath[path]
			if !ok {
				t.Fatalf("no command %q", path)
			}
			checkExitPin(t, c, path, p)
		})
	}
}

func TestExitPinsCoverEveryExitRow(t *testing.T) {
	for _, path := range issue992Commands {
		if _, ok := exitPins[path]; !ok {
			t.Errorf("no exit pin for %q", path)
		}
	}
	if len(exitPins) != len(issue992Commands) {
		t.Errorf("%d pins for %d commands", len(exitPins), len(issue992Commands))
	}
}
