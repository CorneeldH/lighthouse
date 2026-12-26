package initcmd

import (
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/created"
	"github.com/CorneeldH/lighthouse/internal/localinstall"
	"github.com/CorneeldH/lighthouse/internal/manifest"
	"github.com/CorneeldH/lighthouse/internal/packs"
)

// localKey is the config key that marks a local install (#1065).
const localKey = localinstall.Key

// localMode reports whether this run is a local install: the --local flag, or `[init] local =
// true` in lighthouse.toml, so that --upgrade follows the install without the flag.
func localMode(o Options, root string) (bool, error) {
	if o.Local {
		return true, nil
	}
	return localinstall.Enabled(root)
}

// files are the files of one run that a local install moves out of the tracked tree: the
// settings file of the hooks and permissions, and the file of the instruction blocks. The zero
// value is a normal install. Every step that reads or writes them asks this value, so that a
// later --upgrade or uninstall reads where init wrote.
type files struct{ local bool }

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

// localTargets are the paths every local install writes besides the unit files, which
// refuseTrackedUnits checks: together they are every path the plan of a local run can write
// (planProjectFiles writes nothing there), so none of them may be tracked yet.
func localTargets() []string {
	return []string{configPath, localinstall.Instructions, localinstall.Settings, manifest.Path, created.Path}
}

// refuseTrackedUnits refuses a local run when git tracks the file of a desired unit: the install
// would manage, and uninstall delete, a file of the project. It runs before the conflict check,
// so the refusal names the tracked path instead of a local change.
func refuseTrackedUnits(o Options, root string, desired []packs.Unit) error {
	if !o.files.local {
		return nil
	}
	var paths []string
	for _, u := range desired {
		if u.Kind == packs.KindFile {
			paths = append(paths, u.Path)
		}
	}
	if len(paths) == 0 {
		return nil
	}
	return refuseTracked(root, paths)
}

// refuseTracked fails when git tracks any of paths: a local install writes them, and a
// tracked file would show in git status. The error names every tracked path.
func refuseTracked(root string, paths []string) error {
	args := append([]string{"-C", root, "ls-files", "-z", "--"}, paths...)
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

// checkLocal runs the checks of a local run before the plan is built and reports whether the
// run is local. Without --local the config only decides whether this is a local run: an
// unreadable lighthouse.toml is no reason to fail here, later steps report it as before.
func checkLocal(o Options, root string) (bool, error) {
	if !o.Local {
		if on, err := localMode(o, root); err != nil || !on {
			return false, nil
		}
	}
	return true, refuseTracked(root, localTargets())
}

// localOptions binds o to the files of a local run and turns off what a local install never
// writes: the label taxonomy (and the labels on the forge) and the direction documents.
func localOptions(o Options, local bool) Options {
	o.files = files{local: local}
	if local {
		o.Labels, o.CreateLabels, o.Direction = false, false, false
	}
	return o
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

// writeLocalExclude puts the exclude block of a local run into info/exclude of the common git dir.
// WorktreeOnly leaves the shared git dir alone; the main checkout wrote the block.
func writeLocalExclude(o Options, root string, lines []string) error {
	if !o.files.local || o.WorktreeOnly {
		return nil
	}
	if err := reconcileExclude(root, lines); err != nil {
		return fmt.Errorf("info/exclude: %w", err)
	}
	return nil
}
