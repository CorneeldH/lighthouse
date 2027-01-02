package dispatch

import "testing"

// The label field of an Onderzocht reads old and new keys and gives the new one: an old needs_mind
// stays on the session side and never becomes the action side, which is where an unknown value
// goes (spec §1).
func TestInvestigatedLegacyLabel(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ field, want string }{
		{"needs_mind", "needs_session"}, {"needs_session", "needs_session"},
		{"needs_hands", "needs_action"}, {"needs_action", "needs_action"},
		{"blocked_issue", "needs_action"}, {"", "needs_action"},
	} {
		if got := investigatedLabel(c.field); got != c.want {
			t.Errorf("investigatedLabel(%q) = %q, want %q", c.field, got, c.want)
		}
	}
}
