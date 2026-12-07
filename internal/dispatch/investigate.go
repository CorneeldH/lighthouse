package dispatch

import (
	"embed"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/protocol"
)

//go:embed instructions/investigate.md
var investigateFS embed.FS

// investigateInstructionsFile is the text of the instructions of an investigation run (spec §B3).
const investigateInstructionsFile = "instructions/investigate.md"

// investigateTools are the built-in tools of an investigation run: it reads and runs read-only
// commands, and has no Edit, Write or NotebookEdit. Bash stays, because the run posts its comment
// with `lighthouse forge issue comment`.
var investigateTools = []string{"Bash", "Read", "Grep", "Glob"}

// investigateDeny are the permission rules an investigation run may never use: it commits and
// pushes nothing. `git -C <dir> commit` is named too, as the plain rule would not catch it. The form is the
// documented wildcard one (`*` in the middle, a space before it): claude warns about `:*` in the
// middle of a rule and then matches it as a literal. Checked against claude 2.1.318 only so far
// as the flag parses without that warning; a real run needs a login that was not there.
var investigateDeny = []string{
	"Bash(git commit *)", "Bash(git push *)", "Bash(git -C * commit *)", "Bash(git -C * push *)",
}

// InvestigateInstructions is the run instructions of an investigation run, from the binary and
// not from the branch: a skill is read from the worktree, and a branch from before the rollout
// has none. It stands in the place of instructions/run.md and keeps from it only what applies
// to a run that posts one comment and ends: no AskUserQuestion, no background work, the Go TLS
// sandbox exception. The headings of the two comment templates are those of language.
func InvestigateInstructions(language string) string {
	text, err := investigateFS.ReadFile(investigateInstructionsFile)
	if err != nil {
		panic("dispatch: " + err.Error()) // an embedded file is always there
	}
	return strings.NewReplacer(
		"{{handoff}}", protocol.Heading("kind_handoff", language),
		"{{investigated}}", protocol.Heading("kind_investigated", language),
		"{{language}}", language,
	).Replace(string(text))
}
