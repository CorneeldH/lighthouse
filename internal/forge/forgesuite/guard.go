package forgesuite

import (
	"context"
	"errors"
	"sort"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/forge"
)

// refuseAll is a Guard that refuses every write.
type refuseAll struct{}

func (refuseAll) Check(context.Context, forge.GuardCtx, []forge.GuardField) error {
	return &forge.RefusedError{Detail: "body:1: token"}
}

// guardCalls calls each guarded Forge method once with a valid input. The keys must equal the
// guarded methods of the forge package; a test in that package requires it.
var guardCalls = map[string]func(context.Context, forge.Forge) error{
	"CreateComment": func(ctx context.Context, f forge.Forge) error {
		_, err := f.CreateComment(ctx, 1, "text")
		return err
	},
	"CreateChangeComment": func(ctx context.Context, f forge.Forge) error {
		_, err := f.CreateChangeComment(ctx, 1, "text")
		return err
	},
	"CreateIssue": func(ctx context.Context, f forge.Forge) error {
		_, err := f.CreateIssue(ctx, forge.NewIssue{Title: "t", Body: "b", Labels: []string{"bug"}, Milestone: "M3"})
		return err
	},
	"CreateChange": func(ctx context.Context, f forge.Forge) error {
		_, err := f.CreateChange(ctx, forge.NewPR{Title: "t", Body: "b", Head: "h", Base: "main"})
		return err
	},
	"CreatePR": func(ctx context.Context, f forge.Forge) error {
		_, err := f.CreatePR(ctx, forge.NewPR{Title: "t", Body: "b", Head: "h", Base: "main"})
		return err
	},
	"CreateAdvisory": func(ctx context.Context, f forge.Forge) error {
		_, err := f.CreateAdvisory(ctx, forge.NewAdvisory{Title: "t", Body: "b"})
		return err
	},
	"EditIssue": func(ctx context.Context, f forge.Forge) error {
		s := "text"
		_, err := f.EditIssue(ctx, 1, forge.IssueEdit{Title: &s, Body: &s, AddLabels: []string{"bug"}})
		return err
	},
	"UpdateIssueBody": func(ctx context.Context, f forge.Forge) error { return f.UpdateIssueBody(ctx, 1, "text") },
	"UpdatePRBody":    func(ctx context.Context, f forge.Forge) error { return f.UpdatePRBody(ctx, 1, "text") },
	"UpdatePRTitle":   func(ctx context.Context, f forge.Forge) error { return f.UpdatePRTitle(ctx, 1, "text") },
	"CloseIssue":      func(ctx context.Context, f forge.Forge) error { return f.CloseIssue(ctx, 1, "text") },
	"ReopenIssue":     func(ctx context.Context, f forge.Forge) error { return f.ReopenIssue(ctx, 1, "text") },
	"ClosePR":         func(ctx context.Context, f forge.Forge) error { return f.ClosePR(ctx, 1, "text") },
	"CreateMilestone": func(ctx context.Context, f forge.Forge) error {
		_, err := f.CreateMilestone(ctx, "t", "d")
		return err
	},
	"EditMilestone": func(ctx context.Context, f forge.Forge) error {
		s := "text"
		_, err := f.EditMilestone(ctx, 1, &s, &s, nil)
		return err
	},
	"CreateLabel": func(ctx context.Context, f forge.Forge) error { return f.CreateLabel(ctx, "bug", "ff0000") },
	"RenameLabel": func(ctx context.Context, f forge.Forge) error { return f.RenameLabel(ctx, "bug", "defect") },
	"API": func(ctx context.Context, f forge.Forge) error {
		_, err := f.API(ctx, forge.APIRequest{Method: "POST", Path: "/repos/o/r/issues", Fields: []forge.APIField{{Name: "body", Value: "text"}}})
		return err
	},
}

// GuardedMethods are the Forge methods guardRefusesWritesWithZeroRequests calls, sorted.
func GuardedMethods() []string {
	out := make([]string, 0, len(guardCalls))
	for m := range guardCalls {
		out = append(out, m)
	}
	sort.Strings(out)
	return out
}

// guardRefusesWritesWithZeroRequests opens the forge with a Guard that refuses everything and
// calls each guarded method: each answers a *forge.RefusedError and nothing reaches the server.
func guardRefusesWritesWithZeroRequests(t *testing.T, f Fixture) {
	for _, m := range GuardedMethods() {
		t.Run(m, func(t *testing.T) {
			g := f.OpenGuarded(t, refuseAll{})
			before := f.RequestCount()
			err := guardCalls[m](t.Context(), g)
			var re *forge.RefusedError
			if !errors.As(err, &re) {
				t.Fatalf("%s error = %v, want *forge.RefusedError", m, err)
			}
			if got := f.RequestCount() - before; got != 0 {
				t.Errorf("%s sent %d requests, want 0", m, got)
			}
		})
	}
}
