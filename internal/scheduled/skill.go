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
// is upgraded.
func SkillInstalled(ctx context.Context, env Env, ref, command string) error {
	name := strings.TrimPrefix(strings.Fields(command + " ")[0], "/")
	if name == "" || strings.ContainsAny(name, "/\\") || strings.HasPrefix(name, "-") {
		return fmt.Errorf("COULD NOT CHECK: %q is not a slash command", command)
	}
	_, code, err := env.Run(ctx, skillGitLimit, "git", "-C", env.Repo.Dir, "--literal-pathspecs",
		"--no-optional-locks", "-c", "core.hooksPath="+os.DevNull, "cat-file", "-e", ref+":.claude/skills/"+name+"/SKILL.md")
	if err != nil || code != 0 {
		return fmt.Errorf("COULD NOT CHECK: %s is not installed — run /lighthouse-upgrade", command)
	}
	return nil
}
