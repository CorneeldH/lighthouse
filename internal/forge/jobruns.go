package forge

import (
	"context"
	"net/http"
	neturl "net/url"
	"strconv"
	"time"
)

const (
	// jobRunsMaxPages caps the pages of workflow runs JobRuns follows.
	jobRunsMaxPages = 5
	// jobRunsMaxPRs caps the merged pull requests the pull_request fallback looks at.
	jobRunsMaxPRs = 10
	// jobRunsMaxInspect caps the runs whose jobs one JobRuns call reads: each costs a request.
	jobRunsMaxInspect = 100
)

// JobRun is one finished job of a workflow run.
type JobRun struct {
	Name, RunURL string
	Job          int64
	Duration     time.Duration
}

// jobSamples collects job runs and counts the samples per job name.
type jobSamples struct {
	limit int
	count map[string]int
	out   []JobRun
	// inspected counts the runs whose jobs were read, workflows the same per workflow.
	inspected int
	workflows map[int64]*workflowSamples
}

// workflowSamples is what was read of one workflow.
type workflowSamples struct {
	inspected int
	names     map[string]bool
}

// done reports that the inspect cap is reached.
func (s *jobSamples) done() bool { return s.inspected >= jobRunsMaxInspect }

// wants reports that another run of workflow id can add a sample: one of its jobs is short of
// limit samples. A job that does not run every time gets up to twice limit runs. The bound is per
// workflow, so a workflow that runs all day cannot use up the walk of the others.
func (s *jobSamples) wants(id int64) bool {
	w := s.workflows[id]
	if w == nil || w.inspected < s.limit {
		return true
	}
	if w.inspected >= 2*s.limit {
		return false
	}
	for name := range w.names {
		if s.count[name] < s.limit {
			return true
		}
	}
	return len(w.names) == 0
}

// inspect notes that a run of workflow id is read, and returns what is known of the workflow.
func (s *jobSamples) inspect(id int64) *workflowSamples {
	w := s.workflows[id]
	if w == nil {
		w = &workflowSamples{names: map[string]bool{}}
		s.workflows[id] = w
	}
	w.inspected++
	s.inspected++
	return w
}

// add keeps j, a job of w, while its name has fewer than limit samples.
func (s *jobSamples) add(w *workflowSamples, j JobRun) {
	w.names[j.Name] = true
	if s.count[j.Name] >= s.limit {
		return
	}
	s.count[j.Name]++
	s.out = append(s.out, j)
}

// ghWorkflowRun is the part of a workflow run JobRuns reads.
type ghWorkflowRun struct {
	ID         int64  `json:"id"`
	WorkflowID int64  `json:"workflow_id"`
	HTMLURL    string `json:"html_url"`
}

// JobRuns lists the finished jobs of successful workflow runs on branch, newest first, with
// at most limit samples per job name; it reads at most 5 pages of runs and the jobs of 100 runs. event "" means every event;
// "pull_request" reads the runs of recently merged pull requests against branch instead. A job
// without completed_at, or with a duration of zero or less, is left out.
func (c *GitHub) JobRuns(ctx context.Context, branch, event string, limit int) ([]JobRun, error) {
	if limit <= 0 {
		return nil, nil
	}
	if err := c.configured(); err != nil {
		return nil, err
	}
	s := &jobSamples{limit: limit, count: map[string]int{}, workflows: map[int64]*workflowSamples{}}
	var err error
	if event == "pull_request" {
		err = c.mergedPRJobRuns(ctx, branch, s)
	} else {
		err = c.branchJobRuns(ctx, branch, event, s)
	}
	if err != nil {
		return nil, err
	}
	return s.out, nil
}

// branchJobRuns walks the successful runs on branch, page by page, into s.
func (c *GitHub) branchJobRuns(ctx context.Context, branch, event string, s *jobSamples) error {
	q := neturl.Values{"branch": {branch}, "status": {"success"}, "per_page": {"100"}}
	if event != "" {
		q.Set("event", event)
	}
	url := c.repoURL("/actions/runs") + "?" + q.Encode()
	for page := 0; url != "" && page < jobRunsMaxPages && !s.done(); page++ {
		var out struct {
			Runs []ghWorkflowRun `json:"workflow_runs"`
		}
		next, err := c.do(ctx, http.MethodGet, url, nil, &out)
		if err != nil {
			return err
		}
		if err := c.sampleRuns(ctx, out.Runs, s); err != nil {
			return err
		}
		url = next
	}
	return nil
}

// mergedPRJobRuns samples the pull_request runs of the head commits of the newest merged pull
// requests against base. The pull_requests field of a run is not used: it lists open ones only.
func (c *GitHub) mergedPRJobRuns(ctx context.Context, base string, s *jobSamples) error {
	var prs []struct {
		MergedAt *time.Time `json:"merged_at"`
		Head     struct {
			SHA string `json:"sha"`
		} `json:"head"`
	}
	q := neturl.Values{"state": {"closed"}, "base": {base}, "sort": {"updated"}, "direction": {"desc"}, "per_page": {"100"}}
	if _, err := c.do(ctx, http.MethodGet, c.repoURL("/pulls")+"?"+q.Encode(), nil, &prs); err != nil {
		return err
	}
	seen := 0
	for _, pr := range prs {
		if pr.MergedAt == nil {
			continue
		}
		if seen == jobRunsMaxPRs || s.done() {
			return nil
		}
		seen++
		rq := neturl.Values{"event": {"pull_request"}, "head_sha": {pr.Head.SHA}, "status": {"success"}}
		var out struct {
			Runs []ghWorkflowRun `json:"workflow_runs"`
		}
		if _, err := c.do(ctx, http.MethodGet, c.repoURL("/actions/runs")+"?"+rq.Encode(), nil, &out); err != nil {
			return err
		}
		if err := c.sampleRuns(ctx, out.Runs, s); err != nil {
			return err
		}
	}
	return nil
}

// sampleRuns reads the jobs of each run that s still wants into s, until s is done.
func (c *GitHub) sampleRuns(ctx context.Context, runs []ghWorkflowRun, s *jobSamples) error {
	for _, r := range runs {
		if s.done() {
			return nil
		}
		if !s.wants(r.WorkflowID) {
			continue
		}
		w := s.inspect(r.WorkflowID)
		var out struct {
			Jobs []struct {
				ID          int64      `json:"id"`
				Name        string     `json:"name"`
				StartedAt   *time.Time `json:"started_at"`
				CompletedAt *time.Time `json:"completed_at"`
			} `json:"jobs"`
		}
		u := c.repoURL("/actions/runs/"+strconv.FormatInt(r.ID, 10)+"/jobs") + "?per_page=100"
		if _, err := c.do(ctx, http.MethodGet, u, nil, &out); err != nil {
			return err
		}
		for _, j := range out.Jobs {
			if d := jobDuration(j.StartedAt, j.CompletedAt); d > 0 {
				s.add(w, JobRun{Name: j.Name, RunURL: r.HTMLURL, Job: j.ID, Duration: d})
			}
		}
	}
	return nil
}

// jobDuration is the time between start and end, 0 when either is missing.
func jobDuration(start, end *time.Time) time.Duration {
	if start == nil || end == nil || start.IsZero() || end.IsZero() {
		return 0
	}
	return end.Sub(*start)
}
