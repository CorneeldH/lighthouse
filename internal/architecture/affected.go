package architecture

import (
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"path"
	"sort"
	"strings"
)

// AreaStatus is one area that the changed files affect.
type AreaStatus struct {
	Area    string
	DocPath string // the area doc, relative to root, slash-separated
	Touched bool   // the area doc or one of its part docs is among the changed files
}

// ErrEmptyDiff is the error of ChangedFiles when there is nothing to compare.
var ErrEmptyDiff = errors.New("empty diff")

// Affected is the areas that changed files fall under, sorted by area. A file belongs to an area
// through packages:, skills: or paths: (prefix); a paths: entry with affects: false and a file
// under no area are skipped. An area in except is left out. The error means COULD NOT CHECK.
func Affected(root string, cfg Config, changed []string, except []string) ([]AreaStatus, error) {
	r, err := Load(root, cfg)
	if err != nil {
		return nil, err
	}
	_, areas, parts, err := ReadDocs(root, cfg)
	if err != nil {
		return nil, err
	}
	skip, err := exceptSet(areas, except)
	if err != nil {
		return nil, err
	}
	set := map[string]bool{}
	for _, f := range changed {
		set[f] = true
	}
	partTouched := touchedByParts(parts, set)
	hit := hitAreas(r, areas, changed)
	var out []AreaStatus
	for _, d := range areas {
		if name := areaName(d); hit[name] && !skip[name] {
			out = append(out, AreaStatus{Area: name, DocPath: d.Path, Touched: set[d.Path] || partTouched[name]})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Area < out[j].Area })
	return out, nil
}

// touchedByParts is the set of areas of which a part doc is among the changed files.
func touchedByParts(parts []*Doc, changed map[string]bool) map[string]bool {
	out := map[string]bool{}
	for _, p := range parts {
		if changed[p.Path] {
			out[p.Front.Area] = true
		}
	}
	return out
}

// exceptSet is the set of except; an area without a doc is an error.
func exceptSet(areas []*Doc, except []string) (map[string]bool, error) {
	skip := map[string]bool{}
	for _, name := range except {
		if !hasArea(areas, name) {
			return nil, fmt.Errorf("--except %s: no such area", name)
		}
		skip[name] = true
	}
	return skip, nil
}

// hitAreas is the set of areas that own at least one changed file.
func hitAreas(r *Repo, areas []*Doc, changed []string) map[string]bool {
	hit := map[string]bool{}
	for _, f := range changed {
		for _, d := range areas {
			if ownsFile(r, d, f) {
				hit[areaName(d)] = true
			}
		}
	}
	return hit
}

func hasArea(areas []*Doc, name string) bool {
	for _, d := range areas {
		if areaName(d) == name {
			return true
		}
	}
	return false
}

// ownsFile is whether file f is a file of a package, skill or affecting path that d claims.
func ownsFile(r *Repo, d *Doc, f string) bool {
	if p, ok := packageOf(r, f); ok && d.claimed(p, d.Front.Packages) {
		return true
	}
	for _, s := range r.Skills {
		if under(f, s.Dir) && d.claimed(s.Dir, d.Front.Skills) {
			return true
		}
	}
	for _, p := range d.Front.Paths {
		if p.Affects && under(f, strings.TrimSuffix(p.Path, "/")) {
			return true
		}
	}
	return false
}

// packageOf is the Dir of the Go package with the longest Dir that f is under.
func packageOf(r *Repo, f string) (string, bool) {
	best := ""
	for _, p := range r.Packages {
		if p.Dir != "." && under(f, p.Dir) && len(p.Dir) > len(best) {
			best = p.Dir
		}
	}
	return best, best != ""
}

// under is whether f is dir itself or a file below it.
func under(f, dir string) bool {
	return f == dir || strings.HasPrefix(f, dir+"/")
}

// ChangedFiles is the files of the commit, or without one the files that HEAD changed against its
// merge-base with origin/<defaultBranch>. A moved file counts on both sides (--no-renames): the
// area it left needs its doc as much as the area it entered. No file at all is ErrEmptyDiff. A
// commit is never read by git as an option: one that starts with '-' is refused, and it follows
// --end-of-options.
func ChangedFiles(root, defaultBranch, commit string) ([]string, error) {
	var args []string
	if commit != "" {
		if strings.HasPrefix(commit, "-") {
			return nil, fmt.Errorf("commit %q starts with '-': not a commit", commit)
		}
		args = []string{"diff-tree", "--root", "--no-commit-id", "--no-renames", "--name-only", "-r", "-z",
			"--end-of-options", commit}
	} else {
		base, err := gitOut(root, "merge-base", "HEAD", "origin/"+defaultBranch)
		if err != nil {
			return nil, err
		}
		args = []string{"diff", "--no-renames", "--name-only", "-z", strings.TrimSpace(string(base)), "HEAD"}
	}
	out, err := gitOut(root, args...)
	if err != nil {
		return nil, err
	}
	var files []string
	for _, f := range strings.Split(string(out), "\x00") {
		if f != "" {
			files = append(files, path.Clean(f))
		}
	}
	if len(files) == 0 {
		return nil, ErrEmptyDiff
	}
	sort.Strings(files)
	return files, nil
}

func gitOut(root string, args ...string) ([]byte, error) {
	cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return stdout.Bytes(), nil
}
