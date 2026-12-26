package initcmd

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/packs"
)

// Markers of the lighthouse block in info/exclude of a local install (#1065).
const (
	excludeBegin = "# lighthouse:begin"
	excludeEnd   = "# lighthouse:end"
)

// excludeBase are the anchored paths a local install always hides; the units add what the manifest knows.
var excludeBase = []string{
	"/lighthouse.toml",
	"/.lighthouse/",
	"/.claude/hooks/lighthouse/",
	"/.claude/skills/lighthouse-*",
	"/.claude/agents/lighthouse-*",
	"/.agents/skills/lighthouse-*",
	"/CLAUDE.local.md",
	"/.claude/settings.local.json",
}

// excludeGlobs map a unit path prefix to the one anchored pattern that covers every unit below it.
var excludeGlobs = []struct{ prefix, pattern string }{
	{".lighthouse/", "/.lighthouse/"},
	{".claude/hooks/lighthouse/", "/.claude/hooks/lighthouse/"},
	{".claude/skills/lighthouse-", "/.claude/skills/lighthouse-*"},
	{".claude/agents/lighthouse-", "/.claude/agents/lighthouse-*"},
	{".agents/skills/lighthouse-", "/.agents/skills/lighthouse-*"},
}

// excludePaths returns the sorted, de-duplicated anchored patterns for info/exclude: the base paths, one
// pattern per file unit (a pack directory collapses into its glob) and extra, the rules that a normal install
// puts in .gitignore. An empty extra entry is no rule.
func excludePaths(desired []packs.Unit, extra []string) []string {
	out := slices.Clone(excludeBase)
	for _, u := range desired {
		if u.Kind != packs.KindFile {
			continue
		}
		out = append(out, excludePattern(u.Path))
	}
	for _, e := range extra {
		if e != "" {
			out = append(out, e)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func excludePattern(unitPath string) string {
	p := path.Clean(unitPath)
	for _, g := range excludeGlobs {
		if strings.HasPrefix(p, g.prefix) {
			return g.pattern
		}
	}
	return "/" + p
}

// excludeFilePath is info/exclude of the common git dir of root: shared by every worktree, never committed.
func excludeFilePath(root string) (string, error) {
	dir, err := commonGitDir(root)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "info", "exclude"), nil
}

// reconcileExclude puts the lighthouse block with paths into info/exclude of the common git dir of root:
// an existing block is replaced, other lines stay, no paths removes the block. Running it twice changes nothing.
func reconcileExclude(root string, paths []string) error {
	file, err := excludeFilePath(root)
	if err != nil {
		return err
	}
	cur, existed, err := readHookFile(file)
	if err != nil {
		return err
	}
	rest := stripExcludeBlock(cur)
	next := rest
	if len(paths) > 0 {
		if next != "" && !strings.HasSuffix(next, "\n") {
			next += "\n"
		}
		next += excludeBegin + "\n" + strings.Join(paths, "\n") + "\n" + excludeEnd + "\n"
	}
	if existed && next == cur {
		return nil
	}
	return writeExcludeFile(file, next)
}

// removeExclude takes the lighthouse block out of info/exclude of the common git dir of root and leaves the
// other lines; a file that held nothing else goes.
func removeExclude(root string) error {
	file, err := excludeFilePath(root)
	if err != nil {
		return err
	}
	cur, existed, err := readHookFile(file)
	if err != nil || !existed || !strings.Contains(cur, excludeBegin) {
		return err
	}
	return writeExcludeFile(file, stripExcludeBlock(cur))
}

func writeExcludeFile(file, content string) error {
	if strings.TrimSpace(content) == "" {
		if err := os.Remove(file); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
		return fmt.Errorf("write %s: %w", file, err)
	}
	return nil
}

// stripExcludeBlock returns cur without the lighthouse block; a begin marker without an end drops to the end.
func stripExcludeBlock(cur string) string {
	var b strings.Builder
	in := false
	for l := range strings.Lines(cur) {
		switch t := strings.TrimSpace(l); {
		case t == excludeBegin:
			in = true
		case in && t == excludeEnd:
			in = false
		case !in:
			b.WriteString(l)
		}
	}
	return b.String()
}
