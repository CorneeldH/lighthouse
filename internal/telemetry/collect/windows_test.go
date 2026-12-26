package collect

import (
	"testing"

	"github.com/CorneeldH/lighthouse/internal/telemetry/chainparts"
)

const (
	windowSkill = "skill"
	windowStart = "session_start"
)

func TestChainPartAt(t *testing.T) {
	ws := []Window{
		{At: at(0), Event: windowStart, Branch: "issue-9-x"},
		{At: at(10), Event: windowSkill, Skill: "lighthouse-review-spec"},
		{At: at(20), Event: windowSkill, Skill: "superpowers:brainstorming"},
		{At: at(30), Event: windowSkill, Skill: "superpowers:executing-plans"},
	}
	tests := []struct {
		name string
		min  int
		want string
	}{
		{"before the first skill window", 5, ""},
		{"at the start of a window", 10, chainparts.SpecReview},
		{"between two skill windows", 15, chainparts.SpecReview},
		{"a non-chain skill changes nothing", 25, chainparts.SpecReview},
		{"after the last window", 90, chainparts.Lane},
	}
	for _, tc := range tests {
		if got := ChainPartAt(ws, at(tc.min)); got != tc.want {
			t.Errorf("%s: ChainPartAt(+%dm) = %q, want %q", tc.name, tc.min, got, tc.want)
		}
	}
	if got := ChainPartAt(nil, at(5)); got != "" {
		t.Errorf("without windows: %q, want empty", got)
	}
	if got := ChainPartAt(ws, at(-1)); got != "" {
		t.Errorf("before every window: %q, want empty", got)
	}
}

func TestIssueFromWindows(t *testing.T) {
	tests := []struct {
		name string
		ws   []Window
		want int
	}{
		{"no windows", nil, 0},
		{"issue branch", []Window{{At: at(0), Event: windowStart, Branch: "issue-9-x"}}, 9},
		{"default branch", []Window{{At: at(0), Event: windowStart, Branch: "main"}}, 0},
		{"only the first window counts", []Window{{At: at(0), Event: windowStart, Branch: "main"},
			{At: at(1), Event: windowSkill, Skill: "executing-plans", Branch: "issue-9-x"}}, 0},
	}
	for _, tc := range tests {
		if got := issueFromWindows("main", tc.ws); got != tc.want {
			t.Errorf("%s: issueFromWindows = %d, want %d", tc.name, got, tc.want)
		}
	}
}
