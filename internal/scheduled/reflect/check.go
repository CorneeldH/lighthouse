package reflect

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	lhconfig "github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/scheduled"
	"github.com/CorneeldH/lighthouse/internal/scheduled/safefs"
)

// maxBody is the limit, in characters, of the body of the reflect issue, marker included.
const maxBody = 60000

// round is the window of the run Check judges, as Gate recorded it in the open run row.
type round struct {
	run                          string
	newFrom, lookbackFrom, until time.Time
}

// openRound reads the window of the open run row of this schedule. It is never recomputed: a
// later Now would move the window under the ids the agent chose.
func openRound(env scheduled.Env) (round, error) {
	v, _ := openRecord(env)
	w, run := v.Window, v.RunID
	if w == nil {
		return round{}, fmt.Errorf("%s: the open run row has no window", Name)
	}
	n, errN := time.Parse(time.RFC3339, w.NewFrom)
	l, errL := time.Parse(time.RFC3339, w.LookbackFrom)
	u, errU := time.Parse(time.RFC3339, w.Until)
	if err := errors.Join(errN, errL, errU); err != nil {
		return round{}, fmt.Errorf("%s: window of the run: %w", Name, err)
	}
	return round{run: run, newFrom: n, lookbackFrom: l, until: u}, nil
}

// changedPaths are the paths of dir that git status shows against HEAD: tracked changes,
// deletions included, and untracked files that are not ignored.
func changedPaths(ctx context.Context, env scheduled.Env, dir string) ([]string, error) {
	diff, err := git(ctx, env, dir, "diff", "--name-only", "-z", "--no-renames", "--no-ext-diff", "--no-textconv", "HEAD", "--")
	if err != nil {
		return nil, err
	}
	others, err := git(ctx, env, dir, "ls-files", "-z", "--others", "--exclude-standard")
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, p := range strings.Split(diff+others, "\x00") {
		if p != "" && !slices.Contains(paths, p) {
			paths = append(paths, p)
		}
	}
	return paths, nil
}

// readResult reads the result file of dir; a symlink or anything but a regular file is an error.
func readResult(dir string) ([]byte, error) {
	info, err := safefs.Stat(dir, resultRel)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s: is not a regular file", resultRel)
	}
	b, err := os.ReadFile(filepath.Join(dir, resultRel))
	if err != nil {
		return nil, safefs.FileErr(resultRel, err)
	}
	return b, nil
}

// loadHeadings is the headings table of the target repository in env.Dir, never of the cwd.
func loadHeadings(env scheduled.Env) (headings, error) {
	h, err := lhconfig.LoadHeadingsFile(filepath.Join(env.Dir, ".lighthouse", "headings.toml"))
	if err != nil {
		return nil, fmt.Errorf("headings: %w", err)
	}
	return h, nil
}

// readChecked is the parsed result of dir, after the checks on the work tree: it is the only
// changed path, holds no secret and parses against the headings of the repo.
func (j *Job) readChecked(ctx context.Context, env scheduled.Env, dir string) (Result, headings, error) {
	if !j.bound {
		return Result{}, nil, errUnbound
	}
	if env.Forge == nil {
		return Result{}, nil, errNoForge
	}
	paths, err := changedPaths(ctx, env, dir)
	if err != nil {
		return Result{}, nil, err
	}
	if len(paths) != 1 || paths[0] != resultRel {
		return Result{}, nil, fmt.Errorf("want exactly one file, %s; changed: %s", resultRel, strings.Join(paths, ", "))
	}
	// The secret scan after Finish never sees this file: it is not committed.
	if findings := scheduled.ScanSecrets(dir, []string{resultRel}); len(findings) > 0 {
		return Result{}, nil, fmt.Errorf("secret scan: %s", strings.Join(findings, "; "))
	}
	h, err := loadHeadings(env)
	if err != nil {
		return Result{}, nil, err
	}
	b, err := readResult(dir)
	if err != nil {
		return Result{}, nil, err
	}
	res, err := parseResult(b, h)
	return res, h, err
}

// references are the live reflect issues the decisions of a result are held against: the oldest
// open one, whose lessons a result carries, and the last closed one, whose decided lessons do not
// return without new evidence. A missing issue is an empty Result with number 0.
type references struct {
	open, closed     Result
	openNr, closedNr int
	openMarker       scheduled.Marker
}

func liveReferences(ctx context.Context, env scheduled.Env, lb labels) (references, error) {
	var refs references
	open, closed, err := liveIssues(ctx, env)
	if err != nil {
		return refs, err
	}
	refs.open, _ = parseBody(open.Body, lb)
	refs.closed, _ = parseBody(closed.Body, lb)
	refs.openNr, refs.closedNr = open.Number, closed.Number
	refs.openMarker, _ = scheduled.ParseMarker(open.Body)
	return refs, nil
}

// liveIssues are the oldest open reflect issue and the one closed last, each with its body
// fetched again; the zero issue for one that does not exist. Check and Stage read the same pair.
func liveIssues(ctx context.Context, env scheduled.Env) (open, closed forge.Issue, err error) {
	label := env.Repo.Labels.NeedsSession
	if label == "" {
		return open, closed, errNoLabel
	}
	open, err = liveIssue(ctx, env, label, "open", func(is []forge.Issue) forge.Issue { return is[0] })
	if err != nil {
		return open, closed, err
	}
	closed, err = liveIssue(ctx, env, label, "closed", func(is []forge.Issue) forge.Issue {
		return slices.MaxFunc(is, func(a, b forge.Issue) int { return a.ClosedAt.Compare(b.ClosedAt) })
	})
	return open, closed, err
}

// liveIssue is the reflect issue pick chooses among those in state, its body fetched again; the
// zero issue when there is none.
func liveIssue(ctx context.Context, env scheduled.Env, label, state string, pick func([]forge.Issue) forge.Issue) (forge.Issue, error) {
	list, err := scheduled.FindDecisionIssue(ctx, env.Forge, Name, label, state)
	if err != nil || len(list) == 0 {
		return forge.Issue{}, err
	}
	nr := pick(list).Number
	is, err := env.Forge.Issue(ctx, nr)
	if err != nil {
		return forge.Issue{}, fmt.Errorf("read reflect issue #%d: %w", nr, err)
	}
	return is, nil
}

// keptDecisions reports each decision of the open issue the result loses: a ticked candidate or
// lesson that is not ticked, a lesson whose `→ #<nr>` is gone.
func keptDecisions(res Result, refs references) []error {
	var errs []error
	candidates, _ := res.rejected()
	for _, c := range refs.open.Candidates {
		if c.Rejected && !candidates[c.Key] {
			errs = append(errs, fmt.Errorf("candidate `%s` is rejected in #%d, but not in the result", c.Key, refs.openNr))
		}
	}
	for _, l := range refs.open.Lessons {
		got, _ := res.lesson(l.Key)
		if l.Rejected && !got.Rejected {
			errs = append(errs, fmt.Errorf("lesson `%s` is rejected in #%d, but not in the result", l.Key, refs.openNr))
		}
		if l.Issue != 0 && got.Issue != l.Issue {
			errs = append(errs, fmt.Errorf("lesson `%s` points to → #%d in #%d, but not in the result", l.Key, l.Issue, refs.openNr))
		}
	}
	return errs
}

// reintroduced reports each new lesson that was decided in the last closed issue and gives no
// new evidence.
func reintroduced(res Result, refs references) []error {
	var errs []error
	for _, l := range res.Lessons {
		if _, carried := refs.open.lesson(l.Key); carried || l.Again {
			continue
		}
		prev, ok := refs.closed.lesson(l.Key)
		if !ok || !prev.decided() {
			continue
		}
		how := "was rejected"
		if !prev.Rejected {
			how = fmt.Sprintf("became → #%d", prev.Issue)
		}
		errs = append(errs, fmt.Errorf("lesson `%s` %s in #%d: leave it out, or give new evidence (%s …)",
			l.Key, how, refs.closedNr, res.labels[keyAgain][0]))
	}
	return errs
}

// findingRef is one row of findings that an id names.
type findingRef struct {
	repo string
	traj int64
	at   time.Time
}

// lookupFinding is every corpus finding whose source_id is id, of any repo.
func lookupFinding(ctx context.Context, db *sql.DB, id string) ([]findingRef, error) {
	rows, err := db.QueryContext(ctx, `SELECT t.repo, f.trajectory_id, f.recorded_at FROM findings f
		JOIN trajectories t ON t.id = f.trajectory_id WHERE f.source_id = ? AND f.component IN `+findingComponents, id)
	if err != nil {
		return nil, fmt.Errorf("%s: finding %s: %w", Name, id, err)
	}
	defer func() { _ = rows.Close() }()
	var out []findingRef
	for rows.Next() {
		var f findingRef
		var at string
		if err := rows.Scan(&f.repo, &f.traj, &at); err != nil {
			return nil, fmt.Errorf("%s: finding %s: %w", Name, id, err)
		}
		if f.at, err = time.Parse(time.RFC3339, at); err == nil {
			out = append(out, f)
		}
	}
	return out, rows.Err()
}

// pickFinding is the finding of id a new lesson may name: of this repo and in the lookback.
func pickFinding(id string, refs []findingRef, repo string, rd round) (findingRef, error) {
	if len(refs) == 0 {
		return findingRef{}, fmt.Errorf("finding %s does not exist", id)
	}
	mine := slices.DeleteFunc(slices.Clone(refs), func(f findingRef) bool { return f.repo != repo })
	if len(mine) == 0 {
		return findingRef{}, fmt.Errorf("finding %s belongs to another repo", id)
	}
	for _, f := range mine {
		if !f.at.Before(rd.lookbackFrom) && !f.at.After(rd.until) {
			return f, nil
		}
	}
	return findingRef{}, fmt.Errorf("finding %s is outside the lookback (%s to %s)", id,
		rd.lookbackFrom.Format(time.DateOnly), rd.until.Format(time.DateOnly))
}

// newLessonErrors holds a new lesson to the database: every id exists, is of this repo and in the
// lookback, the ids come from at least min_trajectories trajectories, and one of them is new.
func (j *Job) newLessonErrors(ctx context.Context, env scheduled.Env, l Lesson, rd round) []error {
	if env.DB == nil {
		return []error{fmt.Errorf("lesson `%s`: no database to check its findings against", l.Key)}
	}
	var errs []error
	trajectories := map[int64]bool{}
	fresh := false
	for _, id := range l.IDs {
		refs, err := lookupFinding(ctx, env.DB, id)
		if err != nil {
			return append(errs, err)
		}
		f, err := pickFinding(id, refs, env.Repo.Slug, rd)
		if err != nil {
			errs = append(errs, fmt.Errorf("lesson `%s`: %w", l.Key, err))
			continue
		}
		trajectories[f.traj] = true
		fresh = fresh || !f.at.Before(rd.newFrom)
	}
	if n := len(trajectories); n < j.cfg.minTrajectories {
		errs = append(errs, fmt.Errorf("lesson `%s`: findings from %d trajectories, want at least %d", l.Key, n, j.cfg.minTrajectories))
	}
	if !fresh {
		errs = append(errs, fmt.Errorf("lesson `%s`: no new finding since %s", l.Key, rd.newFrom.Format(time.DateOnly)))
	}
	return errs
}

// carriedNote is the note of a lesson carried from the open issue: one per id of the issue that
// is no longer in findings for this repo. Without a database no id can be looked up: no note.
func carriedNote(ctx context.Context, env scheduled.Env, ids []string, gone string) (string, error) {
	if env.DB == nil {
		return "", nil
	}
	var notes []string
	for _, id := range ids {
		refs, err := lookupFinding(ctx, env.DB, id)
		if err != nil {
			return "", err
		}
		if !slices.ContainsFunc(refs, func(f findingRef) bool { return f.repo == env.Repo.Slug }) {
			notes = append(notes, fmt.Sprintf(gone, id))
		}
	}
	return strings.Join(notes, " "), nil
}

// checkLessons holds each lesson to its rules. A lesson carried from the open issue keeps the ids
// of the issue and gets a note for an id that is gone; a new lesson is held to the database.
func (j *Job) checkLessons(ctx context.Context, env scheduled.Env, res *Result, refs references, rd round, gone string) error {
	var errs []error
	for i := range res.Lessons {
		l := &res.Lessons[i]
		prev, carried := refs.open.lesson(l.Key)
		if !carried {
			errs = append(errs, j.newLessonErrors(ctx, env, *l, rd)...)
			continue
		}
		note, err := carriedNote(ctx, env, prev.IDs, gone)
		if err != nil {
			return err
		}
		l.IDs, l.Note, l.carried = prev.IDs, note, true
	}
	return errors.Join(errs...)
}

// render sets the body the decision issue gets: the notes, and every tick of the open issue.
func (r *Result) render(refs references) {
	notes := *r
	notes.Body = r.withNotes()
	r.Body = notes.WithCheckboxes(refs.open.rejected())
}

// fitBody checks that the body, with the marker the round writes, fits the issue limit.
func (r Result) fitBody(refs references, rd round, base string, now time.Time) error {
	m := scheduled.Marker{Kind: Name, Version: 1, Run: cmp.Or(rd.run, runIDAt(now)), Base: base,
		First: now.Format(time.DateOnly), Scans: 1, Until: rd.until.Format(time.DateOnly)}
	if refs.openNr != 0 {
		m.First, m.Scans = refs.openMarker.First, refs.openMarker.Scans+1
	}
	if n := utf8.RuneCountInString(m.String() + "\n\n\n" + r.Body); n > maxBody {
		return fmt.Errorf("the reflect issue body would be %d characters, the limit is %d", n, maxBody)
	}
	return nil
}

// settle reads the checked result of dir with the live reflect issues and the round, and holds
// its lessons to their rules: a carried lesson gets the ids of the open issue and its notes. It
// leaves the decisions of the live issues to verify, so Finish never fails on a box a human ticked
// after Check.
func (j *Job) settle(ctx context.Context, env scheduled.Env, dir string) (Result, references, round, error) {
	res, h, err := j.readChecked(ctx, env, dir)
	if err != nil {
		return Result{}, references{}, round{}, err
	}
	rd, err := openRound(env)
	if err != nil {
		return Result{}, references{}, round{}, err
	}
	refs, err := liveReferences(ctx, env, res.labels)
	if err != nil {
		return Result{}, references{}, round{}, err
	}
	gone, err := h.Heading(keyGone, env.Repo.Language)
	if err != nil {
		return Result{}, references{}, round{}, err
	}
	return res, refs, rd, j.checkLessons(ctx, env, &res, refs, rd, gone)
}

// verify is Check with its outcome: the result with the ids and notes of carried lessons, and
// the body the decision issue gets. Its authority is the work tree, the forge and the database,
// never the corpus.
func (j *Job) verify(ctx context.Context, env scheduled.Env, dir string) (Result, error) {
	res, refs, rd, err := j.settle(ctx, env, dir)
	if err != nil {
		return Result{}, err
	}
	if err := errors.Join(append(keptDecisions(res, refs), reintroduced(res, refs)...)...); err != nil {
		return Result{}, err
	}
	base, err := git(ctx, env, dir, "rev-parse", "HEAD")
	if err != nil {
		return Result{}, err
	}
	res.render(refs)
	return res, res.fitBody(refs, rd, strings.TrimSpace(base), env.Now)
}
