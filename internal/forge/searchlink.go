package forge

import "strings"

// SearchLinker is implemented by a forge that can link to the issue search of its web UI.
// SearchURL has a {q} placeholder for the URL-encoded term; "" when the web host is unknown.
type SearchLinker interface {
	SearchURL() string
}

// webHost cuts the API suffix off an API base URL and maps api.github.com to github.com.
func webHost(base string) string {
	base = strings.TrimRight(base, "/")
	for _, suffix := range []string{"/api/v3", "/api/v4"} {
		base = strings.TrimSuffix(base, suffix)
	}
	return strings.Replace(base, "://api.github.com", "://github.com", 1)
}

// SearchURL is the issue search of the repository on the web host.
func (c *GitHub) SearchURL() string {
	if c.BaseURL == "" || c.Repo == "" {
		return ""
	}
	return webHost(c.BaseURL) + "/" + c.Repo + "/issues?q={q}"
}

// SearchURL is the issue search of the project on the web host.
func (g *GitLab) SearchURL() string {
	if g.BaseURL == "" || g.Repo == "" {
		return ""
	}
	return webHost(g.BaseURL) + "/" + g.Repo + "/-/issues?search={q}"
}
