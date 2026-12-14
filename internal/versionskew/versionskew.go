// Package versionskew compares the lighthouse version a repository was last upgraded to with the
// version of the running binary. It is a leaf package: it imports neither config, pins, selfupdate,
// forge nor manifest, so config can use it without an import cycle.
package versionskew

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"
)

// Relation is how the repository version stands to the binary version.
type Relation int

const (
	// Same means equal, or not comparable (dev, empty or not a release tag): treated as no skew.
	Same Relation = iota
	// RepoOlder means the repository was upgraded with an older lighthouse than the binary.
	RepoOlder
	// RepoNewer means the repository was upgraded with a newer lighthouse than the binary.
	RepoNewer
)

// manifestPath is the manifest, relative to the repository root.
const manifestPath = ".lighthouse/manifest.toml"

// tagRe accepts vX.Y.Z with an optional -dev.N or -rc.N suffix, as selfupdate.channelTagRe does;
// N has no leading zero. The groups are major, minor, patch, label and number.
var tagRe = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(?:-(dev|rc)\.(0|[1-9][0-9]*))?$`)

type tag struct {
	core  [3]uint64
	label string // "", "dev" or "rc"
	n     uint64
}

func parseTag(s string) (tag, bool) {
	m := tagRe.FindStringSubmatch(s)
	if m == nil {
		return tag{}, false
	}
	var t tag
	for i := range t.core {
		v, err := strconv.ParseUint(m[i+1], 10, 64)
		if err != nil {
			return tag{}, false
		}
		t.core[i] = v
	}
	t.label = m[4]
	if t.label != "" {
		v, err := strconv.ParseUint(m[5], 10, 64)
		if err != nil {
			return tag{}, false
		}
		t.n = v
	}
	return t, true
}

// compare orders by semver precedence: a prerelease sorts before its release, and
// dev sorts before rc (lexical order of the label, as pins.Version.Compare does).
func (a tag) compare(b tag) int {
	for i := range a.core {
		if c := cmp(a.core[i], b.core[i]); c != 0 {
			return c
		}
	}
	switch {
	case a.label == b.label:
		return cmp(a.n, b.n)
	case a.label == "":
		return 1
	case b.label == "":
		return -1
	}
	return strings.Compare(a.label, b.label)
}

func cmp(a, b uint64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// Compare says how repo stands to binary. Only when both are strict release tags
// (vX.Y.Z[-dev.N|-rc.N]) can it return RepoOlder or RepoNewer; anything else is Same.
func Compare(repo, binary string) Relation {
	r, ok := parseTag(repo)
	if !ok {
		return Same
	}
	b, ok := parseTag(binary)
	if !ok {
		return Same
	}
	switch r.compare(b) {
	case -1:
		return RepoOlder
	case 1:
		return RepoNewer
	}
	return Same
}

// RepoVersion returns the top-level version of the manifest in dir, or "" when the manifest
// is missing, is not valid TOML or has no string version.
func RepoVersion(dir string) string {
	data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(manifestPath)))
	if err != nil {
		return ""
	}
	var top struct {
		Version string `toml:"version"`
	}
	if _, err := toml.Decode(string(data), &top); err != nil {
		return ""
	}
	return top.Version
}

// Message is the notice for a repository whose version differs from the binary's.
func Message(repo, binary string) string {
	return fmt.Sprintf("lighthouse.toml: repo draait %s, deze binary is %s: lighthouse self-update", repo, binary)
}
