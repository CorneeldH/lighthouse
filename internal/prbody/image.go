package prbody

import (
	"fmt"
	"net/url"
	"regexp"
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
// kind, a 40-hex sha and a path `<issue>/…` without a `..` segment. reason is "" when valid.
func ParseImageLink(link string, repo Repo, issue int) (sha, path, reason string) {
	if repo.Slug == "" {
		return "", "", "cannot check the link: no forge.repo"
	}
	var slug, rawPath string
	if repo.Kind == "gitlab" {
		host := repo.Host
		if host == "" {
			host = gitlabDefaultHost
		}
		prefix := "https://" + host + "/" + repo.Slug + "/-/raw/"
		rest, found := strings.CutPrefix(link, prefix)
		if !found {
			return "", "", fmt.Sprintf("the link does not start with %s", prefix)
		}
		sha, rawPath, found = strings.Cut(rest, "/")
		if !found {
			return "", "", "the link has no path"
		}
		slug = repo.Slug
	} else {
		m := githubLink.FindStringSubmatch(link)
		if m == nil {
			return "", "", "the link is not https://github.com/<owner>/<repo>/blob/<sha>/<path>?raw=true"
		}
		slug, sha, rawPath = m[1], m[2], m[3]
	}
	if slug != repo.Slug {
		return "", "", fmt.Sprintf("the link points to %s, not %s", slug, repo.Slug)
	}
	if !shaRe.MatchString(sha) {
		return "", "", "the sha in the link is not 40 hex characters"
	}
	path, err := url.PathUnescape(rawPath)
	if err != nil {
		return "", "", "the path in the link cannot be decoded"
	}
	if !strings.HasPrefix(path, strconv.Itoa(issue)+"/") {
		return "", "", fmt.Sprintf("the path %s is not under %d/", path, issue)
	}
	for _, seg := range strings.Split(path, "/") {
		if seg == ".." {
			return "", "", "the path in the link has a .. segment"
		}
	}
	return sha, path, ""
}

// imageBlockers is a blocker for each row of Evidence #nr whose image part has an invalid link.
func imageBlockers(rows []Row, repo Repo, nr int) []string {
	var out []string
	for i, r := range rows {
		_, _, link, ok := SplitImage(r.Result)
		if !ok {
			continue
		}
		if _, _, reason := ParseImageLink(link, repo, nr); reason != "" {
			out = append(out, fmt.Sprintf("Closes #%d: row %d: %s", nr, i+1, reason))
		}
	}
	return out
}
