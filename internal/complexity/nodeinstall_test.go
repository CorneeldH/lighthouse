package complexity

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// npmFake is an Exec that records its calls and, like the real npm ci, creates
// node_modules/eslint/package.json in its cwd when it succeeds.
func npmFake(calls *[]execCall, code int, stderr string, makeEslint bool) func(string, []string, []string) ([]byte, []byte, int, error) {
	return func(dir string, argv []string, _ []string) ([]byte, []byte, int, error) {
		*calls = append(*calls, execCall{dir, argv})
		if code == 0 && makeEslint {
			p := filepath.Join(dir, "node_modules", "eslint")
			if err := os.MkdirAll(p, 0o755); err != nil {
				return nil, nil, 0, err
			}
			if err := os.WriteFile(filepath.Join(p, "package.json"), []byte("{}"), 0o644); err != nil {
				return nil, nil, 0, err
			}
		}
		return nil, []byte(stderr), code, nil
	}
}

func installEnv(t *testing.T, calls *[]execCall, code int, stderr string, makeEslint bool) Env {
	t.Helper()
	return Env{CacheDir: t.TempDir(), LookPath: npxFound, Exec: npmFake(calls, code, stderr, makeEslint)}
}

func TestEnsureMeasureSetInstallsOnce(t *testing.T) {
	var calls []execCall
	env := installEnv(t, &calls, 0, "", true)
	dir, err := ensureMeasureSet(env)
	if err != nil {
		t.Fatal(err)
	}
	// --include=dev: the pins are devDependencies, which NODE_ENV=production or omit=dev would skip.
	want := []string{"npm", "ci", "--include=dev", "--ignore-scripts", "--no-audit", "--no-fund"}
	if len(calls) != 1 || strings.Join(calls[0].argv, " ") != strings.Join(want, " ") {
		t.Fatalf("calls = %+v", calls)
	}
	if filepath.Dir(calls[0].dir) != filepath.Dir(dir) {
		t.Errorf("npm cwd %q must be a temp sibling of %q", calls[0].dir, dir)
	}
	requireFiles(t, dir, ".complete", "node_modules/eslint/package.json", "package.json", "package-lock.json")
	dir2, err := ensureMeasureSet(env)
	if err != nil || dir2 != dir || len(calls) != 1 {
		t.Errorf("second call: dir %q err %v calls %d; want same dir and no new install", dir2, err, len(calls))
	}
}

func requireFiles(t *testing.T, dir string, files ...string) {
	t.Helper()
	for _, f := range files {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Errorf("%s missing: %v", f, err)
		}
	}
}

func TestEnsureMeasureSetFailedInstallLeavesNoMarker(t *testing.T) {
	var calls []execCall
	env := installEnv(t, &calls, 1, "first line\nsecond line", false)
	_, err := ensureMeasureSet(env)
	if err == nil || !strings.Contains(err.Error(), "first line") || strings.Contains(err.Error(), "second line") {
		t.Fatalf("err = %v; want the first stderr line only", err)
	}
	if _, err := ensureMeasureSet(env); err == nil || len(calls) != 2 {
		t.Errorf("err %v, calls %d; want a fresh install attempt", err, len(calls))
	}
	root, _ := cacheRoot(env)
	entries, _ := os.ReadDir(filepath.Join(root, "node-measure"))
	if len(entries) != 0 {
		t.Errorf("leftovers after failed installs: %v", entries)
	}
}

func TestEnsureMeasureSetNoNpm(t *testing.T) {
	var calls []execCall
	env := installEnv(t, &calls, 0, "", true)
	env.LookPath = func(string) (string, error) { return "", exec.ErrNotFound }
	_, err := ensureMeasureSet(env)
	want := "npm is not on PATH, needed to install the measurement set; install Node.js"
	if err == nil || err.Error() != want || len(calls) != 0 {
		t.Errorf("err %v, calls %d; want %q", err, len(calls), want)
	}
}

func TestEnsureMeasureSetIgnoresIncompleteDir(t *testing.T) {
	var calls []execCall
	env := installEnv(t, &calls, 0, "", true)
	dir, err := ensureMeasureSet(env)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, "node_modules", "eslint", "package.json")); err != nil {
		t.Fatal(err)
	}
	dir2, err := ensureMeasureSet(env)
	if err != nil || dir2 != dir || len(calls) != 2 {
		t.Fatalf("dir %q err %v calls %d; want a reinstall into the same dir", dir2, err, len(calls))
	}
	if _, err := os.Stat(filepath.Join(dir, "node_modules", "eslint", "package.json")); err != nil {
		t.Errorf("reinstall left no eslint: %v", err)
	}
}

func TestEnsureMeasureSetDirKeyedByLock(t *testing.T) {
	var calls []execCall
	env := installEnv(t, &calls, 0, "", true)
	a, err := ensureMeasureSet(env)
	if err != nil {
		t.Fatal(err)
	}
	old := measureLock
	t.Cleanup(func() { measureLock = old })
	measureLock = append([]byte(nil), old...)
	measureLock = append(measureLock, '\n')
	b, err := ensureMeasureSet(env)
	if err != nil || a == b || len(calls) != 2 {
		t.Errorf("a %q b %q err %v calls %d; want two dirs", a, b, err, len(calls))
	}
}

func TestMeasureSetPinsMatchWeb(t *testing.T) {
	read := func(p string) map[string]string {
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		var m struct {
			Dev map[string]string `json:"devDependencies"`
		}
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatal(err)
		}
		return m.Dev
	}
	web := read("../../web/package.json")
	measure := read("eslint/measure/measure-package.json")
	if len(measure) == 0 {
		t.Fatal("measure set has no dependencies")
	}
	for name, v := range measure {
		if web[name] != v {
			t.Errorf("%s: measure %q, web %q; keep the pins equal", name, v, web[name])
		}
	}
}

// TestCacheRootXDG fails when a relative XDG_CACHE_HOME is used (the XDG spec calls it invalid, and
// the cache would land in the cwd, often the user's repo) instead of falling back to $HOME/.cache.
func TestCacheRootXDG(t *testing.T) {
	abs := filepath.Join(t.TempDir(), "cache")
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", abs)
	if got, err := cacheRoot(Env{}); err != nil || got != filepath.Join(abs, "lighthouse") {
		t.Errorf("absolute XDG_CACHE_HOME: got %q, %v", got, err)
	}
	for _, x := range []string{"rel/cache", ""} {
		t.Setenv("XDG_CACHE_HOME", x)
		if got, err := cacheRoot(Env{}); err != nil || got != filepath.Join(home, ".cache", "lighthouse") {
			t.Errorf("XDG_CACHE_HOME %q: got %q, %v; want the HOME fallback", x, got, err)
		}
	}
	t.Setenv("HOME", "")
	if _, err := cacheRoot(Env{}); err == nil {
		t.Error("want an error without a usable XDG_CACHE_HOME and HOME")
	}
	if got, err := cacheRoot(Env{CacheDir: "/x"}); err != nil || got != "/x" {
		t.Errorf("CacheDir: got %q, %v", got, err)
	}
}

// An npm that exits 0 without installing eslint must not end as a usable measurement set.
func TestEnsureMeasureSetFailsWithoutEslintAfterInstall(t *testing.T) {
	var calls []execCall
	env := installEnv(t, &calls, 0, "", false)
	if dir, err := ensureMeasureSet(env); err == nil {
		t.Errorf("dir %q, err nil; want an incomplete-install error", dir)
	}
}

// A complete dir placed by a concurrent run wins: the rename fails and is not an error.
func TestPromoteMeasureSetKeepsConcurrentDir(t *testing.T) {
	base := t.TempDir()
	dir := filepath.Join(base, "final")
	tmp := filepath.Join(base, "tmp")
	for _, d := range []string{dir, tmp} {
		if err := os.MkdirAll(filepath.Join(d, "node_modules", "eslint"), 0o755); err != nil {
			t.Fatal(err)
		}
		for _, f := range []string{completeMarker, "node_modules/eslint/package.json"} {
			if err := os.WriteFile(filepath.Join(d, f), nil, 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := os.WriteFile(filepath.Join(tmp, "package.json"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "marker-from-first"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := promoteMeasureSet(tmp, dir); err != nil {
		t.Fatalf("err = %v; want the concurrent dir kept", err)
	}
	requireFiles(t, dir, "marker-from-first")
}
