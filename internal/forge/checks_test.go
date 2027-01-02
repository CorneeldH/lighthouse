package forge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// checksServer fakes the GitHub endpoints Checks reads for pull request 5 with head abc.
func checksServer(t *testing.T, runs []map[string]any, statuses []map[string]any) *GitHub {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /repos/o/r/pulls/5", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprint(w, `{"number":5,"head":{"ref":"b","sha":"abc"}}`)
	})
	mux.HandleFunc("GET /repos/o/r/commits/abc/check-runs", func(w http.ResponseWriter, _ *http.Request) {
		writeTestJSON(t, w, map[string]any{"total_count": len(runs), "check_runs": runs})
	})
	mux.HandleFunc("GET /repos/o/r/commits/abc/status", func(w http.ResponseWriter, _ *http.Request) {
		writeTestJSON(t, w, map[string]any{"state": "pending", "statuses": statuses})
	})
	mux.HandleFunc("GET /repos/o/r/actions/jobs/9/logs", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprint(w, "line 1\nline 2\n")
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	c := New("o/r", "secret-token")
	c.BaseURL = srv.URL
	return c
}

func TestGitHubChecksBuckets(t *testing.T) {
	type row struct{ status, conclusion, bucket string }
	rows := []row{
		{"completed", "success", "pass"}, {"completed", "neutral", "pass"},
		{"completed", "failure", "fail"}, {"completed", "timed_out", "fail"},
		{"completed", "action_required", "fail"}, {"completed", "startup_failure", "fail"},
		{"in_progress", "", "pending"}, {"queued", "", "pending"},
		{"completed", "skipped", "skipping"}, {"completed", "cancelled", "cancel"},
	}
	var runs []map[string]any
	for i, r := range rows {
		run := map[string]any{"id": 100 + i, "name": fmt.Sprintf("run-%d", i), "status": r.status, "html_url": fmt.Sprintf("https://x/run/%d", i)}
		if r.conclusion != "" {
			run["conclusion"] = r.conclusion
		}
		runs = append(runs, run)
	}
	statuses := []map[string]any{
		{"context": "s-ok", "state": "success", "target_url": "https://x/s1"},
		{"context": "s-failure", "state": "failure", "target_url": "https://x/s2"},
		{"context": "s-error", "state": "error", "target_url": "https://x/s3"},
		{"context": "s-pending", "state": "pending", "target_url": "https://x/s4"},
	}
	got, err := checksServer(t, runs, statuses).Checks(context.Background(), 5)
	if err != nil {
		t.Fatal(err)
	}
	var want []Check
	for i, r := range rows {
		want = append(want, Check{Name: fmt.Sprintf("run-%d", i), Bucket: r.bucket, Link: fmt.Sprintf("https://x/run/%d", i), Job: int64(100 + i)})
	}
	want = append(want,
		Check{Name: "s-ok", Bucket: "pass", Link: "https://x/s1"},
		Check{Name: "s-failure", Bucket: "fail", Link: "https://x/s2"},
		Check{Name: "s-error", Bucket: "fail", Link: "https://x/s3"},
		Check{Name: "s-pending", Bucket: "pending", Link: "https://x/s4"})
	if !slices.Equal(got, want) {
		t.Errorf("Checks =\n%+v\nwant\n%+v", got, want)
	}
}

func TestChecksEmptyWithoutRuns(t *testing.T) {
	got, err := checksServer(t, nil, nil).Checks(context.Background(), 5)
	if err != nil || got == nil || len(got) != 0 {
		t.Errorf("GitHub Checks = %#v, %v; want empty non-nil slice", got, err)
	}
}

func TestGitHubJobLog(t *testing.T) {
	c := checksServer(t, nil, nil)
	log, err := c.JobLog(context.Background(), 9)
	if err != nil || log != "line 1\nline 2\n" {
		t.Errorf("JobLog(9) = %q, %v", log, err)
	}
	if _, err := c.JobLog(context.Background(), 10); !errors.Is(err, ErrNoJobLog) {
		t.Errorf("JobLog(10) err = %v, want ErrNoJobLog", err)
	}
}

func writeTestJSON(t *testing.T, w http.ResponseWriter, v any) {
	t.Helper()
	if err := json.NewEncoder(w).Encode(v); err != nil {
		t.Error(err)
	}
}

// refChecksServer fakes the endpoints RefChecks reads: the commit list of "main" (newest first)
// and the check-runs per sha. A sha in failing answers 500 on its check-runs; "commits" counts
// the per_page of the commit list request.
func refChecksServer(t *testing.T, shas []string, runs map[string][]map[string]any, failing ...string) (*GitHub, *string) {
	t.Helper()
	var query string
	mux := http.NewServeMux()
	mux.HandleFunc("GET /repos/o/r/commits", func(w http.ResponseWriter, r *http.Request) {
		query = r.URL.RawQuery
		if r.URL.Query().Get("sha") != "main" {
			http.Error(w, "unknown ref", http.StatusNotFound)
			return
		}
		var out []map[string]any
		for _, s := range shas {
			out = append(out, map[string]any{"sha": s})
		}
		writeTestJSON(t, w, out)
	})
	mux.HandleFunc("GET /repos/o/r/commits/{sha}/check-runs", func(w http.ResponseWriter, r *http.Request) {
		if slices.Contains(failing, r.PathValue("sha")) {
			http.Error(w, `{"message":"boom"}`, http.StatusInternalServerError)
			return
		}
		writeTestJSON(t, w, map[string]any{"check_runs": runs[r.PathValue("sha")]})
	})
	mux.HandleFunc("GET /repos/o/r/commits/{sha}/status", func(w http.ResponseWriter, _ *http.Request) {
		writeTestJSON(t, w, map[string]any{"statuses": []map[string]any{}})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	c := New("o/r", "secret-token")
	c.BaseURL = srv.URL
	return c, &query
}

func run(id int, name, status, conclusion string) map[string]any {
	return map[string]any{"id": id, "name": name, "status": status, "conclusion": conclusion, "html_url": fmt.Sprintf("https://x/run/%d", id)}
}

// The head of main is still running and an older commit is red: the older, finished check is the
// answer, not the pending head and not the head without that check.
func TestGitHubRefChecksSkipsPendingAndMissing(t *testing.T) {
	c, query := refChecksServer(t, []string{"h1", "h2", "h3", "h4"}, map[string][]map[string]any{
		"h1": {run(1, "macos", "in_progress", "")},
		"h2": {run(2, "linux", "completed", "success")}, // a docs-only head: no macos check
		"h3": {run(3, "macos", "completed", "failure")},
		"h4": {run(4, "macos", "completed", "success")},
	})
	got, err := c.RefChecks(context.Background(), "main", "macos")
	want := &Check{Name: "macos", Bucket: "fail", Link: "https://x/run/3", Job: 3}
	if err != nil || got == nil || *got != *want {
		t.Errorf("RefChecks = %+v, %v; want %+v", got, err, want)
	}
	if !strings.Contains(*query, "per_page=20") {
		t.Errorf("commit list query = %q, want per_page=20", *query)
	}
}

func TestGitHubRefChecksNoFinishedCheck(t *testing.T) {
	c, _ := refChecksServer(t, []string{"n1", "n2"}, map[string][]map[string]any{
		"n1": {run(1, "macos", "queued", "")},
		"n2": {run(2, "linux", "completed", "success")},
	})
	got, err := c.RefChecks(context.Background(), "main", "macos")
	if err != nil || got != nil {
		t.Errorf("RefChecks = %+v, %v; want nil, nil", got, err)
	}
}

// A failing read is an error, also when an older commit would have answered.
func TestGitHubRefChecksReadFailure(t *testing.T) {
	c, _ := refChecksServer(t, []string{"e1", "e2"}, map[string][]map[string]any{
		"e2": {run(2, "macos", "completed", "success")},
	}, "e1")
	if got, err := c.RefChecks(context.Background(), "main", "macos"); err == nil {
		t.Errorf("RefChecks = %+v, nil; want an error", got)
	}
	c, _ = refChecksServer(t, nil, nil)
	if got, err := c.RefChecks(context.Background(), "nobranch", "macos"); err == nil {
		t.Errorf("unknown ref: RefChecks = %+v, nil; want an error", got)
	}
}

// ghFile is a file of a pull request in GitHub's REST shape.
type ghFile struct {
	Filename         string `json:"filename"`
	PreviousFilename string `json:"previous_filename,omitempty"`
}

// filesServer serves the files of pull request 5 in two pages; failPage2 makes the second fail.
func filesServer(t *testing.T, failPage2 bool) *GitHub {
	t.Helper()
	var base string
	mux := http.NewServeMux()
	mux.HandleFunc("GET /repos/o/r/pulls/5/files", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("page") == "2" {
			if failPage2 {
				http.Error(w, `{"message":"boom"}`, http.StatusInternalServerError)
				return
			}
			writeTestJSON(t, w, []ghFile{{Filename: "c.go"}})
			return
		}
		w.Header().Set("Link", fmt.Sprintf(`<%s/repos/o/r/pulls/5/files?per_page=100&page=2>; rel="next"`, base))
		writeTestJSON(t, w, []ghFile{{Filename: "a.go"}, {Filename: "dir/b.md", PreviousFilename: "src/b.go"}})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	base = srv.URL
	c := New("o/r", "secret-token")
	c.BaseURL = srv.URL
	return c
}

func TestGitHubChangeFilesFollowsEveryPage(t *testing.T) {
	got, err := filesServer(t, false).ChangeFiles(context.Background(), 5)
	if want := []string{"a.go", "dir/b.md", "src/b.go", "c.go"}; err != nil || !slices.Equal(got, want) {
		t.Errorf("ChangeFiles = %v, %v; want %v", got, err, want)
	}
}

func TestChangedPathsRenameGivesNewPathOnly(t *testing.T) {
	got, err := filesServer(t, false).ChangedPaths(context.Background(), 5)
	if want := []string{"a.go", "dir/b.md", "c.go"}; err != nil || !slices.Equal(got, want) {
		t.Errorf("ChangedPaths = %v, %v; want %v", got, err, want)
	}
}

func TestGitHubChangedPathsFailingPageIsError(t *testing.T) {
	if got, err := filesServer(t, true).ChangedPaths(context.Background(), 5); err == nil {
		t.Errorf("ChangedPaths = %v, nil; want an error", got)
	}
}

func TestGitHubChangeFilesFailingPageIsError(t *testing.T) {
	if got, err := filesServer(t, true).ChangeFiles(context.Background(), 5); err == nil {
		t.Errorf("ChangeFiles = %v, nil; want an error", got)
	}
}

// capServer serves total files of pull request 5, a hundred per page.
func capServer(t *testing.T, total int) *GitHub {
	t.Helper()
	var base string
	mux := http.NewServeMux()
	mux.HandleFunc("GET /repos/o/r/pulls/5/files", func(w http.ResponseWriter, r *http.Request) {
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		page = max(page, 1)
		var files []ghFile
		for i := (page - 1) * 100; i < min(page*100, total); i++ {
			files = append(files, ghFile{Filename: fmt.Sprintf("f%d.go", i)})
		}
		if page*100 < total {
			w.Header().Set("Link", fmt.Sprintf(`<%s/repos/o/r/pulls/5/files?per_page=100&page=%d>; rel="next"`, base, page+1))
		}
		writeTestJSON(t, w, files)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	base = srv.URL
	c := New("o/r", "secret-token")
	c.BaseURL = srv.URL
	return c
}

func TestGitHubChangeFilesAtTheCapIsError(t *testing.T) {
	if got, err := capServer(t, 3000).ChangeFiles(context.Background(), 5); err == nil {
		t.Errorf("ChangeFiles = %d paths, nil; want an error at the 3000 cap", len(got))
	}
}

func TestGitHubChangeFilesBelowTheCapIsComplete(t *testing.T) {
	if got, err := capServer(t, 2999).ChangeFiles(context.Background(), 5); err != nil || len(got) != 2999 {
		t.Errorf("ChangeFiles = %d paths, %v; want 2999", len(got), err)
	}
}

// rerunServer serves pull request 5 at head, one check-run named "build" with the given
// conclusion and id, and counts the POSTs on the rerun route of job 77.
func rerunServer(t *testing.T, head, conclusion string, id int, posts *int, status int) *GitHub {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /repos/o/r/pulls/5", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprintf(w, `{"number":5,"head":{"ref":"b","sha":%q}}`, head)
	})
	mux.HandleFunc("GET /repos/o/r/commits/abc/check-runs", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprintf(w, `{"total_count":1,"check_runs":[{"id":%d,"name":"build","status":"completed","conclusion":%q}]}`, id, conclusion)
	})
	mux.HandleFunc("GET /repos/o/r/commits/abc/status", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprint(w, `{"state":"pending","statuses":[]}`)
	})
	mux.HandleFunc("POST /repos/o/r/actions/jobs/{id}/rerun", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("id") == "77" {
			*posts++
		}
		w.WriteHeader(status)
		_, _ = fmt.Fprint(w, `{"message":"Resource not accessible by integration"}`)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	c := New("o/r", "secret-token")
	c.BaseURL = srv.URL
	return c
}

func TestRerunJobPostsOnceOnMatchingHead(t *testing.T) {
	var posts int
	c := rerunServer(t, "abc", "failure", 77, &posts, http.StatusCreated)
	if err := c.RerunJob(t.Context(), 5, "abc", "build"); err != nil {
		t.Fatalf("RerunJob: %v", err)
	}
	if posts != 1 {
		t.Errorf("POSTs on the rerun route = %d, want 1", posts)
	}
}

func TestRerunJobHeadMoved(t *testing.T) {
	var posts int
	c := rerunServer(t, "def", "failure", 77, &posts, http.StatusCreated)
	if err := c.RerunJob(t.Context(), 5, "abc", "build"); !errors.Is(err, ErrHeadMoved) {
		t.Errorf("RerunJob on a moved head = %v, want ErrHeadMoved", err)
	}
	if posts != 0 {
		t.Errorf("POSTs = %d, want 0", posts)
	}
}

func TestRerunJobNoFailedJob(t *testing.T) {
	for name, tc := range map[string]struct {
		conclusion string
		id         int
		job        string
	}{
		"passing job": {"success", 77, "build"},
		"no job id":   {"failure", 0, "build"},
		"other job":   {"failure", 77, "lint"},
	} {
		var posts int
		c := rerunServer(t, "abc", tc.conclusion, tc.id, &posts, http.StatusCreated)
		err := c.RerunJob(t.Context(), 5, "abc", tc.job)
		if err == nil || !strings.Contains(err.Error(), "no failed job named") {
			t.Errorf("%s: RerunJob = %v, want a no-failed-job error", name, err)
		}
		if posts != 0 {
			t.Errorf("%s: POSTs = %d, want 0", name, posts)
		}
	}
}

func TestRerunJobForbiddenIsAnError(t *testing.T) {
	for _, code := range []int{http.StatusForbidden, http.StatusNotFound} {
		var posts int
		c := rerunServer(t, "abc", "failure", 77, &posts, code)
		err := c.RerunJob(t.Context(), 5, "abc", "build")
		if err == nil || !strings.Contains(err.Error(), "Resource not accessible") {
			t.Errorf("status %d: RerunJob = %v, want the forge message", code, err)
		}
	}
}

// jsonObjects decodes a JSON list of objects, as a fake server serves them.
func jsonObjects(t *testing.T, raw string) []map[string]any {
	t.Helper()
	var out []map[string]any
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// CompletedAt is the completed_at of a check-run and the updated_at of an ended commit status; a
// running one has none.
func TestGitHubChecksCompletedAt(t *testing.T) {
	runs := jsonObjects(t, `[
		{"id": 1, "name": "done", "status": "completed", "conclusion": "failure", "completed_at": "2027-01-01T10:00:00Z"},
		{"id": 2, "name": "busy", "status": "in_progress", "completed_at": null}]`)
	statuses := jsonObjects(t, `[
		{"context": "s-failure", "state": "failure", "updated_at": "2027-01-01T11:00:00Z"},
		{"context": "s-pending", "state": "pending", "updated_at": "2027-01-01T12:00:00Z"}]`)
	got, err := checksServer(t, runs, statuses).Checks(context.Background(), 5)
	if err != nil || len(got) != 4 {
		t.Fatalf("Checks = %+v, %v", got, err)
	}
	want := []time.Time{
		time.Date(2027, 1, 1, 10, 0, 0, 0, time.UTC), {},
		time.Date(2027, 1, 1, 11, 0, 0, 0, time.UTC), {},
	}
	for i, w := range want {
		if !got[i].CompletedAt.Equal(w) {
			t.Errorf("%s: CompletedAt = %v, want %v", got[i].Name, got[i].CompletedAt, w)
		}
	}
}
