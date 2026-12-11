package workplace

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// File is a work file a start puts back into a fresh worktree (#622): a gitignored spec or plan
// rebuilt from its chain in the issue. Name is relative to the worktree, with slashes.
type File struct {
	Name    string `json:"name"`
	Content []byte `json:"content"`
}

// WriteIfMissing writes the file into worktree unless a file of that name is already there: an
// existing work file is the run's own and is never overwritten. A name that is not local to the
// worktree is an error and writes nothing.
func (f File) WriteIfMissing(worktree string) error {
	name := filepath.FromSlash(f.Name)
	if !filepath.IsLocal(name) {
		return fmt.Errorf("work file %q is not a path inside the worktree", f.Name)
	}
	target := filepath.Join(worktree, name)
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return fmt.Errorf("work file %s: %w", f.Name, err)
	}
	out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if errors.Is(err, fs.ErrExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("work file %s: %w", f.Name, err)
	}
	_, werr := out.Write(f.Content)
	if cerr := out.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		_ = os.Remove(target)
		return fmt.Errorf("work file %s: %w", f.Name, werr)
	}
	return nil
}
