package coconut

import (
	"reflect"
	"testing"
)

// Class: pure-logic. At risk: a prefix that sweeps in every repo next to the main checkout or
// under $HOME, or a dropped prefix of this repo's own worktrees.
func TestTranscriptPrefixes(t *testing.T) {
	const main, home = "/home/u/code/repo", "/home/u"
	cases := []struct {
		name   string
		wtRoot string
		linked []string
		want   []string
	}{
		{"default root, no linked worktrees", "/home/u/code/repo/.claude/worktrees", nil,
			[]string{"/home/u/code/repo", "/home/u/code/repo/.claude/worktrees"}},
		{"linked worktrees in a forge dir, deduplicated", "/home/u/code/repo/.claude/worktrees",
			[]string{"/home/u/forge/repo/wt-a", "/home/u/forge/repo/wt-b"},
			[]string{"/home/u/code/repo", "/home/u/code/repo/.claude/worktrees", "/home/u/forge/repo"}},
		{"linked worktree next to the main checkout", "/home/u/code/repo/.claude/worktrees",
			[]string{"/home/u/code/repo-wt"},
			[]string{"/home/u/code/repo", "/home/u/code/repo/.claude/worktrees"}},
		{"linked worktree straight in home", "/home/u/code/repo/.claude/worktrees",
			[]string{"/home/u/wt"},
			[]string{"/home/u/code/repo", "/home/u/code/repo/.claude/worktrees"}},
		{"linked worktree in an ancestor of home", "/home/u/code/repo/.claude/worktrees",
			[]string{"/home/wt", "/wt"},
			[]string{"/home/u/code/repo", "/home/u/code/repo/.claude/worktrees"}},
		{"worktree root is the main checkout parent", "/home/u/code", nil,
			[]string{"/home/u/code/repo"}},
		{"worktree root is home", "/home/u", nil,
			[]string{"/home/u/code/repo"}},
		{"absolute worktree root outside the main checkout", "/home/u/worktrees", nil,
			[]string{"/home/u/code/repo"}},
		{"worktree root is the main checkout", "/home/u/code/repo", nil,
			[]string{"/home/u/code/repo"}},
		{"worktree root inside the main checkout", "/home/u/code/repo/wt", nil,
			[]string{"/home/u/code/repo", "/home/u/code/repo/wt"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := transcriptPrefixes(main, tc.wtRoot, home, tc.linked)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %v\nwant %v", got, tc.want)
			}
		})
	}
}

// Class: pure-logic. At risk: $HOME or one of its ancestors as a prefix when the main checkout
// lies outside $HOME, so the parent rule alone does not catch it.
func TestTranscriptPrefixesMainOutsideHome(t *testing.T) {
	const main, wtRoot, home = "/srv/code/repo", "/srv/code/repo/.claude/worktrees", "/home/u"
	cases := []struct {
		name   string
		linked []string
		want   []string
	}{
		{"linked worktree in home", []string{"/home/u/wt"},
			[]string{"/srv/code/repo", "/srv/code/repo/.claude/worktrees"}},
		{"linked worktree in an ancestor of home", []string{"/home/wt"},
			[]string{"/srv/code/repo", "/srv/code/repo/.claude/worktrees"}},
		{"linked worktree below home", []string{"/home/u/forge/repo/wt"},
			[]string{"/home/u/forge/repo", "/srv/code/repo", "/srv/code/repo/.claude/worktrees"}},
		{"linked worktree in an ancestor of the main checkout parent", []string{"/srv/wt"},
			[]string{"/srv/code/repo", "/srv/code/repo/.claude/worktrees"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := transcriptPrefixes(main, wtRoot, home, tc.linked)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %v\nwant %v", got, tc.want)
			}
		})
	}
}

// Class: pure-logic. At risk: the main checkout counted as a linked worktree, or a linked one lost.
func TestLinkedWorktrees(t *testing.T) {
	porcelain := "worktree /code/repo\nHEAD abc\nbranch refs/heads/main\n\n" +
		"worktree /forge/repo/wt-a\nHEAD def\nbranch refs/heads/a\n\n" +
		"worktree /code/repo/.claude/worktrees/b\nHEAD 123\ndetached\n\n"
	got := linkedWorktrees(porcelain)
	want := []string{"/forge/repo/wt-a", "/code/repo/.claude/worktrees/b"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v want %v", got, want)
	}
	if got := linkedWorktrees(""); len(got) != 0 {
		t.Errorf("empty porcelain: got %v, want none", got)
	}
}
