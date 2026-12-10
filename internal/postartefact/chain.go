package postartefact

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/protocol"
)

// Chain is the newest complete, trusted version of one artefact chain (kind and file).
type Chain struct {
	Kind, File string
	Version    int
	// Content is the rebuilt file; it hashes to Hash.
	Content []byte
	Hash    string
	// Skipped names the authors whose comments in this chain were ignored, and why.
	Skipped []string
}

type chainKey struct{ kind, file string }

// verdicts remembers what trust said per author.
type verdicts struct {
	trust func(string) (bool, error)
	cache map[string]string // login -> "" for trusted, else the reason
}

// reason is why login is not trusted; "" when it is. A failed role lookup is a reason: such an
// author is never trusted silently.
func (v *verdicts) reason(login string) string {
	if r, ok := v.cache[login]; ok {
		return r
	}
	r := ""
	ok, err := v.trust(login)
	switch {
	case err != nil:
		r = "role not readable: " + err.Error()
	case !ok:
		r = "not trusted"
	}
	v.cache[login] = r
	return r
}

// Chains reads the chains of kind ("" for every kind) in the comments of issue nr: per chain the
// newest complete version whose comments all come from trusted authors and whose rebuilt content
// hashes to its metadata. A comment of any other author is ignored and named in Skipped; nothing
// is read unfiltered. The result is sorted on kind and file. A chain with no trusted complete
// version is left out, and dropped names the authors skipped in those chains (login and reason,
// never their text), so a caller can still say who was ignored.
func Chains(ctx context.Context, f forge.Forge, nr int, kind string, trust func(login string) (bool, error)) (chains []Chain, dropped []string, err error) {
	if trust == nil {
		return nil, nil, errors.New("no trust function: comments are never read unfiltered")
	}
	comments, err := f.Comments(ctx, nr)
	if err != nil {
		return nil, nil, fmt.Errorf("forge failed: %w", err)
	}
	v := &verdicts{trust: trust, cache: map[string]string{}}
	for _, k := range chainKeys(comments, kind) {
		c, skipped, ok := buildChain(comments, k, v)
		if ok {
			chains = append(chains, c)
			continue
		}
		for _, line := range skipped {
			if !slices.Contains(dropped, line) {
				dropped = append(dropped, line)
			}
		}
	}
	return chains, dropped, nil
}

// chainKeys are the chains in comments, of kind unless that is empty, sorted.
func chainKeys(comments []protocol.Comment, kind string) []chainKey {
	seen := map[chainKey]bool{}
	var keys []chainKey
	for _, c := range comments {
		m, ok := protocol.ParseArtefactMeta(c.Body)
		k := chainKey{m.Kind, m.File}
		if ok && (kind == "" || m.Kind == kind) && !seen[k] {
			seen[k] = true
			keys = append(keys, k)
		}
	}
	sort.Slice(keys, func(i, j int) bool {
		return keys[i].kind < keys[j].kind || keys[i].kind == keys[j].kind && keys[i].file < keys[j].file
	})
	return keys
}

// trustedOf keeps the comments of the chain from trusted authors and names the others.
func trustedOf(comments []protocol.Comment, k chainKey, v *verdicts) (kept []protocol.Comment, skipped []string) {
	for _, c := range comments {
		m, ok := protocol.ParseArtefactMeta(c.Body)
		if !ok || m.Kind != k.kind || m.File != k.file {
			continue
		}
		r := v.reason(c.Author)
		if r == "" {
			kept = append(kept, c)
			continue
		}
		line := fmt.Sprintf("comments of %q skipped (%s)", c.Author, r)
		if !slices.Contains(skipped, line) {
			skipped = append(skipped, line)
		}
	}
	return kept, skipped
}

// buildChain is the newest complete trusted version of k that hashes to its metadata. Without one
// it still returns the skipped lines of k.
func buildChain(comments []protocol.Comment, k chainKey, v *verdicts) (Chain, []string, bool) {
	kept, skipped := trustedOf(comments, k, v)
	for {
		parts := protocol.CurrentArtefact(kept, k.kind, k.file)
		if len(parts) == 0 {
			return Chain{}, skipped, false
		}
		meta, _ := protocol.ParseArtefactMeta(parts[0].Body)
		if content, ok := rebuilt(parts, meta.Hash); ok {
			return Chain{Kind: k.kind, File: k.file, Version: meta.Version, Content: []byte(content),
				Hash: meta.Hash, Skipped: skipped}, skipped, true
		}
		kept = withoutVersion(kept, k, meta.Version)
	}
}

// rebuilt joins the parts and checks the result against hash.
func rebuilt(parts []protocol.Comment, hash string) (string, bool) {
	bodies := make([]string, len(parts))
	for i, p := range parts {
		bodies[i] = p.Body
	}
	content, ok := protocol.ArtefactContent(bodies)
	return content, ok && protocol.ArtefactHash([]byte(content)) == hash
}

// withoutVersion drops the comments of one version of the chain.
func withoutVersion(comments []protocol.Comment, k chainKey, version int) []protocol.Comment {
	return slices.DeleteFunc(slices.Clone(comments), func(c protocol.Comment) bool {
		m, ok := protocol.ParseArtefactMeta(c.Body)
		return ok && m.Kind == k.kind && m.File == k.file && m.Version == version
	})
}
