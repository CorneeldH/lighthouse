package forge

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	neturl "net/url"
	"strconv"
	"time"
)

// refChecksDepth is how many of the newest commits (or pipelines) of a ref RefChecks looks back.
const refChecksDepth = 20

// Check is one CI check of a pull request. Bucket is pass, fail, pending, skipping or cancel.
// Job is the ID JobLog reads, 0 when the check has no log (a commit status).
// CompletedAt is when the check ended, zero while it runs or when the forge names no time.
type Check struct {
	Name, Bucket, Link string
	Job                int64
	CompletedAt        time.Time
}

// ghCheckBucket maps a check-run to a bucket; a run that is not completed is pending.
func ghCheckBucket(status, conclusion string) string {
	if status != "completed" {
		return "pending"
	}
	switch conclusion {
	case "success", "neutral":
		return "pass"
	case "skipped":
		return "skipping"
	case "cancelled":
		return "cancel"
	default: // failure, timed_out, action_required, startup_failure, stale
		return "fail"
	}
}

// ghStatusBucket maps a commit status state to a bucket.
func ghStatusBucket(state string) string {
	switch state {
	case "success":
		return "pass"
	case "failure", "error":
		return "fail"
	default:
		return "pending"
	}
}

// Checks reads the check-runs and the commit statuses of the head of pull request number, every
// page. Check-runs come first, then statuses.
func (c *GitHub) Checks(ctx context.Context, number int) ([]Check, error) {
	p, err := c.pullHead(ctx, number)
	if err != nil {
		return nil, err
	}
	return c.commitChecks(ctx, p)
}

// commitChecks reads the check-runs and the commit statuses of commit sha, every page.
func (c *GitHub) commitChecks(ctx context.Context, sha string) ([]Check, error) {
	out := []Check{}
	url := c.repoURL("/commits/"+sha+"/check-runs") + "?per_page=100"
	for url != "" {
		var page struct {
			Runs []struct {
				ID          int64     `json:"id"`
				Name        string    `json:"name"`
				Status      string    `json:"status"`
				Conclusion  string    `json:"conclusion"`
				HTMLURL     string    `json:"html_url"`
				CompletedAt time.Time `json:"completed_at"`
			} `json:"check_runs"`
		}
		next, err := c.do(ctx, http.MethodGet, url, nil, &page)
		if err != nil {
			return nil, err
		}
		for _, r := range page.Runs {
			out = append(out, Check{Name: r.Name, Bucket: ghCheckBucket(r.Status, r.Conclusion), Link: r.HTMLURL, Job: r.ID,
				CompletedAt: r.CompletedAt})
		}
		url = next
	}
	url = c.repoURL("/commits/"+sha+"/status") + "?per_page=100"
	for url != "" {
		var page struct {
			Statuses []struct {
				Context   string    `json:"context"`
				State     string    `json:"state"`
				TargetURL string    `json:"target_url"`
				UpdatedAt time.Time `json:"updated_at"`
			} `json:"statuses"`
		}
		next, err := c.do(ctx, http.MethodGet, url, nil, &page)
		if err != nil {
			return nil, err
		}
		for _, s := range page.Statuses {
			ch := Check{Name: s.Context, Bucket: ghStatusBucket(s.State), Link: s.TargetURL}
			if ch.Bucket != "pending" {
				ch.CompletedAt = s.UpdatedAt
			}
			out = append(out, ch)
		}
		url = next
	}
	return out, nil
}

// failedJob is the first check named name with bucket "fail" and a job id, nil when none.
func failedJob(checks []Check, name string) *Check {
	for _, ch := range checks {
		if ch.Name == name && ch.Bucket == "fail" && ch.Job != 0 {
			return &ch
		}
	}
	return nil
}

// RerunJob runs the failed job named job of pull request number again, only while its head is
// still head. The id of a check-run of GitHub Actions is the id of its job. A token without
// "Actions: write", or a check-run of another app, answers 403 or 404: that is the error.
func (c *GitHub) RerunJob(ctx context.Context, number int, head, job string) error {
	cur, err := c.pullHead(ctx, number)
	if err != nil {
		return err
	}
	if cur != head {
		return ErrHeadMoved
	}
	checks, err := c.commitChecks(ctx, head)
	if err != nil {
		return err
	}
	found := failedJob(checks, job)
	if found == nil {
		return fmt.Errorf("forge: no failed job named %q on %s", job, head)
	}
	_, err = c.do(ctx, http.MethodPost, c.repoURL("/actions/jobs/"+strconv.FormatInt(found.Job, 10)+"/rerun"), nil, nil)
	if err != nil {
		return fmt.Errorf("forge: rerun job %q: %w", job, err)
	}
	return nil
}

// finishedCheck is the first check named name that is not pending, nil when there is none.
func finishedCheck(checks []Check, name string) *Check {
	for _, ch := range checks {
		if ch.Name == name && ch.Bucket != "pending" {
			return &ch
		}
	}
	return nil
}

// RefChecks reads the newest finished check named name on ref: it walks back over the last 20
// commits of ref until one carries a check of that name in an end state. A pending check, or a
// commit without that check, does not count; nil, nil when no commit has one. A failing read is
// an error.
func (c *GitHub) RefChecks(ctx context.Context, ref, name string) (*Check, error) {
	if err := c.configured(); err != nil {
		return nil, err
	}
	var commits []struct {
		SHA string `json:"sha"`
	}
	q := "?per_page=" + strconv.Itoa(refChecksDepth) + "&sha=" + neturl.QueryEscape(ref)
	if _, err := c.do(ctx, http.MethodGet, c.repoURL("/commits")+q, nil, &commits); err != nil {
		return nil, err
	}
	for _, cm := range commits {
		checks, err := c.commitChecks(ctx, cm.SHA)
		if err != nil {
			return nil, err
		}
		if ch := finishedCheck(checks, name); ch != nil {
			return ch, nil
		}
	}
	return nil, nil
}

// pathSet collects paths in order of first appearance; an empty path is skipped.
type pathSet struct {
	seen  map[string]bool
	paths []string
}

func newPathSet() *pathSet { return &pathSet{seen: map[string]bool{}, paths: []string{}} }

func (s *pathSet) add(paths ...string) {
	for _, p := range paths {
		if p != "" && !s.seen[p] {
			s.seen[p] = true
			s.paths = append(s.paths, p)
		}
	}
}

// ghMaxPRFiles is the number of files after which GitHub's file list of a pull request is cut off.
const ghMaxPRFiles = 3000

// ghChangedFile is one file of a pull request in GitHub's REST shape.
type ghChangedFile struct {
	Filename         string `json:"filename"`
	PreviousFilename string `json:"previous_filename"`
}

// ChangeFiles lists the paths of the diff of pull request number, every page. A renamed file
// counts under both its new and its old path, so a move out of a code directory never looks like
// a change of the new place only. GitHub lists at most 3000 files of a pull request and cuts a
// larger diff off silently; a list that reaches that cap is an error, never a truncated answer.
func (c *GitHub) ChangeFiles(ctx context.Context, number int) ([]string, error) {
	files, err := c.changedFiles(ctx, number)
	if err != nil {
		return nil, err
	}
	out := newPathSet()
	for _, f := range files {
		out.add(f.Filename, f.PreviousFilename)
	}
	return out.paths, nil
}

// ChangedPaths is ChangeFiles with a renamed file under its new path only; a deleted file is
// listed under its old path, the only one it has.
func (c *GitHub) ChangedPaths(ctx context.Context, number int) ([]string, error) {
	files, err := c.changedFiles(ctx, number)
	if err != nil {
		return nil, err
	}
	out := newPathSet()
	for _, f := range files {
		out.add(f.Filename)
	}
	return out.paths, nil
}

// changedFiles reads every page of the files of pull request number and refuses a list at the cap.
func (c *GitHub) changedFiles(ctx context.Context, number int) ([]ghChangedFile, error) {
	if err := c.configured(); err != nil {
		return nil, err
	}
	var all []ghChangedFile
	url := c.repoURL("/pulls/"+strconv.Itoa(number)+"/files") + "?per_page=100"
	for url != "" {
		var page []ghChangedFile
		next, err := c.do(ctx, http.MethodGet, url, nil, &page)
		if err != nil {
			return nil, err
		}
		all = append(all, page...)
		url = next
	}
	if len(all) >= ghMaxPRFiles {
		return nil, fmt.Errorf("forge: pull request #%d lists %d files, the cap of GitHub's file list: the diff may be cut off", number, len(all))
	}
	return all, nil
}

// pullHead is the head sha of pull request number.
func (c *GitHub) pullHead(ctx context.Context, number int) (string, error) {
	if err := c.configured(); err != nil {
		return "", err
	}
	var p struct {
		Head struct {
			SHA string `json:"sha"`
		} `json:"head"`
	}
	if _, err := c.do(ctx, http.MethodGet, c.repoURL("/pulls/"+strconv.Itoa(number)), nil, &p); err != nil {
		return "", err
	}
	if p.Head.SHA == "" {
		return "", fmt.Errorf("forge: pull request #%d has no head sha", number)
	}
	return p.Head.SHA, nil
}

// JobLog reads the log of a check-run's job; the redirect to the log storage is followed.
// Neither hop goes through the ETag cache (uncached).
func (c *GitHub) JobLog(ctx context.Context, job int64) (string, error) {
	if err := c.configured(); err != nil {
		return "", err
	}
	var raw []byte
	if _, err := c.do(uncached(ctx), http.MethodGet, c.repoURL("/actions/jobs/"+strconv.FormatInt(job, 10)+"/logs"), nil, &raw); err != nil {
		var se *httpStatusError
		if errors.As(err, &se) && se.Code == http.StatusNotFound {
			return "", fmt.Errorf("%w %d", ErrNoJobLog, job)
		}
		return "", err
	}
	return string(raw), nil
}
