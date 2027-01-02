package hooks

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/coconut"
	"github.com/CorneeldH/lighthouse/internal/hook"
	"github.com/CorneeldH/lighthouse/internal/store"
)

const gateTestPost = "post"

// historyDB is a migrated database and a repository with an origin, as a session would have.
func historyDB(t *testing.T) (dbPath, root string) {
	t.Helper()
	t.Setenv("LIGHTHOUSE_CONTROLLER_RUN", "")
	dbPath = filepath.Join(t.TempDir(), "lighthouse.db")
	s, err := store.Open(context.Background(), dbPath)
	if err != nil {
		t.Fatal(err)
	}
	_ = s.Close()
	root = t.TempDir()
	gitIn(t, root, "init", "-q")
	gitIn(t, root, "remote", "add", "origin", "git@github.com:Acme/widgets.git")
	return dbPath, root
}

func gateCounts(t *testing.T, dbPath, root string) (runs, red int) {
	t.Helper()
	s, err := store.OpenShared(context.Background(), dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	runs, red, err = s.GateRunCounts(context.Background(), coconut.RepoKey(context.Background(), root), time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	return runs, red
}

func TestGateRecorderWritesUnderTheRepoKey(t *testing.T) {
	dbPath, root := historyDB(t)
	record := newGateRecorder(dbPath)
	record(root, "pre", false)
	record(root, gateTestPost, true)
	if runs, red := gateCounts(t, dbPath, root); runs != 2 || red != 1 {
		t.Errorf("counts = %d runs, %d red; want 2, 1", runs, red)
	}
}

func TestGateRecorderSilentInAControllerRun(t *testing.T) {
	dbPath, root := historyDB(t)
	t.Setenv("LIGHTHOUSE_CONTROLLER_RUN", "0b6b1a4e-0000-4000-8000-000000000000")
	newGateRecorder(dbPath)(root, gateTestPost, true)
	if runs, _ := gateCounts(t, dbPath, root); runs != 0 {
		t.Errorf("a controller run recorded %d runs", runs)
	}
}

func TestGateRecorderWritesNothingWithoutADatabase(t *testing.T) {
	_, root := historyDB(t)
	missing := filepath.Join(t.TempDir(), "sub", "none.db")
	newGateRecorder(missing)(root, gateTestPost, true)
	if m, _ := filepath.Glob(filepath.Join(filepath.Dir(missing), "*")); len(m) != 0 {
		t.Errorf("the recorder created %v", m)
	}
}

// A locked database costs the gate the busy wait and nothing more, and the recorder says nothing.
func TestGateRecorderOnALockedDatabaseIsBounded(t *testing.T) {
	dbPath, root := historyDB(t)
	holder, err := store.OpenShared(context.Background(), dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = holder.Close() }()
	tx, err := holder.DB.BeginTx(context.Background(), nil) // _txlock=immediate: takes the write lock
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()

	start := time.Now()
	newGateRecorder(dbPath)(root, gateTestPost, true)
	if took := time.Since(start); took > 2*time.Second {
		t.Errorf("recorder on a locked database took %v, want about %v", took, gateRecordBusy)
	}
	_ = tx.Rollback()
	if runs, _ := gateCounts(t, dbPath, root); runs != 0 {
		t.Errorf("recorded %d runs through a lock", runs)
	}
}

// The hook entry, with the recorder it builds itself, writes a green and a red run into the
// database under the RepoKey of the repository, which is where the audit reads them.
func TestCommitTestGateRecordsIntoTheDatabase(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("no bash")
	}
	state := t.TempDir()
	t.Setenv("XDG_STATE_HOME", state)
	dbPath, _ := historyDB(t)
	want := filepath.Join(state, "lighthouse", "lighthouse.db")
	if err := os.MkdirAll(filepath.Dir(want), 0o700); err != nil || os.Rename(dbPath, want) != nil {
		t.Fatalf("move database: %v", err)
	}
	root := t.TempDir()
	repo := realDir(t, t.TempDir())
	gitIn(t, repo, "init", "-q", "-b", "main")
	gitIn(t, repo, "remote", "add", "origin", "https://github.com/acme/widgets")
	gitIn(t, repo, "config", "user.name", "t")
	gitIn(t, repo, "config", "user.email", "t@t")
	gitIn(t, repo, "config", "commit.gpgsign", "false")
	gitIn(t, repo, "commit", "-q", "--allow-empty", "-m", "a")
	t.Setenv("LIGHTHOUSE_REPO_ROOT", "")
	t.Setenv("LIGHTHOUSE_TOML", "")
	t.Setenv("LIGHTHOUSE_HOST_TOML", filepath.Join(root, "absent.toml"))
	t.Setenv("LIGHTHOUSE_GATE_SLOT_DIR", filepath.Join(root, "slots"))
	t.Setenv("CLAUDE_PROJECT_DIR", repo)
	raw := `{"session_id":"s1","cwd":` + jsonString(t, repo) + `,"tool_input":{"command":"git commit -m x"}}`
	for _, command := range []string{"true", "echo FAILED; exit 1"} {
		writeFile(t, filepath.Join(root, "lighthouse.toml"), gateMinimalTOML+
			"\n[test_gate]\ncommand = "+jsonString(t, command)+"\nslot_wait_seconds = 0\n")
		CommitTestGate(t.Context(), root, "pre", hook.Payload{Raw: []byte(raw)})
	}
	if runs, red := gateCounts(t, want, repo); runs != 2 || red != 1 {
		t.Errorf("counts = %d runs, %d red; want 2, 1", runs, red)
	}
}
