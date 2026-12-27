package cli

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"

	"github.com/CorneeldH/lighthouse/internal/dispatch"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/sensitiverefs"
	"github.com/CorneeldH/lighthouse/internal/workplace"
)

// sensitiveRefsListDir is the directory of the name list copies, under the host directory and
// under the state directory alike (sensitiverefs.ListPath).
const sensitiveRefsListDir = "sensitive-refs"

// syncSensitiveRefsLists copies, for each repo whose sensitive-refs component is on, the name list
// next to host.toml to the state directory (sensitiverefs.ListPath(stateDir, slug)), where a run
// in a devcontainer (no readable host.toml) finds it through LIGHTHOUSE_STATE_DIR. A list that is
// missing, empty or unreadable leaves a marker LoadStateList reads as missing, returns the repo in
// missing and one line on errOut that names no content and no path; failed reports it. A repo
// whose component is off gets no file, and an old one is removed. Only this tick writes the
// copies: a run on another node does not see them, so Decide defers those (holdSensitiveRefs).
func syncSensitiveRefsLists(env tickEnv, repos []repoconfig.Repo, errOut io.Writer) (missing map[string]bool, failed bool) {
	dir, err := env.stateDir()
	if err != nil {
		_, _ = fmt.Fprintf(errOut, "lighthouse: sensitive-refs: %s\n", oneLine(err))
	}
	missing = map[string]bool{}
	hostDir := filepath.Dir(env.HostToml)
	for _, repo := range repos {
		on := sensitiveRefsEnabled(repo.Dir)
		if dir == "" {
			missing[repo.Slug] = on
			failed = failed || on
			continue
		}
		if on && writeSensitiveRefsCopy(hostDir, dir, repo.Slug, env.Getenv, errOut) {
			missing[repo.Slug], failed = true, true
		}
		if !on {
			failed = removeSensitiveRefsCopy(dir, repo.Slug, errOut) || failed
		}
	}
	return missing, failed
}

// writeSensitiveRefsCopy writes the copy of the list of slug, or its marker; missing reports a
// marker or a write that failed.
func writeSensitiveRefsCopy(hostDir, stateDir, slug string, getenv func(string) string, errOut io.Writer) (missing bool) {
	path := sensitiverefs.ListPath(stateDir, slug)
	names, err := sensitiverefs.LoadList(hostDir, slug, getenv(srSecretEnv))
	data := sensitiverefs.RenderList(names)
	if err != nil {
		reason := srListReason(err)
		data = []byte(sensitiverefs.StateMarker + strconv.Quote(reason) + "\n")
		_, _ = fmt.Fprintf(errOut, "lighthouse: sensitive-refs %s: %s; its runs wait\n", slug, reason)
	}
	if werr := workplace.WriteFileAtomic(path, data); werr != nil {
		_, _ = fmt.Fprintf(errOut, "lighthouse: sensitive-refs %s: the copy for the runs could not be written\n", slug)
		return true
	}
	return err != nil
}

// removeSensitiveRefsCopy removes an old copy of slug; failed reports a removal that failed.
func removeSensitiveRefsCopy(stateDir, slug string, errOut io.Writer) (failed bool) {
	err := os.Remove(sensitiverefs.ListPath(stateDir, slug))
	if err == nil || errors.Is(err, fs.ErrNotExist) {
		return false
	}
	_, _ = fmt.Fprintf(errOut, "lighthouse: sensitive-refs %s: an old copy could not be removed\n", slug)
	return true
}

// srListReason is the first line of why a name list did not load, without content or path: a
// missing or empty list and a malformed line (its number) as they are, anything else only that the
// list is unreadable.
func srListReason(err error) string {
	var pe *sensitiverefs.ParseError
	switch {
	case errors.Is(err, sensitiverefs.ErrMissing):
		return sensitiverefs.ErrMissing.Error()
	case errors.Is(err, sensitiverefs.ErrEmpty):
		return sensitiverefs.ErrEmpty.Error()
	case errors.As(err, &pe):
		return pe.Error()
	}
	return "name list unreadable"
}

// sensitiveRefsState is RepoInput.SensitiveRefs of repo: "" when its component is off, else on, or
// missing when syncSensitiveRefsLists left no copy.
func sensitiveRefsState(repo repoconfig.Repo, missing map[string]bool) string {
	switch {
	case !sensitiveRefsEnabled(repo.Dir):
		return ""
	case missing[repo.Slug]:
		return dispatch.SensitiveRefsMissing
	}
	return dispatch.SensitiveRefsOn
}

// markSensitiveRefs sets the sensitive-refs state of each gathered repo.
func markSensitiveRefs(gathered []gatheredRepo, missing map[string]bool) {
	for i := range gathered {
		gathered[i].in.SensitiveRefs = sensitiveRefsState(gathered[i].repo, missing)
	}
}
