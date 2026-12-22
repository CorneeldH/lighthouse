package hooks

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/bashwrites"
	"github.com/CorneeldH/lighthouse/internal/commitgate"
	"github.com/CorneeldH/lighthouse/internal/gitinvocations"
	"github.com/CorneeldH/lighthouse/internal/gitpath"
	"github.com/CorneeldH/lighthouse/internal/hook"
	"github.com/CorneeldH/lighthouse/internal/weakening"
)

const (
	weakeningName    = "test-weakening-check"
	weakeningCNC     = weakeningName + ": COULD NOT CHECK — "
	weakeningUnknown = weakeningCNC + "unknown mode, expected pre or post"
	weakeningRecords = weakeningName
	reflogGapPrefix  = "reflog gap:"
)

// The time the git reads of the pre and post mode may take, clearly below the timeouts of the hook
// in hooks.json (pre 15 s, post 30 s), so the hook answers before Claude Code kills it.
const (
	weakeningPreDeadline  = 10 * time.Second
	weakeningPostDeadline = 20 * time.Second
)

// TestWeakeningCheck counts the ways a commit weakens a test. It never blocks: a finding is a log
// line on the log stand (Result.LogLines) and a system message on on. pre (PreToolUse `Bash`)
// records the HEAD of every repo a `git commit` of the command runs in, post (PostToolUse and
// PostToolUseFailure `Bash`) reads the reflog from that HEAD and analyses each commit made since.
// A mode other than pre or post is COULD NOT CHECK as a line and a system message, exit 0, and so
// is a diff the hook cannot read.
func TestWeakeningCheck(_ context.Context, _, stand string, p hook.Payload) hook.Result {
	switch stand {
	case "pre":
		recordWeakeningHeads(p.Raw)
		return hook.Result{}
	case "post":
		return weakeningPost(p.Raw)
	}
	return weakeningResult(nil, []string{weakeningUnknown})
}

// weakeningRecordPath is the record of this Bash call, in its own directory of the state dir.
func weakeningRecordPath(raw []byte, create bool) (string, error) {
	var payload map[string]json.RawMessage
	if err := json.Unmarshal(raw, &payload); err != nil {
		return "", fmt.Errorf("payload: %w", err)
	}
	session := ""
	if s, ok := payload["session_id"]; ok {
		if err := json.Unmarshal(s, &session); err != nil {
			session = strings.TrimSpace(string(s))
		}
	}
	state, err := commitgate.StateDir(session, create)
	if err != nil {
		return "", err
	}
	key, err := bashwrites.MarkerKey(payload)
	if err != nil {
		return "", err
	}
	dir := filepath.Join(state, weakeningRecords)
	if create {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return "", err
		}
	}
	return filepath.Join(dir, key+".json"), nil
}

// recordWeakeningHeads writes root to HEAD (or unborn) of every repo a `git commit` of the command
// runs in. A command without a commit leaves no record; pre never fails the call, and a root it
// cannot read has no record, so post logs nothing for it.
func recordWeakeningHeads(raw []byte) {
	command, cwd, ok := commitgate.ReadPayload(raw)
	if !ok || !strings.Contains(command, "commit") {
		return
	}
	if cwd == "" {
		cwd, _ = os.Getwd()
	}
	heads := map[string]string{}
	deadline := time.Now().Add(weakeningPreDeadline)
	for _, root := range commitRoots(command, cwd, deadline) {
		if head, err := bashwrites.HeadOf(root, deadline); err == nil {
			heads[root] = head
		}
	}
	if len(heads) == 0 {
		return
	}
	path, err := weakeningRecordPath(raw, true)
	if err != nil {
		return
	}
	if data, err := json.Marshal(heads); err == nil {
		_ = os.WriteFile(path, data, 0o600)
	}
}

// commitRoots are the repo roots of the `git commit` invocations of command, in order; a target
// that is unresolved, does not exist yet or is no repo has none. The git reads stop at deadline.
func commitRoots(command, cwd string, deadline time.Time) []string {
	found, err := gitinvocations.Find(command, cwd, gitinvocations.Options{})
	if err != nil {
		return nil
	}
	var roots []string
	for _, inv := range found {
		if inv.Action != "commit" || inv.Target == gitinvocations.Unresolved || inv.Target == gitinvocations.NewDir {
			continue
		}
		out, err := bashwrites.Git(inv.Target, deadline, "rev-parse", "--show-toplevel")
		if root := gitpath.Native(string(out)); err == nil && root != "" {
			roots = append(roots, root)
		}
	}
	return roots
}

// takeWeakeningHeads reads and removes the record of this call; a nil map without an error is no
// record.
func takeWeakeningHeads(raw []byte) (map[string]string, error) {
	path, err := weakeningRecordPath(raw, false)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	_ = os.Remove(path)
	var heads map[string]string
	if err := json.Unmarshal(data, &heads); err != nil {
		return nil, fmt.Errorf("record %s: %w", path, err)
	}
	return heads, nil
}

// weakeningPost analyses the commits made since the recorded HEADs.
func weakeningPost(raw []byte) hook.Result {
	heads, err := takeWeakeningHeads(raw)
	if err != nil {
		return weakeningResult(nil, []string{weakeningCNC + oneLine(err.Error())})
	}
	roots := make([]string, 0, len(heads))
	for root := range heads {
		roots = append(roots, root)
	}
	sort.Strings(roots)
	deadline := time.Now().Add(weakeningPostDeadline)
	var findings []weakeningFinding
	var cnc []string
	for _, root := range roots {
		fs, notes := analyseRoot(root, heads[root], deadline)
		findings = append(findings, fs...)
		cnc = append(cnc, notes...)
	}
	return weakeningResult(findings, cnc)
}

// weakeningFinding is a finding with the commit it belongs to.
type weakeningFinding struct {
	sha string
	weakening.Finding
}

// analyseRoot is the findings of the commits made in root since stop, and one COULD NOT CHECK line
// per thing it could not read.
func analyseRoot(root, stop string, deadline time.Time) ([]weakeningFinding, []string) {
	entries, err := bashwrites.ReadReflog(root, deadline)
	if err != nil {
		return nil, []string{weakeningCNC + "the reflog of " + root + " cannot be read: " + oneLine(err.Error())}
	}
	commits, notes := bashwrites.CommitsToCheck(entries, &stop, nil)
	if gap := reflogGap(notes); gap != "" {
		return nil, []string{weakeningCNC + oneLine(gap)}
	}
	man, err := readManifestPaths(root)
	if err != nil {
		return nil, []string{weakeningCNC + oneLine(err.Error())}
	}
	return analyseCommits(root, commits, man, deadline)
}

// reflogGap is the first gap note, or "". The note "HEAD moved without a commit" is a
// fast-forward or merge between the record and the commit: the commits found are still the
// call's own, so it is not a gap.
func reflogGap(notes []string) string {
	for _, n := range notes {
		if strings.HasPrefix(n, reflogGapPrefix) {
			return n
		}
	}
	return ""
}

// analyseCommits is the findings of the commits that are no merge, and a COULD NOT CHECK line for
// each one whose diff cannot be read.
func analyseCommits(root string, commits []bashwrites.Commit, man map[string]bool, deadline time.Time) ([]weakeningFinding, []string) {
	var out []weakeningFinding
	var cnc []string
	for _, c := range commits {
		if c.Merge {
			continue
		}
		fs, err := analyseCommit(root, c.SHA, man, deadline)
		if err != nil {
			cnc = append(cnc, weakeningCNC+"commit "+c.SHA[:min(len(c.SHA), 7)]+": "+oneLine(err.Error()))
			continue
		}
		for _, f := range fs {
			out = append(out, weakeningFinding{c.SHA, f})
		}
	}
	return out, cnc
}

// weakeningResult is the hook result for findings and COULD NOT CHECK lines; with neither it is
// empty.
func weakeningResult(findings []weakeningFinding, cnc []string) hook.Result {
	var lines []string
	for _, f := range findings {
		lines = append(lines, f.Line(f.sha))
	}
	lines = append(lines, cnc...)
	if len(lines) == 0 {
		return hook.Result{}
	}
	message := append(summarise(findings), cnc...)
	return hook.Result{
		Output:   map[string]any{"systemMessage": strings.Join(message, "\n")},
		LogLines: lines,
	}
}

// summarise is one line per case: "<case>: <n> in <m> files", or "<case>: <n>" for a case without
// a file (fix-without-test).
func summarise(findings []weakeningFinding) []string {
	var order []string
	total := map[string]int{}
	files := map[string]map[string]bool{}
	for _, f := range findings {
		if _, seen := total[f.Case]; !seen {
			order = append(order, f.Case)
			files[f.Case] = map[string]bool{}
		}
		total[f.Case] += max(f.Count, 1)
		if f.Path != "" {
			files[f.Case][f.Path] = true
		}
	}
	lines := make([]string, 0, len(order))
	for _, c := range order {
		line := fmt.Sprintf("%s: %d", c, total[c])
		if n := len(files[c]); n > 0 {
			line += fmt.Sprintf(" in %d files", n)
		}
		lines = append(lines, line)
	}
	return lines
}

// oneLine puts s on one line, so a COULD NOT CHECK reason stays a single log line.
func oneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}
