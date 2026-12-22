package cli

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/CorneeldH/lighthouse/internal/levellog"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

// handoverRunLogs moves the logbook that the hooks of a controller run wrote in its run
// directory (<state>/runs/<session>/level-log.jsonl) to the logbook of its repo on this host,
// with the original moments (levellog.Handover). It scans every run directory, not only the runs
// collectRefs offers, so a run that is no longer due still gets its half-moved file finished, and
// it does not need the transcript. The repo follows from the run of the session in lighthouse.db,
// matched on the slug of repos. A run directory whose session has no run, or whose repo this host
// does not serve, is left in place with a line naming the directory and the reason; a handover
// error gets a line with the run id and the reason. Each such line sets failed; the other run
// directories go on.
func handoverRunLogs(ctx context.Context, db *sql.DB, repos []repoconfig.Repo, stateDir string, errOut io.Writer) (failed bool) {
	runsDir := filepath.Join(stateDir, "runs")
	entries, err := os.ReadDir(runsDir)
	if errors.Is(err, fs.ErrNotExist) {
		return false
	}
	if err != nil {
		_, _ = fmt.Fprintf(errOut, "lighthouse: level-log: %s\n", oneLine(err))
		return true
	}
	for _, e := range entries {
		dir := filepath.Join(runsDir, e.Name())
		if !e.IsDir() || !levellog.Pending(dir) {
			continue
		}
		if handoverRunLog(ctx, db, repos, dir, e.Name(), errOut) {
			failed = true
		}
	}
	return failed
}

// handoverRunLog hands the run directory dir of session over; see handoverRunLogs.
func handoverRunLog(ctx context.Context, db *sql.DB, repos []repoconfig.Repo, dir, session string, errOut io.Writer) (failed bool) {
	var id int64
	var slug string
	err := db.QueryRowContext(ctx, `SELECT id, repo FROM runs WHERE session_id = ? ORDER BY id DESC LIMIT 1`, session).Scan(&id, &slug)
	if errors.Is(err, sql.ErrNoRows) {
		_, _ = fmt.Fprintf(errOut, "lighthouse: level-log %s: no run with this session in lighthouse.db, left in place\n", dir)
		return true
	}
	if err != nil {
		_, _ = fmt.Fprintf(errOut, "lighthouse: level-log %s: %s\n", dir, oneLine(err))
		return true
	}
	repo, ok := repoBySlug(repos, slug)
	if !ok {
		_, _ = fmt.Fprintf(errOut, "lighthouse: level-log %s: run %d: repo %s is not served by this host, left in place\n", dir, id, slug)
		return true
	}
	if _, err := levellog.Handover(dir, func(e levellog.Entry) error {
		return levellog.Append(repo.Dir, e.Component, e.Line, e.At)
	}); err != nil {
		_, _ = fmt.Fprintf(errOut, "lighthouse: level-log %s: run %d: %s\n", slug, id, oneLine(err))
		return true
	}
	return false
}

// repoBySlug is the repo of repos with slug.
func repoBySlug(repos []repoconfig.Repo, slug string) (repoconfig.Repo, bool) {
	for _, r := range repos {
		if r.Slug == slug {
			return r, true
		}
	}
	return repoconfig.Repo{}, false
}
