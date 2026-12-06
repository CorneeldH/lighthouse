package cli

import (
	"bytes"
	"context"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/dispatch"
	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/runs"
	"github.com/CorneeldH/lighthouse/internal/workplace"
)

// nodeMeter is a workplace on a node whose GitMeter answers dirty and unpushed, or err.
type nodeMeter struct {
	*measureWorkplace
	dirty, unpushed bool
	err             error
}

func (m nodeMeter) Dirty(context.Context, string) (bool, error) { return m.dirty, m.err }
func (m nodeMeter) Unpushed(context.Context, string, string) (bool, error) {
	return m.unpushed, m.err
}

// The measure after an investigation run belongs to the gather, before decide (spec §B3): measure
// fills RunState.After for each open run with trigger investigate, on self with git on the worktree
// path, on a node through the GitMeter of its workplace, and with ls-remote in the controller's
// checkout for the sha of origin/<branch>. A node that does not answer gives After with OK false
// (and a measure line), never a measure that looks clean. Any other run gets no After. Without the
// measure, After stays nil and every investigation closes as reason_investigate_wrote.
func TestMeasureInvestigationAfter(t *testing.T) {
	sessions := map[string][]workplace.Session{
		"ws-1": {{Key: "k1", WorkspaceID: "ws-1", State: "working"}},
		"ws-2": {{Key: "k2", WorkspaceID: "ws-2", State: "working"}},
		"ws-3": {{Key: "k3", WorkspaceID: "ws-3", State: "working"}},
		"ws-4": {{Key: "k4", WorkspaceID: "ws-4", State: "working"}},
	}
	self := &measureWorkplace{sessions: sessions}
	answers := nodeMeter{measureWorkplace: self, dirty: false, unpushed: true}
	silent := nodeMeter{measureWorkplace: self, err: fmt.Errorf("serve: %w", workplace.ErrUnanswered)}
	var gitPaths []string
	env := tickEnv{StateDir: t.TempDir(),
		Workplace: func(_ repoconfig.Repo, node, _ string) workplace.Workplace {
			switch node {
			case "node-a":
				return answers
			case "node-b":
				return silent
			}
			return self
		},
		Run: func(_ context.Context, _ time.Duration, _ string, args ...string) (string, int, error) {
			gitPaths = append(gitPaths, args[slices.Index(args, "-C")+1])
			if slices.Contains(args, "status") {
				return " M x.go\n", 0, nil
			}
			return "0\n", 0, nil
		},
		LsRemote: func(_ context.Context, dir, branch string, _ []string) (string, error) {
			if dir != "/controller/r" {
				return "", fmt.Errorf("ls-remote in %s", dir)
			}
			return map[string]string{"issue-7-x": "abc123", "issue-8-x": "", "issue-9-x": "def456"}[branch], nil
		},
	}
	open := []runs.OpenRun{
		{ID: 1, Issue: 7, SessionID: sidMeasured, TriggerKey: "investigate:63", Branch: "issue-7-x", WorkspaceID: "ws-1", WorkplaceSession: "k1"},
		{ID: 2, Issue: 8, SessionID: sidGone, TriggerKey: "investigate:64", Branch: "issue-8-x", WorkspaceID: "ws-2", WorkplaceSession: "k2", Node: "node-a"},
		{ID: 3, Issue: 9, SessionID: sidDown, TriggerKey: "investigate:65", Branch: "issue-9-x", WorkspaceID: "ws-3", WorkplaceSession: "k3", Node: "node-b"},
		{ID: 4, Issue: 10, SessionID: sidNoFile, TriggerKey: "handoff:66", Branch: "issue-10-x", WorkspaceID: "ws-4", WorkplaceSession: "k4"},
	}
	var errOut bytes.Buffer
	_, states, err := measure(context.Background(), env, hostconfig.Dispatch{}, repoconfig.Repo{Slug: "o/r", Dir: "/controller/r"}, open, &errOut)
	if err != nil {
		t.Fatal(err)
	}
	want := map[int64]*dispatch.Measure{
		1: {Dirty: true, Unpushed: false, RemoteSHA: "abc123", OK: true},
		2: {Dirty: false, Unpushed: true, RemoteSHA: "", OK: true},
		3: {OK: false},
		4: nil,
	}
	for id, w := range want {
		if got := states[id].After; !reflect.DeepEqual(got, w) {
			t.Errorf("run %d: After = %+v, want %+v", id, got, w)
		}
	}
	if want := []string{"/work/ws-1", "/work/ws-1"}; !reflect.DeepEqual(gitPaths, want) {
		t.Errorf("git ran on %q, want only the worktree of the run on self", gitPaths)
	}
	if !strings.HasPrefix(errOut.String(), "lighthouse: measure o/r: run 3: ") || strings.Count(errOut.String(), "\n") != 1 {
		t.Errorf("errOut = %q, want one measure line for run 3", errOut.String())
	}
}
