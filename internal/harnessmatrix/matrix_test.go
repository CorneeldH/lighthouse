package harnessmatrix

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	return filepath.Join(filepath.Dir(file), "..", "..")
}

func find(t *testing.T, name string) Boundary {
	t.Helper()
	for _, b := range Boundaries() {
		if b.Name == name {
			return b
		}
	}
	t.Fatalf("boundary %q not in Boundaries()", name)
	return Boundary{}
}

func TestBoundariesCoverClaudeHooks(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(repoRoot(t), "pack", "core", "hooks", "blocking"))
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, line := range strings.Split(string(data), "\n") {
		name := strings.TrimSpace(line)
		if name == "" || strings.HasPrefix(name, "#") {
			continue
		}
		n++
		find(t, name)
	}
	if n == 0 {
		t.Fatal("blocking list is empty")
	}
	find(t, "secret-scan")
	find(t, "changelog-fragment")
}

func TestCodexMissingWithoutLayer(t *testing.T) {
	b := find(t, "main-commit-gate")
	if b.Layers["codex"] != LayerNone {
		t.Fatalf("precondition: codex layer = %q", b.Layers["codex"])
	}
	if got := b.For("codex"); got != StatusMissing {
		t.Errorf("main-commit-gate codex = %q, want missing", got)
	}
	if got := find(t, "secret-scan").For("codex"); got != StatusHolds {
		t.Errorf("secret-scan codex = %q, want holds", got)
	}
	if got := b.For("claude"); got != StatusHolds {
		t.Errorf("main-commit-gate claude = %q, want holds", got)
	}
	if got := b.For("unknown-harness"); got != StatusMissing {
		t.Errorf("unknown harness = %q, want missing", got)
	}
}
