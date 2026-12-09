package vulnscan

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func day(s string) time.Time {
	d, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return d
}

func TestParseConfigReadsAcceptAndExclude(t *testing.T) {
	c, err := ParseConfig([]byte(`
[vuln_scan]
exclude = ["vendor/**"]

[[vuln_scan.accept]]
id = "GHSA-xxxx-xxxx-xxxx"
reason = "no fixed version"
until = "2027-03-01"
`))
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Exclude) != 1 || c.Exclude[0] != "vendor/**" {
		t.Errorf("Exclude = %v", c.Exclude)
	}
	if len(c.Accept) != 1 {
		t.Fatalf("Accept = %v", c.Accept)
	}
	a := c.Accept[0]
	if a.ID != "GHSA-xxxx-xxxx-xxxx" || a.Reason != "no fixed version" || !a.Until.Equal(day("2027-03-01")) {
		t.Errorf("Accept[0] = %+v", a)
	}
}

func TestParseConfigWithoutTableIsEmpty(t *testing.T) {
	c, err := ParseConfig([]byte("[project]\nlanguage = \"nl\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Exclude) != 0 || len(c.Accept) != 0 {
		t.Errorf("Config = %+v, want empty", c)
	}
}

func TestParseConfigRejectsMissingField(t *testing.T) {
	full := map[string]string{"id": "GHSA-1", "reason": "why", "until": "2027-01-01"}
	for _, missing := range []string{"id", "reason", "until"} {
		var b strings.Builder
		b.WriteString("[[vuln_scan.accept]]\nid = \"GHSA-0\"\nreason = \"ok\"\nuntil = \"2027-01-01\"\n\n[[vuln_scan.accept]]\n")
		for k, v := range full {
			if k != missing {
				b.WriteString(k + " = \"" + v + "\"\n")
			}
		}
		_, err := ParseConfig([]byte(b.String()))
		if err == nil {
			t.Fatalf("missing %s: no error", missing)
		}
		if !strings.Contains(err.Error(), missing) || !strings.Contains(err.Error(), "accept[1]") {
			t.Errorf("missing %s: error %q lacks field or index", missing, err)
		}
	}
}

func TestParseConfigRejectsBadDate(t *testing.T) {
	_, err := ParseConfig([]byte("[[vuln_scan.accept]]\nid = \"A\"\nreason = \"r\"\nuntil = \"maart\"\n"))
	if err == nil || !strings.Contains(err.Error(), "accept[0]") {
		t.Fatalf("err = %v, want an error naming accept[0]", err)
	}
}

func TestActiveDropsExpired(t *testing.T) {
	c := Config{Accept: []Accept{{ID: "OLD", Until: day("2026-12-07")}, {ID: "EDGE", Until: day("2026-12-08")}}}
	got := c.Active(day("2026-12-08"))
	if len(got) != 1 || got[0].ID != "EDGE" {
		t.Errorf("Active = %+v, want only EDGE", got)
	}
}

func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func acceptTOML(id string) string {
	return "[[vuln_scan.accept]]\nid = \"" + id + "\"\nreason = \"r\"\nuntil = \"2027-01-01\"\n"
}

func TestConfigAtReadsTheRefNotTheWorktree(t *testing.T) {
	dir := t.TempDir()
	gitIn(t, dir, "init", "-q")
	file := filepath.Join(dir, "lighthouse.toml")
	if err := os.WriteFile(file, []byte(acceptTOML("X")), 0o644); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "add", ".")
	gitIn(t, dir, "-c", "commit.gpgsign=false", "commit", "-q", "-m", "a")
	a := gitIn(t, dir, "rev-parse", "HEAD")
	if err := os.WriteFile(file, []byte(acceptTOML("Y")), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := ConfigAt(dir, a)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Accept) != 1 || c.Accept[0].ID != "X" {
		t.Errorf("Accept = %+v, want only X", c.Accept)
	}
	if _, err := ConfigAt(dir, "no-such-ref"); err == nil {
		t.Error("a ref that does not exist must be an error")
	}
}

func TestConfigAtWithoutFileIsEmpty(t *testing.T) {
	dir := t.TempDir()
	gitIn(t, dir, "init", "-q")
	if err := os.WriteFile(filepath.Join(dir, "other.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "add", ".")
	gitIn(t, dir, "-c", "commit.gpgsign=false", "commit", "-q", "-m", "a")
	c, err := ConfigAt(dir, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Accept) != 0 || len(c.Exclude) != 0 {
		t.Errorf("Config = %+v, want empty", c)
	}
}

// git can write a warning to stderr while it succeeds (here a trace); that text must not end up in
// the TOML.
func TestConfigAtIgnoresGitStderr(t *testing.T) {
	dir := t.TempDir()
	gitIn(t, dir, "init", "-q")
	if err := os.WriteFile(filepath.Join(dir, "lighthouse.toml"), []byte(acceptTOML("X")), 0o644); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "add", ".")
	gitIn(t, dir, "-c", "commit.gpgsign=false", "commit", "-q", "-m", "a")
	t.Setenv("GIT_TRACE", "1")

	c, err := ConfigAt(dir, "HEAD")

	if err != nil || len(c.Accept) != 1 || c.Accept[0].ID != "X" {
		t.Errorf("Config = %+v, err %v; want only X", c, err)
	}
}
