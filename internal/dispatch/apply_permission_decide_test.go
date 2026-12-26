package dispatch

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/runs"
)

// Without a judge a permission_decide fails closed: apply posts the human question of the prompt,
// stops the session and closes the run as question, as rule 16 does without the point. Red when
// the kind is missing from apply's dispatch (unknown action kind) or closes without the human.
func TestApplyPermissionDecideFailsClosedToHuman(t *testing.T) {
	h := newHarness(t)
	id := h.seedWorkplace(t, "ws-1", "key-1")
	a := Action{Kind: KindPermissionDecide, Repo: applyRepo, Issue: 7, RunID: id, Outcome: runs.Returned, Stop: true,
		SessionID: oldSession, Reason: reasonPermission, ReasonArg: "`Edit` `/w/x.go`", Language: "nl",
		Worktree: "/w", PermissionTool: "Edit", PermissionPath: "/w/x.go"}
	if _, err := Apply(context.Background(), h.env, []Action{a}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	bodies := h.poster(applyRepo).bodies
	if len(bodies) != 1 || !strings.Contains(bodies[0], "/w/x.go") {
		t.Fatalf("posted %q, want one question naming the path", bodies)
	}
	if want := []string{"ws-1 " + oldSession}; !reflect.DeepEqual(h.wp.stopped, want) {
		t.Errorf("stopped = %q, want %q", h.wp.stopped, want)
	}
	if rows := h.history(t); rows[0].Open || rows[0].Outcome != runs.Question || rows[0].AllowRule != "" {
		t.Errorf("row = %+v, want closed as question without an allow rule", rows[0])
	}
}
