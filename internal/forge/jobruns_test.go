package forge

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"testing"
	"time"
)

const (
	tStart, tEnd30, tEnd2, tEnd3, tEnd4, tEnd9 = "2026-01-01T00:00:00Z", "2026-01-01T00:00:30Z", "2026-01-01T00:02:00Z", "2026-01-01T00:03:00Z", "2026-01-01T00:04:00Z", "2026-01-01T09:00:00Z"
	brMain, brFeat, evPush, evPR, jobTest      = "main", "feat", "push", "pull_request", "test"
	runURLFmt, runURL10, runURL11, runURL12    = "https://x/run/%d", "https://x/run/10", "https://x/run/11", "https://x/run/12"
	runURL20, runURL21, sha2, sha3             = "https://x/run/20", "https://x/run/21", "sha2", "sha3"
	kRuns, kMerged, kHead, kSHA, kNumber       = "workflow_runs", "merged_at", "head", "sha", "number"
	kStatus, kHeadSHA                          = "status", "head_sha"
)

// jobRunsServer fakes the endpoints JobRuns reads. It applies the branch, event, status and
// head_sha filters of /actions/runs for real, so a request that forgets one gets other runs.
func jobRunsServer(t *testing.T, runs []map[string]any, jobs map[int][]map[string]any, prs []map[string]any) *GitHub {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /repos/o/r/actions/runs", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		out := []map[string]any{}
		for _, run := range runs {
			if runMatches(run, q) {
				out = append(out, run)
			}
		}
		writeTestJSON(t, w, map[string]any{kRuns: out})
	})
	mux.HandleFunc("GET /repos/o/r/actions/runs/{id}/jobs", func(w http.ResponseWriter, r *http.Request) {
		var id int
		_, _ = fmt.Sscan(r.PathValue("id"), &id)
		writeTestJSON(t, w, map[string]any{"jobs": jobs[id]})
	})
	mux.HandleFunc("GET /repos/o/r/pulls", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("state") != "closed" || r.URL.Query().Get("base") != brMain {
			http.Error(w, "bad query", http.StatusBadRequest)
			return
		}
		writeTestJSON(t, w, prs)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	c := New("o/r", "secret-token")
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

func ghJob(id int, name string, start, end string) map[string]any {
	j := map[string]any{"id": id, "name": name, "started_at": start}
	if end != "" {
		j["completed_at"] = end
	}
	return j
}

func TestGitHubJobRuns(t *testing.T) {
	var runs []map[string]any
	jobs := map[int][]map[string]any{}
	for i := 1; i <= 5; i++ { // other workflows first: one push yields many runs
		runs = append(runs, ghRun(i, brMain, evPush, "s"))
		jobs[i] = []map[string]any{ghJob(i, "lint", tStart, tEnd30)}
	}
	runs = append(runs,
		ghRun(10, brMain, evPush, "s"), ghRun(11, brMain, evPush, "s"), ghRun(12, brMain, evPush, "s"),
		ghRun(13, "other", evPush, "s"), ghRun(14, brMain, "workflow_dispatch", "s"))
	for _, id := range []int{10, 11, 12} {
		jobs[id] = []map[string]any{
			ghJob(id*10, jobTest, tStart, tEnd3),
			ghJob(id*10+1, "unfinished", tStart, ""),
		}
	}
	jobs[13] = []map[string]any{ghJob(130, jobTest, tStart, tEnd9)}
	jobs[14] = []map[string]any{ghJob(140, jobTest, tStart, tEnd9)}
	c := jobRunsServer(t, runs, jobs, nil)

	got, err := c.JobRuns(context.Background(), brMain, evPush, 3)
	if err != nil {
		t.Fatal(err)
	}
	var tests []JobRun
	for _, j := range got {
		if j.Name == "unfinished" {
			t.Errorf("job without completed_at kept: %+v", j)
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
		{kNumber: 1, kMerged: nil, kHead: map[string]any{kSHA: "closed"}},
		{kNumber: 2, kMerged: merged, kHead: map[string]any{kSHA: sha2}},
		{kNumber: 3, kMerged: merged, kHead: map[string]any{kSHA: sha3}},
	}
	runs := []map[string]any{ghRun(20, brFeat, evPR, sha2), ghRun(21, brFeat, evPR, sha3), ghRun(22, brFeat, evPR, "closed")}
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
