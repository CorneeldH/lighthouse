package dispatch

import "testing"

func TestRoleHarness(t *testing.T) {
	tests := []struct {
		assignment, role, want string
	}{
		{"variant:plan_review=codex", "review", "codex"},
		{"variant:spec_review=codex", "review", "codex"},
		{"variant:plan_review=opus", "review", "claude"},
		{"standard", "review", "claude"},
		{"variant:plan_review=codex", "execute", "claude"},
		{"variant:unknown=codex", "review", "claude"},
		{"", "review", "claude"},
	}
	for _, tt := range tests {
		if got := RoleHarness(tt.assignment, tt.role); got != tt.want {
			t.Errorf("RoleHarness(%q, %q) = %q, want %q", tt.assignment, tt.role, got, tt.want)
		}
	}
}
