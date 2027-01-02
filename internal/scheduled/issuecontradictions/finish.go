package issuecontradictions

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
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

// maxBody is the limit, in characters, of the body of the decision issue, marker included:
// under the 65536 of GitHub.
const maxBody = 60000

// dateLayout is the layout of the date of a run in the comment title.
const dateLayout = "2006-01-02"

// reference is the decision issue the rejections of a result are held against: the oldest open
// one, or without one the last closed one. body is "" when there is neither.
type reference struct {
	body     string
	open     bool
	marker   scheduled.Marker
	openNums []int
}

// liveReference reads the reference decision issue from the forge, its body fetched again.
func liveReference(ctx context.Context, env scheduled.Env) (reference, error) {
	var ref reference
	label := env.Repo.Labels.NeedsSession
	open, err := scheduled.FindDecisionIssue(ctx, env.Forge, Name, label, "open")
	if err != nil {
		return ref, err
	}
	for _, is := range open {
		ref.openNums = append(ref.openNums, is.Number)
	}
	pick, found := forge.Issue{}, len(open) > 0
	if found {
		pick, ref.open = open[0], true
	} else {
		closed, err := scheduled.FindDecisionIssue(ctx, env.Forge, Name, label, "closed")
		if err != nil {
			return ref, err
		}
		if found = len(closed) > 0; found {
			pick = slices.MaxFunc(closed, func(a, b forge.Issue) int {
				return cmp.Or(a.ClosedAt.Compare(b.ClosedAt), cmp.Compare(a.Number, b.Number))
			})
		}
	}
	if !found {
		return ref, nil
	}
	live, err := env.Forge.Issue(ctx, pick.Number)
	if err != nil {
		return ref, fmt.Errorf("read decision issue #%d: %w", pick.Number, err)
	}
	ref.body = live.Body
	ref.marker, _ = scheduled.ParseMarker(live.Body)
	return ref, nil
}

// reading is what Check and Finish hold a result against, all read from the forge again: the
// reference decision issue and the fingerprint of every issue the result or the machine block
// of the reference names.
type reading struct {
	res     result
	ref     reference
	current map[int]string
}

// issueReader reads each issue from the forge once.
type issueReader struct {
	f    forge.Forge
	seen map[int]forge.Issue
}

func (r *issueReader) issue(ctx context.Context, n int) (forge.Issue, error) {
	if is, ok := r.seen[n]; ok {
		return is, nil
	}
	is, err := r.f.Issue(ctx, n)
	if err != nil {
		return is, fmt.Errorf("read #%d: %w", n, err)
	}
	r.seen[n] = is
	return is, nil
}

// read parses the result file of dir and holds every quote against its issue as the forge has
// it now, cut as the corpus cuts it; the corpus is never read.
func read(ctx context.Context, env scheduled.Env, dir string) (reading, error) {
	b, err := readResult(dir)
	if err != nil {
		return reading{}, err
	}
	res, err := parseResult(b)
	if err != nil {
		return reading{}, err
	}
	ref, err := liveReference(ctx, env)
	if err != nil {
		return reading{}, err
	}
	rd := reading{res: res, ref: ref, current: map[int]string{}}
	r := &issueReader{f: env.Forge, seen: map[int]forge.Issue{}}
	var errs []error
	for i, c := range res.Candidates {
		for _, q := range c.Issues {
			errs = append(errs, rd.quoteError(ctx, r, i, q))
		}
	}
	errs = append(errs, rd.storedIssues(ctx, r)...)
	return rd, errors.Join(errs...)
}

// storedIssues records the fingerprint of every issue the machine block of the reference names,
// also those of rows no box ticks yet: a box ticked between Check and Finish is then still judged.
// An issue that is gone (404, 410) gets no fingerprint, so its rows count as changed and end; an
// issue the result names is read before, and a gone one there is an error.
func (rd reading) storedIssues(ctx context.Context, r *issueReader) []error {
	var errs []error
	for _, n := range parseFingerprints(rd.ref.body).numbers() {
		is, err := r.issue(ctx, n)
		switch {
		case err == nil:
			rd.current[n] = IssueFingerprint(is)
		case !forge.IsGone(err):
			errs = append(errs, err)
		}
	}
	return errs
}

// quoteError is nil when q names an open issue other than a decision issue, and its quote is
// literally in that issue as the corpus would show it. It records the fingerprint of the issue.
func (rd reading) quoteError(ctx context.Context, r *issueReader, i int, q quoted) error {
	is, err := r.issue(ctx, q.Number)
	if err != nil {
		return fmt.Errorf("candidate %d: %w", i+1, err)
	}
	switch {
	case is.State != "open":
		return fmt.Errorf("candidate %d: #%d is not open", i+1, q.Number)
	case isDecisionIssue(is) || slices.Contains(rd.ref.openNums, q.Number):
		return fmt.Errorf("candidate %d: #%d is the decision issue", i+1, q.Number)
	}
	rd.current[q.Number] = IssueFingerprint(is)
	ci, err := corpusIssueOf(ctx, r.f, is)
	if err != nil {
		return fmt.Errorf("candidate %d: %w", i+1, err)
	}
	if !quoteIn(ci, q.Quote) {
		return fmt.Errorf("candidate %d: the quote of #%d is not in its title, body or last comments", i+1, q.Number)
	}
	return nil
}

// Check implements scheduled.Job. Its authority is the work tree and the forge, never the
// corpus: the result is the only changed path, holds no secret, parses, quotes every issue it
// names literally as the forge has it now, and fits the body limit.
func (j *Job) Check(ctx context.Context, env scheduled.Env, dir string) error {
	if !j.bound {
		return errUnbound
	}
	if env.Forge == nil {
		return fmt.Errorf("%s: the repo has no forge", Name)
	}
	paths, err := changedPaths(ctx, env, dir)
	if err != nil {
		return err
	}
	if len(paths) != 1 || paths[0] != resultPath {
		return fmt.Errorf("want exactly one file, %s; changed: %s", resultPath, strings.Join(paths, ", "))
	}
	// The secret scan after Finish never sees this file: it is not committed.
	if findings := scheduled.ScanSecrets(dir, []string{resultPath}); len(findings) > 0 {
		return fmt.Errorf("secret scan: %s", strings.Join(findings, "; "))
	}
	rd, err := read(ctx, env, dir)
	if err != nil {
		return err
	}
	content, _ := compose(rd.res, rd.ref.body, rd.current)
	m := scheduled.Marker{Kind: Name, Version: 1, Run: cmp.Or(runID(env), runIDAt(env.Now)),
		First: env.Now.Format(dateLayout), Scans: rd.ref.marker.Scans + 1, Fingerprint: strings.Repeat("0", 64)}
	if n := utf8.RuneCountInString(m.String() + "\n\n\n" + content); n > maxBody {
		return fmt.Errorf("the decision issue body would be %d characters, the limit is %d", n, maxBody)
	}
	return nil
}

// removeResult removes the result file of dir; a missing file is fine.
func removeResult(dir string) error {
	if err := os.Remove(filepath.Join(dir, resultPath)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return safefs.FileErr(resultPath, err)
	}
	return nil
}

// Finish implements scheduled.Job, and is the only forge writer of the job: it writes the
// decision issue and nothing else. It removes the result file on every route, so Postcheck has
// nothing to commit. It posts nothing when the open decision issue already carries this run (the
// helper sees that), or
// when there is no open decision issue and no candidate comes back: the fingerprint of the round
// is then the Head of this run, where the next Gate reads it. On an update the helper re-reads
// the live body: a box ticked there after Check stays ticked.
func (j *Job) Finish(ctx context.Context, env scheduled.Env, dir string, v scheduled.Verdict) (err error) {
	defer func() {
		if rmErr := removeResult(dir); rmErr != nil && err == nil {
			err = rmErr
		}
	}()
	if err := j.ready(env, v); err != nil {
		return err
	}
	rd, err := read(ctx, env, dir)
	if err != nil {
		return err
	}
	content, fresh := compose(rd.res, rd.ref.body, rd.current)
	if !rd.ref.open && fresh == 0 {
		return nil
	}
	p, err := j.publish(env, v, rd)
	if err != nil {
		return err
	}
	// content is the body of a new issue, composed against the reference; an update composes again
	// in Merge, against the live body the helper re-reads, so a box ticked after Check stays.
	p.Body = content
	_, err = scheduled.PublishDecisionIssue(ctx, env.Forge, p)
	return err
}

// ready fails a Finish that cannot publish: unbound, no forge, no run id or no decision label.
func (j *Job) ready(env scheduled.Env, v scheduled.Verdict) error {
	switch {
	case !j.bound:
		return errUnbound
	case env.Forge == nil:
		return fmt.Errorf("%s: the repo has no forge", Name)
	case v.RunID == "":
		return fmt.Errorf("%s: the verdict has no run id", Name)
	case env.Repo.Labels.NeedsSession == "":
		return fmt.Errorf("%s: labels.needs_session is not set", Name)
	}
	return nil
}

// publish is the decision issue write of run v, without its Body. The fingerprint of the round is
// v.Head, the one Gate measured: the next Gate compares against it.
func (j *Job) publish(env scheduled.Env, v scheduled.Verdict, rd reading) (scheduled.Publish, error) {
	h, err := lhconfig.LoadHeadingsFile(filepath.Join(env.Dir, ".lighthouse", "headings.toml"))
	if err != nil {
		return scheduled.Publish{}, fmt.Errorf("headings: %w", err)
	}
	candidates, err := h.Heading("scan_candidates", env.Repo.Language)
	if err != nil {
		return scheduled.Publish{}, err
	}
	of, err := h.Heading("scan_of", env.Repo.Language)
	if err != nil {
		return scheduled.Publish{}, err
	}
	return scheduled.Publish{
		Kind:         Name,
		Title:        Name + ": " + candidates,
		Label:        env.Repo.Labels.NeedsSession,
		ExtraLabels:  slices.Clone(j.cfg.labels),
		Run:          v.RunID,
		Fingerprint:  v.Head,
		Now:          env.Now,
		MaxBody:      maxBody,
		Merge:        func(live string) string { c, _ := compose(rd.res, live, rd.current); return c },
		CommentTitle: of + " " + runDate(rd.ref.marker),
	}, nil
}

// runDate is the date of the run of m, else its first date.
func runDate(m scheduled.Marker) string {
	if t, err := time.Parse(runIDLayout, strings.TrimPrefix(m.Run, runIDPrefix)); err == nil {
		return t.Format(dateLayout)
	}
	return m.First
}
