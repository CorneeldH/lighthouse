package bashwrites

import "regexp"

// createsRootRE finds a `git init`, `git clone` or `git worktree add` at the start of a command or
// after `&&`, `||`, `;`, `|`, `&` or `(`, with any number of `-C <dir>` in between. It is no shell
// parser: a quoted `; git init` inside a commit message matches too, which only means post is
// silent for a root pre could not have seen anyway.
var createsRootRE = regexp.MustCompile(`(?:^|[;&|(])\s*git(?:\s+-C\s+\S+)*\s+(?:init|clone|worktree\s+add)\b`)

// createsRoot reports whether the command makes a git root of its own, a root pre cannot have
// seeded because it did not exist yet.
func createsRoot(command string) bool {
	return createsRootRE.MatchString(command)
}
