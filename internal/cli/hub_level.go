package cli

import (
	"cmp"
	"context"
	"database/sql"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/hubsync"
	"github.com/CorneeldH/lighthouse/internal/levellog"
	"github.com/CorneeldH/lighthouse/internal/levels"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/version"
)

// defaultHubName is the machine name the hub counts its own log under when [hub] machine is unset.
const defaultHubName = hostconfig.DefaultHubMachine

// installedSince is the moment the installed level counts from.
func installedSince(in levels.Installed) (time.Time, error) {
	since, err := time.Parse(time.RFC3339, in.Since)
	if err != nil {
		return time.Time{}, fmt.Errorf("%s: since %q: %w", levels.InstalledPath, in.Since, err)
	}
	return since, nil
}

// ownLevelCounts is how often each log component of root would have reported since the installed
// level began (since is the zero time without an installed level). `lighthouse level` and the
// hub's level endpoint both count through it.
func ownLevelCounts(root string) (since time.Time, counts map[string]int, err error) {
	in, found, err := levels.ReadInstalled(root)
	if err != nil {
		return time.Time{}, nil, err
	}
	if found {
		if since, err = installedSince(in); err != nil {
			return time.Time{}, nil, err
		}
	}
	counts, err = levellog.Count(root, since)
	return since, counts, err
}

// repoRoots maps the lowercased slug of every served repo to its root: the repos of [dispatch]
// that load, or, without them, repo as the repo root of the current directory.
func repoRoots(dirs []string, repo string) map[string]string {
	roots := map[string]string{}
	for _, l := range repoconfig.LoadAll(dirs) {
		if l.Err == nil {
			roots[strings.ToLower(l.Repo.Slug)] = l.Path
		}
	}
	if len(dirs) == 0 && repo != "" {
		if root, err := config.RepoRoot(); err == nil {
			roots[strings.ToLower(repo)] = root
		}
	}
	return roots
}

// slugLevelCounts is ownLevelCounts of the root of slug. A slug without a known root has no own
// log: no counts, and since is the zero time, so every forwarded line of that repo counts.
func slugLevelCounts(roots map[string]string, slug string) (time.Time, map[string]int, error) {
	root, ok := roots[strings.ToLower(slug)]
	if !ok {
		return time.Time{}, nil, nil
	}
	return ownLevelCounts(root)
}

// hubLevelFunc returns the level reader of the hub endpoint, nil without [hub.machines]: the
// counts of repo per machine, with the hub's own log of that repo's root under the hub's machine name.
func hubLevelFunc(db *sql.DB, hub hostconfig.Hub, roots map[string]string) func(context.Context, string) (hubsync.HubLevelReport, error) {
	if len(hub.Machines) == 0 {
		return nil
	}
	name := cmp.Or(hub.Machine, defaultHubName)
	return func(ctx context.Context, repo string) (hubsync.HubLevelReport, error) {
		since, own, err := slugLevelCounts(roots, repo)
		if err != nil {
			return hubsync.HubLevelReport{}, err
		}
		return hubsync.Level(ctx, db, repo, since, own, name)
	}
}

// hubIngestHandler is the hub's ingest handler, or nil when host.toml lists no machines. The cause
// of a failure of the hub goes to errOut.
func hubIngestHandler(db *sql.DB, hub hostconfig.Hub, errOut io.Writer) http.Handler {
	if len(hub.Machines) == 0 {
		return nil
	}
	return hubsync.NewHandler(hubsync.HandlerDeps{Hub: hub, DB: db, Version: version.String(), Log: errOut})
}
