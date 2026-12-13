package packcontract

import (
	"strings"
	"testing"
)

// A close-check runs on `closecheck/issue-<n>-pr-<pr>`, a branch nobody pushes
// (the tick document names this), and `IssueBranches` skips it. A handoff written from there must
// not push it and must not name it as its branch.

// Classification: fails when write-handoff pushes in step 1 or step 5 on a `closecheck/` branch, or
// stops naming the main checkout and the default branch for a handoff written from a close-check.
func TestWriteHandoffFromACloseCheckWorkspace(t *testing.T) {
	for variant, body := range variants(t, "core/skills/write-handoff") {
		t.Run(variant, func(t *testing.T) {
			for name, s := range map[string]string{
				"step 1": section(t, body, "1. Push the branch", "2. Build the block"),
				"step 5": section(t, body, "5. **Post** the block", "Then post:"),
			} {
				if !strings.Contains(flat(s), "`closecheck/`") || !strings.Contains(flat(s), "never push") {
					t.Errorf("%s does not say to skip the push on a `closecheck/` branch:\n%s", name, s)
				}
			}
			s := section(t, body, "A path is absolute and without spaces.", "4. **`when:`**")
			wantAll(t, flat(s),
				"From a close-check workspace (branch `closecheck/…`), `worktree:` is the main checkout and `branch:` the default branch",
				"never the `closecheck/` branch")
		})
	}
}
