package backlogjudge

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

type planningForge struct {
	forge.Forge
	p forge.Planning
}

func (f planningForge) Planning(context.Context) (forge.Planning, error) { return f.p, nil }

func testPlanning() forge.Planning {
	return forge.Planning{
		Issues: []forge.PlanIssue{
			{Number: 1, Title: "none", Labels: []string{"a"}},
			{Number: 2, Title: "open ms", Milestone: &forge.Milestone{Number: 5, Title: "M5", State: "open"}},
			{Number: 3, Title: "closed ms", Milestone: &forge.Milestone{Number: 6, Title: "Old one", State: "closed"}},
		},
		Milestones: []forge.MilestoneCount{{Milestone: forge.Milestone{Number: 5, Title: "M5", Description: "pitch"}}},
	}
}

func gather(t *testing.T, root string, paths repoconfig.Paths) (Input, string) {
	t.Helper()
	var log bytes.Buffer
	in, err := Gather(context.Background(), planningForge{p: testPlanning()}, root, paths, "nl", &log)
	if err != nil {
		t.Fatal(err)
	}
	return in, log.String()
}

func write(t *testing.T, root, rel, text string) {
	t.Helper()
	p := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Only issues without a milestone or in a closed one are backlog. Red when an issue in an open milestone is included.
func TestGatherBacklog(t *testing.T) {
	in, _ := gather(t, t.TempDir(), repoconfig.Paths{})
	if len(in.Issues) != 2 || in.Issues[0].Number != 1 || in.Issues[1].Number != 3 {
		t.Fatalf("issues = %+v", in.Issues)
	}
	if len(in.Milestones) != 1 || in.Milestones[0].Pitch != "pitch" {
		t.Errorf("milestones = %+v", in.Milestones)
	}
	if got := BacklogNumbers(testPlanning()); len(got) != 2 || !got[1] || !got[3] {
		t.Errorf("BacklogNumbers = %v", got)
	}
}

// Red when the title of the closed milestone is not kept on the issue.
func TestGatherClosedMilestoneTitle(t *testing.T) {
	in, _ := gather(t, t.TempDir(), repoconfig.Paths{})
	if in.Issues[1].ClosedMilestone != "Old one" || in.Issues[0].ClosedMilestone != "" {
		t.Errorf("issues = %+v", in.Issues)
	}
}

func writeHeadings(t *testing.T, root string) {
	t.Helper()
	b, err := os.ReadFile("../../pack/core/headings.toml")
	if err != nil {
		t.Fatal(err)
	}
	write(t, root, ".lighthouse/headings.toml", string(b))
}

// Red when an ID of the strategy, the tenets or an area file is not derived.
func TestGatherDirection(t *testing.T) {
	root := t.TempDir()
	writeHeadings(t, root)
	write(t, root, "docs/strategie.md", "# S\n\n## Bewust niet\n\n- **S1** iets\n")
	write(t, root, "docs/tenets.md", "# T\n\n## A. Titel\n\ntekst\n\n## B. Weg (vervallen)\n")
	write(t, root, "docs/areas/web.md", "# W\n\n## Bewust niet\n\n- **N1** later\n")
	in, log := gather(t, root, repoconfig.Paths{Strategy: "docs/strategie.md", Tenets: "docs/tenets.md", Areas: "docs/areas"})
	for _, id := range []string{"strategie/S1", "uitgangspunt A", "web/N1"} {
		if !in.IDs[id] {
			t.Errorf("IDs lacks %q: %v", id, in.IDs)
		}
	}
	if in.IDs["uitgangspunt B"] || len(in.Direction) != 3 || log != "" {
		t.Errorf("IDs = %v, docs = %d, log = %q", in.IDs, len(in.Direction), log)
	}
}

// Red when empty paths give an error or a document.
func TestGatherNoDirection(t *testing.T) {
	in, log := gather(t, t.TempDir(), repoconfig.Paths{})
	if len(in.Direction) != 0 || len(in.IDs) != 0 || log != "" {
		t.Errorf("in = %+v, log = %q", in, log)
	}
}

// Red when a path outside the repo is read or skipped without a line in the log.
func TestGatherPathOutsideRepo(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Dir(root), "x-outside.md", "- **S1** x\n")
	in, log := gather(t, root, repoconfig.Paths{Strategy: "../x-outside.md"})
	if len(in.Direction) != 0 || len(in.IDs) != 0 {
		t.Errorf("in = %+v", in)
	}
	if strings.Count(log, "\n") != 1 || !strings.Contains(log, "../x-outside.md") {
		t.Errorf("log = %q", log)
	}
}

// Red when an ID-shaped bullet outside the not-now section counts as an ID, or a lapsed tenet does.
func TestGatherIDsFollowTheParser(t *testing.T) {
	root := t.TempDir()
	writeHeadings(t, root)
	write(t, root, "docs/strategie.md", "# S\n\n## Beleid\n\n- **S7** geen ID\n\n## Bewust niet\n\n- **S1** wel\n")
	write(t, root, "docs/tenets.md", "## A. Eén\n\n## B. Twee (vervallen)\n")
	in, _ := gather(t, root, repoconfig.Paths{Strategy: "docs/strategie.md", Tenets: "docs/tenets.md"})
	if !in.IDs["strategie/S1"] || in.IDs["strategie/S7"] || !in.IDs["uitgangspunt A"] || in.IDs["uitgangspunt B"] {
		t.Errorf("IDs = %v", in.IDs)
	}
}

// Red when a nil log panics or an unreadable area directory is called a document.
func TestGatherNilLogAndMissingAreas(t *testing.T) {
	in, err := Gather(context.Background(), planningForge{p: testPlanning()}, t.TempDir(), repoconfig.Paths{Areas: "docs/nope"}, "nl", nil)
	if err != nil || len(in.Direction) != 0 {
		t.Fatalf("in = %+v, err = %v", in, err)
	}
	_, log := gather(t, t.TempDir(), repoconfig.Paths{Areas: "docs/nope"})
	if strings.Contains(log, "direction document") || !strings.Contains(log, "docs/nope") {
		t.Errorf("log = %q", log)
	}
}
