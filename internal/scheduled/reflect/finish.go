package reflect

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/scheduled"
	"github.com/CorneeldH/lighthouse/internal/scheduled/safefs"
)

const keyTitle = "reflect_title"

// errNoForge and errNoLabel are the errors of every step that needs the forge, or the label of
// the decision issue, of a repo without one.
var (
	errNoForge = fmt.Errorf("%s: the repo has no forge", Name)
	errNoLabel = fmt.Errorf("%s: labels.needs_session is not set", Name)
)

// openRecord is the verdict of the open run row of this schedule in env.History; ok is false
// without one. Cleanup and Check get no Verdict, so they read what the gate recorded there.
func openRecord(env scheduled.Env) (v scheduled.Verdict, ok bool) {
	for _, row := range env.History {
		if !row.Open || row.Schedule != env.Schedule.Name {
			continue
		}
		if rec, err := scheduled.DecodeRecord(row.Verdict); err == nil {
			v, ok = rec.Verdict, true
		}
	}
	return v, ok
}

// openMarker is the marker of the oldest open reflect issue; ok is false without one.
func openMarker(ctx context.Context, env scheduled.Env) (m scheduled.Marker, ok bool, err error) {
	switch {
	case env.Forge == nil:
		return m, false, errNoForge
	case env.Repo.Labels.NeedsSession == "":
		return m, false, errNoLabel
	}
	open, err := scheduled.FindDecisionIssue(ctx, env.Forge, Name, env.Repo.Labels.NeedsSession, "open")
	if err != nil || len(open) == 0 {
		return m, false, err
	}
	m, _ = scheduled.ParseMarker(open[0].Body)
	return m, true, nil
}

// publishedBy reports whether the open reflect issue carries run in its marker.
func publishedBy(ctx context.Context, env scheduled.Env, run string) (bool, error) {
	if run == "" {
		return false, nil
	}
	m, ok, err := openMarker(ctx, env)
	return ok && m.Run == run, err
}

// resultShown is nil when git status shows a non-blank result file in dir.
func resultShown(ctx context.Context, env scheduled.Env, dir string) error {
	paths, err := changedPaths(ctx, env, dir)
	if err != nil {
		return err
	}
	if !slices.Contains(paths, resultRel) {
		return fmt.Errorf("%s: git status does not show it (missing or ignored)", resultRel)
	}
	b, err := readResult(dir)
	if err != nil {
		return err
	}
	if strings.TrimSpace(string(b)) == "" {
		return fmt.Errorf("%s: is empty", resultRel)
	}
	return nil
}

// resultOrPublished is nil when dir shows a result, or when the open reflect issue already
// carries the run of the open run row: an earlier Postcheck of the run published and removed it.
func resultOrPublished(ctx context.Context, env scheduled.Env, dir string) error {
	missing := resultShown(ctx, env, dir)
	if missing == nil {
		return nil
	}
	v, _ := openRecord(env)
	published, err := publishedBy(ctx, env, v.RunID)
	if err != nil {
		return fmt.Errorf("%w; the reflect issue could not be read: %w", missing, err)
	}
	if published {
		return nil
	}
	return missing
}

// removeResult removes the result file of dir; a missing file is fine.
func removeResult(dir string) error {
	if err := os.Remove(filepath.Join(dir, resultRel)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return safefs.FileErr(resultRel, err)
	}
	return nil
}

// open reports whether the result leaves a human anything to decide: a candidate or a lesson
// without a decision.
func (r Result) open() bool {
	return slices.ContainsFunc(r.Candidates, func(c Candidate) bool { return !c.Rejected }) ||
		slices.ContainsFunc(r.Lessons, func(l Lesson) bool { return !l.decided() })
}

// merge is the content of an update: the checked body, with every tick of the live issue, also
// one set after Check.
func (r Result) merge(live string) string {
	parsed, _ := parseBody(live, r.labels)
	candidates, lessons := parsed.rejected()
	return r.WithCheckboxes(candidates, lessons)
}

// roundDate is the date of the round of run id, else until, else first.
func roundDate(prev scheduled.Marker) string {
	if t, err := time.Parse(runIDLayout, strings.TrimPrefix(prev.Run, Name+"-")); err == nil {
		return t.Format(time.DateOnly)
	}
	if prev.Until != "" {
		return prev.Until
	}
	return prev.First
}

// Finish implements scheduled.Job: it publishes the checked result through
// scheduled.PublishDecisionIssue, its marker carrying the end of the window, and removes the
// result file on every route, so Postcheck has nothing to commit and the run ends done without a
// PR. It posts nothing when there is neither an open reflect issue nor anything to decide; the
// window still moves on then, through the window the gate recorded in the run row. An open issue
// that already carries this run gets nothing either (PublishDecisionIssue). On an update the live body is read again: a box
// ticked there after Check stays ticked.
func (j *Job) Finish(ctx context.Context, env scheduled.Env, dir string, v scheduled.Verdict) (err error) {
	defer func() {
		if rmErr := removeResult(dir); rmErr != nil && err == nil {
			err = rmErr
		}
	}()
	if !j.bound {
		return errUnbound
	}
	if v.RunID == "" {
		return fmt.Errorf("%s: the verdict has no run id", Name)
	}
	prev, isOpen, err := openMarker(ctx, env)
	if err != nil {
		return err
	}
	res, refs, rd, err := j.settle(ctx, env, dir)
	if err != nil || (!isOpen && !res.open()) {
		return err
	}
	res.render(refs)
	p, err := j.publishOf(ctx, env, dir, res, rd)
	if err != nil {
		return err
	}
	p.Run, p.CommentTitle = v.RunID, p.Title+" ("+roundDate(prev)+")"
	_, err = scheduled.PublishDecisionIssue(ctx, env.Forge, p)
	return err
}

// publishOf is the publication of res but its run and comment title: the title from the
// headings, the labels, the base and the until of round rd.
func (j *Job) publishOf(ctx context.Context, env scheduled.Env, dir string, res Result, rd round) (scheduled.Publish, error) {
	h, err := loadHeadings(env)
	if err != nil {
		return scheduled.Publish{}, err
	}
	title, err := h.Heading(keyTitle, env.Repo.Language)
	if err != nil {
		return scheduled.Publish{}, err
	}
	base, err := git(ctx, env, dir, "rev-parse", "HEAD")
	if err != nil {
		return scheduled.Publish{}, err
	}
	return scheduled.Publish{
		Kind:        Name,
		Title:       Name + ": " + title,
		Label:       env.Repo.Labels.NeedsSession,
		ExtraLabels: slices.Clone(j.cfg.labels),
		Base:        strings.TrimSpace(base),
		Until:       rd.until.Format(time.DateOnly),
		Now:         env.Now,
		Body:        res.Body,
		MaxBody:     maxBody,
		Merge:       res.merge,
	}, nil
}
