package dispatch

import (
	"context"
	"testing"
)

// Every kind of run takes the model and effort of its own profile.
func TestStartModelFromProfile(t *testing.T) {
	t.Parallel()
	scheduled := func(t *testing.T) *harness {
		h, _, _ := scheduledHarness(t)
		return h
	}
	investigate := func(t *testing.T) *harness {
		h := newHarness(t)
		h.wp.prepareErr = ownWork()
		return h
	}
	cases := []struct {
		name    string
		harness func(t *testing.T) *harness
		action  Action
	}{
		{"issue", newHarness, startAction()},
		{"investigation", investigate, investigateAction()},
		{"scheduled", scheduled, scheduledStart()},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h := c.harness(t)
			h.env.Model = func(profile string) (string, string) {
				if profile != c.action.Profile {
					t.Errorf("asked for profile %q, want %q", profile, c.action.Profile)
				}
				return "sonnet", "medium"
			}
			if _, err := Apply(context.Background(), h.env, []Action{c.action}); err != nil {
				t.Fatalf("Apply: %v", err)
			}
			if len(h.wp.spawned) != 1 || h.wp.spawned[0].Model != "sonnet" || h.wp.spawned[0].Effort != "medium" {
				t.Errorf("spawned %+v, want one spawn on sonnet with effort medium", h.wp.spawned)
			}
		})
	}
}
