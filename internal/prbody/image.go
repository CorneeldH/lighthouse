package prbody

import (
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var (
	imagePartRe = regexp.MustCompile(`(?s)^(.+) · !\[([^\]]*)\]\(([^)\s]+)\)\s*$`)
	shaRe       = regexp.MustCompile(`^[0-9a-f]{40}$`)
	githubLink  = regexp.MustCompile(`^https://github\.com/([^/]+/[^/]+)/blob/([^/]+)/(.+)\?raw=true$`)
)

// SplitImage splits a Result cell into its text and a closing ` · ![alt](url)` image part. Any
// other place of an image leaves the result whole and ok false.
func SplitImage(result string) (rest, alt, url string, ok bool) {
	m := imagePartRe.FindStringSubmatch(result)
	if m == nil {
		return result, "", "", false
	}
	return m[1], m[2], m[3], true
}

// ParseImageLink checks the link of an image part against repo and issue: the form of the forge
// kind, a 40-hex sha and a path `<issue>/<file>` without a `..` segment. reason is "" when valid.
func ParseImageLink(link string, repo Repo, issue int) (sha, path, reason string) {
	if repo.Slug == "" {
		return "", "", "cannot check the link: no forge.repo"
	}
	slug, sha, rawPath, reason := splitLink(link, repo)
	switch {
	case reason != "":
		return "", "", reason
	case slug != repo.Slug:
		return "", "", fmt.Sprintf("the link points to %s, not %s", slug, repo.Slug)
	case !shaRe.MatchString(sha):
		return "", "", "the sha in the link is not 40 hex characters"
	}
	path, reason = checkPath(rawPath, issue)
	if reason != "" {
		return "", "", reason
	}
	return sha, path, ""
}

// splitLink cuts a link of the forge kind of repo into project, sha and still encoded path.
func splitLink(link string, repo Repo) (slug, sha, rawPath, reason string) {
	if repo.Kind != "gitlab" {
		m := githubLink.FindStringSubmatch(link)
		if m == nil {
			return "", "", "", "the link is not https://github.com/<owner>/<repo>/blob/<sha>/<path>?raw=true"
		}
		return m[1], m[2], m[3], ""
	}
	host := repo.Host
	if host == "" {
		host = gitlabDefaultHost
	}
	prefix := "https://" + host + "/" + repo.Slug + "/-/raw/"
	rest, found := strings.CutPrefix(link, prefix)
	if !found {
		return "", "", "", fmt.Sprintf("the link does not start with %s", prefix)
	}
	sha, rawPath, found = strings.Cut(rest, "/")
	if !found {
		return "", "", "", "the link has no path"
	}
	return repo.Slug, sha, rawPath, ""
}

// checkPath decodes rawPath and requires a file under `<issue>/` without a `..` segment.
func checkPath(rawPath string, issue int) (path, reason string) {
	path, err := url.PathUnescape(rawPath)
	if err != nil {
		return "", "the path in the link cannot be decoded"
	}
	if !strings.HasPrefix(path, strconv.Itoa(issue)+"/") || strings.HasSuffix(path, "/") {
		return "", fmt.Sprintf("the path %s is not a file under %d/", path, issue)
	}
	if slices.Contains(strings.Split(path, "/"), "..") {
		return "", "the path in the link has a .. segment"
	}
	return path, ""
}

// looseImageRe finds a closing image-like part that SplitImage may refuse.
var looseImageRe = regexp.MustCompile(`(?s) · !\[[^\n]*\]\([^\n]*\)\s*$`)

// imageBlockers is a blocker for each row of Evidence #nr whose image part has an invalid link;
// prefix is "Closes" or "Refs". A closing image-like part that SplitImage refuses (parentheses or
// spaces in the link) is malformed and blocks too.
func imageBlockers(rows []Row, repo Repo, prefix string, nr int) []string {
	var out []string
	for i, r := range rows {
		_, _, link, ok := SplitImage(r.Result)
		reason := ""
		switch {
		case ok:
			_, _, reason = ParseImageLink(link, repo, nr)
		case looseImageRe.MatchString(r.Result):
			reason = "malformed image part (parentheses or spaces in the link must be percent-encoded)"
		}
		if reason != "" {
			out = append(out, fmt.Sprintf("%s #%d: row %d: %s", prefix, nr, i+1, reason))
		}
	}
	return out
}
