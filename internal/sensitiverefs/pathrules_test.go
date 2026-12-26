package sensitiverefs

import (
	"strings"
	"testing"
)

// seededScan is a fake scan whose config is the seed, so its rules apply to paths.
func seededScan(t *testing.T, files map[string]string) *fakeScan {
	t.Helper()
	s := newFakeScan(t, files)
	writeFile(t, s.cfg, SeedConfig)
	return s
}

func TestCheck_PatternInPathHidesPathAndIsFinding(t *testing.T) {
	cases := []struct{ rel, rule string }{
		{"hosts/box.tail1234.ts.net.md", "tailnet-name"},
		{"inventory/10.20.30.40/notes.md", "ipv4"},
	}
	for _, c := range cases {
		s := seededScan(t, map[string]string{c.rel: "plain\n"})
		s.report = `[{"RuleID":"home-path","File":"` + c.rel + `","StartLine":1}]`
		got := s.check(t, nil)
		wantFindings(t, got, "(path hidden):0: "+c.rule, "(path hidden):1: home-path")
		for _, f := range got {
			if !f.PathHidden {
				t.Errorf("%s: finding not hidden: %+v", c.rel, f)
			}
		}
		for _, line := range strs(got) {
			if strings.Contains(line, "ts.net") || strings.Contains(line, "10.20") {
				t.Errorf("output holds the value: %q", line)
			}
		}
	}
}

// Allowlists do not count on a path: a documentation address in a path still hides it.
func TestCheck_PathRulesIgnoreAllowlists(t *testing.T) {
	s := seededScan(t, map[string]string{"lab/192.0.2.10.md": "plain\n"})
	wantFindings(t, s.check(t, nil), "(path hidden):0: ipv4")
}

func TestCheck_CleanPathStaysShown(t *testing.T) {
	s := seededScan(t, map[string]string{"docs/v1.2/notes.md": "plain\n"})
	s.report = `[{"RuleID":"ipv4","File":"docs/v1.2/notes.md","StartLine":1}]`
	wantFindings(t, s.check(t, nil), "docs/v1.2/notes.md:1: ipv4")
}

func TestCheck_RuleRegexGoCannotCompileIsError(t *testing.T) {
	s := newFakeScan(t, oneFile())
	writeFile(t, s.cfg, "[[rules]]\nid = \"odd\"\nregex = '''(?<=10\\.1)x'''\n")
	_, err := Check(s.deps(), s.root, s.cfg, nil, nil)
	if err == nil || strings.Contains(err.Error(), "10\\.1") || strings.Contains(err.Error(), "(?<=") {
		t.Errorf("want an error that does not quote the regex, got %v", err)
	}
	if s.ran {
		t.Error("gitleaks ran with a rule Go cannot compile")
	}
}

// An ordinary directory named home is no home path: the seed rule needs /home/ at the start or
// after a character that cannot end a path segment.
func TestCheck_SeedHomeRuleSkipsHomeDirectory(t *testing.T) {
	for _, rel := range []string{"app/home/page.tsx", "internal/home/x.go"} {
		s := seededScan(t, map[string]string{rel: "plain\n"})
		wantFindings(t, s.check(t, nil))
	}
}
