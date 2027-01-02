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

// glJobBucket maps a job status to a bucket; a failed job that may fail passes.
func glJobBucket(status string, allowFailure bool) string {
	switch status {
	case "success":
		return "pass"
	case "failed":
		if allowFailure {
			return "pass"
		}
		return "fail"
	case "skipped", "manual":
		return "skipping"
	case "canceled":
		return "cancel"
	default: // created, waiting_for_resource, preparing, pending, running, scheduled
		return "pending"
	}
}

// glPipeline is a merge request pipeline as GitLab lists it.
type glPipeline struct {
	ID     int    `json:"id"`
	SHA    string `json:"sha"`
	Status string `json:"status"`
	WebURL string `json:"web_url"`
}

// latestMRPipeline is the newest pipeline of merge request number; ID 0 when it has none.
func (g *GitLab) latestMRPipeline(ctx context.Context, number int) (glPipeline, error) {
	pipelines, err := getAll[glPipeline](ctx, g, g.projectPath("/merge_requests/"+strconv.Itoa(number)+"/pipelines"), nil)
	if err != nil {
		return glPipeline{}, err
	}
	var latest glPipeline
	for _, p := range pipelines {
		if p.ID > latest.ID {
			latest = p
		}
	}
	return latest, nil
}

// Checks reads the jobs of the newest pipeline of merge request number. A merge request without
// a pipeline has no checks; a newest pipeline without jobs that did not succeed is one check
// named "pipeline".
func (g *GitLab) Checks(ctx context.Context, number int) ([]Check, error) {
	if err := g.configured(); err != nil {
		return nil, err
	}
	latest, err := g.latestMRPipeline(ctx, number)
	if err != nil {
		return nil, err
	}
	if latest.ID == 0 {
		return []Check{}, nil
	}
	out, err := g.pipelineJobs(ctx, latest.ID)
	if err != nil {
		return nil, err
	}
	// A pipeline that fails before its jobs (an error in .gitlab-ci.yml) has no jobs; its own
	// status is then the only signal. The reason lives only in GraphQL, so the link is the pointer.
	if len(out) == 0 && latest.Status != "success" {
		out = append(out, Check{Name: "pipeline", Bucket: glJobBucket(latest.Status, false), Link: latest.WebURL})
	}
	return out, nil
}

// RerunJob retries the failed job named job of merge request number, only while the merge
// request head is still head. A newest pipeline that names another sha than head has no job of
// this head. See Forge.RerunJob.
func (g *GitLab) RerunJob(ctx context.Context, number int, head, job string) error {
	if err := g.configured(); err != nil {
		return err
	}
	var mr struct {
		SHA string `json:"sha"`
	}
	if _, err := g.get(ctx, g.projectPath("/merge_requests/"+strconv.Itoa(number)), nil, &mr); err != nil {
		return err
	}
	if mr.SHA != head {
		return ErrHeadMoved
	}
	latest, err := g.latestMRPipeline(ctx, number)
	if err != nil {
		return err
	}
	var found *Check
	if latest.ID != 0 && (latest.SHA == "" || latest.SHA == head) {
		jobs, err := g.pipelineJobs(ctx, latest.ID)
		if err != nil {
			return err
		}
		found = failedJob(jobs, job)
	}
	if found == nil {
		return fmt.Errorf("forge: no failed job named %q on %s", job, head)
	}
	_, err = g.do(ctx, http.MethodPost, g.projectPath("/jobs/"+strconv.FormatInt(found.Job, 10)+"/retry"), nil, nil, nil)
	return err
}

// pipelineJobs reads the jobs of pipeline id as checks, every page.
func (g *GitLab) pipelineJobs(ctx context.Context, id int) ([]Check, error) {
	jobs, err := getAll[struct {
		ID           int64     `json:"id"`
		Name         string    `json:"name"`
		Status       string    `json:"status"`
		AllowFailure bool      `json:"allow_failure"`
		WebURL       string    `json:"web_url"`
		FinishedAt   time.Time `json:"finished_at"`
	}](ctx, g, g.projectPath("/pipelines/"+strconv.Itoa(id)+"/jobs"), nil)
	if err != nil {
		return nil, err
	}
	out := []Check{}
	for _, j := range jobs {
		out = append(out, Check{Name: j.Name, Bucket: glJobBucket(j.Status, j.AllowFailure), Link: j.WebURL, Job: j.ID,
			CompletedAt: j.FinishedAt})
	}
	return out, nil
}

// RefChecks reads the newest finished job named name on ref: the last 20 pipelines of ref,
// newest first, until one has a job of that name in an end state. A pending job, or a pipeline
// without that job, does not count; nil, nil when none has one. A failing read is an error.
func (g *GitLab) RefChecks(ctx context.Context, ref, name string) (*Check, error) {
	if err := g.configured(); err != nil {
		return nil, err
	}
	var pipelines []struct {
		ID int `json:"id"`
	}
	q := neturl.Values{"ref": {ref}, "order_by": {"id"}, "sort": {"desc"}, "per_page": {strconv.Itoa(refChecksDepth)}}
	if _, err := g.get(ctx, g.projectPath("/pipelines"), q, &pipelines); err != nil {
		return nil, err
	}
	for _, p := range pipelines {
		jobs, err := g.pipelineJobs(ctx, p.ID)
		if err != nil {
			return nil, err
		}
		if ch := finishedCheck(jobs, name); ch != nil {
			return ch, nil
		}
	}
	return nil, nil
}

// glDiffPaths is one file of a merge request: a deleted file has no new path.
type glDiffPaths struct {
	NewPath string `json:"new_path"`
	OldPath string `json:"old_path"`
}

// mrDiffs reads every page of /diffs, not the truncated /changes.
func (g *GitLab) mrDiffs(ctx context.Context, number int) ([]glDiffPaths, error) {
	if err := g.configured(); err != nil {
		return nil, err
	}
	return getAll[glDiffPaths](ctx, g, g.projectPath("/merge_requests/"+strconv.Itoa(number)+"/diffs"), nil)
}

// ChangeFiles lists the paths of the diff of merge request number, every page. A renamed file
// counts under both its new and its old path.
func (g *GitLab) ChangeFiles(ctx context.Context, number int) ([]string, error) {
	diffs, err := g.mrDiffs(ctx, number)
	if err != nil {
		return nil, err
	}
	out := newPathSet()
	for _, d := range diffs {
		out.add(d.NewPath, d.OldPath)
	}
	return out.paths, nil
}

// ChangedPaths is ChangeFiles with a renamed file under its new path only; a deleted file is
// listed under its old path.
func (g *GitLab) ChangedPaths(ctx context.Context, number int) ([]string, error) {
	diffs, err := g.mrDiffs(ctx, number)
	if err != nil {
		return nil, err
	}
	out := newPathSet()
	for _, d := range diffs {
		if d.NewPath != "" {
			out.add(d.NewPath)
		} else {
			out.add(d.OldPath)
		}
	}
	return out.paths, nil
}

// JobLog reads the trace of job.
func (g *GitLab) JobLog(ctx context.Context, job int64) (string, error) {
	if err := g.configured(); err != nil {
		return "", err
	}
	var raw []byte
	if _, err := g.do(ctx, http.MethodGet, g.projectPath("/jobs/"+strconv.FormatInt(job, 10)+"/trace"), neturl.Values{}, nil, &raw); err != nil {
		var se *httpStatusError
		if errors.As(err, &se) && se.Code == http.StatusNotFound {
			return "", fmt.Errorf("%w %d", ErrNoJobLog, job)
		}
		return "", err
	}
	return string(raw), nil
}

// JobRuns is not supported on GitLab.
func (g *GitLab) JobRuns(context.Context, string, string, int) ([]JobRun, error) {
	return nil, ErrNotSupported
}
