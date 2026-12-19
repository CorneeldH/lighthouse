package mapreview

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/forge/forgetest"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/scheduled"
	"github.com/CorneeldH/lighthouse/internal/workplace"
)

// Classification: io/filesystem (a real git clone of a bare origin, the real forge client against
// the fake GitHub of forgetest). The regression surface is what the run may write (Allowed),
// what Check accepts of the catalog after the run (only what and why may differ from HEAD, and
// map check stays clean), and what Finish does with the notes file: a decision issue when it
// holds text, and the file gone on every route. Each test names the production change it guards.

const (
	jobLogin     = "lh-bot"
	sessionLabel = "3-needs-session"
)

func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=t@example.com")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func put(t *testing.T, dir, rel, body string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// rig is a clone of a bare origin on main, and a fake forge.
type rig struct {
	t            *testing.T
	origin, repo string
	srv          *forgetest.Server
	seq          int
}

func newRig(t *testing.T) *rig {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	r := &rig{t: t, origin: filepath.Join(root, "origin.git"), repo: filepath.Join(root, "repo"), srv: forgetest.New(t)}
	r.srv.Login = jobLogin
	r.srv.Issues = map[int]map[string]any{}
	gitIn(t, root, "init", "-q", "--bare", "-b", "main", r.origin)
	gitIn(t, root, "clone", "-q", r.origin, r.repo)
	gitIn(t, r.repo, "checkout", "-q", "-b", "main")
	put(t, r.repo, "README.md", "# r\n")
	r.commitMsg("init")
	return r
}

// commitMsg commits the work tree with msg and pushes it; it returns the new HEAD.
func (r *rig) commitMsg(msg string) string {
	r.t.Helper()
	gitIn(r.t, r.repo, "add", "-A")
	gitIn(r.t, r.repo, "commit", "-q", "--allow-empty", "-m", msg)
	gitIn(r.t, r.repo, "push", "-q", "origin", "main")
	return r.head()
}

func (r *rig) head() string { return gitIn(r.t, r.repo, "rev-parse", "HEAD") }

// marker lands the squash commit of a merged map-review PR: the base of the next gate.
func (r *rig) marker() string {
	return r.commitMsg("chore: geplande run " + Name + " (20261130T0400)")
}

// change commits a new version of each path.
func (r *rig) change(paths ...string) {
	r.t.Helper()
	for _, p := range paths {
		r.seq++
		put(r.t, r.repo, p, fmt.Sprintf("// change %d\n", r.seq))
	}
	r.commitMsg("change")
}

// item is a catalog item with a ref to p; the rig creates p (a .go file, else a directory).
func item(id, p string) string {
	return fmt.Sprintf(`{"id": %q, "kind": "job", "status": "works", "ref": {"path": %q}, "what": "what of %s", "why": "why of %s"}`, id, p, id, id)
}

// blobItem is an item whose ref is a blob URL of the repo o/r.
func blobItem(id, url string) string { return item(id, url) }

// planned is an item without a ref.
func planned(id string) string {
	return fmt.Sprintf(`{"id": %q, "kind": "job", "status": "planned", "issue": 1, "what": "w", "why": "y"}`, id)
}

// catalog commits the catalog with items, and the code each ref names.
func (r *rig) catalog(items ...string) {
	r.t.Helper()
	for _, it := range items {
		_, rest, ok := strings.Cut(it, `"path": "`)
		if !ok {
			continue
		}
		p, _, _ := strings.Cut(rest, `"`)
		p = strings.TrimPrefix(p, "https://github.com/o/r/blob/main/")
		if path.Ext(p) == ".go" {
			put(r.t, r.repo, p, "package x\n")
		} else {
			put(r.t, r.repo, p+"/x.go", "package x\n")
		}
	}
	put(r.t, r.repo, catalogPath, "{\n  \"items\": [\n    "+strings.Join(items, ",\n    ")+"\n  ]\n}\n")
	r.commitMsg("catalog")
}

func (r *rig) env() scheduled.Env {
	c := forge.New("o/r", "secret-token")
	c.BaseURL = r.srv.URL()
	return scheduled.Env{
		Repo: repoconfig.Repo{Dir: r.repo, DefaultBranch: "main", Slug: "o/r", Kind: "github", Language: "nl",
			Labels: repoconfig.Labels{NeedsSession: sessionLabel},
			Maps: []repoconfig.Map{{Name: "catalog", Role: "catalog", File: catalogPath, Items: "items[]",
				Text: []string{"what", "why"}}}},
		Schedule: repoconfig.Schedule{Name: Name, Job: Name},
		Dir:      r.repo,
		Base:     r.head(),
		Now:      time.Date(2026, 12, 14, 4, 0, 0, 0, time.UTC),
		Run:      workplace.ExecRunner(),
		Forge:    c,
	}
}

// bind is the job configured with params, failing the test on a config error.
func bind(t *testing.T, params map[string]any) *Job {
	t.Helper()
	j, err := scheduled.Bind(New(), repoconfig.Schedule{Name: Name, Job: Name, Params: params})
	if err != nil {
		t.Fatalf("Bind: %v", err)
	}
	return j.(*Job)
}

// edit rewrites the catalog in the work tree with old replaced by new.
func (r *rig) edit(old, new string) {
	r.t.Helper()
	b, err := os.ReadFile(filepath.Join(r.repo, catalogPath))
	if err != nil {
		r.t.Fatal(err)
	}
	if !strings.Contains(string(b), old) {
		r.t.Fatalf("catalog has no %q", old)
	}
	put(r.t, r.repo, catalogPath, strings.Replace(string(b), old, new, 1))
}

func check(t *testing.T, r *rig) error {
	t.Helper()
	return bind(t, nil).Check(context.Background(), r.env(), r.repo)
}

func TestAllowed(t *testing.T) {
	// Fails if Allowed lets any path but the catalog and the notes file through, or refuses one
	// of those two.
	j := bind(t, nil)
	for _, p := range []string{catalogPath, notesPath} {
		if !j.Allowed(p) {
			t.Errorf("Allowed(%s) = false", p)
		}
	}
	for _, p := range []string{"docs/site/data/loop.json", "x/" + notesPath, ".lighthouse/" + notesPath, "README.md",
		"internal/a/x.go", catalogPath + ".bak", "lighthouse.toml"} {
		if j.Allowed(p) {
			t.Errorf("Allowed(%s) = true, want false", p)
		}
	}
	if New().Allowed(catalogPath) {
		t.Error("the unbound job allows a write")
	}
}

func TestCheckAcceptsText(t *testing.T) {
	// Fails if Check refuses a run that only rewrote what or why, or one that changed nothing.
	r := newRig(t)
	r.catalog(item("job:a", "internal/a"), item("job:b", "internal/b"))
	if err := check(t, r); err != nil {
		t.Fatalf("unchanged catalog: %v", err)
	}
	r.edit(`"why of job:a"`, `"A new why, \"quoted\"."`)
	r.edit(`"what of job:b"`, `"A new what."`)
	if err := check(t, r); err != nil {
		t.Errorf("only text changed: %v", err)
	}
}

func TestCheckRejectsStructure(t *testing.T) {
	// Fails if Check lets the run change anything but what and why: a ref, another field, a new
	// or a removed item, the order of the items; or if it misses a map check problem (a text
	// emptied), or reads the catalog the run wrote as its "before".
	for name, tc := range map[string]struct {
		edit func(r *rig)
		want string
	}{
		"ref":       {func(r *rig) { r.edit(`"internal/a"`, `"internal/b"`) }, "more than what and why"},
		"status":    {func(r *rig) { r.edit(`"status": "works"`, `"status": "idea"`) }, "more than what and why"},
		"new field": {func(r *rig) { r.edit(`"kind": "job",`, `"kind": "job", "note": "x",`) }, "more than what and why"},
		"new item": {func(r *rig) {
			r.edit(`[`, "[\n    "+item("job:c", "internal/a")+",")
		}, "more than what and why"},
		"order": {func(r *rig) {
			r.edit(item("job:a", "internal/a"), item("job:tmp", "internal/a"))
			r.edit(item("job:b", "internal/b"), item("job:a", "internal/a"))
			r.edit(item("job:tmp", "internal/a"), item("job:b", "internal/b"))
		}, "more than what and why"},
		"why emptied": {func(r *rig) { r.edit(`"why of job:a"`, `""`) }, "job:a: why not written"},
		"not json":    {func(r *rig) { put(r.t, r.repo, catalogPath, "{") }, catalogPath},
		"removed":     {func(r *rig) { _ = os.Remove(filepath.Join(r.repo, catalogPath)) }, catalogPath},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			r.catalog(item("job:a", "internal/a"), item("job:b", "internal/b"))
			tc.edit(r)
			if err := check(t, r); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("err = %v, want it to contain %q", err, tc.want)
			}
		})
	}
}

func TestCheckComparesWithBase(t *testing.T) {
	// Fails if Check takes HEAD as its "before": on the resume path of Postcheck the checkout is
	// the commit the agent pushed, so a changed ref there would pass. Also fails if Check runs
	// without a base.
	r := newRig(t)
	r.catalog(item("job:a", "internal/a"), item("job:b", "internal/b"))
	env := r.env()
	r.edit(`"internal/a"`, `"internal/b"`)
	r.commitMsg("agent commit")
	if err := bind(t, nil).Check(context.Background(), env, r.repo); err == nil || !strings.Contains(err.Error(), "more than what and why") {
		t.Errorf("committed ref change: err = %v", err)
	}
	env.Base = ""
	if err := bind(t, nil).Check(context.Background(), env, r.repo); err == nil || !strings.Contains(err.Error(), "no base") {
		t.Errorf("no base: err = %v", err)
	}
}

func TestCheckNotes(t *testing.T) {
	// Fails if Check lets a notes file through that the decision issue could not hold, that is
	// a symlink, or that carries a secret (the secret scan after Finish never sees it: it is not
	// committed).
	for name, tc := range map[string]struct {
		write func(r *rig)
		want  string
	}{
		"too long": {func(r *rig) { put(r.t, r.repo, notesPath, strings.Repeat("x", maxNotes+1)) }, "characters"},
		"symlink": {func(r *rig) {
			if err := os.Symlink("README.md", filepath.Join(r.repo, notesPath)); err != nil {
				r.t.Skip(err)
			}
		}, "symlink"},
		"secret": {func(r *rig) { put(r.t, r.repo, notesPath, "- job:a: key ghp_"+strings.Repeat("a1B2", 9)+"\n") }, "secret scan"},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			r.catalog(item("job:a", "internal/a"))
			tc.write(r)
			if err := check(t, r); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("err = %v, want it to contain %q", err, tc.want)
			}
		})
	}
	r := newRig(t)
	r.catalog(item("job:a", "internal/a"))
	put(t, r.repo, notesPath, "- job:a: the job now does something else entirely\n")
	if err := check(t, r); err != nil {
		t.Errorf("a plain notes file: %v", err)
	}
}

func notesExist(t *testing.T, r *rig) bool {
	t.Helper()
	_, err := os.Lstat(filepath.Join(r.repo, notesPath))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	return err == nil
}

func finish(t *testing.T, r *rig, env scheduled.Env) error {
	t.Helper()
	return bind(t, nil).Finish(context.Background(), env, r.repo, scheduled.Verdict{Mode: modeReview, Args: "job:a", RunID: "review-20261214T0400"})
}

func TestFinishPublishesNotes(t *testing.T) {
	// Fails if Finish does not open a decision issue with the notes, or leaves the notes file to
	// be committed.
	r := newRig(t)
	r.catalog(item("job:a", "internal/a"))
	put(t, r.repo, notesPath, "- job:a: the job now does something else entirely\n")
	if err := finish(t, r, r.env()); err != nil {
		t.Fatal(err)
	}
	if notesExist(t, r) {
		t.Error("the notes file is still there")
	}
	if len(r.srv.Issues) != 1 {
		t.Fatalf("%d issues, want 1", len(r.srv.Issues))
	}
	for _, is := range r.srv.Issues {
		body := fmt.Sprint(is["body"])
		m, ok := scheduled.ParseMarker(body)
		if !ok || m.Kind != Name || m.Run != "review-20261214T0400" || !strings.Contains(body, "something else entirely") {
			t.Errorf("issue body = %q", body)
		}
	}
}

func TestFinishWithoutNotes(t *testing.T) {
	// Fails if Finish opens an issue for a missing or blank notes file, or leaves a blank one.
	for name, write := range map[string]bool{"missing": false, "blank": true} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			r.catalog(item("job:a", "internal/a"))
			if write {
				put(t, r.repo, notesPath, " \n\n")
			}
			if err := finish(t, r, r.env()); err != nil {
				t.Fatal(err)
			}
			if notesExist(t, r) || len(r.srv.Issues) != 0 {
				t.Errorf("notes left %v, %d issues; want none of either", notesExist(t, r), len(r.srv.Issues))
			}
		})
	}
}

func TestFinishRemovesNotesOnError(t *testing.T) {
	// Fails if the notes file survives a Finish that cannot publish (no forge): it must never be
	// committed.
	r := newRig(t)
	r.catalog(item("job:a", "internal/a"))
	put(t, r.repo, notesPath, "- job:a: gone\n")
	env := r.env()
	env.Forge = nil
	if err := finish(t, r, env); err == nil {
		t.Error("want an error without a forge")
	}
	if notesExist(t, r) {
		t.Error("the notes file is still there")
	}
}

func TestCleanupUnlinksNotesSymlink(t *testing.T) {
	// Fails if Cleanup leaves a symlink at the notes path, which Finish would read through.
	r := newRig(t)
	if err := os.Symlink("README.md", filepath.Join(r.repo, notesPath)); err != nil {
		t.Skip(err)
	}
	if err := bind(t, nil).Cleanup(context.Background(), r.env(), r.repo); err != nil {
		t.Fatal(err)
	}
	if notesExist(t, r) {
		t.Error("the symlink is still there")
	}
	if _, err := os.Stat(filepath.Join(r.repo, "README.md")); err != nil {
		t.Errorf("the target is gone: %v", err)
	}
}

func TestLaunch(t *testing.T) {
	// Fails if the launch plan loses the IDs of the verdict, the params, or the rules that keep
	// the run inside what and why of the catalog.
	j := bind(t, map[string]any{"max_runtime": "10m", "tools": "Read Edit"})
	lp, err := j.Launch(scheduled.Verdict{Mode: modeReview, Args: "job:a,job:b", Rest: "job:c"}, scheduled.Env{})
	if err != nil {
		t.Fatal(err)
	}
	if lp.Command != "Review the catalog entries listed in your instructions." || lp.MaxRuntime != 10*time.Minute ||
		strings.Join(lp.Tools, " ") != "Read Edit" {
		t.Errorf("plan = %+v", lp)
	}
	for _, want := range []string{"- job:a\n- job:b\n", catalogPath, "`what`", "`why`", "lighthouse map check", notesPath, "Do NOT create a git commit", "[[map.derive]]"} {
		if !strings.Contains(lp.Instructions, want) {
			t.Errorf("instructions miss %q:\n%s", want, lp.Instructions)
		}
	}
	if strings.Contains(lp.Instructions, "job:c") {
		t.Error("the instructions name an ID of the remainder")
	}
}
