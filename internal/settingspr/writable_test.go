package settingspr

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// lockGitDir makes the .git of root read-only, as ProtectHome=read-only does for a service.
func lockGitDir(t *testing.T, root string) string {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory modes")
	}
	git := filepath.Join(root, ".git")
	if err := os.Chmod(git, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(git, 0o755) })
	return git
}

func wantConflict(t *testing.T, err error, dir string) {
	t.Helper()
	se, ok := err.(*Error)
	if !ok || se.Code != http.StatusConflict {
		t.Fatalf("err = %v, want a 409 *Error", err)
	}
	for _, want := range []string{dir, "ReadWritePaths=", "docs/install.md"} {
		if !strings.Contains(se.Msg, want) {
			t.Errorf("message %q lacks %q", se.Msg, want)
		}
	}
}

func TestRefreshUnwritableCheckoutIs409(t *testing.T) {
	f := newFixture(t)
	git := lockGitDir(t, f.root)
	wantConflict(t, Refresh(context.Background(), f.deps, f.repo), git)
}

func TestMutationsUnwritableCheckoutAre409(t *testing.T) {
	f := newFixture(t)
	git := lockGitDir(t, f.root)
	ctx := context.Background()
	_, err := Set(ctx, f.deps, f.repo, LayerProject, "forge.default_branch", "main", false)
	wantConflict(t, err, git)
	_, err = CreatePR(ctx, f.deps, f.repo)
	wantConflict(t, err, git)
	wantConflict(t, Discard(ctx, f.deps, f.repo), git)
}
