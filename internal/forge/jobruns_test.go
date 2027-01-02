package forge

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	tStart, tEnd30, tEnd2, tEnd3, tEnd4, tEnd9 = "2026-01-01T00:00:00Z", "2026-01-01T00:00:30Z", "2026-01-01T00:02:00Z", "2026-01-01T00:03:00Z", "2026-01-01T00:04:00Z", "2026-01-01T09:00:00Z"
	brMain, brFeat, evPush, evPR, jobTest      = "main", "feat", "push", "pull_request", "test"
	runURLFmt, runURL10, runURL11, runURL12    = "https://x/run/%d", "https://x/run/10", "https://x/run/11", "https://x/run/12"
	runURL20, runURL21, sha2, sha3             = "https://x/run/20", "https://x/run/21", "sha2", "sha3"
	kRuns, kMerged, kHead, kSHA, kNumber       = "workflow_runs", "merged_at", "head", "sha", "number"
	tokenX, kJobs, stClosed                    = "secret-token", "jobs", "closed"
	routeJobs, routeRuns                       = "GET /repos/o/r/actions/runs/{id}/jobs", "GET /repos/o/r/actions/runs"
	kStatus, kHeadSHA                          = "status", "head_sha"
)

// jobRunsServer fakes the endpoints JobRuns reads. It applies the branch, event, status and
// head_sha filters of /actions/runs for real, so a request that forgets one gets other runs.
func jobRunsServer(t *testing.T, runs []map[string]any, jobs map[int][]map[string]any, prs []map[string]any) *GitHub {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc(routeRuns, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		out := []map[string]any{}
		for _, run := range runs {
			if runMatches(run, q) {
				out = append(out, run)
			}
		}
		writeTestJSON(t, w, map[string]any{kRuns: out})
	})
	mux.HandleFunc(routeJobs, func(w http.ResponseWriter, r *http.Request) {
		var id int
		_, _ = fmt.Sscan(r.PathValue("id"), &id)
		writeTestJSON(t, w, map[string]any{kJobs: jobs[id]})
	})
	mux.HandleFunc("GET /repos/o/r/pulls", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("state") != stClosed || r.URL.Query().Get("base") != brMain {
			http.Error(w, "bad query", http.StatusBadRequest)
			return
		}
		writeTestJSON(t, w, prs)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	c := New("o/r", tokenX)
	c.BaseURL = srv.URL
	return c
}

// runMatches applies the filters of /actions/runs that are set in q.
func runMatches(run map[string]any, q url.Values) bool {
	for param, field := range map[string]string{"branch": "head_branch", "event": "event", kHeadSHA: kHeadSHA, kStatus: "conclusion"} {
		if v := q.Get(param); v != "" && run[field] != v {
			return false
		}
	}
	return true
}

func ghRun(id int, branch, event, sha string) map[string]any {
	return map[string]any{"id": id, "head_branch": branch, "event": event, kHeadSHA: sha, "conclusion": "success",
		"html_url": fmt.Sprintf(runURLFmt, id), "pull_requests": []any{}}
}

// ofWorkflow makes run a run of the workflow with this id; without it the id is 0.
func ofWorkflow(id int, run map[string]any) map[string]any {
	run["workflow_id"] = id
	run["path"] = fmt.Sprintf(".github/workflows/w%d.yml@main", id)
	return run
}

func ghJob(id int, name string, start, end string) map[string]any {
	j := map[string]any{"id": id, "name": name, "started_at": start}
	if start == "" {
		j["started_at"] = nil
	}
	if end != "" {
		j["completed_at"] = end
	}
	return j
}

func TestGitHubJobRuns(t *testing.T) {
	var runs []map[string]any
	jobs := map[int][]map[string]any{}
	// Non-matching runs carry a slow test job and come first (newest first): a dropped filter
	// would sample them before the matching runs.
	failed := ghRun(15, brMain, evPush, "s")
	failed["conclusion"] = "failure"
	runs = append(runs, failed, ghRun(13, "other", evPush, "s"), ghRun(14, brMain, "workflow_dispatch", "s"))
	for i := 1; i <= 5; i++ { // other workflows next: one push yields many runs
		runs = append(runs, ofWorkflow(7, ghRun(i, brMain, evPush, "s")))
		jobs[i] = []map[string]any{ghJob(i, "lint", tStart, tEnd30)}
	}
	runs = append(runs,
		ghRun(10, brMain, evPush, "s"), ghRun(11, brMain, evPush, "s"), ghRun(12, brMain, evPush, "s"))
	for _, id := range []int{10, 11, 12} {
		jobs[id] = []map[string]any{
			ghJob(id*10, jobTest, tStart, tEnd3),
			ghJob(id*10+1, "unfinished", tStart, ""),
			ghJob(id*10+2, "backwards", tEnd3, tStart),
			ghJob(id*10+3, "nostart", "", tEnd3),
		}
	}
	jobs[13] = []map[string]any{ghJob(130, jobTest, tStart, tEnd9)}
	jobs[14] = []map[string]any{ghJob(140, jobTest, tStart, tEnd9)}
	jobs[15] = []map[string]any{ghJob(150, jobTest, tStart, tEnd9)}
	c := jobRunsServer(t, runs, jobs, nil)

	got, err := c.JobRuns(context.Background(), brMain, evPush, 3)
	if err != nil {
		t.Fatal(err)
	}
	var tests []JobRun
	for _, j := range got {
		if j.Name == "unfinished" || j.Name == "backwards" || j.Name == "nostart" {
			t.Errorf("job without a positive duration kept: %+v", j)
		}
		if j.Name == jobTest {
			tests = append(tests, j)
		}
	}
	want := []JobRun{
		{Name: jobTest, RunURL: runURL10, Job: 100, Duration: 3 * time.Minute},
		{Name: jobTest, RunURL: runURL11, Job: 110, Duration: 3 * time.Minute},
		{Name: jobTest, RunURL: runURL12, Job: 120, Duration: 3 * time.Minute},
	}
	if !slices.Equal(tests, want) {
		t.Errorf("test jobs = %+v, want %+v", tests, want)
	}
}

func TestGitHubJobRunsPullRequestFallback(t *testing.T) {
	merged := tStart
	prs := []map[string]any{
		{kNumber: 1, kMerged: nil, kHead: map[string]any{kSHA: stClosed}},
		{kNumber: 2, kMerged: merged, kHead: map[string]any{kSHA: sha2}},
		{kNumber: 3, kMerged: merged, kHead: map[string]any{kSHA: sha3}},
	}
	runs := []map[string]any{ghRun(20, brFeat, evPR, sha2), ghRun(21, brFeat, evPR, sha3), ghRun(22, brFeat, evPR, stClosed)}
	jobs := map[int][]map[string]any{
		20: {ghJob(200, jobTest, tStart, tEnd2)},
		21: {ghJob(210, jobTest, tStart, tEnd4)},
		22: {ghJob(220, jobTest, tStart, tEnd9)},
	}
	got, err := jobRunsServer(t, runs, jobs, prs).JobRuns(context.Background(), brMain, evPR, 2)
	if err != nil {
		t.Fatal(err)
	}
	want := []JobRun{
		{Name: jobTest, RunURL: runURL20, Job: 200, Duration: 2 * time.Minute},
		{Name: jobTest, RunURL: runURL21, Job: 210, Duration: 4 * time.Minute},
	}
	if !slices.Equal(got, want) {
		t.Errorf("JobRuns = %+v, want %+v", got, want)
	}
}

func TestGitLabJobRuns(t *testing.T) {
	_, g := glClient(t)
	if _, err := g.JobRuns(context.Background(), brMain, "", 3); !errors.Is(err, ErrNotSupported) {
		t.Errorf("JobRuns err = %v, want ErrNotSupported", err)
	}
}

func TestGitHubJobRunsHTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/jobs") {
			http.Error(w, "boom", http.StatusInternalServerError)
			return
		}
		writeTestJSON(t, w, map[string]any{kRuns: []map[string]any{ghRun(1, brMain, evPush, "s")}})
	}))
	t.Cleanup(srv.Close)
	c := New("o/r", tokenX)
	c.BaseURL = srv.URL
	c.retryWait = func(context.Context) error { return nil }
	if got, err := c.JobRuns(context.Background(), brMain, evPush, 3); err == nil {
		t.Errorf("JobRuns = %+v, nil; want the 500 as an error", got)
	}
}

func TestGitHubJobRunsLimitZero(t *testing.T) {
	got, err := (&GitHub{}).JobRuns(context.Background(), brMain, evPush, 0)
	if got != nil || err != nil {
		t.Errorf("JobRuns(limit 0) = %+v, %v; want nil, nil", got, err)
	}
}

// Classification: fails when JobRuns follows more than five pages, or none beyond the first.
func TestGitHubJobRunsPagesAreBounded(t *testing.T) {
	var pages int
	var srv *httptest.Server
	mux := http.NewServeMux()
	mux.HandleFunc(routeRuns, func(w http.ResponseWriter, r *http.Request) {
		pages++
		w.Header().Set("Link", fmt.Sprintf(`<%s/repos/o/r/actions/runs?page=%d>; rel="next"`, srv.URL, pages+1))
		writeTestJSON(t, w, map[string]any{kRuns: []map[string]any{ghRun(pages, brMain, evPush, "s")}})
	})
	mux.HandleFunc(routeJobs, func(w http.ResponseWriter, r *http.Request) {
		writeTestJSON(t, w, map[string]any{kJobs: []map[string]any{ghJob(1, jobTest, tStart, tEnd3)}})
	})
	srv = httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	c := New("o/r", tokenX)
	c.BaseURL = srv.URL
	got, err := c.JobRuns(context.Background(), brMain, evPush, 100)
	if err != nil || pages != 5 || len(got) != 5 {
		t.Errorf("JobRuns = %d samples, %v after %d pages; want 5 samples after 5 pages", len(got), err, pages)
	}
}

// requestLog serves JobRuns with n successful runs of job name (finished only when finished is
// set), spread over pages of 30, and counts the requests to the runs and jobs endpoints.
func requestLog(t *testing.T, n int, finished bool) (c *GitHub, runReqs, jobReqs *int) {
	t.Helper()
	runReqs, jobReqs = new(int), new(int)
	var srv *httptest.Server
	mux := http.NewServeMux()
	mux.HandleFunc(routeRuns, func(w http.ResponseWriter, r *http.Request) {
		page := 1
		_, _ = fmt.Sscan(r.URL.Query().Get("page"), &page)
		*runReqs++
		var runs []map[string]any
		for i := (page - 1) * 30; i < min(page*30, n); i++ {
			runs = append(runs, ghRun(i+1, brMain, evPush, "s"))
		}
		if page*30 < n {
			w.Header().Set("Link", fmt.Sprintf(`<%s/repos/o/r/actions/runs?page=%d>; rel="next"`, srv.URL, page+1))
		}
		writeTestJSON(t, w, map[string]any{kRuns: runs})
	})
	mux.HandleFunc(routeJobs, func(w http.ResponseWriter, r *http.Request) {
		*jobReqs++
		end := ""
		if finished {
			end = tEnd3
		}
		writeTestJSON(t, w, map[string]any{kJobs: []map[string]any{ghJob(1, jobTest, tStart, end)}})
	})
	srv = httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	c = New("o/r", tokenX)
	c.BaseURL = srv.URL
	return c, runReqs, jobReqs
}

// Classification: fails when a workflow is read on after each of its jobs has its samples.
func TestGitHubJobRunsStopsReadingAFullWorkflow(t *testing.T) {
	c, _, jobReqs := requestLog(t, 90, true)
	got, err := c.JobRuns(context.Background(), brMain, "", 3)
	if err != nil || len(got) != 3 {
		t.Fatalf("JobRuns = %d samples, %v; want 3", len(got), err)
	}
	if *jobReqs != 3 {
		t.Errorf("%d jobs requests, want 3", *jobReqs)
	}
}

// Classification: fails when a workflow whose jobs never give a sample is read more than twice the limit.
func TestGitHubJobRunsWorkflowWithoutSamplesIsBounded(t *testing.T) {
	c, _, jobReqs := requestLog(t, 90, false)
	got, err := c.JobRuns(context.Background(), brMain, "", 3)
	if err != nil || len(got) != 0 {
		t.Fatalf("JobRuns = %+v, %v; want none", got, err)
	}
	if *jobReqs != 6 {
		t.Errorf("%d jobs requests, want 6", *jobReqs)
	}
}

// Classification: fails when the runs of one busy workflow end the walk before a rarer workflow is read.
func TestGitHubJobRunsBusyWorkflowDoesNotHideAnother(t *testing.T) {
	var runs []map[string]any
	jobs := map[int][]map[string]any{}
	for i := 1; i <= 120; i++ {
		runs = append(runs, ofWorkflow(7, ghRun(i, brMain, evPush, "s")))
		jobs[i] = []map[string]any{ghJob(i, "roadmap", tStart, tEnd30)}
	}
	runs = append(runs, ofWorkflow(8, ghRun(500, brMain, evPush, "s")))
	jobs[500] = []map[string]any{ghJob(5000, jobTest, tStart, tEnd9)}
	got, err := jobRunsServer(t, runs, jobs, nil).JobRuns(context.Background(), brMain, "", 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 4 || got[3].Name != jobTest {
		t.Errorf("JobRuns = %+v, want 3 roadmap samples and the test job", got)
	}
}

// Classification: fails when a job that most runs skip is missed because the other jobs are full, or
// when a job of one workflow takes the samples of a job with the same name in another.
func TestGitHubJobRunsConditionalAndSameNamedJobs(t *testing.T) {
	var runs []map[string]any
	jobs := map[int][]map[string]any{}
	for i := 1; i <= 4; i++ {
		runs = append(runs, ofWorkflow(7, ghRun(i, brMain, evPush, "s")))
		jobs[i] = []map[string]any{ghJob(i, "web", tStart, tEnd30), ghJob(i+50, jobTest, tStart, tStart)}
	}
	jobs[4][1] = ghJob(54, jobTest, tStart, tEnd9)
	runs = append(runs, ofWorkflow(8, ghRun(9, brMain, evPush, "s")))
	jobs[9] = []map[string]any{ghJob(90, "web", tStart, tEnd4)}
	got, err := jobRunsServer(t, runs, jobs, nil).JobRuns(context.Background(), brMain, "", 3)
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	for _, j := range got {
		found = append(found, fmt.Sprintf("%s %s %s", j.Workflow, j.Name, j.Duration))
	}
	want := []string{"w7.yml web 30s", "w7.yml web 30s", "w7.yml web 30s", "w7.yml test 9h0m0s", "w8.yml web 4m0s"}
	if !slices.Equal(found, want) {
		t.Errorf("JobRuns = %q, want %q", found, want)
	}
}

// Classification: fails when only the first page of the jobs of a run is read.
func TestGitHubJobRunsReadsEveryPageOfJobs(t *testing.T) {
	var srv *httptest.Server
	mux := http.NewServeMux()
	mux.HandleFunc(routeRuns, func(w http.ResponseWriter, r *http.Request) {
		writeTestJSON(t, w, map[string]any{kRuns: []map[string]any{ghRun(1, brMain, evPush, "s")}})
	})
	mux.HandleFunc(routeJobs, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("page") == "2" {
			writeTestJSON(t, w, map[string]any{kJobs: []map[string]any{ghJob(2, jobTest, tStart, tEnd3)}})
			return
		}
		w.Header().Set("Link", fmt.Sprintf(`<%s/repos/o/r/actions/runs/1/jobs?page=2>; rel="next"`, srv.URL))
		writeTestJSON(t, w, map[string]any{kJobs: []map[string]any{ghJob(1, "lint", tStart, tEnd30)}})
	})
	srv = httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	c := New("o/r", tokenX)
	c.BaseURL = srv.URL
	got, err := c.JobRuns(context.Background(), brMain, "", 3)
	if err != nil || len(got) != 2 || got[1].Name != jobTest {
		t.Errorf("JobRuns = %+v, %v; want lint and the test job of page 2", got, err)
	}
}

// Classification: fails when many workflows together cost more than jobRunsMaxInspect requests.
func TestGitHubJobRunsInspectCap(t *testing.T) {
	var runs []map[string]any
	jobs := map[int][]map[string]any{}
	for i := 1; i <= 130; i++ {
		runs = append(runs, ofWorkflow(i, ghRun(i, brMain, evPush, "s")))
		jobs[i] = []map[string]any{ghJob(i, fmt.Sprintf("job-%d", i), tStart, tEnd3)}
	}
	got, err := jobRunsServer(t, runs, jobs, nil).JobRuns(context.Background(), brMain, "", 3)
	if err != nil || len(got) != 100 {
		t.Errorf("JobRuns = %d samples, %v; want the cap of 100", len(got), err)
	}
}

// Classification: fails when event "" still sends an event filter.
func TestGitHubJobRunsAnyEvent(t *testing.T) {
	runs := []map[string]any{ghRun(1, brMain, evPush, "s"), ghRun(2, brMain, "workflow_dispatch", "s")}
	jobs := map[int][]map[string]any{
		1: {ghJob(10, jobTest, tStart, tEnd3)},
		2: {ghJob(20, jobTest, tStart, tEnd3)},
	}
	got, err := jobRunsServer(t, runs, jobs, nil).JobRuns(context.Background(), brMain, "", 5)
	if err != nil || len(got) != 2 {
		t.Errorf("JobRuns = %+v, %v; want the jobs of both events", got, err)
	}
}
