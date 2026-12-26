package issuestate

import (
	"context"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

// Filter turns the comments of issue nr, as f read them, into the ones that count, as the
// dispatcher counts them: only trusted authors ([dispatch] answer_permissions), only the token's
// 🚀. issuestate cannot build it itself, dispatch imports issuestate.
type Filter func(ctx context.Context, f forge.Forge, nr int, comments []protocol.Comment) ([]protocol.Comment, error)

// Snapshot is one live read of an issue: what its state follows from, the state itself, and the
// forge and labels to act on it with.
type Snapshot struct {
	Forge  forge.Forge
	Labels repoconfig.Labels
	// Comments are the kept comments of the issue, oldest first; Input is derived from them.
	Comments []protocol.Comment
	Input    Input
	State    Result
}

// Read loads the config, opens the forge and reads issue nr live, as `state show` does, but over
// the comments filter returns only: an answer by an untrusted author then leaves a question open,
// as it does for the dispatcher. A nil filter keeps every comment.
func Read(ctx context.Context, env Env, nr int, filter Filter) (Snapshot, error) {
	t, _, err := load(ctx, env)
	if err != nil {
		return Snapshot{}, err
	}
	in, comments, err := t.read(ctx, env, nr, filter)
	if err != nil {
		return Snapshot{}, err
	}
	return Snapshot{Forge: t.f, Labels: t.labels, Comments: comments, Input: in, State: Of(in, t.labels)}, nil
}

// keptComments reads the comments of issue nr and passes them through filter; a nil filter keeps
// all. A failed filter fails the read.
func keptComments(ctx context.Context, f forge.Forge, nr int, filter Filter) ([]protocol.Comment, error) {
	all, err := f.Comments(ctx, nr)
	if err != nil || filter == nil {
		return all, err
	}
	return filter(ctx, f, nr, all)
}
