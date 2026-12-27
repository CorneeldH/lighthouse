package cli

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/levels"
	"github.com/CorneeldH/lighthouse/internal/sensitiverefs"
	"github.com/CorneeldH/lighthouse/internal/worktreeroot"
)

// sensitiveRefsEnabled reports whether .lighthouse/components.toml of root sets the
// sensitive-refs component explicitly to on. A missing or unreadable file, or one that does not
// name the component, is off: Installed.Stand would read those as on.
func sensitiveRefsEnabled(root string) bool {
	if root == "" {
		return false
	}
	installed, found, err := levels.ReadInstalled(root)
	return found && err == nil && installed.Components["sensitive-refs"] == levels.StandOn
}

// sensitiveRefsGuard is the guard of every forge write of the repo at root with slug: nil when
// the component is not on or root is empty. The name list and the pattern config are loaded on
// the first write and kept once they loaded; a failed load is tried again on the next write.
func sensitiveRefsGuard(root, slug string, getenv func(string) string) forge.Guard {
	if !sensitiveRefsEnabled(root) {
		return nil
	}
	return &srGuard{root: root, slug: slug, getenv: getenv}
}

type srGuard struct {
	root, slug string
	getenv     func(string) string

	mu      sync.Mutex
	checker *sensitiverefs.TextChecker
	wtRoot  string // the [worktree] root of the repo; "" when it cannot be read
}

// Check refuses a write whose text hits a pattern or a name, and every write while the check
// cannot run (COULD NOT CHECK). Detail holds field, line and kind only.
func (g *srGuard) Check(_ context.Context, c forge.GuardCtx, fields []forge.GuardField) error {
	checker, wtRoot, err := g.load()
	if err != nil {
		return &forge.RefusedError{Method: c.Method, Detail: "COULD NOT CHECK — " + err.Error()}
	}
	in := make([]sensitiverefs.Field, len(fields))
	for i, f := range fields {
		in[i] = sensitiverefs.Field{Name: f.Name, Text: f.Text}
	}
	var skip func(field, line string) bool
	if c.Protocol {
		skip = protocolSkip(wtRoot, c.ExemptValues)
	}
	found := checker.Check(in, skip)
	if len(found) == 0 {
		return nil
	}
	lines := make([]string, len(found))
	for i, f := range found {
		lines[i] = f.String()
	}
	return &forge.RefusedError{Method: c.Method, Detail: strings.Join(lines, "\n")}
}

// load is the checker and the worktree root, built on the first call that succeeds.
func (g *srGuard) load() (*sensitiverefs.TextChecker, string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.checker != nil {
		return g.checker, g.wtRoot, nil
	}
	names, err := srGuardNames(g.slug, g.getenv)
	if err != nil {
		return nil, "", err
	}
	checker, err := sensitiverefs.NewTextChecker(g.root, filepath.Join(g.root, srConfigFile), names)
	if err != nil {
		return nil, "", err
	}
	g.checker, g.wtRoot = checker, srWorktreeRoot(g.root)
	return g.checker, g.wtRoot, nil
}

// srGuardNames is the name list of repo, with an error that holds no content: a missing or empty
// list says where it belongs (as `sensitive-refs check` does), a malformed one its line number,
// and any other failure only that the list is unreadable, never the OS error with its path.
func srGuardNames(repo string, getenv func(string) string) ([]sensitiverefs.Name, error) {
	names, err := srNamesWith(repo, getenv)
	var pe *sensitiverefs.ParseError
	switch {
	case err == nil, errors.Is(err, sensitiverefs.ErrMissing), errors.Is(err, sensitiverefs.ErrEmpty), errors.As(err, &pe):
		return names, err
	default:
		return nil, errors.New("name list unreadable")
	}
}

// srWorktreeRoot is the absolute [worktree] root of the repo at root, "" when its config cannot
// be read: then only the values a caller marks exempt are.
func srWorktreeRoot(root string) string {
	cfg, err := config.Load(filepath.Join(root, "lighthouse.toml"))
	if err != nil {
		return ""
	}
	value, err := configValue(cfg, "worktree.root")
	if err != nil {
		return ""
	}
	main := root
	if m, err := worktreeroot.MainCheckout(root); err == nil {
		main = m
	}
	return worktreeroot.Resolve(main, value)
}

// protocolSkip drops a line of a protocol comment from the pattern check: a `worktree:` or
// `anchor:` line whose value is a clean absolute path under wtRoot or one of exempt, and a
// `transcript:` or `command:` line whose value is one of exempt. The names are still checked on every line.
func protocolSkip(wtRoot string, exempt []string) func(field, line string) bool {
	return func(_, line string) bool {
		key, value, ok := strings.Cut(line, ": ")
		if !ok {
			return false
		}
		switch key {
		case "worktree", "anchor":
			return slices.Contains(exempt, value) || underRoot(wtRoot, value)
		case "transcript", "command":
			return slices.Contains(exempt, value)
		}
		return false
	}
}

// underRoot reports a clean absolute path below root; a path with `..` or a doubled separator
// is not one.
func underRoot(root, path string) bool {
	return root != "" && filepath.IsAbs(path) && filepath.Clean(path) == path && worktreeroot.Contains(root, path)
}
