package scheduled

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"
)

const skillGitLimit = time.Minute

// SkillInstalled checks that the skill a job's slash command starts is in the repo at ref
// (.claude/skills/<name>/SKILL.md, name = command without its slash and arguments). A repo on an
// older pack lacks it; that is an error, never a skip, so the tick keeps the slot until the repo
// is upgraded. A git failure (no ref, no repository) is a COULD NOT CHECK error that names git,
// never the advice to upgrade.
func SkillInstalled(ctx context.Context, env Env, ref, command string) error {
	name := strings.TrimPrefix(strings.Fields(command + " ")[0], "/")
	if name == "" || strings.ContainsAny(name, "/\\") || strings.HasPrefix(name, "-") {
		return fmt.Errorf("COULD NOT CHECK: %q is not a slash command", command)
	}
	// ls-tree exits 0 with no output for a path that is absent at ref, and non-zero when ref
	// itself cannot be read: the two cases cat-file -e does not tell apart.
	out, code, err := env.Run(ctx, skillGitLimit, "git", "-C", env.Repo.Dir, "--literal-pathspecs",
		"--no-optional-locks", "-c", "core.hooksPath="+os.DevNull, "ls-tree", "--name-only", ref, "--", ".claude/skills/"+name+"/SKILL.md")
	if err != nil {
		return fmt.Errorf("COULD NOT CHECK: git ls-tree %s for %s: %w", ref, command, err)
	}
	if code != 0 {
		return fmt.Errorf("COULD NOT CHECK: git ls-tree %s for %s: exit code %d", ref, command, code)
	}
	if strings.TrimSpace(out) == "" {
		return fmt.Errorf("COULD NOT CHECK: %s is not installed — run /lighthouse-upgrade", command)
	}
	return nil
}
