package dispatch

import (
	"context"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/hostconfig"
)

// bypassEnv gives every profile bypassPermissions and proves the harness does.
func bypassEnv(t *testing.T, h *harness) {
	t.Helper()
	h.env.PermissionMode = func(string) string { return hostconfig.PermissionBypass }
	if h.env.PermissionMode("writing") == "" {
		t.Fatal("harness profile has no permission mode: the test proves nothing")
	}
}

// An issue run takes the permission mode of its profile.
func TestStartPermissionModeFromProfile(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	bypassEnv(t, h)
	if _, err := Apply(context.Background(), h.env, []Action{startAction()}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if len(h.wp.spawned) != 1 || h.wp.spawned[0].PermissionMode != hostconfig.PermissionBypass {
		t.Errorf("spawned %+v, want one spawn with bypassPermissions", h.wp.spawned)
	}
}

// An Env without a PermissionMode leaves the mode auto.
func TestStartPermissionModeNilEnv(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.env.PermissionMode = nil
	if _, err := Apply(context.Background(), h.env, []Action{startAction()}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if len(h.wp.spawned) != 1 || h.wp.spawned[0].PermissionMode != "" {
		t.Errorf("spawned %+v, want one spawn without a permission mode", h.wp.spawned)
	}
}

// An investigation run keeps its deny list, so it stays auto even on a bypass profile.
func TestInvestigatePermissionModeStaysAuto(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	bypassEnv(t, h)
	h.wp.prepareErr = ownWork()
	if _, err := Apply(context.Background(), h.env, []Action{investigateAction()}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if len(h.wp.spawned) != 1 || len(h.wp.spawned[0].Deny) == 0 || h.wp.spawned[0].PermissionMode != "" {
		t.Errorf("spawned %+v, want one spawn with a deny list and no permission mode", h.wp.spawned)
	}
}

// A scheduled run stays auto even on a bypass profile.
func TestApplyScheduledStartWithoutPermissionMode(t *testing.T) {
	t.Parallel()
	h, _, _ := scheduledHarness(t)
	bypassEnv(t, h)
	if _, err := Apply(context.Background(), h.env, []Action{scheduledStart()}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if len(h.wp.spawned) != 1 || h.wp.spawned[0].PermissionMode != "" {
		t.Errorf("spawned %+v, want one spawn without a permission mode", h.wp.spawned)
	}
}
