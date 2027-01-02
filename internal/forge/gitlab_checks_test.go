package forge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/forge/gitlabtest"
)

func TestGitLabChecksBuckets(t *testing.T) {
	srv, g := glClient(t)
	srv.AddMR(map[string]any{"iid": 3, "state": "opened"})
	srv.AddMRPipeline(3, 40) // an older pipeline: its jobs must not show
	srv.AddJob(40, map[string]any{"id": 1, "name": "old", "status": "failed"})
	srv.AddMRPipeline(3, 41)
	rows := []struct {
		status string
		allow  bool
		bucket string
	}{
		{"success", false, "pass"}, {"failed", true, "pass"}, {"failed", false, "fail"},
		{"created", false, "pending"}, {"waiting_for_resource", false, "pending"}, {"preparing", false, "pending"},
		{"pending", false, "pending"}, {"running", false, "pending"}, {"scheduled", false, "pending"},
		{"skipped", false, "skipping"}, {"manual", false, "skipping"}, {"canceled", false, "cancel"},
	}
	var want []Check
	for i, r := range rows {
		id := 200 + i
		name := "job-" + r.status
		if r.allow {
			name += "-allowed"
		}
		srv.AddJob(41, map[string]any{"id": id, "name": name, "status": r.status, "allow_failure": r.allow, "web_url": "https://gl/j/" + name})
		want = append(want, Check{Name: name, Bucket: r.bucket, Link: "https://gl/j/" + name, Job: int64(id)})
	}
	got, err := g.Checks(context.Background(), 3)
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("Checks = %+v, %v\nwant %+v", got, err, want)
	}
}

func TestGitLabChecksEmptyWithoutPipelines(t *testing.T) {
	srv, g := glClient(t)
	srv.AddMR(map[string]any{"iid": 3, "state": "opened"})
	got, err := g.Checks(context.Background(), 3)
	if err != nil || got == nil || len(got) != 0 {
		t.Errorf("Checks = %#v, %v; want empty non-nil slice", got, err)
	}
}

// A pipeline that fails before its jobs (an error in .gitlab-ci.yml) has no jobs: the merge
// request must still show one failing check, not an empty list.
func TestGitLabChecksPipelineWithoutJobs(t *testing.T) {
	rows := []struct {
		status string
		want   []Check
	}{
		{"failed", []Check{{Name: "pipeline", Bucket: "fail", Link: "https://gl/p/41"}}},
		{"canceled", []Check{{Name: "pipeline", Bucket: "cancel", Link: "https://gl/p/41"}}},
		{"pending", []Check{{Name: "pipeline", Bucket: "pending", Link: "https://gl/p/41"}}},
		{"success", []Check{}},
	}
	for _, r := range rows {
		t.Run(r.status, func(t *testing.T) {
			srv, g := glClient(t)
			srv.AddMR(map[string]any{"iid": 3, "state": "opened"})
			srv.AddMRPipelineWith(3, 41, r.status, "https://gl/p/41")
			got, err := g.Checks(context.Background(), 3)
			if err != nil || !slices.Equal(got, r.want) {
				t.Errorf("Checks = %#v, %v; want %#v", got, err, r.want)
			}
		})
	}
}

func TestGitLabJobLog(t *testing.T) {
	srv, g := glClient(t)
	srv.SetTrace(7, "boom\n")
	if log, err := g.JobLog(context.Background(), 7); err != nil || log != "boom\n" {
		t.Errorf("JobLog(7) = %q, %v", log, err)
	}
	if _, err := g.JobLog(context.Background(), 8); !errors.Is(err, ErrNoJobLog) {
		t.Errorf("JobLog(8) err = %v, want ErrNoJobLog", err)
	}
}

// glJob is a job in GitLab's REST shape.
type glJob struct {
	ID     int    `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"`
	WebURL string `json:"web_url,omitempty"`
}

// addJob seeds job j in pipeline pid.
func addJob(t *testing.T, srv *gitlabtest.Server, pid int, j glJob) {
	t.Helper()
	b, err := json.Marshal(j)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	srv.AddJob(pid, m)
}

// glDiff is one entry of a merge request's diffs.
func glDiff(newPath, oldPath string) map[string]any {
	b, err := json.Marshal(struct {
		NewPath string `json:"new_path"`
		OldPath string `json:"old_path"`
	}{newPath, oldPath})
	if err != nil {
		panic(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		panic(err)
	}
	return m
}

// Pipelines of main come newest first; the head pipeline is still running and has no finished
// job of that name, an older one has a red job: that older job is the answer.
func TestGitLabRefChecksSkipsPendingAndMissing(t *testing.T) {
	srv, g := glClient(t)
	srv.AddRefPipeline("main", 50)
	addJob(t, srv, 50, glJob{5, "macos", "running", ""})
	srv.AddRefPipeline("main", 49) // a docs-only pipeline: no macos job
	addJob(t, srv, 49, glJob{4, "linux", "success", ""})
	srv.AddRefPipeline("main", 48)
	addJob(t, srv, 48, glJob{3, "macos", "failed", "https://gl/j/3"})
	srv.AddRefPipeline("main", 47)
	addJob(t, srv, 47, glJob{2, "macos", "success", ""})
	srv.AddRefPipeline("other", 60) // another ref never counts
	addJob(t, srv, 60, glJob{6, "macos", "success", ""})
	got, err := g.RefChecks(context.Background(), "main", "macos")
	want := &Check{Name: "macos", Bucket: "fail", Link: "https://gl/j/3", Job: 3}
	if err != nil || got == nil || *got != *want {
		t.Errorf("RefChecks = %+v, %v; want %+v", got, err, want)
	}
}

func TestGitLabRefChecksNoFinishedJob(t *testing.T) {
	srv, g := glClient(t)
	got, err := g.RefChecks(context.Background(), "main", "macos")
	if err != nil || got != nil {
		t.Errorf("no pipelines: RefChecks = %+v, %v; want nil, nil", got, err)
	}
	srv.AddRefPipeline("main", 50)
	addJob(t, srv, 50, glJob{5, "macos", "pending", ""})
	got, err = g.RefChecks(context.Background(), "main", "macos")
	if err != nil || got != nil {
		t.Errorf("only pending: RefChecks = %+v, %v; want nil, nil", got, err)
	}
}

func TestGitLabRefChecksReadFailure(t *testing.T) {
	srv, g := glClient(t)
	srv.AddRefPipeline("main", 50)
	srv.FailJobs(50)
	if got, err := g.RefChecks(context.Background(), "main", "macos"); err == nil {
		t.Errorf("RefChecks = %+v, nil; want an error", got)
	}
}

// ChangeFiles reads /diffs, not the truncated /changes; the path is new_path, or old_path for a
// deleted file's counterpart, over every page; a failing page is an error.
func TestGitLabChangeFiles(t *testing.T) {
	srv, g := glClient(t)
	var want []string
	for i := range 101 { // one more than a page
		p := fmt.Sprintf("f%03d.go", i)
		srv.AddMRDiff(3, glDiff(p, p))
		want = append(want, p)
	}
	srv.AddMRDiff(3, glDiff("", "gone.md"))
	srv.AddMRDiff(3, glDiff("notes/x.md", "src/x.go")) // a rename counts under both paths
	want = append(want, "gone.md", "notes/x.md", "src/x.go")
	got, err := g.ChangeFiles(context.Background(), 3)
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("ChangeFiles = %v, %v; want %v", got, err, want)
	}
	srv.FailMRDiffsPage2(3)
	if got, err := g.ChangeFiles(context.Background(), 3); err == nil {
		t.Errorf("failing page 2: ChangeFiles = %d paths, nil; want an error", len(got))
	}
}

// ChangedPaths gives a renamed file under its new path only and a deleted file under its old one.
func TestGitLabChangedPathsRenameGivesNewPathOnly(t *testing.T) {
	srv, g := glClient(t)
	srv.AddMRDiff(3, glDiff("a.go", "a.go"))
	srv.AddMRDiff(3, glDiff("", "gone.md"))
	srv.AddMRDiff(3, glDiff("notes/x.md", "src/x.go"))
	got, err := g.ChangedPaths(context.Background(), 3)
	if want := []string{"a.go", "gone.md", "notes/x.md"}; err != nil || !slices.Equal(got, want) {
		t.Errorf("ChangedPaths = %v, %v; want %v", got, err, want)
	}
}

// CompletedAt is the finished_at of a job; a running job has none.
func TestGitLabChecksCompletedAt(t *testing.T) {
	srv, g := glClient(t)
	srv.AddMR(jsonObjects(t, `[{"iid": 3, "state": "opened"}]`)[0])
	srv.AddMRPipeline(3, 41)
	for _, job := range jsonObjects(t, `[
		{"id": 1, "name": "done", "status": "failed", "finished_at": "2027-01-01T10:00:00.5Z"},
		{"id": 2, "name": "busy", "status": "running", "finished_at": null}]`) {
		srv.AddJob(41, job)
	}
	got, err := g.Checks(context.Background(), 3)
	if err != nil || len(got) != 2 {
		t.Fatalf("Checks = %+v, %v", got, err)
	}
	if want := time.Date(2027, 1, 1, 10, 0, 0, 500_000_000, time.UTC); !got[0].CompletedAt.Equal(want) {
		t.Errorf("done: CompletedAt = %v, want %v", got[0].CompletedAt, want)
	}
	if !got[1].CompletedAt.IsZero() {
		t.Errorf("busy: CompletedAt = %v, want zero", got[1].CompletedAt)
	}
}
