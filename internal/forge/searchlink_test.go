package forge

import "testing"

func TestGitHubSearchURL(t *testing.T) {
	cases := []struct{ base, want string }{
		{"https://api.github.com", "https://github.com/o/r/issues?q={q}"},
		{"https://ghe.example/api/v3", "https://ghe.example/o/r/issues?q={q}"},
	}
	for _, c := range cases {
		g := &GitHub{Repo: "o/r", BaseURL: c.base}
		if got := g.SearchURL(); got != c.want {
			t.Errorf("SearchURL(%q) = %q, want %q", c.base, got, c.want)
		}
	}
}

func TestGitLabSearchURL(t *testing.T) {
	g := &GitLab{Repo: "g/sub/p", BaseURL: "https://gitlab.com/api/v4"}
	want := "https://gitlab.com/g/sub/p/-/issues?search={q}"
	if got := g.SearchURL(); got != want {
		t.Errorf("SearchURL = %q, want %q", got, want)
	}
}

func TestGuardedForgeKeepsSearchURL(t *testing.T) {
	gh := &GitHub{Repo: "o/r", BaseURL: DefaultBaseURL}
	l, ok := Guarded(gh, &recordGuard{}).(SearchLinker)
	if !ok {
		t.Fatal("Guarded(GitHub) lost SearchLinker")
	}
	if l.SearchURL() != gh.SearchURL() || l.SearchURL() == "" {
		t.Errorf("guarded SearchURL = %q, want %q", l.SearchURL(), gh.SearchURL())
	}
	if got := Guarded(&countingForge{}, &recordGuard{}).(SearchLinker).SearchURL(); got != "" {
		t.Errorf("forge without SearchLinker gave %q, want empty", got)
	}
}
