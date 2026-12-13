package dispatch

import "testing"

// The label field of an Onderzocht reads old and new keys: an old needs_mind stays on the
// session side and never becomes the action side, which is where an unknown value goes (spec §1).
// Until the label keys switch (Task 4 of #868) the result is still the old key.
func TestInvestigatedLegacyLabel(t *testing.T) {
	for _, c := range []struct{ field, want string }{
		{"needs_mind", "needs_mind"}, {"needs_session", "needs_mind"},
		{"needs_hands", "needs_hands"}, {"needs_action", "needs_hands"},
		{"blocked_issue", "needs_hands"}, {"", "needs_hands"},
	} {
		if got := investigatedLabel(c.field); got != c.want {
			t.Errorf("investigatedLabel(%q) = %q, want %q", c.field, got, c.want)
		}
	}
}
