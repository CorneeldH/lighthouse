package backlogjudge

import (
	"context"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

var (
	strategyBullet = regexp.MustCompile(`^- \*\*S(\d+)\*\*`)
	notNowBullet   = regexp.MustCompile(`^- \*\*N(\d+)\*\*`)
	tenetHeading   = regexp.MustCompile(`^## ([A-Z])\. (.+)$`)
)

// BacklogNumbers are the numbers of the open issues that count as backlog: no milestone, or a
// closed one.
func BacklogNumbers(p forge.Planning) map[int]bool {
	out := map[int]bool{}
	for _, is := range p.Issues {
		if isBacklog(is) {
			out[is.Number] = true
		}
	}
	return out
}

func isBacklog(is forge.PlanIssue) bool {
	return is.Milestone == nil || is.Milestone.State == "closed"
}

// Gather reads the backlog and the open milestones through f and the direction documents under
// root. A direction path that is unset is left out; one that is outside root or unreadable is
// skipped with one line in log, never an error.
func Gather(ctx context.Context, f forge.Forge, root string, paths repoconfig.Paths, language string, log io.Writer) (Input, error) {
	p, err := f.Planning(ctx)
	if err != nil {
		return Input{}, fmt.Errorf("backlog judgment: planning: %w", err)
	}
	in := Input{Issues: backlogIssues(p), Milestones: openMilestones(p), IDs: map[string]bool{}, Language: language}
	d := directionReader{root: root, log: log, in: &in}
	d.strategy(paths.Strategy)
	d.tenets(paths.Tenets)
	d.areas(paths.Areas)
	return in, nil
}

func backlogIssues(p forge.Planning) []IssueRef {
	out := []IssueRef{}
	for _, is := range p.Issues {
		if !isBacklog(is) {
			continue
		}
		ref := IssueRef{Number: is.Number, Title: is.Title, Labels: is.Labels}
		if is.Milestone != nil {
			ref.ClosedMilestone = is.Milestone.Title
		}
		out = append(out, ref)
	}
	return out
}

func openMilestones(p forge.Planning) []MilestoneRef {
	out := []MilestoneRef{}
	for _, m := range p.Milestones {
		out = append(out, MilestoneRef{Number: m.Number, Title: m.Title, Pitch: m.Description})
	}
	return out
}

type directionReader struct {
	root string
	log  io.Writer
	in   *Input
}

func (d directionReader) skip(rel, why string) {
	fmt.Fprintf(d.log, "backlog judgment: direction document %s skipped: %s\n", rel, why)
}

// read returns the text of rel when it is inside the repo and readable; otherwise it notes the skip.
func (d directionReader) read(rel string) (string, bool) {
	clean, ok := d.inside(rel)
	if !ok {
		return "", false
	}
	b, err := os.ReadFile(filepath.Join(d.root, filepath.FromSlash(clean)))
	if err != nil {
		d.skip(rel, "unreadable")
		return "", false
	}
	return string(b), true
}

// inside cleans rel and reports whether it stays inside the repo; otherwise it notes the skip.
func (d directionReader) inside(rel string) (string, bool) {
	clean := path.Clean(filepath.ToSlash(rel))
	if filepath.IsAbs(rel) || clean == ".." || strings.HasPrefix(clean, "../") {
		d.skip(rel, "outside the repo")
		return "", false
	}
	return clean, true
}

func (d directionReader) add(kind, rel, text string) {
	d.in.Direction = append(d.in.Direction, Doc{Kind: kind, Path: rel, Text: text})
}

func (d directionReader) strategy(rel string) {
	if rel == "" {
		return
	}
	if text, ok := d.read(rel); ok {
		d.add("strategy", rel, text)
		d.ids(text, strategyBullet, "strategie/S%s")
	}
}

func (d directionReader) tenets(rel string) {
	if rel == "" {
		return
	}
	text, ok := d.read(rel)
	if !ok {
		return
	}
	d.add("tenets", rel, text)
	for _, l := range strings.Split(text, "\n") {
		if m := tenetHeading.FindStringSubmatch(l); m != nil && !strings.Contains(m[2], "(vervallen)") {
			d.in.IDs["uitgangspunt "+m[1]] = true
		}
	}
}

func (d directionReader) areas(dir string) {
	if dir == "" {
		return
	}
	clean, ok := d.inside(dir)
	if !ok {
		return
	}
	entries, err := os.ReadDir(filepath.Join(d.root, filepath.FromSlash(clean)))
	if err != nil {
		d.skip(dir, "unreadable")
		return
	}
	names := []string{}
	for _, e := range entries {
		if n, ok := strings.CutSuffix(e.Name(), ".md"); ok && !e.IsDir() {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	for _, n := range names {
		rel := path.Join(clean, n+".md")
		if text, ok := d.read(rel); ok {
			d.add("area", rel, text)
			d.ids(text, notNowBullet, n+"/N%s")
		}
	}
}

func (d directionReader) ids(text string, re *regexp.Regexp, format string) {
	for _, l := range strings.Split(text, "\n") {
		if m := re.FindStringSubmatch(l); m != nil {
			d.in.IDs[fmt.Sprintf(format, m[1])] = true
		}
	}
}

func sortedIDs(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for id := range m {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}
