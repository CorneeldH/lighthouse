package initcmd

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/created"
	"github.com/CorneeldH/lighthouse/internal/gitpath"
	"github.com/CorneeldH/lighthouse/internal/localinstall"
	"github.com/CorneeldH/lighthouse/internal/manifest"
	"github.com/CorneeldH/lighthouse/internal/packs"
	"github.com/CorneeldH/lighthouse/internal/reconcile"
)

// localKey is the config key that marks a local install (#1065).
const localKey = localinstall.Key

// localMode reports whether this run is a local install: the --local flag, or `[init] local =
// true` in lighthouse.toml, so that --upgrade follows the install without the flag.
func localMode(o Options, root string) (bool, error) {
	if o.Local {
		return true, nil
	}
	on, err := localinstall.Enabled(root)
	if err != nil || on {
		return on, err
	}
	return recordedLocal(root)
}

// recordedLocal reports whether created.toml records the exclude block that every local run
// writes: a local install stays local when its lighthouse.toml, with the key, is gone.
func recordedLocal(root string) (bool, error) {
	c, found, err := created.Read(root)
	return found && len(c.ExcludeLines) > 0, err
}

// files are the files of one run that a local install moves out of the tracked tree: the
// settings file of the hooks and permissions, and the file of the instruction blocks. The zero
// value is a normal install. Every step that reads or writes them asks this value, so that a
// later --upgrade or uninstall reads where init wrote.
type files struct {
	local bool
	// exclude are the lines of the exclude block of a local run, set once the units are known;
	// nil for a normal run.
	exclude []string
}

// settings is the settings file of the run.
func (f files) settings() string {
	if f.local {
		return localinstall.Settings
	}
	return settingsPath
}

// instructions is the file of the instruction blocks of the run.
func (f files) instructions() string {
	if f.local {
		return localinstall.Instructions
	}
	return agentsMDPath
}

// localTargets are the paths every local install writes besides the unit files: together with
// those they are every path the plan of a local run can write (planProjectFiles writes nothing
// there), so refuseTrackedUnits checks them all.
func localTargets() []string {
	return []string{configPath, localinstall.Instructions, localinstall.Settings, manifest.Path, created.Path}
}

// refuseTrackedUnits refuses a local run when git tracks a path it would write: one of
// localTargets or the file of a desired unit (the install would manage, and uninstall delete, a
// file of the project). One refusal names them all. It runs before the conflict check, so the
// refusal names the tracked path instead of a local change, and before anything is written.
func refuseTrackedUnits(o Options, root string, desired []packs.Unit) error {
	if !o.files.local {
		return nil
	}
	paths := localTargets()
	for _, u := range desired {
		if u.Kind == packs.KindFile {
			paths = append(paths, u.Path)
		}
	}
	return refuseTracked(root, paths)
}

// refuseTracked fails when git tracks any of paths: a local install writes them, and a
// tracked file would show in git status. The error names every tracked path.
func refuseTracked(root string, paths []string) error {
	args := append([]string{"--literal-pathspecs", "-C", root, "ls-files", "-z", "--"}, paths...)
	var stderr bytes.Buffer
	cmd := exec.Command("git", args...)
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("git ls-files: %v: %s", err, strings.TrimSpace(stderr.String()))
	}
	var tracked []string
	for _, f := range strings.Split(string(out), "\x00") {
		if f != "" {
			tracked = append(tracked, f)
		}
	}
	if len(tracked) == 0 {
		return nil
	}
	return fmt.Errorf("--local would write paths git already tracks: %s; remove them from git first (git rm --cached), or install without --local", strings.Join(tracked, ", "))
}

// refuseConversion refuses --local on an initialized repository whose install is not local: it
// does not convert a normal install. It runs inside openRepo, before the "already initialized"
// check, so that this refusal is the one the user sees.
func refuseConversion(o Options, root string, initialized bool) error {
	if !o.Local || !initialized {
		return nil
	}
	was, err := localMode(Options{}, root)
	if err != nil {
		return err
	}
	if !was {
		return errors.New("this repository has a normal install; --local does not convert it: run `lighthouse uninstall` first, then `lighthouse init --local`")
	}
	return nil
}

// localRun binds o to the files of the run: local with --local or `[init] local = true`.
// Without --local an unreadable lighthouse.toml counts as a normal run; later steps report it
// as before. A local run refuses the flags of what a local install never writes: the label
// taxonomy (and the labels on the forge) and the direction documents. A level that turns the
// labels on stays silent: levelSetsLabels is off in a local run.
func localRun(o Options, root string) (Options, error) {
	local, err := localMode(o, root) // with --local it is true without reading anything
	o.files = files{local: local && err == nil}
	if !o.files.local {
		return o, nil
	}
	switch {
	case o.Labels || o.CreateLabels:
		return o, errors.New("--labels is not available with --local: a local install writes no label taxonomy and creates no labels on the forge")
	case o.Direction:
		return o, errors.New("--direction is not available with --local: a local install seeds no direction documents")
	}
	return o, nil
}

// localSkipLine says on a first local init what a local install leaves out.
const localSkipLine = "local: skipped workflows, seeds (labels, direction documents, glossary, dependabot, .gitleaks.toml), .gitignore, .gitattributes, AGENTS.md, CLAUDE.md and the forge security settings"

// reportLocalSkips prints localSkipLine on the first init of a local install; an --upgrade
// without changes still prints only `No changes.`.
func reportLocalSkips(o Options, initialized bool) {
	if o.files.local && !initialized {
		_, _ = fmt.Fprintln(o.Out, localSkipLine)
	}
}

// forgePrefixes are the directories of the forge files: workflows and the PR or MR template.
var forgePrefixes = []string{".github/", ".gitlab/"}

// dropForgeFiles leaves out every file unit under a forge directory: a local install runs no
// workflow on the forge of someone else and adds no template to it.
func dropForgeFiles(desired []packs.Unit) []packs.Unit {
	out := desired[:0:0]
	for _, u := range desired {
		if u.Kind == packs.KindFile && slices.ContainsFunc(forgePrefixes, func(p string) bool { return strings.HasPrefix(u.Path, p) }) {
			continue
		}
		out = append(out, u)
	}
	return out
}

// localExclude is the exclude block of a local run: the paths of the units and of the local
// files, the worktree root and the work directory that a normal install puts in .gitignore. A
// normal run has none.
func localExclude(o Options, desired []packs.Unit, worktreeValue string) []string {
	if !o.files.local {
		return nil
	}
	return excludePaths(desired, []string{worktreeIgnoreRule(worktreeValue), workIgnoreRule})
}

// writeLocalExclude puts the exclude block of a local run into info/exclude of the common git
// dir. It runs right before the files are written (and on a run without changes), so a write
// that fails halfway leaves nothing visible in git status. WorktreeOnly leaves the shared git
// dir alone; the main checkout wrote the block.
func writeLocalExclude(o Options, root string) error {
	if !o.files.local || o.WorktreeOnly {
		return nil
	}
	if err := reconcileExclude(root, o.files.exclude); err != nil {
		return fmt.Errorf("info/exclude: %w", err)
	}
	return nil
}

// agentsImport is the line that makes Claude Code read AGENTS.md through CLAUDE.local.md.
const agentsImport = "@AGENTS.md"

// importsAgentsMD reports whether the instruction block of a local run must import AGENTS.md:
// Claude Code reads AGENTS.md only when no CLAUDE.md, .claude/CLAUDE.md or CLAUDE.local.md is
// found, so CLAUDE.local.md would hide the AGENTS.md of the project. With a CLAUDE.md the project
// decides what is read. It only checks which files exist.
func importsAgentsMD(root string) bool {
	has := func(rel string) bool {
		_, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel)))
		return err == nil
	}
	return has(agentsMDPath) && !has(claudeMDPath) && !has(".claude/CLAUDE.md")
}

// localUnits gives the units of a local run: the core block starts with agentsImport when
// importsAgentsMD says so. The line is part of the block unit, so the manifest records it,
// --upgrade sees no change and uninstall removes it with the block. A normal run keeps desired.
func localUnits(o Options, root string, desired []packs.Unit) []packs.Unit {
	if !o.files.local || !importsAgentsMD(root) {
		return desired
	}
	out := slices.Clone(desired)
	for i, u := range out {
		if u.Kind == packs.KindBlock && u.ID == "core" {
			out[i].Content = append([]byte(agentsImport+"\n\n"), u.Content...)
		}
	}
	return out
}

// worktreeSource finds the checkout whose local install a fresh linked worktree at root takes
// its files from: the first worktree of the repository (the main checkout leads the list) other
// than root that holds a manifest and runs in local mode. "" when there is none: root is no
// linked worktree of a local install.
func worktreeSource(root string) (string, error) {
	out, err := exec.Command("git", "-C", root, "worktree", "list", "--porcelain").Output()
	if err != nil {
		return "", fmt.Errorf("git worktree list: %w", err)
	}
	for _, block := range strings.Split(string(out), "\n\n") {
		dir := worktreeDir(block)
		if dir != "" && !sameDir(dir, root) && hasLocalInstall(dir) {
			return dir, nil
		}
	}
	return "", nil
}

// worktreeDir is the directory of one block of `git worktree list --porcelain`; "" for a bare
// repository, which has no checkout.
func worktreeDir(block string) string {
	dir := ""
	for _, line := range strings.Split(block, "\n") {
		if line == "bare" {
			return ""
		}
		if v, ok := strings.CutPrefix(line, "worktree "); ok {
			dir = gitpath.Native(v)
		}
	}
	return dir
}

// hasLocalInstall reports whether dir holds a manifest and runs in local mode.
func hasLocalInstall(dir string) bool {
	if _, err := manifest.Read(dir); err != nil {
		return false
	}
	on, err := localMode(Options{}, dir)
	return err == nil && on
}

// sameDir reports whether a and b are one directory, symlinks resolved.
func sameDir(a, b string) bool {
	ra, errA := filepath.EvalSymlinks(a)
	rb, errB := filepath.EvalSymlinks(b)
	return errA == nil && errB == nil && ra == rb
}

// seedWorktree makes a fresh linked worktree of a local install ready for init: ignored files
// never reach a worktree, so it has no lighthouse.toml, manifest or created.toml. It copies
// those byte for byte from the checkout that has them (the hooks and `lighthouse config` read
// lighthouse.toml from the worktree root, and a default would set other stands). The run then
// is an --upgrade: the units the manifest lists and the worktree lacks are laid down again.
// A repository without a local install elsewhere, or a worktree that has a manifest already, is
// left alone. WorktreeOnly stays out: it writes nothing outside the worktree root, and this
// reads another checkout.
func seedWorktree(o Options) (Options, error) {
	root, err := repoRoot(o.Dir)
	if err != nil {
		return o, nil // openRepo reports it
	}
	if !isLinkedWorktree(root) {
		return o, nil // the main checkout takes nothing from a worktree
	}
	if _, err := manifest.Read(root); err == nil || !errors.Is(err, fs.ErrNotExist) {
		return o, nil
	}
	src, err := worktreeSource(root)
	if err != nil || src == "" {
		return o, err
	}
	for _, rel := range []string{configPath, manifest.Path, created.Path} {
		if err := copyMissing(src, root, rel); err != nil {
			return o, err
		}
	}
	o.Upgrade = true
	_, _ = fmt.Fprintf(o.Out, "local: new worktree of a local install; took lighthouse.toml and the manifest from %s\n", src)
	return o, nil
}

// copyMissing copies rel from src to dst unless dst has it or src lacks it.
func copyMissing(src, dst, rel string) error {
	to := filepath.Join(dst, filepath.FromSlash(rel))
	if _, err := os.Stat(to); err == nil {
		return nil
	}
	b, err := os.ReadFile(filepath.Join(src, filepath.FromSlash(rel)))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	return os.WriteFile(to, b, 0o644)
}

// forgiveLocalWorktree turns the conflict of a unit that the manifest lists and a linked
// worktree of a local install lacks into a replace: every file of a local install is ignored,
// so a fresh worktree has none of them, and that is no local change. It covers the blocks, hooks
// and permissions that live in the local files too. A unit that is present but edited stays a
// conflict. The main checkout keeps its conflicts: there a missing file is a deletion.
func forgiveLocalWorktree(o Options, root string, changes []reconcile.Change) []reconcile.Change {
	if !o.files.local || !isLinkedWorktree(root) {
		return changes
	}
	for i, c := range changes {
		if c.Action == reconcile.Conflict && c.Desired != nil && !c.Current.Present && c.Entry != nil {
			changes[i].Action = reconcile.Replace
		}
	}
	return changes
}

// isLinkedWorktree reports whether root is a linked worktree: its .git is a file, not a directory.
func isLinkedWorktree(root string) bool {
	fi, err := os.Stat(filepath.Join(root, ".git"))
	return err == nil && !fi.IsDir()
}
