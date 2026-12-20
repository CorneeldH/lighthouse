package cli

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/runs"
)

// The status options of triageToml, and the end of a night handoff, the table below names.
const (
	optController = "c1"
	optToDo       = "t1"
	nightEnd      = "when: night"
)

// activeBlockerFixture puts #17, blocked by #5 of o/r, on the board; blocker is the status
// option of #5 ("" leaves it off the board), weight gives #17 a milestone priority, and run
// opens a run of #5.
func activeBlockerFixture(t *testing.T, toml, blocker string, weight, run bool) *triageFix {
	t.Helper()
	fx := triageFixture(t, toml)
	is := fx.issue(17, "2-area:cli")
	if weight {
		fx.srv.Milestones = []map[string]any{{"number": 1, "title": "M1", "state": "open", "description": "Priority: 1"}}
		is["milestone"] = fx.srv.Milestones[0]
	}
	fx.onBoard(17, optToDo, map[string]any{"blockedBy": map[string]any{"nodes": []any{map[string]any{
		"number": 5, "state": "OPEN", "repository": map[string]any{"nameWithOwner": "o/r"},
	}}}})
	if blocker != "" {
		fx.onBoard(5, blocker, nil)
	}
	fx.judge.answers[17] = answer("#17 Poort 4b: writing-plans — x", 4, "b")
	if run {
		claim := runs.Claim{Repo: "o/r", Issue: 5, SessionID: "aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee", Mode: "start",
			Trigger: "handoff", TriggerKey: "start:5", Command: "/lighthouse-start-issue 5",
			Now: time.Date(2026, 10, 31, 10, 0, 0, 0, time.UTC)}
		if _, err := runs.Take(context.Background(), openStore(t, fx.db), claim); err != nil {
			t.Fatal(err)
		}
	}
	return fx
}

// Classification: contract. Fails when triage does not hand the board status of a blocker and
// the open runs of the repo to Choose, so a blocked issue with one active blocker stays on
// the comment alone instead of going to Controller.
func TestTriageForwardsBlockedWithActiveBlocker(t *testing.T) {
	only := []string{`comment 17: <!-- lighthouse: {"kind":"triage","version":1,"gate":"4b","blockers":[5],"label":null} -->`}
	forwarded := []string{"comment 17: " + marker4b, "comment 17: " + robotHO, "SetStatus PVTI_17 " + optController}
	for _, tc := range []struct {
		name, toml, blocker string
		weight, run         bool
		want                []string
		end                 string // what the handoff of a forwarded issue ends in, "" without one
	}{
		{"blocker on Controller", triageToml, optController, true, false, forwarded, nightEnd},
		{"blocker on Controller, no night", withTriage("wait_for_night = false\n"), optController, true, false, forwarded,
			"next: /lighthouse-start-issue 17"},
		{"blocker To do, no run", triageToml, optToDo, true, false, only, ""},
		{"blocker To do, open run", triageToml, optToDo, true, true, forwarded, nightEnd},
		{"blocker off the board", triageToml, "", true, false, only, ""},
		{"no priority weight", triageToml, optController, false, false, only, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fx := activeBlockerFixture(t, tc.toml, tc.blocker, tc.weight, tc.run)
			if _, errOut, err := fx.run(triageOpts{}); err != nil {
				t.Fatalf("triage = %v\n%s", err, errOut)
			}
			assertWrites(t, fx.srv, tc.want...)
			if b := bodies(fx.srv, 17); tc.end != "" && len(b) == 2 && !strings.HasSuffix(b[1], tc.end) {
				t.Errorf("handoff = %q, want it to end in %q", b[1], tc.end)
			}
		})
	}
}

// Classification: contract. Fails when a forward past a blocker is not counted in max_forwarded,
// so two blocked issues with an active blocker both go to Controller under max_forwarded = 1.
func TestTriageBlockedForwardCountsForMaxForwarded(t *testing.T) {
	fx := activeBlockerFixture(t, withTriage("max_forwarded = 1\n"), optController, true, false)
	is := fx.issue(18, "2-area:cli")
	is["milestone"] = fx.srv.Milestones[0]
	fx.onBoard(18, optToDo, map[string]any{"blockedBy": map[string]any{"nodes": []any{map[string]any{
		"number": 5, "state": "OPEN", "repository": map[string]any{"nameWithOwner": "o/r"},
	}}}})
	fx.judge.answers[18] = answer("#18 Poort 4b: writing-plans — x", 4, "b")
	if _, errOut, err := fx.run(triageOpts{}); err != nil {
		t.Fatalf("triage = %v\n%s", err, errOut)
	}
	n := 0
	for _, w := range triageWrites(fx.srv) {
		if strings.HasPrefix(w, "SetStatus ") && strings.HasSuffix(w, " "+optController) {
			n++
		}
	}
	if n != 1 {
		t.Errorf("forwarded to Controller = %d, want 1; writes: %v", n, triageWrites(fx.srv))
	}
}
