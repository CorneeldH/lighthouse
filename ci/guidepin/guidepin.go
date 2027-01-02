package main

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
)

// releaseTag is the one shape of a stable release tag: vMAJOR.MINOR.PATCH. The same shape is in
// ci/changelog (tagRe) and in the subject check of release.yml; keep them in step. The branch
// pattern release/vX.Y derived from it is in BranchOf, release.yml, release-train.yml and
// ci/changelog (branchRe in nextver.go, the Sprintf in split.go).
const releaseTag = `^v([0-9]+)\.([0-9]+)\.[0-9]+$`

var releaseTagRe = regexp.MustCompile(releaseTag)

// stampPrefix starts the line Stamp inserts; a line with this prefix is replaced, not repeated.
const stampPrefix = "> This guide is for lighthouse "

// Paths of the guide, relative to the source checkout and to the site.
const (
	sourceGuide = "docs/site/agents/install.md"
	siteGuide   = "agents/install.md"
)

// BranchOf returns the release branch of a stable tag: v0.28.3 gives release/v0.28. Any other
// shape (prerelease, calver, empty) is an error.
func BranchOf(tag string) (string, error) {
	m := releaseTagRe.FindStringSubmatch(tag)
	if m == nil {
		return "", fmt.Errorf("not a stable release tag: %q", tag)
	}
	return "release/v" + m[1] + "." + m[2], nil
}

// Stamp inserts `> This guide is for lighthouse <tag>.` after the title on line 1, with a blank
// line on both sides. An existing stamp line is replaced. Without a `# ` title on line 1 it is an
// error.
func Stamp(guide []byte, tag string) ([]byte, error) {
	title, rest, _ := bytes.Cut(guide, []byte("\n"))
	if !bytes.HasPrefix(title, []byte("# ")) {
		return nil, errors.New("guide has no `# ` title on line 1")
	}
	rest = trimBlankLines(rest)
	if bytes.HasPrefix(rest, []byte(stampPrefix)) {
		_, rest, _ = bytes.Cut(rest, []byte("\n"))
		rest = trimBlankLines(rest)
	}
	var out bytes.Buffer
	out.Write(title)
	out.WriteString("\n\n" + stampPrefix + tag + ".\n")
	if len(rest) > 0 {
		out.WriteString("\n")
		out.Write(rest)
	}
	return out.Bytes(), nil
}

// trimBlankLines drops the blank lines at the start of b.
func trimBlankLines(b []byte) []byte {
	for {
		line, after, found := bytes.Cut(b, []byte("\n"))
		if !found || len(bytes.TrimSpace(line)) > 0 {
			return b
		}
		b = after
	}
}
