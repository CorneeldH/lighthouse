package cli

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/waitsweep"
)

// sweepWaitDates applies the wait dates of the blocked_external issues of each repo (waitsweep):
// an until date that has passed releases the issue, a check_on date that has come asks for a look.
// It runs on every tick for every repo with a forge, not through the dispatcher: a repo that is not
// due this tick still has its date go off on time. A repo without a forge this tick is skipped (the
// tick said why); each action or error is a line on errOut, and failed reports an error, not a passing
// outage of the forge (waitsweep.Sweep). A repo that fails never holds the next back.
func sweepWaitDates(ctx context.Context, env tickEnv, repos []repoconfig.Repo, ticked map[string]forge.Forge, errOut io.Writer) (failed bool) {
	for _, repo := range repos {
		f, ok := ticked[repo.Slug]
		if !ok {
			continue // the tick already said why this repo has no forge
		}
		lines, bad := waitsweep.Sweep(ctx, f, repo.Labels, env.now())
		for _, line := range lines {
			_, _ = fmt.Fprintf(errOut, "lighthouse: wait date %s\n", waitLine(repo.Slug, line))
		}
		failed = failed || bad
	}
	return failed
}

// waitLine puts the slug before a sweep line: "o/r#7: ..." for an issue line, "o/r: ..." for the rest.
func waitLine(slug, line string) string {
	if strings.HasPrefix(line, "#") {
		return slug + line
	}
	return slug + ": " + line
}
