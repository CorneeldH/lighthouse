package forge

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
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

// Pipelines of main come newest first; the head pipeline is still running and has no finished
// job of that name, an older one has a red job: that older job is the answer.
func TestGitLabRefChecksSkipsPendingAndMissing(t *testing.T) {
	srv, g := glClient(t)
	srv.AddRefPipeline("main", 50)
	srv.AddJob(50, map[string]any{"id": 5, "name": "macos", "status": "running"})
	srv.AddRefPipeline("main", 49) // a docs-only pipeline: no macos job
	srv.AddJob(49, map[string]any{"id": 4, "name": "linux", "status": "success"})
	srv.AddRefPipeline("main", 48)
	srv.AddJob(48, map[string]any{"id": 3, "name": "macos", "status": "failed", "web_url": "https://gl/j/3"})
	srv.AddRefPipeline("main", 47)
	srv.AddJob(47, map[string]any{"id": 2, "name": "macos", "status": "success"})
	srv.AddRefPipeline("other", 60) // another ref never counts
	srv.AddJob(60, map[string]any{"id": 6, "name": "macos", "status": "success"})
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
	srv.AddJob(50, map[string]any{"id": 5, "name": "macos", "status": "pending"})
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
	srv.AddMR(map[string]any{"iid": 3, "state": "opened"})
	var want []string
	for i := range 101 { // one more than a page
		p := fmt.Sprintf("f%03d.go", i)
		srv.AddMRDiff(3, map[string]any{"new_path": p, "old_path": p})
		want = append(want, p)
	}
	srv.AddMRDiff(3, map[string]any{"new_path": "", "old_path": "gone.md", "deleted_file": true})
	want = append(want, "gone.md")
	got, err := g.ChangeFiles(context.Background(), 3)
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("ChangeFiles = %v, %v; want %v", got, err, want)
	}
	srv.FailMRDiffsPage2(3)
	if got, err := g.ChangeFiles(context.Background(), 3); err == nil {
		t.Errorf("failing page 2: ChangeFiles = %d paths, nil; want an error", len(got))
	}
}
