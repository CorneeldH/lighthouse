package cli

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/scratch"
)

// Classification: io (temp home, mountinfo and /proc) through warnScratchTmpfs and cleanScratch.
// These tests fail if the warning stops naming CLAUDE_CODE_TMPDIR, the recommended path or where
// the scratchpads are now, warns for a location on disk, ignores the setting in settings.json for
// the environment (or the other way round), if cleanup stops using env.Now and the 3-day limit,
// or if a failure of either step reaches the tick as anything but one line.

// scratchEnv is a tick environment with a fake home, mountinfo and /proc. tmpfsRoot, when not "",
// is a mount point of type tmpfs in the fake mountinfo.
func scratchEnv(t *testing.T, tmpfsRoot string, vars map[string]string) (tickEnv, string) {
	t.Helper()
	home := t.TempDir()
	all := map[string]string{"HOME": home}
	for k, v := range vars {
		all[k] = v
	}
	mounts := filepath.Join(t.TempDir(), "mountinfo")
	body := "26 1 8:1 / / rw - ext4 /dev/sda1 rw\n"
	if tmpfsRoot != "" {
		body += fmt.Sprintf("40 26 0:30 / %s rw - tmpfs tmpfs rw\n", mountinfoPath(t, tmpfsRoot))
	}
	if err := os.WriteFile(mounts, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	proc := t.TempDir()
	if err := os.Mkdir(filepath.Join(proc, "self"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(proc, "self", "mountinfo"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	return tickEnv{Getenv: func(k string) string { return all[k] }, MountInfo: mounts,
		ProcRoot: proc}, home
}

// mountinfoPath is path as the kernel writes it in mountinfo: symlinks resolved, and a backslash
// or a space as an octal escape. The temp directory of CI has all three.
func mountinfoPath(t *testing.T, path string) string {
	t.Helper()
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatal(err)
	}
	return strings.NewReplacer(`\`, `\134`, " ", `\040`).Replace(real)
}

func writeClaudeSettings(t *testing.T, home, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(home, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".claude", "settings.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestWarnScratchTmpfs_WarnsWithSetting(t *testing.T) {
	tmp := t.TempDir()
	env, home := scratchEnv(t, tmp, nil)
	writeClaudeSettings(t, home, fmt.Sprintf(`{"env":{"CLAUDE_CODE_TMPDIR":%q}}`, tmp))
	want, err := scratch.Dir(env.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	var errOut bytes.Buffer
	warnScratchTmpfs(env, &errOut)
	got := errOut.String()
	for _, part := range []string{"CLAUDE_CODE_TMPDIR", want, filepath.Join(tmp, fmt.Sprintf("claude-%d", os.Getuid()))} {
		if !strings.Contains(got, part) {
			t.Errorf("warning %q lacks %q", got, part)
		}
	}
	if strings.Count(got, "\n") != 1 {
		t.Errorf("warning = %q, want one line", got)
	}
}

func TestWarnScratchTmpfs_UnsetNamesTmp(t *testing.T) {
	env, _ := scratchEnv(t, "/tmp", nil)
	var errOut bytes.Buffer
	warnScratchTmpfs(env, &errOut)
	if want := fmt.Sprintf("/tmp/claude-%d", os.Getuid()); !strings.Contains(errOut.String(), want) {
		t.Errorf("warning %q lacks %q", errOut.String(), want)
	}
}

func TestWarnScratchTmpfs_EnvironmentWhenNoSetting(t *testing.T) {
	tmp := t.TempDir()
	env, _ := scratchEnv(t, tmp, map[string]string{"CLAUDE_CODE_TMPDIR": tmp})
	var errOut bytes.Buffer
	warnScratchTmpfs(env, &errOut)
	if !strings.Contains(errOut.String(), tmp) {
		t.Errorf("warning %q lacks the environment path %q", errOut.String(), tmp)
	}
}

func TestWarnScratchTmpfs_QuietOnDisk(t *testing.T) {
	env, _ := scratchEnv(t, "", nil)
	var errOut bytes.Buffer
	warnScratchTmpfs(env, &errOut)
	if errOut.Len() != 0 {
		t.Errorf("errOut = %q, want quiet for a location on disk", errOut.String())
	}
}

func TestWarnScratchTmpfs_QuietWhenSettingsPointToDisk(t *testing.T) {
	// The process environment says tmpfs, the settings file (which wins) says disk.
	tmpfs, disk := t.TempDir(), t.TempDir()
	env, home := scratchEnv(t, tmpfs, map[string]string{"CLAUDE_CODE_TMPDIR": tmpfs})
	writeClaudeSettings(t, home, fmt.Sprintf(`{"env":{"CLAUDE_CODE_TMPDIR":%q}}`, disk))
	var errOut bytes.Buffer
	warnScratchTmpfs(env, &errOut)
	if errOut.Len() != 0 {
		t.Errorf("errOut = %q, want quiet when the settings point to disk", errOut.String())
	}
}

func TestWarnScratchTmpfs_InvalidSettingsFallBack(t *testing.T) {
	env, home := scratchEnv(t, "/tmp", nil)
	writeClaudeSettings(t, home, `{not json`)
	var errOut bytes.Buffer
	warnScratchTmpfs(env, &errOut)
	if !strings.Contains(errOut.String(), "CLAUDE_CODE_TMPDIR") {
		t.Errorf("errOut = %q, want the /tmp warning despite an invalid settings file", errOut.String())
	}
}

func TestWarnScratchTmpfs_QuietWithoutMountinfoOrHome(t *testing.T) {
	env, _ := scratchEnv(t, "/tmp", nil)
	env.MountInfo = filepath.Join(t.TempDir(), "missing")
	var errOut bytes.Buffer
	warnScratchTmpfs(env, &errOut)
	env2, _ := scratchEnv(t, "/tmp", nil)
	env2.Getenv = func(string) string { return "" }
	warnScratchTmpfs(env2, &errOut)
	if errOut.Len() != 0 {
		t.Errorf("errOut = %q, want quiet when it cannot be determined", errOut.String())
	}
}

const (
	scratchOldSID = "6d9fc8dd-1a43-47f3-b286-cdf2c531188e"
	scratchNewSID = "e33ab10c-04ed-4acf-bce5-e276e16290ab"
)

// scratchSession makes root/claude-1000/-p/<sid> with a file aged by age before now. No process
// in the fake /proc runs it, so the session ended.
func scratchSession(t *testing.T, env tickEnv, now time.Time, sid string, age time.Duration) string {
	t.Helper()
	root, err := scratch.Dir(env.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	return agedDir(t, filepath.Join(root, "claude-1000", "-p", sid), now.Add(-age))
}

func agedDir(t *testing.T, dir string, ts time.Time) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir+"/f", nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{dir + "/f", dir} {
		if err := os.Chtimes(p, ts, ts); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestCleanScratch_UsesFakeClock(t *testing.T) {
	env, _ := scratchEnv(t, "", nil)
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	env.Now = func() time.Time { return now }
	oldDir := scratchSession(t, env, now, scratchOldSID, 3*24*time.Hour+time.Hour)
	newDir := scratchSession(t, env, now, scratchNewSID, 3*24*time.Hour-time.Hour)
	var errOut bytes.Buffer
	cleanScratch(env, &errOut)
	if _, err := os.Stat(oldDir); !os.IsNotExist(err) {
		t.Errorf("session older than 3 days: Stat err = %v, want removed", err)
	}
	if _, err := os.Stat(newDir); err != nil {
		t.Errorf("session younger than 3 days: %v, want kept", err)
	}
	if errOut.Len() != 0 {
		t.Errorf("errOut = %q, want quiet", errOut.String())
	}
}

// The configuration directory of Claude Code gives both the transcripts, which find a scratchpad
// by its short id, and the registrations, which keep the scratchpad of a running session.
func TestCleanScratch_ReadsClaudeConfigDir(t *testing.T) {
	config := t.TempDir()
	env, home := scratchEnv(t, "", map[string]string{"CLAUDE_CONFIG_DIR": config})
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	env.Now = func() time.Time { return now }
	short := filepath.Join(home, ".cache", "lighthouse", "scratch", "claude-1000", "s")
	ended := agedDir(t, filepath.Join(short, "401234063113"), now.Add(-5*24*time.Hour))   // scratchOldSID
	running := agedDir(t, filepath.Join(short, "131313050409"), now.Add(-5*24*time.Hour)) // scratchNewSID
	for path, body := range map[string]string{
		filepath.Join(config, "projects", "-p", scratchOldSID+".jsonl"): "",
		filepath.Join(config, "projects", "-p", scratchNewSID+".jsonl"): "",
		filepath.Join(config, "sessions", "10.json"):                    `{"sessionId":"` + scratchNewSID + `","procStart":"77"}`,
		filepath.Join(env.ProcRoot, "10", "stat"):                       "10 (claude) S" + strings.Repeat(" 0", 18) + " 77 0\n",
		filepath.Join(env.ProcRoot, "10", "cmdline"):                    "claude\x00",
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var errOut bytes.Buffer
	cleanScratch(env, &errOut)
	if _, err := os.Stat(ended); !os.IsNotExist(err) {
		t.Errorf("scratchpad of an ended session: Stat err = %v, want removed", err)
	}
	if _, err := os.Stat(running); err != nil {
		t.Errorf("scratchpad of a running session: %v, want kept", err)
	}
	if errOut.Len() != 0 {
		t.Errorf("errOut = %q, want quiet", errOut.String())
	}
}

func TestCleanScratch_SaysWhenItCannotTell(t *testing.T) {
	env, _ := scratchEnv(t, "", nil)
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	env.Now = func() time.Time { return now }
	env.ProcRoot = filepath.Join(env.ProcRoot, "missing")
	dir := scratchSession(t, env, now, scratchOldSID, 5*24*time.Hour)
	var errOut bytes.Buffer
	cleanScratch(env, &errOut)
	if want := "lighthouse: scratch: kept 1 old session(s): cannot tell whether they still run\n"; errOut.String() != want {
		t.Errorf("errOut = %q, want %q", errOut.String(), want)
	}
	if _, err := os.Stat(dir); err != nil {
		t.Errorf("session of unknown liveness: %v, want kept", err)
	}
}

func TestCleanScratch_ErrorNeverFailsTick(t *testing.T) {
	env, _ := scratchEnv(t, "", nil)
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	env.Now = func() time.Time { return now }
	dir := scratchSession(t, env, now, scratchOldSID, 5*24*time.Hour)
	// A read-only parent makes the removal fail.
	parent := filepath.Dir(dir)
	if err := os.Chmod(parent, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(parent, 0o755) })
	if os.Geteuid() == 0 {
		t.Skip("root removes through a read-only directory")
	}
	var errOut bytes.Buffer
	cleanScratch(env, &errOut)
	if got := errOut.String(); !strings.HasPrefix(got, "lighthouse: scratch: ") || strings.Count(got, "\n") != 1 {
		t.Errorf("errOut = %q, want one lighthouse: scratch: line", got)
	}
}

func TestCleanScratch_QuietWithoutHome(t *testing.T) {
	env, _ := scratchEnv(t, "", nil)
	env.Getenv = func(string) string { return "" }
	var errOut bytes.Buffer
	cleanScratch(env, &errOut)
	if errOut.Len() != 0 {
		t.Errorf("errOut = %q, want quiet when no scratch directory can be told", errOut.String())
	}
}
