package issuestate

import (
	"context"
	"slices"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/protocol"
)

// commentForge is an inputForge whose issue has the comments of its fakeForge.
type commentForge struct{ inputForge }

func (c commentForge) Comments(ctx context.Context, nr int) ([]protocol.Comment, error) {
	return c.fakeForge.Comments(ctx, nr)
}

// onlyBot keeps the comments of the login bot and drops the rest.
func onlyBot(_ context.Context, _ forge.Forge, _ int, cs []protocol.Comment) ([]protocol.Comment, error) {
	return slices.DeleteFunc(cs, func(c protocol.Comment) bool { return c.Author != "bot" }), nil
}

// Classification: logic. Red when Read classifies the comments before the filter drops those of
// an untrusted author: the stranger's reply then answers the question and the issue leaves
// needs_action.
func TestReadDropsUntrustedComments(t *testing.T) {
	f := commentForge{inputForge{&fakeForge{comments: []protocol.Comment{
		{ID: 1, Author: "bot", Body: "🤖 Vraag\n\nA of B?"},
		{ID: 2, Author: "stranger", Body: "A"},
	}}}}
	env := closedEnv(t, f.fakeForge)
	env.Forge = func(context.Context) (forge.Forge, error) { return f, nil }
	env.Run = func(context.Context, string, int) (string, error) { return "", nil }
	for _, tc := range []struct {
		name     string
		filter   Filter
		open     bool
		comments int
	}{
		{"trusted only", onlyBot, true, 1},
		{"everyone", nil, false, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, err := Read(context.Background(), env, 7, tc.filter)
			if err != nil {
				t.Fatal(err)
			}
			if s.Input.OpenQuestion != tc.open || len(s.Comments) != tc.comments {
				t.Errorf("OpenQuestion %v with %d comments; want %v with %d", s.Input.OpenQuestion, len(s.Comments), tc.open, tc.comments)
			}
			if s.Forge == nil || s.Labels.NeedsAction != "needs-action" {
				t.Errorf("Read gave forge %v and labels %+v; want the forge and the repo labels", s.Forge, s.Labels)
			}
		})
	}
}
