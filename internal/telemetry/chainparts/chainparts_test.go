package chainparts

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestForSkill(t *testing.T) {
	tests := []struct {
		skill  string
		want   string
		wantOK bool
	}{
		{"lighthouse-review-spec", "spec_review", true},
		{"lighthouse-review-plan", "plan_review", true},
		{"subagent-driven-development", "lane", true},
		{"executing-plans", "lane", true},
		{"superpowers:subagent-driven-development", "lane", true},
		{"superpowers:executing-plans", "lane", true},
		{"superpowers:lighthouse-review-spec", "spec_review", true},
		{"superpowers:brainstorming", "", false},
		{"", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.skill, func(t *testing.T) {
			got, ok := ForSkill(tt.skill)
			if got != tt.want || ok != tt.wantOK {
				t.Fatalf("ForSkill(%q) = %q, %v; want %q, %v", tt.skill, got, ok, tt.want, tt.wantOK)
			}
		})
	}
}

// TestConstantsMatchExistingLiterals pins the constants to the string
// literals the telemetry code still spells out by hand.
func TestConstantsMatchExistingLiterals(t *testing.T) {
	files := []string{
		"../report/components.go",
		"../report/trajectories.go",
		"../report/coverage.go",
		"../record_review_run.go",
	}
	for _, f := range files {
		b, err := os.ReadFile(filepath.FromSlash(f))
		if err != nil {
			t.Fatal(err)
		}
		src := string(b)
		for _, part := range []string{SpecReview, PlanReview} {
			if !strings.Contains(src, `"`+part+`"`) {
				t.Errorf("%s no longer contains the literal %q", f, part)
			}
		}
	}
	b, err := os.ReadFile("../report/trajectories.go")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"`+Lane+`"`) {
		t.Errorf("report/trajectories.go no longer contains the literal %q", Lane)
	}
}
