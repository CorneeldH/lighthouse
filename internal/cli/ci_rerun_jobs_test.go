package cli

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/dispatch"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

// checksForge answers Checks from checks per PR number, or fails for a number in fail, and
// records each number it was asked for.
type checksForge struct {
	forge.Forge
	checks map[int][]forge.Check
	fail   map[int]bool
	asked  []int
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
