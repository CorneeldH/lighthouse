package cli

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Classification: fails when the command maps a rejected metric or a good run to the wrong
// exit code, or loses the message.
func TestMeasureStartIssueCommand(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		wantCode int
		wantErr  string
	}{
		{"unknown metric", []string{"bogus"}, 2,
			"measure: unknown metric \"bogus\" (choose from leadin, worktree-first, mistrigger, paths, gate, scout)\n"},
		{"extra argument", []string{"leadin", "extra"}, 2,
			"measure: unknown metric \"extra\" (choose from leadin, worktree-first, mistrigger, paths, gate, scout)\n"},
		{"empty metric", []string{""}, 2,
			"measure: unknown metric \"\" (choose from leadin, worktree-first, mistrigger, paths, gate, scout)\n"},
		{"empty directory", []string{"leadin", "--dir", t.TempDir()}, 0, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			root := NewRoot(bytes.NewReader(nil), &out, &errOut)
			root.SetArgs(append([]string{"measure-start-issue-kpi"}, tt.args...))
			code := execute(root, &errOut)
			if code != tt.wantCode || errOut.String() != tt.wantErr {
				t.Errorf("code %d stderr %q, want %d %q", code, errOut.String(), tt.wantCode, tt.wantErr)
			}
			if tt.wantCode == 0 && out.Len() == 0 {
				t.Error("no table on stdout")
			}
			if tt.wantCode != 0 && out.Len() != 0 {
				t.Errorf("stdout %q on a failure", out.String())
			}
		})
	}
}

// Classification: fails when --since is not passed on to git log: the paths row prints it and
// counts only the files added after it.
func TestMeasureStartIssueSince(t *testing.T) {
	repo := t.TempDir()
	toml := filepath.Join(t.TempDir(), "lighthouse.toml")
	if err := os.WriteFile(toml, []byte("[project]\nlanguage = \"en\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LIGHTHOUSE_REPO_ROOT", repo)
	t.Setenv("LIGHTHOUSE_TOML", toml)
	for _, args := range [][]string{{"init", "-q"}, {"add", "f.md"}, {"commit", "-q", "-m", "x"}} {
		if args[0] == "add" {
			if err := os.WriteFile(filepath.Join(repo, "f.md"), []byte("x\n"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com",
			"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com",
			"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	var out, errOut bytes.Buffer
	root := NewRoot(bytes.NewReader(nil), &out, &errOut)
	root.SetArgs([]string{"measure-start-issue-kpi", "paths", "--dir", t.TempDir(), "--since", "2099-01-01"})
	if code := execute(root, &errOut); code != 0 {
		t.Fatalf("code %d stderr %q", code, errOut.String())
	}
	if !strings.Contains(out.String(), "\"since\": \"2099-01-01\"") || !strings.Contains(out.String(), "\"share\": null") {
		t.Errorf("stdout %q", out.String())
	}
}

// Classification: fails when measure-fix-pr-kpi is not registered or prints no scope row.
func TestMeasureCommandsRun(t *testing.T) {
	var out, errOut bytes.Buffer
	root := NewRoot(bytes.NewReader(nil), &out, &errOut)
	root.SetArgs([]string{"measure-fix-pr-kpi", "scope", "--dir", t.TempDir()})
	if code := execute(root, &errOut); code != 0 {
		t.Fatalf("code %d stderr %q", code, errOut.String())
	}
	if !strings.Contains(out.String(), "\"past_the_boundary\": 0") {
		t.Errorf("stdout %q", out.String())
	}
}

// Classification: fails when --json is not registered, writes more than one line, or loses a
// metric. The text is indented Python-style JSON; --json is the same values on one compact
// line (a pyFloat 1.0 is 1 there).
func TestMeasureStartIssueJSON(t *testing.T) {
	const all = `{"leadin":{"routed":{"n":0},"unrouted":{"n":0},"no_route":0},` +
		`"worktree-first":{"in_worktree":0,"outside_worktree":0,"no_visible_write":0,"share":null,"note":"Write/Edit only; Bash writes are invisible"},` +
		`"mistrigger":{"loaded":0,"without_issue_number":0,"examples":[]},` +
		`"paths":{"since":null,"right_dir":0,"superpowers_default_dir":0,"share":null},` +
		`"gate":{"reported":0,"not_reported":0,"share":null,"distribution":{},"pickup_without_skill":0},` +
		`"scout":{"triggered":0,"skipped_with_reason":0,"silent":0,"mistrigger":0,"gate_unknown":0,"share":null,` +
		`"runtime_seconds":{"n":0,"median":null,"max":null},"tool_calls":{"n":0,"median":null,"max":null},"over_budget":0}}` + "\n"
	run := func(args ...string) (string, string, int) {
		var out, errOut bytes.Buffer
		root := NewRoot(bytes.NewReader(nil), &out, &errOut)
		root.SetArgs(append([]string{"measure-start-issue-kpi"}, args...))
		code := execute(root, &errOut)
		return out.String(), errOut.String(), code
	}
	t.Run("all metrics", func(t *testing.T) {
		out, errOut, code := run("--json", "--dir", t.TempDir())
		if code != 0 || errOut != "" {
			t.Fatalf("code %d stderr %q", code, errOut)
		}
		if out != all {
			t.Errorf("stdout %q, want %q", out, all)
		}
	})
	t.Run("one metric", func(t *testing.T) {
		out, _, code := run("leadin", "--json", "--dir", t.TempDir())
		if code != 0 || out != `{"leadin":{"routed":{"n":0},"unrouted":{"n":0},"no_route":0}}`+"\n" {
			t.Errorf("code %d stdout %q", code, out)
		}
	})
	t.Run("unknown metric", func(t *testing.T) {
		out, errOut, code := run("bogus", "--json")
		want := "measure: unknown metric \"bogus\" (choose from leadin, worktree-first, mistrigger, paths, gate, scout)\n"
		if code != 2 || errOut != want || out != "" {
			t.Errorf("code %d stderr %q stdout %q", code, errOut, out)
		}
	})
}

// Classification: fails when --json on measure-fix-pr-kpi is missing, multi-line, or a
// metric is dropped.
func TestMeasureFixPRJSON(t *testing.T) {
	var out, errOut bytes.Buffer
	root := NewRoot(bytes.NewReader(nil), &out, &errOut)
	root.SetArgs([]string{"measure-fix-pr-kpi", "scope", "--json", "--dir", t.TempDir()})
	if code := execute(root, &errOut); code != 0 {
		t.Fatalf("code %d stderr %q", code, errOut.String())
	}
	if want := `{"scope":{"loaded":0,"past_the_boundary":0}}` + "\n"; out.String() != want {
		t.Errorf("stdout %q, want %q", out.String(), want)
	}
}

// Classification: fails when measure-fix-pr-kpi --json drops a metric or changes their order.
func TestMeasureFixPRJSONAll(t *testing.T) {
	var out, errOut bytes.Buffer
	root := NewRoot(bytes.NewReader(nil), &out, &errOut)
	root.SetArgs([]string{"measure-fix-pr-kpi", "--json", "--dir", t.TempDir()})
	if code := execute(root, &errOut); code != 0 {
		t.Fatalf("code %d stderr %q", code, errOut.String())
	}
	want := `{"leadin":{"n":0,"without_mutation":0},"diagnose":{"n":0},` +
		`"mistrigger":{"loaded":0,"without_fix_request":0,"examples":[]},` +
		`"scope":{"loaded":0,"past_the_boundary":0}}` + "\n"
	if out.String() != want {
		t.Errorf("stdout %q, want %q", out.String(), want)
	}
}

// Classification: fails when --json changes the exit code, the message or the empty stdout of
// a missing transcript directory.
func TestMeasureJSONMissingDir(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "absent")
	for _, name := range []string{"measure-start-issue-kpi", "measure-fix-pr-kpi"} {
		var out, errOut bytes.Buffer
		root := NewRoot(bytes.NewReader(nil), &out, &errOut)
		root.SetArgs([]string{name, "--json", "--dir", dir})
		code := execute(root, &errOut)
		if want := "transcript directory does not exist: " + dir + "\n"; code != 2 || errOut.String() != want || out.Len() != 0 {
			t.Errorf("%s: code %d stderr %q stdout %q", name, code, errOut.String(), out.String())
		}
	}
}
