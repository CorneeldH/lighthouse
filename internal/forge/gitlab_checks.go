package forge

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	neturl "net/url"
	"strconv"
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

// Checks reads the jobs of the newest pipeline of merge request number. A merge request without
// a pipeline has no checks; a newest pipeline without jobs that did not succeed is one check
// named "pipeline".
func (g *GitLab) Checks(ctx context.Context, number int) ([]Check, error) {
	if err := g.configured(); err != nil {
		return nil, err
	}
	type pipeline struct {
		ID     int    `json:"id"`
		Status string `json:"status"`
		WebURL string `json:"web_url"`
	}
	pipelines, err := getAll[pipeline](ctx, g, g.projectPath("/merge_requests/"+strconv.Itoa(number)+"/pipelines"), nil)
	if err != nil {
		return nil, err
	}
	out := []Check{}
	var latest pipeline
	for _, p := range pipelines {
		if p.ID > latest.ID {
			latest = p
		}
	}
	newest := latest.ID
	if newest == 0 {
		return out, nil
	}
	jobs, err := getAll[struct {
		ID           int64  `json:"id"`
		Name         string `json:"name"`
		Status       string `json:"status"`
		AllowFailure bool   `json:"allow_failure"`
		WebURL       string `json:"web_url"`
	}](ctx, g, g.projectPath("/pipelines/"+strconv.Itoa(newest)+"/jobs"), nil)
	if err != nil {
		return nil, err
	}
	for _, j := range jobs {
		out = append(out, Check{Name: j.Name, Bucket: glJobBucket(j.Status, j.AllowFailure), Link: j.WebURL, Job: j.ID})
	}
	// A pipeline that fails before its jobs (an error in .gitlab-ci.yml) has no jobs; its own
	// status is then the only signal. The reason lives only in GraphQL, so the link is the pointer.
	if len(out) == 0 && latest.Status != "success" {
		out = append(out, Check{Name: "pipeline", Bucket: glJobBucket(latest.Status, false), Link: latest.WebURL})
	}
	return out, nil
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
