package dispatch

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/postartefact"
	"github.com/CorneeldH/lighthouse/internal/workplace"
)

// HandoffPath is the path argument of a start command: the spec or plan its handoff names, ""
// when the command has none.
func HandoffPath(command string) string {
	fields := strings.Fields(command)
	if len(fields) != 2 || !pathArg.MatchString(fields[1]) {
		return ""
	}
	return fields[1]
}

// Relocate moves the path argument of command into worktree, the run's own. A handoff written
// in another checkout of the repo names its spec or plan there (#237): a path the run cannot
// read, because its devcontainer mounts only the forge worktrees. The longest tail of at least
// two components that names a file in worktree replaces the path. A command without a path
// argument, or with one already in worktree, stays as it is; a path of which no such tail is a
// file in worktree is an error.
func Relocate(command, worktree string) (string, error) {
	arg := HandoffPath(command)
	if arg == "" {
		return command, nil
	}
	p, root := filepath.Clean(arg), filepath.Clean(worktree)
	if strings.HasPrefix(p, root+string(filepath.Separator)) {
		return command, nil
	}
	verb := strings.Fields(command)[0]
	parts := strings.Split(strings.TrimPrefix(p, "/"), "/")
	for i := 0; i <= len(parts)-2; i++ {
		candidate := filepath.Join(append([]string{root}, parts[i:]...)...)
		if st, err := os.Stat(candidate); err == nil && st.Mode().IsRegular() {
			return verb + " " + candidate, nil
		}
	}
	return "", &OutsideWorktreeError{Path: arg, Worktree: worktree}
}

// FindInWorktree lists the files in worktree whose path ends in a tail of missingPath: the
// candidates for a path a session asked for and did not find. It walks worktree (never .git or
// node_modules, only regular files) and keeps the files that share the longest tail of at least
// two components, sorted. Relocate cannot give this: it joins every tail to the root and so finds
// one file per length. nil is no hit, no worktree, or a missingPath already inside worktree.
func FindInWorktree(missingPath, worktree string) []string {
	if worktree == "" {
		return nil
	}
	p, root := filepath.Clean(missingPath), filepath.Clean(worktree)
	if strings.HasPrefix(p, root+string(filepath.Separator)) {
		return nil
	}
	w := tailWalk{root: root, want: strings.Split(strings.TrimPrefix(p, "/"), "/"), best: 1} // a tail of one component is no hit
	_ = filepath.WalkDir(root, w.visit)
	sort.Strings(w.hits)
	return w.hits
}

// tailWalk collects, during a walk of root, the files sharing the longest tail with want.
type tailWalk struct {
	root string
	want []string
	best int
	hits []string
}

func (w *tailWalk) visit(path string, d fs.DirEntry, err error) error {
	if err != nil {
		return nil // an unreadable entry is skipped, the rest still counts
	}
	if d.IsDir() {
		if d.Name() == ".git" || d.Name() == "node_modules" {
			return filepath.SkipDir
		}
		return nil
	}
	if d.Type().IsRegular() {
		w.add(path)
	}
	return nil
}

func (w *tailWalk) add(path string) {
	rel := strings.Split(strings.TrimPrefix(path, w.root+string(filepath.Separator)), string(filepath.Separator))
	n := commonTail(rel, w.want)
	switch {
	case n <= w.best && w.best == 1: // a tail of one component is no hit
	case n < w.best:
	case n > w.best:
		w.best, w.hits = n, []string{path}
	default:
		w.hits = append(w.hits, path)
	}
}

// commonTail is the number of trailing components a and b share.
func commonTail(a, b []string) int {
	n := 0
	for n < len(a) && n < len(b) && a[len(a)-1-n] == b[len(b)-1-n] {
		n++
	}
	return n
}

// OutsideWorktreeError is a handoff path that Relocate cannot bring into the worktree: no tail of
// it is a file there. The run cannot go on without that file, and no retry makes it appear: a
// human has to commit and push it, or write the handoff again (#898).
type OutsideWorktreeError struct{ Path, Worktree string }

func (e *OutsideWorktreeError) Error() string {
	return fmt.Sprintf("%s is not in the worktree %s, and no file there has its tail", e.Path, e.Worktree)
}

// WorkPaths are paths.specs and paths.plans of a repo, relative to it.
type WorkPaths struct{ Specs, Plans string }

// EnsureWorkFile puts the work file the handoff path names back into a fresh worktree (#622). A
// path under paths.specs or paths.plans names a gitignored file that only the worktree of the
// handoff holds; its content comes from the chain in issue nr with the file name of the path,
// read through trust, so exactly the document of the handoff, never the newest of its kind.
//
// On self, worktree is the run's worktree: a file already there is kept (nil, nil, no forge
// read), a missing one is written and returned. On a node, worktree is "": the file is only
// returned, for the relocate request. A path under neither is nil, nil. No trusted chain of that
// file is an error, which the start turns into start_failed. Relocate runs after it, and lets a
// path already under the worktree through unchecked.
func EnsureWorkFile(ctx context.Context, f forge.Forge, trust *Trust, nr int, handoffPath, worktree string,
	paths WorkPaths) (*workplace.File, error) {
	kind, name := workFileName(handoffPath, paths)
	if kind == "" {
		return nil, nil
	}
	if worktree != "" {
		if _, err := os.Lstat(filepath.Join(worktree, filepath.FromSlash(name))); err == nil {
			return nil, nil
		}
	}
	content, err := trustedChain(ctx, f, trust, nr, kind, path.Base(name))
	if err != nil {
		return nil, err
	}
	file := &workplace.File{Name: name, Content: content}
	if worktree != "" {
		if err := file.WriteIfMissing(worktree); err != nil {
			return nil, err
		}
	}
	return file, nil
}

// workFileName is the kind ("spec" or "plan") and the worktree-relative name of the file
// handoffPath names when its directory ends in paths.specs or paths.plans; "", "" otherwise.
func workFileName(handoffPath string, paths WorkPaths) (kind, name string) {
	dir, base := path.Split(path.Clean(filepath.ToSlash(handoffPath)))
	for _, d := range []struct{ kind, dir string }{{"spec", paths.Specs}, {"plan", paths.Plans}} {
		rel := strings.Trim(path.Clean(filepath.ToSlash(d.dir)), "/")
		if rel != "" && rel != "." && strings.HasSuffix(dir, "/"+rel+"/") {
			return d.kind, rel + "/" + base
		}
	}
	return "", ""
}

// trustedChain is the content of the newest complete chain of kind for file in issue nr, of
// authors trust lets through.
func trustedChain(ctx context.Context, f forge.Forge, trust *Trust, nr int, kind, file string) ([]byte, error) {
	if trust == nil {
		return nil, fmt.Errorf("issue #%d: no trust to read the %s chain %s with", nr, kind, file)
	}
	chains, dropped, err := postartefact.Chains(ctx, f, nr, kind, func(login string) (bool, error) {
		return trust.Trusted(ctx, login)
	})
	if err != nil {
		return nil, fmt.Errorf("issue #%d: %s chain %s: %w", nr, kind, file, err)
	}
	for _, c := range chains {
		if path.Base(c.File) == file {
			return c.Content, nil
		}
	}
	if len(dropped) > 0 {
		return nil, fmt.Errorf("issue #%d has no complete trusted %s chain %s (%s)", nr, kind, file, strings.Join(dropped, "; "))
	}
	return nil, fmt.Errorf("issue #%d has no complete trusted %s chain %s", nr, kind, file)
}
