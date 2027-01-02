package dispatch

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/forge/forgetest"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/testpath"
	"github.com/CorneeldH/lighthouse/internal/workplace"
)

// planContent is the content of the posted plan file.
const planContent = "the plan\n"

func writeEmpty(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestRelocate(t *testing.T) {
	t.Parallel()
	wt := t.TempDir()
	writeEmpty(t, filepath.Join(wt, "design", "plans", "p.md"))
	writeEmpty(t, filepath.Join(wt, "root.md"))
	cases := []struct {
		name, command, want string
		posixAbs            bool // Relocate parses POSIX paths only
	}{
		{
			// Run 19 of #237: the handoff was written in a worktree of the main checkout.
			name:     "a plan in another checkout",
			command:  "/superpowers:subagent-driven-development /home/u/repo/.claude/worktrees/issue-147-x/design/plans/p.md",
			want:     "/superpowers:subagent-driven-development " + filepath.Join(wt, "design", "plans", "p.md"),
			posixAbs: true,
		},
		{
			name:     "a plan in the run's worktree stays",
			command:  "/lighthouse-review-plan " + wt + "/design/plans/p.md",
			want:     "/lighthouse-review-plan " + wt + "/design/plans/p.md",
			posixAbs: true,
		},
		{
			name:    "no path argument",
			command: "/lighthouse-start-issue 7",
			want:    "/lighthouse-start-issue 7",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if c.posixAbs {
				testpath.SkipOnWindowsPOSIXAbs(t)
			}
			got, err := Relocate(c.command, wt)
			if err != nil || got != c.want {
				t.Errorf("Relocate = %q, %v; want %q", got, err, c.want)
			}
		})
	}
}

func TestRelocateNoTailInTheWorktreeIsAnError(t *testing.T) {
	t.Parallel()
	testpath.SkipOnWindowsPOSIXAbs(t)
	wt := t.TempDir()
	writeEmpty(t, filepath.Join(wt, "p.md"))
	for _, command := range []string{
		"/lighthouse-review-spec /elsewhere/design/specs/s.md", // nothing of it in the worktree
		"/lighthouse-review-spec /elsewhere/design/p.md",       // only the bare file name matches
	} {
		if got, err := Relocate(command, wt); err == nil {
			t.Errorf("Relocate(%q) = %q, nil; want an error", command, got)
		}
	}
}

// workPaths are the paths.specs and paths.plans of the work file tests.
var workPaths = WorkPaths{Specs: ".lighthouse/work/specs", Plans: ".lighthouse/work/plans"}

const (
	workPlan    = "2026-12-10-issue-7-x.md"
	workHandoff = "/home/u/repo/.lighthouse/work/plans/" + workPlan
)

// chainBody is one comment of version v of a chain of kind and file with content, in one part,
// by author.
func chainBody(t *testing.T, author, kind, file string, v int, content string) map[string]any {
	t.Helper()
	m := protocol.ArtefactMeta{Kind: kind, Version: v, Part: 1, Parts: 1, File: file,
		Hash: protocol.ArtefactHash([]byte(content))}
	body, err := protocol.RenderArtefactAt(m, content, "en", protocol.Source{Repo: "o/r"})
	if err != nil {
		t.Fatal(err)
	}
	return map[string]any{"body": body, "user": map[string]any{"login": author}}
}

// chainForge is a forge whose issue 7 has the comments, where ann is admin and mallory reads.
func chainForge(t *testing.T, comments ...map[string]any) (*forgetest.Server, forge.Forge) {
	t.Helper()
	srv := forgetest.New(t)
	for i := range comments {
		comments[i]["id"] = i + 1
	}
	srv.Comments = map[int][]map[string]any{7: comments}
	srv.Roles = map[string]string{"ann": "admin", "mallory": "read"}
	f, err := forge.Open(forge.Config{Kind: "github", Repo: "o/r", Token: "t", BaseURL: srv.URL()})
	if err != nil {
		t.Fatal(err)
	}
	return srv, f
}

func TestEnsureWorkFileWritesMissingFileLocally(t *testing.T) {
	t.Parallel()
	_, f := chainForge(t, chainBody(t, "ann", "plan", workPlan, 1, planContent))
	wt := t.TempDir()
	got, err := EnsureWorkFile(context.Background(), f, NewTrust(f, defaultAllowed), 7, workHandoff, wt, workPaths)
	if err != nil {
		t.Fatalf("EnsureWorkFile: %v", err)
	}
	want := &workplace.File{Name: ".lighthouse/work/plans/" + workPlan, Content: []byte(planContent)}
	if got == nil || got.Name != want.Name || string(got.Content) != string(want.Content) {
		t.Errorf("EnsureWorkFile = %+v, want %+v", got, want)
	}
	data, err := os.ReadFile(filepath.Join(wt, ".lighthouse", "work", "plans", workPlan))
	if err != nil || string(data) != planContent {
		t.Errorf("work file = %q, %v; want the chain's content", data, err)
	}
}

// On a node (no local worktree) nothing is written here: the file goes with the request.
func TestEnsureWorkFileOnANodeOnlyReturnsTheFile(t *testing.T) {
	t.Parallel()
	_, f := chainForge(t, chainBody(t, "ann", "plan", workPlan, 1, planContent))
	got, err := EnsureWorkFile(context.Background(), f, NewTrust(f, defaultAllowed), 7, workHandoff, "", workPaths)
	if err != nil || got == nil || string(got.Content) != planContent {
		t.Fatalf("EnsureWorkFile = %+v, %v; want the file with the chain's content", got, err)
	}
}

func TestEnsureWorkFileKeepsExisting(t *testing.T) {
	t.Parallel()
	srv, f := chainForge(t, chainBody(t, "ann", "plan", workPlan, 1, planContent))
	wt := t.TempDir()
	target := filepath.Join(wt, ".lighthouse", "work", "plans", workPlan)
	writeEmpty(t, target)
	if err := os.WriteFile(target, []byte("mine\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := EnsureWorkFile(context.Background(), f, NewTrust(f, defaultAllowed), 7, workHandoff, wt, workPaths)
	if err != nil || got != nil {
		t.Fatalf("EnsureWorkFile = %+v, %v; want nil, nil", got, err)
	}
	if data, _ := os.ReadFile(target); string(data) != "mine\n" {
		t.Errorf("work file = %q, want it untouched", data)
	}
	if n := srv.Count("/repos/o/r/issues/7/comments"); n != 0 {
		t.Errorf("comment requests = %d, want 0", n)
	}
}

func TestEnsureWorkFilePicksChainByFileName(t *testing.T) {
	t.Parallel()
	_, f := chainForge(t,
		chainBody(t, "ann", "plan", workPlan, 1, planContent),
		chainBody(t, "ann", "plan", "2026-12-09-issue-7-y.md", 3, "a newer plan\n"))
	got, err := EnsureWorkFile(context.Background(), f, NewTrust(f, defaultAllowed), 7, workHandoff, "", workPaths)
	if err != nil || got == nil || string(got.Content) != planContent {
		t.Fatalf("EnsureWorkFile = %+v, %v; want the chain of %s", got, err, workPlan)
	}
}

func TestEnsureWorkFileUntrustedOnlyFails(t *testing.T) {
	t.Parallel()
	_, f := chainForge(t, chainBody(t, "mallory", "plan", workPlan, 99, "evil\n"))
	wt := t.TempDir()
	got, err := EnsureWorkFile(context.Background(), f, NewTrust(f, defaultAllowed), 7, workHandoff, wt, workPaths)
	if err == nil || !strings.Contains(err.Error(), workPlan) {
		t.Fatalf("EnsureWorkFile = %+v, %v; want an error naming %s", got, err, workPlan)
	}
	if _, err := os.Stat(filepath.Join(wt, ".lighthouse", "work", "plans", workPlan)); err == nil {
		t.Error("work file written from an untrusted chain")
	}
}

func TestEnsureWorkFileIgnoresNonPlanningPath(t *testing.T) {
	t.Parallel()
	srv, f := chainForge(t)
	for _, p := range []string{"/home/u/repo/design/plans/" + workPlan, "/home/u/repo/" + workPlan} {
		got, err := EnsureWorkFile(context.Background(), f, nil, 7, p, t.TempDir(), workPaths)
		if err != nil || got != nil {
			t.Errorf("EnsureWorkFile(%s) = %+v, %v; want nil, nil", p, got, err)
		}
	}
	if n := srv.Count("/repos/o/r/issues/7/comments"); n != 0 {
		t.Errorf("comment requests = %d, want 0", n)
	}
}

func TestFindInWorktreeOneHit(t *testing.T) {
	t.Parallel()
	wt := t.TempDir()
	hit := filepath.Join(wt, ".claude/skills/lighthouse-review-plan/reviewer-prompt.md")
	writeEmpty(t, hit)
	writeEmpty(t, filepath.Join(wt, "node_modules/x/.claude/skills/lighthouse-review-plan/reviewer-prompt.md"))
	got := FindInWorktree("/home/u/.claude/skills/lighthouse-review-plan/reviewer-prompt.md", wt)
	if len(got) != 1 || got[0] != hit {
		t.Errorf("FindInWorktree = %v, want [%s]", got, hit)
	}
}

func TestFindInWorktreeSeveralHits(t *testing.T) {
	t.Parallel()
	wt := t.TempDir()
	a := filepath.Join(wt, ".agents/skills/lighthouse-review-plan/reviewer-prompt.md")
	b := filepath.Join(wt, ".claude/skills/lighthouse-review-plan/reviewer-prompt.md")
	writeEmpty(t, b)
	writeEmpty(t, a)
	got := FindInWorktree("/x/lighthouse-review-plan/reviewer-prompt.md", wt)
	if len(got) != 2 || got[0] != a || got[1] != b {
		t.Errorf("FindInWorktree = %v, want [%s %s]", got, a, b)
	}
}

func TestFindInWorktreeLongestTailWins(t *testing.T) {
	t.Parallel()
	wt := t.TempDir()
	long := filepath.Join(wt, "a/skills/p/r.md")
	writeEmpty(t, long)
	writeEmpty(t, filepath.Join(wt, "other/p/r.md"))
	got := FindInWorktree("/h/skills/p/r.md", wt)
	if len(got) != 1 || got[0] != long {
		t.Errorf("FindInWorktree = %v, want only the longer tail [%s]", got, long)
	}
}

func TestFindInWorktreeNoHit(t *testing.T) {
	t.Parallel()
	wt := t.TempDir()
	writeEmpty(t, filepath.Join(wt, "other/other.md"))
	// a single-component tail is no hit, and a directory is no file
	writeEmpty(t, filepath.Join(wt, "reviewer-prompt.md"))
	if err := os.MkdirAll(filepath.Join(wt, "x/lighthouse-review-plan/reviewer-prompt.md"), 0o700); err != nil {
		t.Fatal(err)
	}
	if got := FindInWorktree("/h/lighthouse-review-plan/reviewer-prompt.md", wt); got != nil {
		t.Errorf("FindInWorktree = %v, want nil", got)
	}
	if got := FindInWorktree("/h/a/b.md", ""); got != nil {
		t.Errorf("no worktree: %v, want nil", got)
	}
}

func TestFindInWorktreeInsideWorktree(t *testing.T) {
	t.Parallel()
	wt := t.TempDir()
	p := filepath.Join(wt, "a/b.md")
	writeEmpty(t, p)
	writeEmpty(t, filepath.Join(wt, "z/a/b.md"))
	if got := FindInWorktree(p, wt); got != nil {
		t.Errorf("FindInWorktree = %v, want nil for a path already in the worktree", got)
	}
}
