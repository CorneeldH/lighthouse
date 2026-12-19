package prbody

import "testing"

func TestSplitImage(t *testing.T) {
	tests := []struct {
		name, in, rest, alt, url string
		ok                       bool
	}{
		{"trailing image", "`1 passed` · ![AC2](https://x/y)", "`1 passed`", "AC2", "https://x/y", true},
		{"no separator", "![logo](assets/logo.png)", "![logo](assets/logo.png)", "", "", false},
		{"text after", "a · ![x](u) tail", "a · ![x](u) tail", "", "", false},
		{"image in the middle", "a ![x](u) b · c", "a ![x](u) b · c", "", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rest, alt, url, ok := SplitImage(tt.in)
			if rest != tt.rest || alt != tt.alt || url != tt.url || ok != tt.ok {
				t.Errorf("SplitImage(%q) = %q, %q, %q, %v", tt.in, rest, alt, url, ok)
			}
		})
	}
}

func TestParseImageLink(t *testing.T) {
	sha := "0123456789abcdef0123456789abcdef01234567"
	gh := Repo{Kind: "github", Slug: "o/r"}
	gl := Repo{Kind: "gitlab", Slug: "grp/proj", Host: "git.example"}
	tests := []struct {
		name, url string
		repo      Repo
		path      string
		valid     bool
	}{
		{"github", "https://github.com/o/r/blob/" + sha + "/621/ab12-ac2.png?raw=true", gh, "621/ab12-ac2.png", true},
		{"github encoded", "https://github.com/o/r/blob/" + sha + "/621/ab12-ac%202.png?raw=true", gh, "621/ab12-ac 2.png", true},
		{"gitlab", "https://git.example/grp/proj/-/raw/" + sha + "/621/ab12-ac2.png", gl, "621/ab12-ac2.png", true},
		{"empty file name", "https://github.com/o/r/blob/" + sha + "/621/?raw=true", gh, "", false},
		{"encoded non-ascii", "https://github.com/o/r/blob/" + sha + "/621/ab12-%C3%A9.png?raw=true", gh, "621/ab12-é.png", true},
		{"other repo", "https://github.com/o/x/blob/" + sha + "/621/a.png?raw=true", gh, "", false},
		{"short sha", "https://github.com/o/r/blob/" + sha[:39] + "/621/a.png?raw=true", gh, "", false},
		{"other issue", "https://github.com/o/r/blob/" + sha + "/622/a.png?raw=true", gh, "", false},
		{"raw host", "https://raw.githubusercontent.com/o/r/" + sha + "/621/a.png", gh, "", false},
		{"dotdot", "https://github.com/o/r/blob/" + sha + "/621/../a.png?raw=true", gh, "", false},
		{"no slug", "https://github.com/o/r/blob/" + sha + "/621/a.png?raw=true", Repo{Kind: "github"}, "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotSha, path, reason := ParseImageLink(tt.url, tt.repo, 621)
			if tt.valid {
				if reason != "" || path != tt.path || gotSha != sha {
					t.Errorf("got %q, %q, %q", gotSha, path, reason)
				}
			} else if reason == "" {
				t.Error("want a reason")
			}
		})
	}
}
