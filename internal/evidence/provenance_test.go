//go:build !windows

package evidence

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const uiCell = "`npx playwright test e2e/a.ts`"

// isolateGit keeps the user's and the system's git configuration out of the fixtures.
func isolateGit(t *testing.T) {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_AUTHOR_NAME", "t")
	t.Setenv("GIT_AUTHOR_EMAIL", "t@t")
	t.Setenv("GIT_COMMITTER_NAME", "t")
	t.Setenv("GIT_COMMITTER_EMAIL", "t@t")
}

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// evidenceRepo is a bare origin and a work clone on an orphan lighthouse-evidence branch.
type evidenceRepo struct{ origin, work string }

func newEvidenceRepo(t *testing.T) evidenceRepo {
	t.Helper()
	isolateGit(t)
	base := t.TempDir()
	r := evidenceRepo{origin: filepath.Join(base, "origin.git"), work: filepath.Join(base, "work")}
	git(t, base, "init", "-q", "--bare", r.origin)
	git(t, base, "init", "-q", r.work)
	git(t, r.work, "remote", "add", "origin", r.origin)
	git(t, r.work, "checkout", "-q", "--orphan", "lighthouse-evidence")
	return r
}

// commit writes path (relative to the work tree) and commits it with msg; it returns the sha.
func (r evidenceRepo) commit(t *testing.T, path, content, msg string) string {
	t.Helper()
	full := filepath.Join(r.work, path)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, full, content, 0o644)
	git(t, r.work, "add", "--", path)
	git(t, r.work, "commit", "-q", "-m", msg)
	return git(t, r.work, "rev-parse", "HEAD")
}

func (r evidenceRepo) push(t *testing.T) {
	t.Helper()
	git(t, r.work, "push", "-q", "origin", "lighthouse-evidence")
}

func trailer(cell string) string { return "evidence\n\nEvidence-Command: " + cell }

func wantProvenance(t *testing.T, p *provenance, sha, path, cell, outcome, reasonPart string) {
	t.Helper()
	got, reason := p.check(sha, path, cell)
	if got != outcome || !strings.Contains(reason, reasonPart) {
		t.Errorf("check(%s, %q) = (%q, %q), want (%q, containing %q)", sha[:7], path, got, reason, outcome, reasonPart)
	}
}

func TestProvenanceValid(t *testing.T) {
	r := newEvidenceRepo(t)
	root := r.commit(t, "621/a-root.png", "root", trailer(uiCell))
	sha := r.commit(t, "621/b-shot.png", "png", trailer(uiCell))
	r.push(t)
	p := &provenance{cwd: r.work}
	wantProvenance(t, p, sha, "621/b-shot.png", uiCell, "", "")
	// (d) a root commit is compared with the empty tree.
	wantProvenance(t, p, root, "621/a-root.png", uiCell, "", "")
}

func TestProvenanceSpecialCharactersInPath(t *testing.T) {
	r := newEvidenceRepo(t)
	path := "621/20261219-abc-scherm één.png"
	sha := r.commit(t, path, "png", trailer(uiCell))
	r.push(t)
	wantProvenance(t, &provenance{cwd: r.work}, sha, path, uiCell, "", "")
}

func TestProvenanceNotOnTheBranch(t *testing.T) {
	r := newEvidenceRepo(t)
	r.commit(t, "621/a.png", "a", trailer(uiCell))
	r.push(t)
	git(t, r.work, "checkout", "-q", "-b", "other")
	sha := r.commit(t, "621/b.png", "b", trailer(uiCell))
	wantProvenance(t, &provenance{cwd: r.work}, sha, "621/b.png", uiCell, Invalid, "not on origin/lighthouse-evidence")
}

func TestProvenanceUnknownSha(t *testing.T) {
	r := newEvidenceRepo(t)
	r.commit(t, "621/a.png", "a", trailer(uiCell))
	r.push(t)
	wantProvenance(t, &provenance{cwd: r.work}, strings.Repeat("ab", 20), "621/a.png", uiCell, Invalid, "not on origin/lighthouse-evidence")
}

func TestProvenanceCommitDoesNotAddThePath(t *testing.T) {
	r := newEvidenceRepo(t)
	r.commit(t, "621/old.png", "old", trailer(uiCell))
	sha := r.commit(t, "621/new.png", "new", trailer(uiCell))
	r.push(t)
	wantProvenance(t, &provenance{cwd: r.work}, sha, "621/old.png", uiCell, Invalid, "does not add")
}

func TestProvenanceTrailer(t *testing.T) {
	r := newEvidenceRepo(t)
	none := r.commit(t, "621/a.png", "a", "evidence without trailer")
	other := r.commit(t, "621/b.png", "b", trailer("`npx playwright test e2e/other.ts`"))
	padded := r.commit(t, "621/c.png", "c", trailer("`npx  playwright test   e2e/a.ts`"))
	r.push(t)
	p := &provenance{cwd: r.work}
	wantProvenance(t, p, none, "621/a.png", uiCell, Invalid, "no Evidence-Command trailer")
	wantProvenance(t, p, other, "621/b.png", uiCell, Invalid, "Evidence-Command trailer")
	wantProvenance(t, p, padded, "621/c.png", "npx playwright test e2e/a.ts", "", "")
}

func TestProvenanceOriginUnreachable(t *testing.T) {
	r := newEvidenceRepo(t)
	sha := r.commit(t, "621/a.png", "a", trailer(uiCell))
	r.push(t)
	git(t, r.work, "remote", "set-url", "origin", filepath.Join(t.TempDir(), "gone.git"))
	wantProvenance(t, &provenance{cwd: r.work}, sha, "621/a.png", uiCell, Unmeasurable, "cannot fetch origin/lighthouse-evidence")
}

func TestProvenanceBranchMissingOnOrigin(t *testing.T) {
	r := newEvidenceRepo(t)
	sha := r.commit(t, "621/a.png", "a", trailer(uiCell))
	// Pushed elsewhere, and a stale remote-tracking ref of a former fetch must not count.
	git(t, r.work, "push", "-q", "origin", "lighthouse-evidence:other")
	git(t, r.work, "update-ref", "refs/remotes/origin/lighthouse-evidence", sha)
	wantProvenance(t, &provenance{cwd: r.work}, sha, "621/a.png", uiCell, Unmeasurable, "cannot fetch origin/lighthouse-evidence")
}

func TestProvenanceFetchesOncePerRun(t *testing.T) {
	r := newEvidenceRepo(t)
	a := r.commit(t, "621/a.png", "a", trailer(uiCell))
	b := r.commit(t, "621/b.png", "b", trailer(uiCell))
	r.push(t)
	p := &provenance{cwd: r.work}
	wantProvenance(t, p, a, "621/a.png", uiCell, "", "")
	if !p.fetched {
		t.Fatal("fetched not set after the first check")
	}
	// A second fetch would now fail: the second check must use the first fetch.
	if err := os.Rename(r.origin, r.origin+".moved"); err != nil {
		t.Fatal(err)
	}
	wantProvenance(t, p, b, "621/b.png", uiCell, "", "")
}

func TestProvenanceFetchFailureIsRemembered(t *testing.T) {
	r := newEvidenceRepo(t)
	sha := r.commit(t, "621/a.png", "a", trailer(uiCell))
	r.push(t)
	moved := r.origin + ".moved"
	if err := os.Rename(r.origin, moved); err != nil {
		t.Fatal(err)
	}
	p := &provenance{cwd: r.work}
	wantProvenance(t, p, sha, "621/a.png", uiCell, Unmeasurable, "cannot fetch")
	if err := os.Rename(moved, r.origin); err != nil {
		t.Fatal(err)
	}
	wantProvenance(t, p, sha, "621/a.png", uiCell, Unmeasurable, "cannot fetch")
}
