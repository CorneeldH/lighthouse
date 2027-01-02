package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/protocol"
)

type fakeIssues struct {
	items    []forge.Item
	findErr  error
	calls    []string
	created  []forge.NewIssue
	commentN int
}

func (f *fakeIssues) FindByMarker(context.Context, string) ([]forge.Item, error) {
	return f.items, f.findErr
}

func (f *fakeIssues) CreateIssue(_ context.Context, in forge.NewIssue) (forge.Issue, error) {
	f.calls = append(f.calls, "CreateIssue")
	f.created = append(f.created, in)
	n := 100 + len(f.created)
	f.items = append(f.items, forge.Item{Number: n, State: "open", Body: in.Body, Author: "bot"})
	return forge.Issue{Number: n}, nil
}

func (f *fakeIssues) UpdateIssueBody(_ context.Context, n int, body string) error {
	f.calls = append(f.calls, "UpdateIssueBody")
	for i := range f.items {
		if f.items[i].Number == n {
			f.items[i].Body = body
		}
	}
	return nil
}

func (f *fakeIssues) CreateComment(context.Context, int, string) (protocol.Comment, error) {
	f.calls = append(f.calls, "CreateComment")
	f.commentN++
	return protocol.Comment{}, nil
}

func (f *fakeIssues) CloseIssue(_ context.Context, n int, _ string) error {
	f.calls = append(f.calls, "CloseIssue")
	for i := range f.items {
		if f.items[i].Number == n {
			f.items[i].State = "closed"
		}
	}
	return nil
}

const (
	tMain    = "main"
	tRelease = "release"
)

const cleanScan = `{"config":{"scan_level":"symbol"}}` + "\n"

const findingScan = `{"config":{"scan_level":"symbol"}}
{"osv":{"id":"GO-2026-1","summary":"bad","affected":[{"package":{"name":"stdlib"}}]}}
{"finding":{"osv":"GO-2026-1","fixed_version":"go1.26.12","trace":[{"module":"stdlib","version":"go1.26.10","package":"net/http","function":"Get"}]}}
`

// env writes a lighthouse.toml and the scan files; a nil content leaves the file absent.
func env(t *testing.T, scans map[string]string) (root string, args []string) {
	t.Helper()
	root = t.TempDir()
	toml := "[ci]\nbot_login = \"bot\"\n[labels]\nneeds_action = \"3-needs-action\"\n"
	if err := os.WriteFile(filepath.Join(root, "lighthouse.toml"), []byte(toml), 0o600); err != nil {
		t.Fatal(err)
	}
	args = []string{"--release-tag", "v0.29.0"}
	i := 0
	for target, content := range scans {
		path := filepath.Join(root, fmt.Sprintf("scan%d.json", i))
		i++
		if content != "" {
			if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		args = append(args, "--scan", target+"="+path)
	}
	return root, args
}

func runIt(t *testing.T, root string, args []string, f *fakeIssues) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := run(context.Background(), args, root, f, &out, &errb)
	return code, out.String(), errb.String()
}

func TestRunCreatesOneIssueWithLabels(t *testing.T) {
	root, args := env(t, map[string]string{tMain: cleanScan, tRelease: findingScan})
	f := &fakeIssues{}
	code, _, stderr := runIt(t, root, args, f)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if len(f.created) != 1 || strings.Join(f.calls, ",") != "CreateIssue" {
		t.Fatalf("calls %v", f.calls)
	}
	if got := strings.Join(f.created[0].Labels, ","); got != "2-area:meta,3-needs-action" {
		t.Fatalf("labels %q", got)
	}
}

func TestRunMissingScanFileIsCouldNotCheck(t *testing.T) {
	root, args := env(t, map[string]string{tMain: cleanScan, tRelease: ""})
	f := &fakeIssues{items: []forge.Item{{Number: 7, State: "open", Author: "bot", Body: "x"}}}
	code, _, stderr := runIt(t, root, args, f)
	if code != 2 || !strings.Contains(stderr, "COULD NOT CHECK "+tRelease) || len(f.calls) != 0 {
		t.Fatalf("exit %d calls %v stderr %q", code, f.calls, stderr)
	}
}

func TestRunCleanClosesAfterBody(t *testing.T) {
	root, args := env(t, map[string]string{tMain: cleanScan, tRelease: cleanScan})
	f := &fakeIssues{items: []forge.Item{{Number: 7, State: "open", Author: "bot", Body: "old"}}}
	code, _, stderr := runIt(t, root, args, f)
	if code != 0 || strings.Join(f.calls, ",") != "UpdateIssueBody,CloseIssue" {
		t.Fatalf("exit %d calls %v stderr %q", code, f.calls, stderr)
	}
}

func TestRunSecondRunWritesNothing(t *testing.T) {
	root, args := env(t, map[string]string{tMain: findingScan, tRelease: cleanScan})
	f := &fakeIssues{}
	if code, _, stderr := runIt(t, root, args, f); code != 0 {
		t.Fatalf("first run exit %d: %s", code, stderr)
	}
	f.calls = nil
	if code, _, stderr := runIt(t, root, args, f); code != 0 || len(f.calls) != 0 {
		t.Fatalf("second run exit %d calls %v: %s", code, f.calls, stderr)
	}
}

func TestRunDryRunWritesNothing(t *testing.T) {
	root, args := env(t, map[string]string{tMain: cleanScan, tRelease: findingScan})
	f := &fakeIssues{}
	code, stdout, _ := runIt(t, root, append(args, "--dry-run"), f)
	if code != 0 || len(f.calls) != 0 || !strings.Contains(stdout, "Create") {
		t.Fatalf("exit %d calls %v stdout %q", code, f.calls, stdout)
	}
}

func TestRunNeedsBothTargets(t *testing.T) {
	root, args := env(t, map[string]string{tMain: cleanScan})
	f := &fakeIssues{}
	if code, _, _ := runIt(t, root, args, f); code != 2 || len(f.calls) != 0 {
		t.Fatalf("exit %d", code)
	}
}

func TestRunOneMissingPlatformFileMakesTargetUnchecked(t *testing.T) {
	root, args := env(t, map[string]string{tMain: cleanScan, tRelease: cleanScan})
	args = append(args, "--scan", tRelease+"="+filepath.Join(root, "absent.json"))
	f := &fakeIssues{items: []forge.Item{{Number: 7, State: "open", Author: "bot", Body: "x"}}}
	code, _, stderr := runIt(t, root, args, f)
	if code != 2 || len(f.calls) != 0 || !strings.Contains(stderr, "COULD NOT CHECK "+tRelease) {
		t.Fatalf("exit %d calls %v stderr %q", code, f.calls, stderr)
	}
}

func TestRunForgeErrorIsCouldNotCheck(t *testing.T) {
	root, args := env(t, map[string]string{tMain: cleanScan, tRelease: cleanScan})
	f := &fakeIssues{findErr: errors.New("boom")}
	code, _, stderr := runIt(t, root, args, f)
	if code != 2 || !strings.Contains(stderr, "COULD NOT CHECK") {
		t.Fatalf("exit %d stderr %q", code, stderr)
	}
}

func TestRunWithoutBotLoginIsExit2(t *testing.T) {
	root, args := env(t, map[string]string{tMain: cleanScan, tRelease: cleanScan})
	if err := os.WriteFile(filepath.Join(root, "lighthouse.toml"), []byte("[labels]\nneeds_action = \"x\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	f := &fakeIssues{}
	if code, _, _ := runIt(t, root, args, f); code != 2 {
		t.Fatalf("exit %d", code)
	}
}
