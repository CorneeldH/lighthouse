package waitdate

import (
	"context"
	"fmt"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/protocol"
)

// Trust decides whether a comment author may set a wait date: a repository role of admin,
// maintain or write. It asks once per login and keeps the answer. Not safe for concurrent use.
type Trust struct {
	forge forge.Forge
	cache map[string]bool
}

// NewTrust returns a Trust for the repo of f.
func NewTrust(f forge.Forge) *Trust {
	return &Trust{forge: f, cache: map[string]bool{}}
}

// Trusted reports whether login has write access. An empty login and a login the repo does
// not know are not trusted; neither is an error. A failed request is.
func (t *Trust) Trusted(ctx context.Context, login string) (bool, error) {
	if login == "" {
		return false, nil
	}
	if ok, found := t.cache[login]; found {
		return ok, nil
	}
	role, err := t.forge.Role(ctx, login)
	if err != nil {
		return false, fmt.Errorf("waitdate: role of %s: %w", login, err)
	}
	ok := role == "admin" || role == "maintain" || role == "write"
	t.cache[login] = ok
	return ok, nil
}

// TrustedComments reads the comments of issue nr and keeps those of trusted authors, in the
// order the forge returned them (oldest first).
func TrustedComments(ctx context.Context, f forge.Forge, nr int, t *Trust) ([]protocol.Comment, error) {
	all, err := f.Comments(ctx, nr)
	if err != nil {
		return nil, fmt.Errorf("waitdate: comments of #%d: %w", nr, err)
	}
	return t.Filter(ctx, all)
}

// Filter keeps the comments of all whose author is trusted, in their order.
func (t *Trust) Filter(ctx context.Context, all []protocol.Comment) ([]protocol.Comment, error) {
	var out []protocol.Comment
	for _, c := range all {
		ok, err := t.Trusted(ctx, c.Author)
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, c)
		}
	}
	return out, nil
}
