package cli

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/dispatch"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

// The red jobs of the fake checks.
const (
	jobBuild = "build"
	jobTest  = "test"
)

// checksForge answers Checks from checks per PR number, or fails for a number in fail, and
// records each number it was asked for. JobLog answers from logs per job id, ErrNoJobLog for an
// id without one, and records each id in logged.
type checksForge struct {
	forge.Forge
	checks map[int][]forge.Check
	fail   map[int]bool
	asked  []int
	logs   map[int64]string
	logged []int64
}

func (f *checksForge) JobLog(_ context.Context, job int64) (string, error) {
	f.logged = append(f.logged, job)
	log, ok := f.logs[job]
	if !ok {
		return "", forge.ErrNoJobLog
	}
	return log, nil
}

func (f *checksForge) Checks(_ context.Context, number int) ([]forge.Check, error) {
	f.asked = append(f.asked, number)
	if f.fail[number] {
		return nil, errors.New("forge down")
	}
	return f.checks[number], nil
}

// failedJobsInput is one item with the PRs prs, and the decider of ci-rerun when kind is not "".
func failedJobsInput(kind decision.DeciderKind, prs ...forge.PR) dispatch.RepoInput {
	in := dispatch.RepoInput{Snapshot: dispatch.Snapshot{Items: []dispatch.Item{{Issue: 1, PRs: prs}}}}
	if kind != "" {
		in.Deciders = map[string]decision.DeciderKind{decision.PointCIRerun: kind}
	}
	return in
}

// redPR is an open red PR of this repository on ref.
func redPR(n int, ref string) forge.PR {
	return forge.PR{Number: n, State: "OPEN", HeadRef: ref, HeadSHA: "abc1234", Checks: "FAILURE"}
}

// withFailedJobs reads the checks of an open red PR of this repository only while the decider of
// ci-rerun is human, and keeps the failed checks with a job id, in order, once each. Red when it
// reads under rule (extra API calls), reads a fork, a green or the default branch's PR, keeps a
// commit status (Job 0) or a passing job, or crashes on a failed read.
func TestWithFailedJobs(t *testing.T) {
	repo := repoconfig.Repo{Slug: "o/r", DefaultBranch: "main"}
	f := &checksForge{checks: map[int][]forge.Check{
		1: {{Name: "build", Bucket: "fail", Job: 11}, {Name: "lint", Bucket: "pass", Job: 12},
			{Name: "status", Bucket: "fail"}, {Name: "test", Bucket: "fail", Job: 13}, {Name: "build", Bucket: "fail", Job: 14}},
	}, fail: map[int]bool{6: true}}
	fork, green, trunk, closed := redPR(2, "fork"), redPR(3, "green"), redPR(4, "main"), redPR(5, "old")
	fork.CrossRepo, green.Checks, closed.State = true, "SUCCESS", "CLOSED"
	prs := []forge.PR{redPR(1, "feat"), fork, green, trunk, closed, redPR(6, "down")}

	for _, kind := range []decision.DeciderKind{"", decision.KindRule} {
		in := failedJobsInput(kind, prs...)
		withFailedJobs(context.Background(), f, repo, &in, &strings.Builder{})
		if len(f.asked) != 0 || in.Snapshot.Items[0].PRs[0].FailedJobs != nil {
			t.Fatalf("decider %q: asked %v, jobs %q, want no read", kind, f.asked, in.Snapshot.Items[0].PRs[0].FailedJobs)
		}
	}

	in := failedJobsInput(decision.KindHuman, prs...)
	var report strings.Builder
	withFailedJobs(context.Background(), f, repo, &in, &report)
	if want := []int{1, 6}; !reflect.DeepEqual(f.asked, want) {
		t.Errorf("asked %v, want %v", f.asked, want)
	}
	got := in.Snapshot.Items[0].PRs
	if want := []string{"build", "test"}; !reflect.DeepEqual(got[0].FailedJobs, want) {
		t.Errorf("FailedJobs = %q, want %q", got[0].FailedJobs, want)
	}
	if got[5].FailedJobs != nil || !strings.Contains(report.String(), "#6") {
		t.Errorf("failed read: jobs %q, report %q, want none and a line naming #6", got[5].FailedJobs, report.String())
	}
}

// Under agent each failed job name gets the log of its first failed check with a job id (the one
// RerunJob runs), cut to the end, and the PR the newest completion per job. Under human no
// log is read, under rule nothing at all. Red when rule or human costs a JobLog call, a later job
// of the same name or a passing one is read, the log is not cut, or JobDoneAt drops a passing job,
// keeps a running one or a commit status, or takes an older time.
func TestWithFailedJobsReadsLogsForAgent(t *testing.T) {
	repo := repoconfig.Repo{Slug: "o/r", DefaultBranch: "main"}
	at := func(h int) time.Time { return time.Date(2027, 1, 1, h, 0, 0, 0, time.UTC) }
	f := &checksForge{checks: map[int][]forge.Check{1: {
		{Name: "build", Bucket: "fail", Job: 11, CompletedAt: at(9)},
		{Name: "lint", Bucket: "pass", Job: 12, CompletedAt: at(20)},
		{Name: "status", Bucket: "fail", CompletedAt: at(21)},
		{Name: "busy", Bucket: "pending", Job: 15},
		{Name: "test", Bucket: "fail", Job: 13, CompletedAt: at(11)},
		{Name: "build", Bucket: "fail", Job: 14, CompletedAt: at(10)},
	}}, logs: map[int64]string{11: strings.Repeat("x", 9000) + "\nboom\n", 13: "FAIL\n", 14: "other\n"}}

	for _, kind := range []decision.DeciderKind{decision.KindRule, decision.KindHuman} {
		in := failedJobsInput(kind, redPR(1, "feat"))
		withFailedJobs(context.Background(), f, repo, &in, &strings.Builder{})
		if pr := in.Snapshot.Items[0].PRs[0]; len(f.logged) != 0 || pr.FailedJobLogs != nil {
			t.Fatalf("decider %q: logged %v, logs %q, want no log read", kind, f.logged, pr.FailedJobLogs)
		}
	}

	in := failedJobsInput(decision.KindAgent, redPR(1, "feat"))
	withFailedJobs(context.Background(), f, repo, &in, &strings.Builder{})
	pr := in.Snapshot.Items[0].PRs[0]
	if want := []int64{11, 13}; !reflect.DeepEqual(f.logged, want) {
		t.Errorf("logged %v, want %v", f.logged, want)
	}
	if want := map[string]string{jobBuild: "boom\n", jobTest: "FAIL\n"}; !reflect.DeepEqual(pr.FailedJobLogs, want) {
		t.Errorf("FailedJobLogs = %q, want %q", pr.FailedJobLogs, want)
	}
	if want := []string{"build", "test"}; !reflect.DeepEqual(pr.FailedJobs, want) {
		t.Errorf("FailedJobs = %q, want %q", pr.FailedJobs, want)
	}
	if want := map[string]time.Time{jobBuild: at(10), "lint": at(20), jobTest: at(11)}; !reflect.DeepEqual(pr.JobDoneAt, want) {
		t.Errorf("JobDoneAt = %v, want %v", pr.JobDoneAt, want)
	}
}

// A job without a readable log keeps its place: an empty log and a line naming it, and the next
// job is still read. Red when the error drops the job or ends the loop.
func TestWithFailedJobsLogError(t *testing.T) {
	repo := repoconfig.Repo{Slug: "o/r", DefaultBranch: "main"}
	f := &checksForge{checks: map[int][]forge.Check{1: {
		{Name: "build", Bucket: "fail", Job: 11}, {Name: "test", Bucket: "fail", Job: 13},
	}}, logs: map[int64]string{13: "FAIL\n"}}
	in := failedJobsInput(decision.KindAgent, redPR(1, "feat"))
	var report strings.Builder
	withFailedJobs(context.Background(), f, repo, &in, &report)
	pr := in.Snapshot.Items[0].PRs[0]
	if want := map[string]string{jobBuild: "", jobTest: "FAIL\n"}; !reflect.DeepEqual(pr.FailedJobLogs, want) {
		t.Errorf("FailedJobLogs = %q, want %q", pr.FailedJobLogs, want)
	}
	if want := []string{"build", "test"}; !reflect.DeepEqual(pr.FailedJobs, want) {
		t.Errorf("FailedJobs = %q, want %q", pr.FailedJobs, want)
	}
	if got := report.String(); !strings.Contains(got, `"build"`) || strings.Contains(got, `"test"`) {
		t.Errorf("report %q, want a line for build only", got)
	}
}

// tailLog keeps the end of a log within max bytes, from a line boundary; a single longer line
// keeps its last bytes, on a whole rune.
func TestTailLogKeepsEnd(t *testing.T) {
	for _, c := range []struct {
		log  string
		max  int
		want string
	}{
		{"", 8, ""},
		{"ab\ncd\n", 6, "ab\ncd\n"},
		{"one\ntwo\nthree\n", 10, "two\nthree\n"},
		{"one\ntwo\nthree\n", 9, "three\n"},
		{"abcdefghij\n", 5, "ghij\n"},
		{"aaé€", 4, "€"},
	} {
		if got := tailLog(c.log, c.max); got != c.want {
			t.Errorf("tailLog(%q, %d) = %q, want %q", c.log, c.max, got, c.want)
		}
	}
}
