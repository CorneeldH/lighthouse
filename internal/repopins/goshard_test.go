package repopins

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const pusherPkg = "github.com/CorneeldH/lighthouse/internal/pusher"

// goList is the output of `go list ./...` in the repo root.
func goList(t *testing.T) string {
	t.Helper()
	needTools(t)
	cmd := exec.Command("go", "list", "./...")
	cmd.Dir = repoRoot(t)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("COULD NOT CHECK: go list ./...: %v", err)
	}
	return string(out)
}

// runGoShard runs ci/go-shard.sh with stdin and returns stdout, stderr and the exit code.
func runGoShard(t *testing.T, stdin string, args ...string) (string, string, int) {
	t.Helper()
	needTools(t)
	root := repoRoot(t)
	cmd := exec.Command("bash", append([]string{filepath.Join(root, "ci", "go-shard.sh")}, args...)...)
	cmd.Dir = root
	cmd.Stdin = strings.NewReader(stdin)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		ee, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatalf("COULD NOT CHECK: bash ci/go-shard.sh: %v", err)
		}
		code = ee.ExitCode()
	}
	return stdout.String(), stderr.String(), code
}

func shardNames(t *testing.T) []string {
	t.Helper()
	out, errOut, code := runGoShard(t, "", "--list")
	if code != 0 {
		t.Fatalf("--list: exit %d: %s", code, errOut)
	}
	return strings.Fields(out)
}

// A production change that fails this test: a package that lands in no shard (or in two), so its
// tests silently stop running in CI, or are run twice.
func TestGoShardsCoverEveryPackageOnce(t *testing.T) {
	all := goList(t)
	want := strings.Fields(all)
	seen := map[string]string{}
	for _, shard := range shardNames(t) {
		out, errOut, code := runGoShard(t, all, shard)
		if code != 0 {
			t.Fatalf("shard %s: exit %d: %s", shard, code, errOut)
		}
		pkgs := strings.Fields(out)
		if len(pkgs) == 0 {
			t.Errorf("shard %s is empty", shard)
		}
		for _, p := range pkgs {
			if prev, dup := seen[p]; dup {
				t.Errorf("package %s is in shards %s and %s", p, prev, shard)
			}
			seen[p] = shard
		}
	}
	var got []string
	for p := range seen {
		got = append(got, p)
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("union of the shards differs from go list ./...\n got: %v\nwant: %v", got, want)
	}
}

// A production change that fails this test: a sixth shard (or a renamed one) that the workflow
// matrices do not list, so a workflow runs a different split than the script.
func TestGoShardListNamesFiveShards(t *testing.T) {
	want := []string{"cli", "pusher", "codelang-dispatch", "lane-initcmd", "rest"}
	if got := shardNames(t); !slices.Equal(got, want) {
		t.Errorf("--list = %v, want %v", got, want)
	}
}

// A production change that fails this test: dropping the check that every fixed package exists, so a
// renamed or removed internal/pusher leaves a green shard that tests nothing.
func TestGoShardFailsOnMissingPackage(t *testing.T) {
	var kept []string
	for _, p := range strings.Fields(goList(t)) {
		if p != pusherPkg {
			kept = append(kept, p)
		}
	}
	in := strings.Join(kept, "\n") + "\n"
	for _, shard := range []string{"pusher", "rest"} {
		out, errOut, code := runGoShard(t, in, shard)
		if code == 0 {
			t.Errorf("shard %s: exit 0 with %s missing, stdout %q", shard, pusherPkg, out)
		}
		if !strings.Contains(errOut, "internal/pusher") {
			t.Errorf("shard %s: stderr does not name internal/pusher: %q", shard, errOut)
		}
	}
}

// A production change that fails this test: an unknown shard name that prints nothing and exits 0,
// so a typo in a workflow matrix is a green run.
func TestGoShardFailsOnUnknownShard(t *testing.T) {
	_, errOut, code := runGoShard(t, goList(t), "nope")
	if code == 0 {
		t.Error("unknown shard exited 0")
	}
	if !strings.Contains(errOut, "nope") {
		t.Errorf("stderr does not name the shard: %q", errOut)
	}
}

// A production change that fails this test: committing the script without the executable bit, so
// the workflows that call it directly fail with "permission denied".
func TestGoShardScriptIsTrackedExecutable(t *testing.T) {
	assertTrackedExecutable(t, "ci/go-shard.sh")
}

// A production change that fails this test: ci/measure-outcome.sh prints an empty line (or fails) for a
// shard whose .outcome file is missing, so a shard that timed out or was cancelled shows as an empty
// or green row in the summary instead of `missing`.
func TestMeasureOutcomeReportsMissing(t *testing.T) {
	needTools(t)
	root := repoRoot(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go-test-cli.outcome"), []byte("success"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "go-test-rest.outcome"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"go-test-cli": "success", "go-test-pusher": "missing", "go-test-rest": "missing"} {
		cmd := exec.Command("bash", filepath.Join(root, "ci", "measure-outcome.sh"), dir, name)
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := strings.TrimSpace(string(out)); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
}

// A production change that fails this test: committing the script without the executable bit, so
// the summary job fails with "permission denied".
func TestMeasureOutcomeScriptIsTrackedExecutable(t *testing.T) {
	assertTrackedExecutable(t, "ci/measure-outcome.sh")
}
