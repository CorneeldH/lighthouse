package worktreeaudit

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestRepoRootOfPrefersTheGivenRootThenTheMainCheckoutThenTheWorkingDirectory(t *testing.T) {
	wts := []WorktreeInfo{{Path: "/main"}}

	got, err := repoRootOf("/given", wts)
	if err != nil || got != "/given" {
		t.Errorf("given root: %q, %v", got, err)
	}
	got, err = repoRootOf("", wts)
	if err != nil || got != "/main" {
		t.Errorf("first worktree: %q, %v", got, err)
	}
	wd, _ := os.Getwd()
	got, err = repoRootOf("", nil)
	if err != nil || got != wd {
		t.Errorf("working directory: %q, %v; want %q", got, err, wd)
	}
}

func TestBranchesByWorktreeLeavesOutDetachedAndEmptyBranches(t *testing.T) {
	main, empty := "main", ""
	wts := []WorktreeInfo{{Path: "/a", Branch: &main}, {Path: "/b"}, {Path: "/c", Branch: &empty}}

	got := branchesByWorktree(wts)

	if want := map[string]WorktreeInfo{"main": wts[0]}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestPortsOfReadsTheRegistryOfAnOrphanThatListsOne(t *testing.T) {
	withFile, bare := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(withFile, ".port-registry"), []byte("a=1\nb = 2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"a": "1", "b": "2"}

	got := portsOf([]OrphanDir{
		{Path: bare, DirEntries: []string{"x"}},
		{Path: withFile, DirEntries: []string{"x", ".port-registry"}},
	})
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	// What the listing does not name is not read, even where the file exists.
	if got := portsOf([]OrphanDir{{Path: withFile, DirEntries: []string{"x"}}}); got == nil || len(got) != 0 {
		t.Errorf("not listed: got %#v, want an empty map", got)
	}
	// Listed but unreadable: an empty map, which also replaces what an earlier orphan gave.
	got = portsOf([]OrphanDir{
		{Path: withFile, DirEntries: []string{".port-registry"}},
		{Path: bare, DirEntries: []string{".port-registry"}},
	})
	if got == nil || len(got) != 0 {
		t.Errorf("unreadable registry: got %#v, want an empty map", got)
	}
}

func TestAddWorktreeFactsAsksDirtyOnlyOfADetachedWorktree(t *testing.T) {
	main := "main"
	dirty := "M x\n"
	f := &gitFake{answer: func([]string) *string { return &dirty }}
	env, _ := collectEnv(t, f, "")
	c := &collector{ctx: context.Background(), env: env}
	in := &Inputs{
		Worktrees:     []WorktreeInfo{{Path: "/on-branch", Branch: &main}, {Path: "/detached"}},
		Transcripts:   map[string]Transcript{},
		DetachedDirty: map[string]*bool{},
	}

	c.addWorktreeFacts(in)

	if len(in.DetachedDirty) != 1 || in.DetachedDirty["/detached"] == nil || !*in.DetachedDirty["/detached"] {
		t.Errorf("DetachedDirty = %v, want only /detached, dirty", in.DetachedDirty)
	}
	if len(f.calls) != 1 || !f.called("status", "--porcelain") {
		t.Errorf("calls = %v, want one status call", f.calls)
	}
}
