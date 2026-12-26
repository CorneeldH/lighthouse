package dispatch

import (
	"reflect"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/runs"
)

const (
	jobBuild = "build"
	jobTest  = "test"
	head12   = "abc123"
)

// ciRerunAsks is the summary of the ci-rerun Question about job on PR #12 at abc123.
func ciRerunAsks(job string) string {
	return string(KindDecisionQuestion) + "::" + ciRerunArg(12, head12, job)
}

// humanCIRerun sets the effective decider of ci-rerun to human, as [decisions.ci-rerun] would.
func humanCIRerun(in *Input) {
	in.Repos[0].Deciders = map[string]decision.DeciderKind{decision.PointCIRerun: decision.KindHuman}
}

// failedJobs gives PR #12 the red Actions jobs names.
func failedJobs(names ...string) func(*Input) {
	return func(in *Input) { pr12(in).FailedJobs = names }
}

// spentJob gives the history a row that holds the ci-rerun key of job on PR #12 at abc123.
func spentJob(job string) func(*Input) {
	return func(in *Input) {
		addRows(in, runs.Row{ID: 90, Issue: 7, Outcome: runs.Done, Command: cmdDecision,
			TriggerKey: ciRerunKey(12, head12, job), Branch: "issue-7-bouw-de-keten"})
	}
}

// redSummary is Decide's summary of settle-green-pr-done with red checks after mutate.
func redSummary(t *testing.T, mutate func(*Input)) []string {
	t.Helper()
	in := loadInput(t, "settle-green-pr-done")
	all(red, mutate)(&in)
	return summary(Decide(in))
}

// Without [decisions.ci-rerun] the red own PR keeps the fix-pr route, failed jobs or not: three
// fix-pr starts, then the ceiling. Red when ciRerunRequest reads an absent decider as human.
func TestCIRerunDefaultKeepsFixPRRoute(t *testing.T) {
	keys := []string{"fixpr:12:s1", "fixpr:12:s2", "fixpr:12:s3"}
	for n := 0; n <= len(keys); n++ {
		earlier := func(in *Input) { addRows(in, fixRows(keys[:n]...)...) }
		without := redSummary(t, earlier)
		with := redSummary(t, all(earlier, failedJobs(jobBuild)))
		if !reflect.DeepEqual(with, without) {
			t.Errorf("%d fix-pr runs: summary %q with failed jobs, %q without", n, with, without)
		}
		want := []string{fixClose12, "start:reason_pr_red:"}
		if n == len(keys) {
			want = []string{"return:reason_pr_red_ceiling:"}
		}
		if !reflect.DeepEqual(with, want) {
			t.Errorf("%d fix-pr runs: summary %q, want %q", n, with, want)
		}
	}
}

// With decider human a red own PR with a failed job closes the run on the ci-rerun Question about
// that job on its head, with the asked record and no fix-pr start. Red when fixPR starts fix-pr
// first, or the Question loses its point, object, job or session.
func TestCIRerunHumanAsksQuestion(t *testing.T) {
	in := loadInput(t, "settle-green-pr-done")
	all(red, humanCIRerun, failedJobs(jobBuild))(&in)
	got := Decide(in)
	if s := summary(got); !reflect.DeepEqual(s, []string{ciRerunAsks(jobBuild)}) {
		t.Fatalf("summary = %q, want only the ci-rerun Question", s)
	}
	a := got[len(got)-1]
	if a.RunID != 5 || a.PR != 12 || a.HeadSHA != head12 || a.Job != jobBuild || !a.End || a.Outcome != runs.Question {
		t.Errorf("question = %+v, want run 5 closed as question on job build of PR 12 at abc123", a)
	}
	want := decision.Decision{Point: decision.PointCIRerun, Object: decision.ObjectJobOf(12, head12, jobBuild),
		Decider: decision.KindHuman, Session: row5(&in).SessionID}
	if a.Decision == nil || *a.Decision != want {
		t.Errorf("Decision = %+v, want %+v", a.Decision, want)
	}
}

// Decider human without a failed job (a commit status only, or a failed read) keeps the fix-pr
// route. Red when ciRerunRequest asks about no job.
func TestCIRerunNoJobsFallsBackToRed(t *testing.T) {
	if s := redSummary(t, humanCIRerun); !reflect.DeepEqual(s, []string{fixClose12, "start:reason_pr_red:"}) {
		t.Errorf("summary = %q, want the fix-pr start", s)
	}
}

// A job whose key is spent on this head is not asked again: the next red job is; with every job
// spent the fix-pr route takes over. Red when ciRerunRequest ignores the key or its head.
func TestCIRerunSkipsSpentJob(t *testing.T) {
	two := all(humanCIRerun, failedJobs(jobBuild, jobTest))
	for _, tt := range []struct {
		name   string
		mutate func(*Input)
		want   []string
	}{
		{"first spent", all(two, spentJob(jobBuild)), []string{ciRerunAsks(jobTest)}},
		{"both spent", all(two, spentJob(jobBuild), spentJob(jobTest)), []string{fixClose12, "start:reason_pr_red:"}},
		{"spent on another head", all(two, func(in *Input) {
			addRows(in, runs.Row{ID: 91, Issue: 7, Outcome: runs.Done, Command: cmdDecision,
				TriggerKey: ciRerunKey(12, "old111", jobBuild)})
		}), []string{ciRerunAsks(jobBuild)}},
	} {
		if s := redSummary(t, tt.mutate); !reflect.DeepEqual(s, tt.want) {
			t.Errorf("%s: summary = %q, want %q", tt.name, s, tt.want)
		}
	}
}

// At maxRerunsPerHead decision rows of ci-rerun on this head no Question follows: the fix-pr route
// takes over. Red when ciRerunRequest skips the ceiling.
func TestCIRerunCeilingFallsBackToRed(t *testing.T) {
	jobs := []string{"a", "b", "c", jobBuild}
	mutate := humanCIRerun
	for _, job := range jobs[:maxRerunsPerHead] {
		mutate = all(mutate, spentJob(job))
	}
	if s := redSummary(t, all(mutate, failedJobs(jobs...))); !reflect.DeepEqual(s, []string{fixClose12, "start:reason_pr_red:"}) {
		t.Errorf("summary = %q, want the fix-pr start at the ceiling", s)
	}
}

// Only the run's own PR is asked about: a fork or a PR on another branch gets no Question. Red
// when ciRerunRequest runs outside ownOpenPR.
func TestCIRerunOnlyOwnPR(t *testing.T) {
	base := all(humanCIRerun, failedJobs(jobBuild))
	for name, m := range map[string]func(*Input){
		"fork":         func(in *Input) { pr12(in).CrossRepo = true },
		"other branch": func(in *Input) { pr12(in).HeadRef = "other-branch" },
	} {
		s := redSummary(t, all(base, m))
		for _, line := range s {
			if line == ciRerunAsks(jobBuild) {
				t.Errorf("%s: summary = %q, want no ci-rerun Question", name, s)
			}
		}
	}
}

// A conflicting own PR whose checks are not red is not asked about, failed jobs or not. Red when
// ciRerunRequest ignores fixCause.
func TestCIRerunOnlyForRedCause(t *testing.T) {
	in := loadInput(t, "settle-green-pr-done")
	all(conflict, humanCIRerun, failedJobs(jobBuild))(&in)
	if s := summary(Decide(in)); !reflect.DeepEqual(s, []string{fixClose12, "start:reason_pr_conflict:"}) {
		t.Errorf("summary = %q, want the conflict fix-pr start", s)
	}
}
