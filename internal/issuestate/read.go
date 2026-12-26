package issuestate

import (
	"context"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

// Keep reports whether the comments of author login count. The dispatcher's Trust
// ([dispatch] answer_permissions) is one; issuestate cannot build it itself, dispatch imports it.
type Keep func(ctx context.Context, login string) (bool, error)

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
// the comments of authors keep accepts only: an answer by an untrusted author then leaves a
// question open, as it does for the dispatcher. A nil keep accepts every comment.
func Read(ctx context.Context, env Env, nr int, keep Keep) (Snapshot, error) {
	t, _, err := load(ctx, env)
	if err != nil {
		return Snapshot{}, err
	}
	in, comments, err := t.read(ctx, env, nr, keep)
	if err != nil {
		return Snapshot{}, err
	}
	return Snapshot{Forge: t.f, Labels: t.labels, Comments: comments, Input: in, State: Of(in, t.labels)}, nil
}

// keptComments reads the comments of issue nr and keeps those whose author keep accepts; a nil
// keep keeps all. A failed trust check fails the read.
func keptComments(ctx context.Context, f forge.Forge, nr int, keep Keep) ([]protocol.Comment, error) {
	all, err := f.Comments(ctx, nr)
	if err != nil || keep == nil {
		return all, err
	}
	kept := make([]protocol.Comment, 0, len(all))
	for _, c := range all {
		ok, err := keep(ctx, c.Author)
		if err != nil {
			return nil, err
		}
		if ok {
			kept = append(kept, c)
		}
	}
	return kept, nil
}
