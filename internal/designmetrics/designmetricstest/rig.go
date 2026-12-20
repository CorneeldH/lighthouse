// Package designmetricstest builds git fixtures for the design-metrics tests: a bare origin and a
// clone of it, with commits at fixed dates. It needs no network. A test package that uses it also
// imports internal/gitenvscrub in a gitenv_test.go.
package designmetricstest

import (
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"testing"
	"time"
)

// Branch is the default branch of the rig.
const Branch = "main"

// Rig is a bare origin and a clone of it. Both are inside t.TempDir().
type Rig struct {
	t      *testing.T
	Dir    string // the clone
	Origin string // the bare origin
}

// NewRig makes an empty bare origin and a clone of it. There is no commit yet.
func NewRig(t *testing.T) *Rig {
	t.Helper()
	root := t.TempDir()
	r := &Rig{t: t, Dir: filepath.Join(root, "clone"), Origin: filepath.Join(root, "origin.git")}
	r.git(root, time.Time{}, "init", "--quiet", "--bare", "--initial-branch="+Branch, r.Origin)
	r.git(root, time.Time{}, "clone", "--quiet", r.Origin, r.Dir)
	return r
}

// Commit writes files (path relative to the repository root, any content, any name) in the clone,
// commits them with author and committer date at, and pushes to origin.
func (r *Rig) Commit(at time.Time, subject string, files map[string]string) {
	r.t.Helper()
	r.commitIn(r.Dir, at, subject, files)
	r.git(r.Dir, time.Time{}, "push", "--quiet", "origin", "HEAD:refs/heads/"+Branch)
}

// CommitOnOrigin commits only on origin, through a scratch clone: the clone falls behind.
func (r *Rig) CommitOnOrigin(at time.Time, subject string, files map[string]string) {
	r.t.Helper()
	scratch := filepath.Join(r.t.TempDir(), "scratch")
	r.git(filepath.Dir(scratch), time.Time{}, "clone", "--quiet", r.Origin, scratch)
	r.commitIn(scratch, at, subject, files)
	r.git(scratch, time.Time{}, "push", "--quiet", "origin", "HEAD:refs/heads/"+Branch)
}

// StoreForgeContract is the name of the contract that ContractToml declares.
const StoreForgeContract = "store kent de forge niet"

// ContractToml is a [[design_metrics.contracts]] block: nothing under internal/store imports
// internal/forge.
const ContractToml = "\n[[design_metrics.contracts]]\nname = \"" + StoreForgeContract + "\"\nkind = \"forbidden\"\n" +
	"from = [\"internal/store\"]\nto = [\"internal/forge\"]\n"

// StoreImports is a Go module ex with internal/forge and the files internal/store/s0.go up to
// s<of-1>.go, of which the first n import ex/internal/forge on line 3: n violations of the contract
// of ContractToml. Committing it with a smaller n removes the extra imports again.
func StoreImports(n, of int) map[string]string {
	files := map[string]string{"go.mod": "module ex\n\ngo 1.22\n", "internal/forge/f.go": "package forge\n"}
	for i := range of {
		src := "package store\n"
		if i < n {
			src += "\nimport _ \"ex/internal/forge\"\n"
		}
		files["internal/store/s"+strconv.Itoa(i)+".go"] = src
	}
	return files
}

// BreakOrigin removes the origin directory, so every fetch fails.
func (r *Rig) BreakOrigin() {
	r.t.Helper()
	if err := os.RemoveAll(r.Origin); err != nil {
		r.t.Fatalf("remove origin: %v", err)
	}
}

func (r *Rig) commitIn(dir string, at time.Time, subject string, files map[string]string) {
	r.t.Helper()
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			r.t.Fatalf("mkdir for %q: %v", name, err)
		}
		if err := os.WriteFile(path, []byte(files[name]), 0o644); err != nil {
			r.t.Fatalf("write %q: %v", name, err)
		}
	}
	r.git(dir, at, "add", "--all")
	r.git(dir, at, "commit", "--quiet", "--allow-empty", "-m", subject)
}

// git runs git in dir. A non-zero at sets the author and committer date.
func (r *Rig) git(dir string, at time.Time, args ...string) {
	r.t.Helper()
	cmd := exec.Command("git", append([]string{
		"-c", "user.name=Rig", "-c", "user.email=rig@example.invalid",
		"-c", "commit.gpgsign=false", "-c", "core.hooksPath=" + os.DevNull,
	}, args...)...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_SYSTEM="+os.DevNull)
	if !at.IsZero() {
		stamp := at.Format(time.RFC3339)
		cmd.Env = append(cmd.Env, "GIT_AUTHOR_DATE="+stamp, "GIT_COMMITTER_DATE="+stamp)
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		r.t.Fatalf("git %s: %v\n%s", args[0], err, out)
	}
}
