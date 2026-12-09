package vulnscan

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/packs"
)

func goDecl() packs.VulnScanDecl {
	return packs.VulnScanDecl{Lockfiles: []string{"go.mod"}}
}

func pythonDecl() packs.VulnScanDecl {
	return packs.VulnScanDecl{
		Lockfiles: []string{"uv.lock", "requirements*.txt"},
		Triggers:  []string{"pyproject.toml"},
	}
}

func nodeDecl() packs.VulnScanDecl {
	return packs.VulnScanDecl{Lockfiles: []string{"package-lock.json"}, Triggers: []string{"package.json"}}
}

func TestScopeMatchesAtAnyDepth(t *testing.T) {
	s := NewScope([]packs.VulnScanDecl{nodeDecl()}, nil)
	for _, p := range []string{"package-lock.json", "web/package-lock.json", "a/b/package-lock.json"} {
		if !s.IsLockfile(p) {
			t.Errorf("IsLockfile(%q) = false, want true", p)
		}
	}
	if s.IsLockfile("web/package.json") {
		t.Error("a trigger is not a lockfile")
	}
}

func TestScopeTriggerIncludesLockfiles(t *testing.T) {
	s := NewScope([]packs.VulnScanDecl{goDecl(), pythonDecl()}, nil)
	for _, p := range []string{"go.mod", "sub/go.mod", "pyproject.toml", "svc/pyproject.toml"} {
		if !s.IsTrigger(p) {
			t.Errorf("IsTrigger(%q) = false, want true", p)
		}
	}
	if s.IsTrigger("main.go") {
		t.Error("IsTrigger(main.go) = true")
	}
}

func TestScopeSkipsTestdata(t *testing.T) {
	s := NewScope([]packs.VulnScanDecl{goDecl()}, nil)
	for _, p := range []string{"internal/x/testdata/a/go.mod", "testdata/go.mod"} {
		if s.IsLockfile(p) || s.IsTrigger(p) {
			t.Errorf("%q is in scope, want skipped", p)
		}
	}
}

func TestScopeHonoursExclude(t *testing.T) {
	s := NewScope([]packs.VulnScanDecl{goDecl()}, []string{"vendor/*"})
	if s.IsLockfile("vendor/m/go.mod") || s.IsTrigger("vendor/m/go.mod") {
		t.Error("vendor/m/go.mod is in scope, want excluded")
	}
	if !s.IsLockfile("go.mod") {
		t.Error("go.mod must stay in scope")
	}
}

func TestScopeRequirementsGlob(t *testing.T) {
	s := NewScope([]packs.VulnScanDecl{pythonDecl()}, nil)
	for _, p := range []string{"requirements.txt", "requirements-dev.txt", "api/requirements-dev.txt"} {
		if !s.IsLockfile(p) {
			t.Errorf("IsLockfile(%q) = false, want true", p)
		}
	}
	if s.IsLockfile("notes.txt") {
		t.Error("IsLockfile(notes.txt) = true")
	}
}

func TestScopeForReadsManifestPackages(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".lighthouse")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "manifest.toml"), []byte("version = \"dev\"\npackages = [\"core\", \"go\"]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := ScopeFor(root, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !s.IsLockfile("go.mod") {
		t.Error("go.mod must be a lockfile with the go pack")
	}
	if s.IsLockfile("package-lock.json") {
		t.Error("package-lock.json must not be one without the node pack")
	}
	if s.Empty() {
		t.Error("Empty() = true with the go pack")
	}
}

func TestScopeWithoutLanguagePackIsEmpty(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".lighthouse")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "manifest.toml"), []byte("version = \"dev\"\npackages = [\"core\"]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := ScopeFor(root, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !s.Empty() {
		t.Error("Empty() = false, want true without a language pack")
	}
	if s.IsLockfile("go.mod") || s.IsTrigger("go.mod") {
		t.Error("an empty scope matches nothing")
	}
}
