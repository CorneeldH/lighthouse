package vulnscan

import (
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/fnmatch"
	"github.com/CorneeldH/lighthouse/internal/manifest"
	"github.com/CorneeldH/lighthouse/internal/packs"
	"github.com/CorneeldH/lighthouse/pack"
)

// Scope says which files of a repo the scan cares about: the lockfiles it scans and the files whose
// change should trigger a scan.
type Scope struct {
	lockfiles, triggers, exclude []string
}

// NewScope merges the declarations of the language packs; exclude holds fnmatch globs over the whole
// repo-relative path.
func NewScope(decls []packs.VulnScanDecl, exclude []string) Scope {
	var s Scope
	for _, d := range decls {
		s.lockfiles = append(s.lockfiles, d.Lockfiles...)
		s.triggers = append(s.triggers, d.Triggers...)
	}
	s.exclude = slices.Clone(exclude)
	return s
}

// ScopeFor builds the Scope of the packages in .lighthouse/manifest.toml of the repo at root, plus
// the packages of that manifest at ref (the default branch; "" for none): a push cannot drop a pack
// the default branch has.
func ScopeFor(root, ref string, exclude []string) (Scope, error) {
	m, err := manifest.Read(root)
	if err != nil {
		return Scope{}, err
	}
	var decls []packs.VulnScanDecl
	for _, name := range union(m.Packages, packagesAt(root, ref)) {
		sub, err := fs.Sub(pack.Files, name)
		if err != nil {
			return Scope{}, fmt.Errorf("pack %s: %w", name, err)
		}
		p, err := packs.Load(sub, name, m.Version)
		if err != nil {
			return Scope{}, fmt.Errorf("pack %s: %w", name, err)
		}
		if p.VulnScan != nil {
			decls = append(decls, *p.VulnScan)
		}
	}
	return NewScope(decls, exclude), nil
}

// Empty reports that no pack declares a lockfile, so there is nothing to scan.
func (s Scope) Empty() bool { return len(s.lockfiles) == 0 }

// IsLockfile reports whether p, a repo-relative path with "/", is a lockfile in scope.
func (s Scope) IsLockfile(p string) bool { return s.inScope(p) && baseMatches(s.lockfiles, p) }

// IsTrigger reports whether a change of p should start a scan: a trigger or a lockfile.
func (s Scope) IsTrigger(p string) bool {
	return s.inScope(p) && (baseMatches(s.triggers, p) || baseMatches(s.lockfiles, p))
}

// inScope is false for fixtures under testdata and for the excluded globs.
func (s Scope) inScope(p string) bool {
	if slices.Contains(strings.Split(p, "/"), "testdata") {
		return false
	}
	return !slices.ContainsFunc(s.exclude, func(g string) bool { return fnmatch.Match(g, p) })
}

func baseMatches(patterns []string, p string) bool {
	base := path.Base(p)
	return slices.ContainsFunc(patterns, func(g string) bool {
		ok, err := path.Match(g, base)
		return err == nil && ok
	})
}

// union is a followed by the elements of b that a does not hold.
func union(a, b []string) []string {
	out := slices.Clone(a)
	for _, x := range b {
		if !slices.Contains(out, x) {
			out = append(out, x)
		}
	}
	return out
}
