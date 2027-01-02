package sensitiverefs

import (
	"path/filepath"
	"strings"
	"testing"
)

func seededChecker(t *testing.T, names []Name) *TextChecker {
	t.Helper()
	root := t.TempDir()
	cfg := filepath.Join(root, ".sensitive-refs.toml")
	writeFile(t, cfg, SeedConfig)
	c, err := NewTextChecker(root, cfg, names)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func findingStrings(fs []TextFinding) []string {
	var out []string
	for _, f := range fs {
		out = append(out, f.String())
	}
	return out
}

func wantText(t *testing.T, got []TextFinding, want ...string) {
	t.Helper()
	g := findingStrings(got)
	if strings.Join(g, "|") != strings.Join(want, "|") {
		t.Errorf("findings = %q, want %q", g, want)
	}
}

func TestCheckText_PatternHit(t *testing.T) {
	c := seededChecker(t, nil)
	got := c.Check([]Field{{Name: "body", Text: "fine\nserver at 10.1.2.3 here\n"}}, nil)
	wantText(t, got, "body:2: ipv4")
}

func TestCheckText_AllowlistedExampleValue(t *testing.T) {
	c := seededChecker(t, nil)
	got := c.Check([]Field{{Name: "body", Text: "use 192.0.2.10 or 127.0.0.1"}}, nil)
	wantText(t, got)
}

func TestCheckText_HomePathHit(t *testing.T) {
	c := seededChecker(t, nil)
	got := c.Check([]Field{{Name: "title", Text: "see /home/alice/work"}}, nil)
	wantText(t, got, "title:1: home-path")
}

func TestCheckText_NameHitWholeWordCaseInsensitive(t *testing.T) {
	c := seededChecker(t, []Name{{Kind: "person", Value: "Alice"}})
	got := c.Check([]Field{{Name: "comment", Text: "ok\nask ALICE today\nmalice\n"}}, nil)
	wantText(t, got, "comment:2: person")
}

func TestCheckText_SkipSuppressesPatternsNotNames(t *testing.T) {
	c := seededChecker(t, []Name{{Kind: "person", Value: "alice"}})
	skip := func(field, line string) bool { return strings.Contains(line, "/home/") }
	got := c.Check([]Field{{Name: "body", Text: "/home/bob and alice"}}, skip)
	wantText(t, got, "body:1: person")
}

func TestCheckText_StringNeverHoldsText(t *testing.T) {
	c := seededChecker(t, []Name{{Kind: "person", Value: "zorbatron"}})
	got := c.Check([]Field{{Name: "body", Text: "zorbatron 10.9.8.7 /home/zed"}}, nil)
	if len(got) != 3 {
		t.Fatalf("want 3 findings, got %q", findingStrings(got))
	}
	for _, s := range findingStrings(got) {
		for _, secret := range []string{"zorbatron", "10.9.8.7", "zed"} {
			if strings.Contains(s, secret) {
				t.Errorf("%q holds %q", s, secret)
			}
		}
	}
	root := t.TempDir()
	cfg := filepath.Join(root, ".sensitive-refs.toml")
	writeFile(t, cfg, "[[rules]]\nid = \"odd\"\nregex = '''(?<=zorbatron)x'''\n")
	_, err := NewTextChecker(root, cfg, nil)
	if err == nil || strings.Contains(err.Error(), "zorbatron") {
		t.Errorf("want an error without the regex, got %v", err)
	}
	writeFile(t, cfg, "[[rules]]\nid = \"r\"\nregex = 'x'\n[[rules.allowlists]]\nregexes = ['''(?<=zorbatron)y''']\n")
	_, err = NewTextChecker(root, cfg, nil)
	if err == nil || strings.Contains(err.Error(), "zorbatron") {
		t.Errorf("want an allowlist error without the regex, got %v", err)
	}
	_, err = NewTextChecker(root, cfg, []Name{{Kind: "person", Value: ""}})
	if err == nil {
		t.Error("want an error for an empty name")
	}
}

func TestNewTextChecker_ConfigMissingIsError(t *testing.T) {
	root := t.TempDir()
	if _, err := NewTextChecker(root, filepath.Join(root, "absent.toml"), nil); err == nil {
		t.Error("want an error for a missing config")
	}
}

func TestNewTextChecker_RefusesIgnoreEntry(t *testing.T) {
	root := t.TempDir()
	cfg := filepath.Join(root, ".sensitive-refs.toml")
	writeFile(t, cfg, SeedConfig)
	writeFile(t, filepath.Join(root, ".gitleaksignore"), "a.md:ipv4:3\n")
	if _, err := NewTextChecker(root, cfg, nil); err == nil {
		t.Error("want an error for an ignore entry of a rule")
	}
}

func TestNewTextChecker_UnreadKeysAreErrors(t *testing.T) {
	cases := []struct{ name, body, owner string }{
		{"allowlist stopwords", "[[rules]]\nid='zr'\nregex='x'\n[[rules.allowlists]]\nstopwords=['a']\n", `rule "zr"`},
		{"allowlist target", "[[rules]]\nid='zr'\nregex='x'\n[[rules.allowlists]]\nregexTarget='line'\nregexes=['a']\n", `rule "zr"`},
		{"allowlist paths", "[allowlist]\npaths=['a']\n", "global"},
		{"allowlist condition", "[[rules]]\nid='zr'\nregex='x'\n[[rules.allowlists]]\ncondition='AND'\nregexes=['a']\n", `rule "zr"`},
		{"global targetRules", "[[allowlists]]\ntargetRules=['zr']\nregexes=['a']\n[[rules]]\nid='zr'\nregex='x'\n", "global"},
		{"rule keywords", "[[rules]]\nid='zr'\nregex='x'\nkeywords=['k']\n", `"zr"`},
		{"rule secretGroup", "[[rules]]\nid='zr'\nregex='(x)'\nsecretGroup=1\n", `"zr"`},
		{"rule path", "[[rules]]\nid='zr'\nregex='x'\npath='p'\n", `"zr"`},
		{"rule entropy", "[[rules]]\nid='zr'\nregex='x'\nentropy=3.5\n", `"zr"`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			cfg := filepath.Join(root, ".sensitive-refs.toml")
			writeFile(t, cfg, c.body)
			_, err := NewTextChecker(root, cfg, nil)
			if err == nil || !strings.Contains(err.Error(), c.owner) {
				t.Errorf("want an error naming %s, got %v", c.owner, err)
			}
		})
	}
}

func TestCheckText_GlobalAllowlistsEntryAndLegacyRuleAllowlist(t *testing.T) {
	root := t.TempDir()
	cfg := filepath.Join(root, ".sensitive-refs.toml")
	writeFile(t, cfg, "[[allowlists]]\nregexes=['''^g-[0-9]+$''']\n[[rules]]\nid='tok'\nregex='[gl]-[0-9]+'\n[rules.allowlist]\nregexes=['''^l-[0-9]+$''']\n")
	c, err := NewTextChecker(root, cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	wantText(t, c.Check([]Field{{Name: "body", Text: "g-1 l-2\nx-3"}}, nil))
}

func TestCheckText_GlobalAllowlistAndRuleWithoutRegex(t *testing.T) {
	root := t.TempDir()
	cfg := filepath.Join(root, ".sensitive-refs.toml")
	writeFile(t, cfg, "[allowlist]\nregexes=['''^ok-[0-9]+$''']\n[[rules]]\nid='tok'\nregex='ok-[0-9]+|bad-[0-9]+'\n[[rules]]\nid='pathonly'\n")
	c, err := NewTextChecker(root, cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	wantText(t, c.Check([]Field{{Name: "body", Text: "ok-1 bad-2"}}, nil), "body:1: tok")
}
