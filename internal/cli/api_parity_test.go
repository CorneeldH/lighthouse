package cli

import (
	"encoding/json"
	"io"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

// parityCommands maps an operationId from web/openapi.json to the command path in
// the cobra tree that gives the same data (principle H: every action has a CLI
// command).
var parityCommands = map[string]string{
	"get-brake-faults":           "brake faults",
	"get-scheduled-failures":     "scheduled failures",
	"post-brake-seen":            "brake seen",
	"post-scheduled-seen":        "scheduled seen",
	"get-usage":                  "usage report",
	"get-questions":              "questions",
	"get-returned":               "returned",
	"get-priorities":             "priorities",
	"post-milestone-ranks":       "priorities set-rank",
	"get-steer":                  "steer",
	"get-runs":                   "runs",
	"get-cleanup":                "cleanup",
	"get-telemetry-components":   "telemetry components",
	"get-telemetry-coverage":     "telemetry coverage",
	"get-telemetry-timeline":     "telemetry timeline",
	"get-telemetry-trajectories": "telemetry trajectories",
	"get-telemetry-trajectory":   "telemetry trajectories",
	"get-hub-level":              "level",
	"get-levels":                 "level",
	"get-level-log":              "level log",
	"get-settings":               "config",
}

// parityException takes an operation out of the parity rule. A permanent exception
// has a Reason; a temporary one also names the Issue that closes it and is removed
// from the list when that issue is done.
type parityException struct {
	Reason string
	Issue  string // "#<nr>" for a temporary exception, else empty
}

// settingsIssue closes the temporary exceptions of the settings endpoints.
const settingsIssue = "#873"

var parityExceptions = map[string]parityException{
	"get-health":         {Reason: "covered by `lighthouse version`"},
	"get-latest-comment": {Reason: "a redirect for links in the UI, no data"},
	"post-hub-ingest":    {Reason: "machine-tot-machine: de CLI-tegenhanger is de zendkant `lighthouse hub send`, niet een commando dat dit endpoint lokaal bedient"},
	"get-level-repos":    {Reason: "lists the repos of [dispatch] repos; the CLI reads the repo of its working directory"},
	// Temporary within #873: the next task of that issue adds config set, pr and discard and
	// moves these three to parityCommands.
	"post-settings":         {Reason: "`config set` follows in the same issue", Issue: settingsIssue},
	"post-settings-pr":      {Reason: "`config pr` follows in the same issue", Issue: settingsIssue},
	"post-settings-discard": {Reason: "`config discard` follows in the same issue", Issue: settingsIssue},
}

const openAPIPath = "../../web/openapi.json"

func openAPIOperationIDs(t *testing.T) []string {
	t.Helper()
	raw, err := os.ReadFile(openAPIPath)
	if err != nil {
		t.Fatalf("read %s: %v", openAPIPath, err)
	}
	var doc struct {
		Paths map[string]map[string]struct {
			OperationID string `json:"operationId"`
		} `json:"paths"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("decode %s: %v", openAPIPath, err)
	}
	var ids []string
	for _, methods := range doc.Paths {
		for _, op := range methods {
			if op.OperationID != "" {
				ids = append(ids, op.OperationID)
			}
		}
	}
	sort.Strings(ids)
	return ids
}

// commandExists is true when path ("scheduled seen") is a command of root, not
// only root with arguments.
func commandExists(root *cobra.Command, path string) bool {
	found, rest, err := root.Find(strings.Fields(path))
	return err == nil && found != root && len(rest) == 0
}

// checkParity returns one message per violation of the parity rules.
func checkParity(root *cobra.Command, ids []string, cmds map[string]string, exc map[string]parityException) []string {
	inSpec := map[string]bool{}
	var problems []string
	for _, id := range ids {
		inSpec[id] = true
		problems = append(problems, operationProblems(root, id, cmds, exc)...)
	}
	for id := range cmds {
		if !inSpec[id] {
			problems = append(problems, "parityCommands names "+id+" but that operation is not in web/openapi.json: remove the line")
		}
	}
	for id, e := range exc {
		if !inSpec[id] {
			problems = append(problems, "parityExceptions names "+id+" but that operation is not in web/openapi.json: remove the line")
		}
		problems = append(problems, exceptionProblems(id, e)...)
	}
	sort.Strings(problems)
	return problems
}

// operationProblems checks the link or exception of one operation.
func operationProblems(root *cobra.Command, id string, cmds map[string]string, exc map[string]parityException) []string {
	path, linked := cmds[id]
	_, excepted := exc[id]
	switch {
	case linked && excepted:
		return []string{"operation " + id + " is in both parityCommands and parityExceptions: remove one"}
	case !linked && !excepted:
		return []string{"operation " + id + " has no CLI command: build a command that calls the same Go function and add it to parityCommands, or add the operation with a reason to parityExceptions (a temporary one names the issue that closes it)"}
	case linked && !commandExists(root, path):
		return []string{"operation " + id + " points to command path \"" + path + "\" that is not in the cobra tree: fix the path in parityCommands"}
	}
	return nil
}

// exceptionProblems checks that an exception has a reason and a well-formed issue.
func exceptionProblems(id string, e parityException) []string {
	var problems []string
	if strings.TrimSpace(e.Reason) == "" {
		problems = append(problems, "exception "+id+" has no reason: add a Reason")
	}
	if e.Issue != "" && !strings.HasPrefix(e.Issue, "#") {
		problems = append(problems, "exception "+id+" names issue \""+e.Issue+"\" not as #<nr>")
	}
	return problems
}

// TestAPIParity enforces principle H: every API operation has a CLI command or an
// exception with a reason.
func TestAPIParity(t *testing.T) {
	root := NewRoot(strings.NewReader(""), io.Discard, io.Discard)
	for _, p := range checkParity(root, openAPIOperationIDs(t), parityCommands, parityExceptions) {
		t.Error(p)
	}
}

func TestCheckParityFlagsViolations(t *testing.T) {
	root := NewRoot(strings.NewReader(""), io.Discard, io.Discard)
	ids := []string{"a-linked", "b-excepted", "c-missing", "d-badpath", "e-noreason", "f-both"}
	cmds := map[string]string{
		"a-linked":  "scheduled seen",
		"d-badpath": "scheduled nope",
		"f-both":    "scheduled seen",
		"z-gone":    "scheduled seen",
	}
	exc := map[string]parityException{
		"b-excepted": {Reason: "because"},
		"e-noreason": {},
		"f-both":     {Reason: "because"},
		"y-gone":     {Reason: "because"},
	}
	got := strings.Join(checkParity(root, ids, cmds, exc), "\n")
	for _, want := range []string{
		"operation c-missing has no CLI command",
		"operation d-badpath points to command path \"scheduled nope\"",
		"exception e-noreason has no reason",
		"operation f-both is in both",
		"parityCommands names z-gone",
		"parityExceptions names y-gone",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing message %q in:\n%s", want, got)
		}
	}
	for _, bad := range []string{"a-linked", "b-excepted"} {
		if strings.Contains(got, "operation "+bad) {
			t.Errorf("%s flagged but is fine:\n%s", bad, got)
		}
	}
}
