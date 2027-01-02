package coconut

import (
	"context"

	"github.com/CorneeldH/lighthouse/internal/repoidentity"
)

// RepoKey is the key under which the gate-run history of a repository is written and read: the
// RemoteKey of its origin, equal for every worktree and clone of the project. It is empty when
// there is no usable origin; the writer then records nothing and the reader counts nothing.
func RepoKey(root string) string {
	url, set, err := repoidentity.Origin(context.Background(), root)
	if err != nil || !set {
		return ""
	}
	key, _ := repoidentity.RemoteKey(url)
	return key
}
