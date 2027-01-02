package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/direction"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/server"
)

// directionReader reads the direction of a repo from its checkout: the entry of dirs ([dispatch]
// repos) with that slug or, without dirs, the repo root of the working directory for the --repo
// slug repo.
func directionReader(dirs []string, repo string) server.DirectionReader {
	return func(_ context.Context, slug string) (direction.Direction, error) {
		root, err := directionRoot(dirs, repo, slug)
		if err != nil {
			return direction.Direction{}, err
		}
		// An unparsable lighthouse.toml gives "": that is no other repo but an error of Read.
		if other := repoconfig.LenientSlug(root); other != "" && !strings.EqualFold(other, slug) {
			return direction.Direction{}, fmt.Errorf("%w: checkout at %s is %s, not %s", server.ErrLevelUnavailable, root, other, slug)
		}
		return direction.Read(root, repoconfig.LenientSource(root))
	}
}

// directionRoot is the checkout of slug: with dirs the entry of that name, else the repo root of
// the working directory when slug is repo. Without one it is ErrLevelUnavailable.
func directionRoot(dirs []string, repo, slug string) (string, error) {
	none := fmt.Errorf("%w: no checkout of %s on this machine", server.ErrLevelUnavailable, slug)
	if len(dirs) > 0 {
		return dispatchRoot(dirs, slug, none)
	}
	if repo == "" || !strings.EqualFold(repo, slug) {
		return "", none
	}
	root, err := config.RepoRoot()
	if err != nil {
		return "", none
	}
	return root, nil
}

// dispatchRoot is the entry of dirs that names slug, else none. An entry that cannot name its
// repo may be slug, so then its load error is returned instead; a removed checkout is none.
func dispatchRoot(dirs []string, slug string, none error) (string, error) {
	var unnamed error
	for _, l := range repoconfig.LoadAll(dirs) {
		name := l.Repo.Slug
		if name == "" {
			name = repoconfig.LenientSlug(l.Path)
		}
		if strings.EqualFold(name, slug) {
			return l.Path, nil
		}
		if name == "" && l.Err != nil && !errors.Is(l.Err, fs.ErrNotExist) && unnamed == nil {
			unnamed = fmt.Errorf("%s: %w", l.Path, l.Err)
		}
	}
	return "", cmp.Or(unnamed, none)
}
