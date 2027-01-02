package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBranchOf(t *testing.T) {
	cases := []struct {
		tag, want string
		fail      bool
	}{
		{tag: "v0.28.0", want: "release/v0.28"},
		{tag: "v0.28.3", want: "release/v0.28"},
		{tag: "v0.28.0-rc.1", fail: true},
		{tag: "v0.28.0-dev.2", fail: true},
		{tag: "2027.1.0", fail: true},
		{tag: "", fail: true},
	}
	for _, c := range cases {
		got, err := BranchOf(c.tag)
		if c.fail {
			if err == nil {
				t.Errorf("BranchOf(%q) = %q, want an error", c.tag, got)
			}
			continue
		}
		if err != nil || got != c.want {
			t.Errorf("BranchOf(%q) = %q, %v; want %q", c.tag, got, err, c.want)
		}
	}
}

func TestStampInsertsAfterTitle(t *testing.T) {
	got, err := Stamp([]byte("# Install\n\nBody.\n"), "v0.28.3")
	if err != nil {
		t.Fatal(err)
	}
	want := "# Install\n\n> This guide is for lighthouse v0.28.3.\n\nBody.\n"
	if string(got) != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestStampIsIdempotent(t *testing.T) {
	in := []byte("# Install\n\nBody.\n")
	once, err := Stamp(in, "v0.28.3")
	if err != nil {
		t.Fatal(err)
	}
	twice, err := Stamp(once, "v0.28.3")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(once, twice) {
		t.Errorf("second stamp changed the guide: %q vs %q", once, twice)
	}
	other, err := Stamp(once, "v0.29.0")
	if err != nil {
		t.Fatal(err)
	}
	want := "# Install\n\n> This guide is for lighthouse v0.29.0.\n\nBody.\n"
	if string(other) != want {
		t.Errorf("got %q, want %q", other, want)
	}
}

func TestStampNeedsTitle(t *testing.T) {
	for _, in := range []string{"", "Body.\n", "\n# Install\n", "## Sub\n"} {
		if _, err := Stamp([]byte(in), "v0.28.3"); err == nil {
			t.Errorf("Stamp(%q) succeeded, want an error", in)
		}
	}
}

func writeGuide(t *testing.T, dir, text string) string {
	t.Helper()
	p := filepath.Join(dir, "docs", "site", "agents", "install.md")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestRunWritesOnlyOnSuccess(t *testing.T) {
	source, site := t.TempDir(), t.TempDir()
	writeGuide(t, source, "# Install\n\nBody.\n")
	target := filepath.Join(site, "agents", "install.md")
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer

	if code := run([]string{"--tag", "v0.28.3", "--source", source, "--site", site}, &out, &errb); code != 0 {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
	got, _ := os.ReadFile(target)
	if want := "# Install\n\n> This guide is for lighthouse v0.28.3.\n\nBody.\n"; string(got) != want {
		t.Errorf("target = %q, want %q", got, want)
	}

	// A guide without a title, a prerelease tag and a missing source each fail and leave the target.
	bad := t.TempDir()
	writeGuide(t, bad, "no title\n")
	before, _ := os.ReadFile(target)
	for _, args := range [][]string{
		{"--tag", "v0.28.3", "--source", bad, "--site", site},
		{"--tag", "v0.28.0-rc.1", "--source", source, "--site", site},
		{"--tag", "v0.28.3", "--source", t.TempDir(), "--site", site},
	} {
		errb.Reset()
		if code := run(args, &out, &errb); code != 1 {
			t.Errorf("run(%v) = %d, want 1", args, code)
		}
		if n := strings.Count(strings.TrimSpace(errb.String()), "\n"); n != 0 || errb.Len() == 0 {
			t.Errorf("run(%v) stderr should be one line, got %q", args, errb.String())
		}
		after, _ := os.ReadFile(target)
		if !bytes.Equal(before, after) {
			t.Errorf("run(%v) changed the target", args)
		}
	}
}

func TestPrintBranch(t *testing.T) {
	var out, errb bytes.Buffer
	if code := run([]string{"--print-branch", "--tag", "v0.28.3"}, &out, &errb); code != 0 {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
	if out.String() != "release/v0.28\n" {
		t.Errorf("stdout = %q", out.String())
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"--print-branch", "--tag", "v0.28.0-rc.1"}, &out, &errb); code != 1 {
		t.Errorf("exit %d, want 1", code)
	}
	if out.Len() != 0 || errb.Len() == 0 {
		t.Errorf("stdout %q stderr %q", out.String(), errb.String())
	}
}

func TestRunRejectsBadArguments(t *testing.T) {
	source, site := t.TempDir(), t.TempDir()
	writeGuide(t, source, "# Install\n\nBody.\n")
	for _, args := range [][]string{
		{"--tag", "v0.28.3", "--site", site},
		{"--tag", "v0.28.3", "--source", source},
		{"--tag", "v0.28.3", "--source", source, "--site", site, "extra"},
		{"--print-branch", "--tag", "v0.28.3", "extra"},
	} {
		var out, errb bytes.Buffer
		if code := run(args, &out, &errb); code != 1 {
			t.Errorf("run(%v) = %d, want 1", args, code)
		}
		if out.Len() != 0 || errb.Len() == 0 {
			t.Errorf("run(%v) stdout %q stderr %q", args, out.String(), errb.String())
		}
		if _, err := os.Stat(filepath.Join(site, "agents")); err == nil {
			t.Errorf("run(%v) wrote into the site", args)
		}
	}
}
