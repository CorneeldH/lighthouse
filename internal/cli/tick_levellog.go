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

	"github.com/CorneeldH/lighthouse/internal/coconut"
	"github.com/CorneeldH/lighthouse/internal/levellog"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/store"
)

// handoverRunLogs moves the logbook that the hooks of a controller run wrote in its run
// directory (<state>/runs/<session>/level-log.jsonl) to the logbook of its repo on this host,
// with the original moments (levellog.Handover). It scans every run directory, not only the runs
// collectRefs offers, so a run that is no longer due still gets its half-moved file finished, and
// it does not need the transcript. The repo follows from the run of the session in lighthouse.db,
// matched on the slug of repos. A run directory whose session has no run, or whose repo this host
// does not serve, is left in place with a line naming the directory and the reason; a handover
// error gets a line with the run id and the reason. Each such line sets failed; the other run
// directories go on. The run logbook beside it (gate-runs.jsonl) moves the same way
// (levellog.HandoverRuns), but is only a measurement: a line about it alone never sets failed.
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
		if !e.IsDir() || (!levellog.Pending(dir) && !levellog.PendingRuns(dir)) {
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
	id, repo, err := runRepo(ctx, db, repos, session)
	if err != nil {
		_, _ = fmt.Fprintf(errOut, "lighthouse: level-log %s: %s\n", dir, oneLine(err))
		return levellog.Pending(dir)
	}
	if _, err := levellog.Handover(dir, func(e levellog.Entry) error {
		return levellog.Append(repo.Dir, e.Component, e.Line, e.At)
	}); err != nil {
		_, _ = fmt.Fprintf(errOut, "lighthouse: level-log %s: run %d: %s\n", repo.Slug, id, oneLine(err))
		failed = true
	}
	if err := handoverGateRuns(dir, repo.Dir); err != nil {
		_, _ = fmt.Fprintf(errOut, "lighthouse: gate-runs %s: run %d: %s\n", repo.Slug, id, oneLine(err))
	}
	return failed
}

// handoverGateRuns hands the run lines in the run directory dir over to the run logbook of the
// repository at root.
func handoverGateRuns(dir, root string) error {
	if !levellog.PendingRuns(dir) {
		return nil
	}
	path, err := levellog.RunsPath(root)
	if err != nil {
		return err
	}
	_, err = levellog.HandoverRuns(dir, func(e levellog.RunEntry) error {
		return levellog.AppendRunFile(path, e)
	})
	return err
}

// runRepo is the newest run of session and its repo among repos. Without one the error says why
// the run directory is left in place.
func runRepo(ctx context.Context, db *sql.DB, repos []repoconfig.Repo, session string) (id int64, repo repoconfig.Repo, err error) {
	var slug string
	err = db.QueryRowContext(ctx, `SELECT id, repo FROM runs WHERE session_id = ? ORDER BY id DESC LIMIT 1`, session).Scan(&id, &slug)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, repo, errors.New("no run with this session in lighthouse.db, left in place")
	}
	if err != nil {
		return 0, repo, err
	}
	repo, ok := repoBySlug(repos, slug)
	if !ok {
		return id, repo, fmt.Errorf("run %d: repo %s is not served by this host, left in place", id, slug)
	}
	return id, repo, nil
}

// foldRepoRuns folds the run logbook of each repo into db (foldGateRuns). A failure is one line
// and nothing more: it never turns the tick red. A directory without .git is no checkout: no hook
// can have written a logbook for it, so there is nothing to fold or report.
func foldRepoRuns(ctx context.Context, db *sql.DB, repos []repoconfig.Repo, errOut io.Writer) {
	for _, repo := range repos {
		if _, err := os.Lstat(filepath.Join(repo.Dir, ".git")); errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if line := foldGateRuns(ctx, &store.Store{DB: db}, repo.Dir); line != "" {
			_, _ = fmt.Fprintf(errOut, "lighthouse: %s: %s\n", repo.Slug, line)
		}
	}
}

// foldGateRuns folds the run logbook of the repository at root into st, under the key the coconut
// audit reads (coconut.RepoKey). It returns the one line to report, "" when there is none.
func foldGateRuns(ctx context.Context, st *store.Store, root string) string {
	if _, err := levellog.FoldRuns(ctx, root, coconut.RepoKey(ctx, root), st); err != nil {
		return "gate-runs: " + oneLine(err)
	}
	return ""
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
