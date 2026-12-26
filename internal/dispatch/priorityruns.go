package dispatch

import "github.com/CorneeldH/lighthouse/internal/priorities"

// PriorityRuns maps run views to the runs the prioritisation view shows next to an issue.
// The result is never nil.
func PriorityRuns(views []RunView) []priorities.Run {
	out := make([]priorities.Run, 0, len(views))
	for _, v := range views {
		out = append(out, priorities.Run{Repo: v.Repo, Issue: v.Issue, State: v.State, Phase: v.Phase})
	}
	return out
}

// PriorityWaiting maps waiting views to the waiting issues the prioritisation view marks. The
// result and every Numbers are never nil.
func PriorityWaiting(views []WaitingView) []priorities.Waiting {
	out := make([]priorities.Waiting, 0, len(views))
	for _, v := range views {
		numbers := append([]int{}, v.Numbers...)
		out = append(out, priorities.Waiting{Repo: v.Repo, Issue: v.Issue, On: v.On, Numbers: numbers})
	}
	return out
}
