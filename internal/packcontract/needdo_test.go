package packcontract

import (
	"path/filepath"
	"strings"
	"testing"
)

// `lighthouse ask --need do` is for a question that only asks a person to do something (push
// themselves, test by hand, set a secret); a question that asks for a decision or information
// stays `decide`, which is the default and carries no flag. Every ask example in the skills is a
// decision, so none carries `--need do`; close-issue, the skill with the full example, names the
// rule next to it.

// Classification: fails when close-issue stops telling the session when an ask is `--need do`
// and that its own question stays decide, or when its ask example gets `--need do`.
func TestNeedDoRuleBesideTheCloseCheckAsk(t *testing.T) {
	for variant, body := range variants(t, closeIssue) {
		t.Run(variant, func(t *testing.T) {
			s := section(t, body, "**Open criteria: one question.**", "A command the user has to run for")
			wantAll(t, flat(s),
				"`--need do` only when the one thing asked is an action of the person (push, test by hand, set a secret)",
				"This question chooses, so it stays `decide` and carries no `--need`")
			ex := section(t, s, "```bash\nlighthouse ask", "--recommended")
			wantNone(t, ex, "--need")
		})
	}
}

// Classification: fails when any skill's `lighthouse ask` example gets `--need do` for a
// decision (start-issue, close-issue, write-pr, write-handoff).
func TestNeedDoNotOnADecideQuestion(t *testing.T) {
	for _, dir := range []string{"core/skills/close-issue", "core/skills/start-issue", "core/skills/write-pr", "core/skills/write-handoff"} {
		for variant, body := range variants(t, dir) {
			t.Run(filepath.Base(dir)+"/"+variant, func(t *testing.T) {
				for _, p := range strings.Split(body, "lighthouse ask --")[1:] {
					// An example is the command, up to its closing fence or the blank line after it.
					cmd, _, _ := strings.Cut(p, "```")
					cmd, _, _ = strings.Cut(cmd, "\n\n")
					wantNone(t, cmd, "--need do")
				}
			})
		}
	}
}
