// Package gate_test is the flinch Contract suite of internal/gate: it proves the obligations
// in README.md through the exported API only (Go, Node, GoPackages, NodeTouches, Env).
package gate_test

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/gate"
	"github.com/CorneeldH/lighthouse/internal/stubbin"
)

// Contract: gate/A1
// Contract: gate/A2
// Contract: gate/A3
func TestGoPackagesFixtures(t *testing.T) {
	data, err := os.ReadFile("../../tests/pack/fixtures/gate_go/select.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name    string
		Listing []map[string]json.RawMessage
		Files   []string
		Want    []string
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			var listing []gate.GoPackage
			for _, entry := range c.Listing {
				var rel string
				_ = json.Unmarshal(entry["rel"], &rel)
				var pkg gate.GoPackage
				raw, _ := json.Marshal(entry)
				if err := json.Unmarshal(raw, &pkg); err != nil {
					t.Fatal(err)
				}
				pkg.Dir = filepath.Join("/repo", rel)
				pkg.ImportPath = strings.TrimSuffix("example.com/m/"+rel, "/")
				listing = append(listing, pkg)
			}
			got := gate.GoPackages(c.Files, listing, "/repo")
			if strings.Join(got, "|") != strings.Join(c.Want, "|") {
				t.Errorf("GoPackages = %q, want %q", got, c.Want)
			}
		})
	}
}

// Contract: gate/A1
func TestGoPackagesSortedUniqueAndOnlyTouched(t *testing.T) {
	listing := []gate.GoPackage{
		{ImportPath: "example.com/m/b", Dir: "/repo/b", GoFiles: []string{"b.go"}, TestGoFiles: []string{"b_test.go"}},
		{ImportPath: "example.com/m/a", Dir: "/repo/a", GoFiles: []string{"a.go"}, EmbedFiles: []string{"x.txt"}},
		{ImportPath: "example.com/m/c", Dir: "/repo/c", GoFiles: []string{"c.go"}},
	}
	got := gate.GoPackages([]string{"b/b_test.go", "b/b.go", "a/x.txt"}, listing, "/repo")
	if strings.Join(got, "|") != "example.com/m/a|example.com/m/b" {
		t.Errorf("GoPackages = %q, want a and b, sorted, once each", got)
	}
}

// Contract: gate/A2
// Contract: gate/A3
func TestGoPackagesSpecialFiles(t *testing.T) {
	listing := []gate.GoPackage{{ImportPath: "example.com/m/a", Dir: "/repo/a", GoFiles: []string{"a.go"}}}
	cases := []struct {
		name  string
		files []string
		want  int
	}{
		{"empty and module files", []string{"", "go.mod", "go.sum"}, 0},
		{"file outside every package", []string{"notes/readme.md"}, 0},
		{"testdata file", []string{"a/testdata/x/y.txt"}, 1},
		{"deleted go file", []string{"a/gone.go"}, 1},
		{"unknown go file in subdirectory", []string{"a/sub/other.go"}, 0},
		{"non-go file the listing does not know", []string{"a/notes.txt"}, 0},
		{"the package directory itself", []string{"a"}, 0},
		{"a sibling with the same prefix", []string{"ab/a.go"}, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := gate.GoPackages(c.files, listing, "/repo"); len(got) != c.want {
				t.Errorf("GoPackages(%q) = %q, want %d package(s)", c.files, got, c.want)
			}
		})
	}
}

// goModule is a module example.com/m with packages a and b.
func goModule(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go not on PATH")
	}
	dir := t.TempDir()
	write := func(name, body string) {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module example.com/m\n\ngo 1.21\n")
	write("a/a.go", "package a\n")
	write("b/b.go", "package b\n\nimport _ \"example.com/m/a\"\n")
	return dir
}

func runGo(t *testing.T, dir, files string, args ...string) (rc int, stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	rc = gate.Go(args, gate.Env{Dir: dir, FilesPath: files, Stdout: &out, Stderr: &errOut})
	return rc, out.String(), errOut.String()
}

func filesList(t *testing.T, dir string, lines ...string) string {
	t.Helper()
	path := filepath.Join(dir, "files.txt")
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// Contract: gate/A4
func TestGoPackagesResolvesSymlinkedRoot(t *testing.T) {
	real := t.TempDir()
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(real, link); err != nil {
		t.Skip("no symlinks: ", err)
	}
	listing := []gate.GoPackage{{ImportPath: "example.com/m/a", Dir: filepath.Join(real, "a"), GoFiles: []string{"a.go"}}}
	got := gate.GoPackages([]string{"a/a.go"}, listing, link)
	if len(got) != 1 || got[0] != "example.com/m/a" {
		t.Errorf("GoPackages = %q, want example.com/m/a", got)
	}
}

// A package directory that no longer exists, reached through a symlink, still matches the
// resolved root.
//
// Contract: gate/A4
func TestGoPackagesMissingDirUnderSymlink(t *testing.T) {
	real := t.TempDir()
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(real, link); err != nil {
		t.Skip("no symlinks: ", err)
	}
	listing := []gate.GoPackage{{ImportPath: "example.com/m/a", Dir: filepath.Join(link, "a"), GoFiles: []string{"a.go"}}}
	got := gate.GoPackages([]string{"a/a.go"}, listing, real)
	if len(got) != 1 || got[0] != "example.com/m/a" {
		t.Errorf("GoPackages = %q, want example.com/m/a", got)
	}
}

// Contract: gate/A4
func TestGoPackagesMissingFileDeepUnderSymlink(t *testing.T) {
	real := t.TempDir()
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(real, link); err != nil {
		t.Skip("no symlinks: ", err)
	}
	listing := []gate.GoPackage{{ImportPath: "example.com/m/x/y", Dir: filepath.Join(real, "x", "y"), GoFiles: []string{"y.go"}}}
	got := gate.GoPackages([]string{"x/y/gone.go", "x/./y/../y/y.go"}, listing, link)
	if len(got) != 1 {
		t.Errorf("GoPackages = %q, want example.com/m/x/y", got)
	}
}

// Contract: gate/A5
func TestGoWithoutFilesRunsAll(t *testing.T) {
	stubbin.RequirePOSIX(t, "runs echo, false or sh as the command")
	rc, out, _ := runGo(t, t.TempDir(), "", "--", "echo")
	if rc != 0 || out != "./...\n" {
		t.Errorf("rc=%d out=%q, want 0 and ./...", rc, out)
	}
	rc, _, _ = runGo(t, t.TempDir(), "", "--", "sh", "-c", "exit 5")
	if rc != 5 {
		t.Errorf("rc = %d, want 5", rc)
	}
}

// Contract: gate/A6
func TestGoTouchedPackageIsSelected(t *testing.T) {
	stubbin.RequirePOSIX(t, "runs echo, false or sh as the command")
	dir := goModule(t)
	rc, out, errOut := runGo(t, dir, filesList(t, dir, "a/a.go"), "--", "echo")
	if rc != 0 {
		t.Fatalf("rc=%d stderr=%q", rc, errOut)
	}
	// The first line is the gate's announcement, the second what CMD (echo) received.
	if want := "gate-go: example.com/m/a\nexample.com/m/a\n"; out != want {
		t.Errorf("stdout = %q, want %q", out, want)
	}
	// b imports a, yet touching only a must not select b (importers are not selected).
	if strings.Contains(out, "example.com/m/b") {
		t.Errorf("importer b was selected: %q", out)
	}
}

// Contract: gate/A6
func TestGoSeveralPackagesAreSelectedInOrder(t *testing.T) {
	stubbin.RequirePOSIX(t, "runs echo, false or sh as the command")
	dir := goModule(t)
	rc, out, errOut := runGo(t, dir, filesList(t, dir, "b/b.go", "a/a.go"), "--", "echo")
	if rc != 0 {
		t.Fatalf("rc=%d stderr=%q", rc, errOut)
	}
	if want := "gate-go: example.com/m/a example.com/m/b\nexample.com/m/a example.com/m/b\n"; out != want {
		t.Errorf("stdout = %q, want %q", out, want)
	}
}

// Contract: gate/A6
func TestGoSymlinkedCwdSelectsPackage(t *testing.T) {
	stubbin.RequirePOSIX(t, "runs echo, false or sh as the command")
	dir := goModule(t)
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(dir, link); err != nil {
		t.Skip("no symlinks: ", err)
	}
	rc, out, errOut := runGo(t, link, filesList(t, dir, "a/a.go"), "--", "echo")
	if rc != 0 || !strings.Contains(out, "gate-go: example.com/m/a") {
		t.Errorf("rc=%d stdout=%q stderr=%q", rc, out, errOut)
	}
}

// Contract: gate/A7
func TestGoNothingTouchedIsSkipped(t *testing.T) {
	stubbin.RequirePOSIX(t, "runs echo, false or sh as the command")
	dir := goModule(t)
	rc, out, _ := runGo(t, dir, filesList(t, dir, "README.md"), "--", "false")
	if rc != 0 || out != "gate-go: skipped — the commit touches no Go package\n" {
		t.Errorf("rc=%d out=%q", rc, out)
	}
}

// Contract: gate/A8
func TestGoCommandExitCodePassesThrough(t *testing.T) {
	stubbin.RequirePOSIX(t, "runs echo, false or sh as the command")
	dir := goModule(t)
	rc, _, _ := runGo(t, dir, filesList(t, dir, "a/a.go"), "--", "sh", "-c", "exit 7")
	if rc != 7 {
		t.Errorf("rc = %d, want 7", rc)
	}
}

// Contract: gate/A8
func TestGoSignalledCommandIsRed(t *testing.T) {
	stubbin.RequirePOSIX(t, "runs echo, false or sh as the command")
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no POSIX signals")
	}
	rc, _, _ := runGo(t, t.TempDir(), "", "--", "sh", "-c", "kill -TERM $$")
	if rc != 143 {
		t.Errorf("rc = %d, want 143", rc)
	}
}

// Contract: gate/A9
func TestGoListFailureKeepsItsStderr(t *testing.T) {
	stubbin.RequirePOSIX(t, "runs echo, false or sh as the command")
	dir := goModule(t)
	if err := os.WriteFile(filepath.Join(dir, "a", "a.go"), []byte("package a\nimport (\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	rc, out, errOut := runGo(t, dir, filesList(t, dir, "a/a.go"), "--", "echo")
	if rc != gate.Unchecked {
		t.Errorf("rc = %d, want 3", rc)
	}
	for _, want := range []string{"gate-go: COULD NOT CHECK — go list failed", "a.go"} {
		if !strings.Contains(errOut, want) {
			t.Errorf("stderr %q lacks %q", errOut, want)
		}
	}
	if strings.Contains(out, "gate-go: example.com") {
		t.Errorf("stdout = %q", out)
	}
}

// Contract: gate/A9
func TestGoUsageErrorIsUnchecked(t *testing.T) {
	for _, args := range [][]string{{"echo"}, {"--"}, {}} {
		rc, _, errOut := runGo(t, t.TempDir(), "", args...)
		if rc != gate.Unchecked || !strings.Contains(errOut, "gate-go: COULD NOT CHECK — usage: lighthouse gate go -- CMD...") {
			t.Errorf("args %q: rc=%d stderr=%q", args, rc, errOut)
		}
	}
}

// Contract: gate/A9
func TestGoMissingFilesListIsUnchecked(t *testing.T) {
	stubbin.RequirePOSIX(t, "runs echo, false or sh as the command")
	dir := goModule(t)
	rc, out, errOut := runGo(t, dir, filepath.Join(dir, "nope.txt"), "--", "echo")
	if rc != gate.Unchecked || !strings.Contains(errOut, "cannot read the changed files") || out != "" {
		t.Errorf("rc=%d stdout=%q stderr=%q", rc, out, errOut)
	}
}

// Contract: gate/A9
func TestGoMissingGoIsUnchecked(t *testing.T) {
	stubbin.RequirePOSIX(t, "runs echo, false or sh as the command")
	dir := t.TempDir()
	files := filesList(t, dir, "a/a.go")
	t.Setenv("PATH", t.TempDir())
	rc, _, errOut := runGo(t, dir, files, "--", "echo")
	if rc != gate.Unchecked || !strings.Contains(errOut, "go not on PATH") {
		t.Errorf("rc=%d stderr=%q", rc, errOut)
	}
	if strings.Contains(errOut, "changed files") {
		t.Errorf("stderr = %q", errOut)
	}
}

// Contract: gate/A9
func TestGoCommandThatCannotStartIsUnchecked(t *testing.T) {
	dir := goModule(t)
	for name, files := range map[string]string{"with files": filesList(t, dir, "a/a.go"), "without files": ""} {
		t.Run(name, func(t *testing.T) {
			rc, _, errOut := runGo(t, dir, files, "--", "lighthouse-no-such-cmd")
			if rc != gate.Unchecked || !strings.Contains(errOut, "gate-go: COULD NOT CHECK — lighthouse-no-such-cmd cannot start") {
				t.Errorf("rc=%d stderr=%q", rc, errOut)
			}
		})
	}
}
