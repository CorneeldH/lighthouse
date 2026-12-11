package postartefact

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/gitpath"
	"github.com/CorneeldH/lighthouse/internal/protocol"
)

// Fetch writes the newest complete trusted chain of kind (spec or plan) of issue nr as a work
// file under paths.specs or paths.plans, named after the file in the metadata. With file empty
// the issue may hold one chain of that kind; otherwise file (a name or path) picks it. A file
// that exists with other content is never overwritten. It returns the success lines.
func Fetch(ctx context.Context, env Env, nr int, kind, file string) (string, error) {
	line, err := fetch(ctx, env, nr, kind, file)
	if err != nil {
		return "", err
	}
	return line, nil
}

func fetch(ctx context.Context, env Env, nr int, kind, file string) (string, *Error) {
	if kind != "spec" && kind != "plan" {
		return "", fail("kind must be spec or plan, not %q", kind)
	}
	p, err := fetchPoster(ctx, env)
	if err != nil {
		return "", err
	}
	f, err := p.forgeOf()
	if err != nil {
		return "", err
	}
	chains, dropped, cerr := Chains(ctx, f, nr, kind, env.Trust)
	if cerr != nil {
		return "", fail("%s", cerr)
	}
	line, skipped, err := writePicked(p, chains, nr, kind, file)
	if err != nil {
		return "", &Error{Line: withSkipped(err.Line, dropped)}
	}
	return withSkipped(line, append(skipped, dropped...)), nil
}

// writePicked writes the chain pick chooses and returns its line and its skipped authors.
func writePicked(p *poster, chains []Chain, nr int, kind, file string) (string, []string, *Error) {
	c, err := pick(chains, nr, kind, file)
	if err != nil {
		return "", nil, err
	}
	target, err := p.target(kind, c)
	if err != nil {
		return "", nil, err
	}
	line, err := writeChain(target, c)
	if err != nil {
		return "", nil, err
	}
	return line, slices.Clone(c.Skipped), nil
}

// fetchPoster is a poster with the configuration, the git top of the working directory and the
// forge.
func fetchPoster(ctx context.Context, env Env) (*poster, *Error) {
	cfg, cfgErr := env.Config()
	if cfgErr != nil {
		return nil, configError(cfgErr)
	}
	p := &poster{ctx: ctx, run: env.Run, open: env.Forge, cfg: cfg}
	top, runErr := p.git(".", "rev-parse", "--show-toplevel")
	if runErr != nil {
		return nil, fail("the working directory is not in a git repository")
	}
	p.top = gitpath.Native(top)
	return p, nil
}

// pick chooses the chain: the one named by file, or the only one.
func pick(chains []Chain, nr int, kind, file string) (Chain, *Error) {
	var names []string
	var match []Chain
	for _, c := range chains {
		names = append(names, path.Base(c.File))
		if file == "" || file == c.File || file == path.Base(c.File) {
			match = append(match, c)
		}
	}
	switch {
	case len(chains) == 0:
		return Chain{}, fail("issue #%d has no complete trusted %s chain", nr, kind)
	case len(match) == 0:
		return Chain{}, fail("issue #%d has no %s chain %s; it has: %s", nr, kind, file, strings.Join(names, ", "))
	case len(match) > 1:
		return Chain{}, fail("issue #%d has %d %s chains; choose one with --file: %s", nr, len(match), kind, strings.Join(names, ", "))
	}
	return match[0], nil
}

// target is the path the chain is written to.
func (p *poster) target(kind string, c Chain) (string, *Error) {
	dir, err := p.setting(map[string]string{"spec": "paths.specs", "plan": "paths.plans"}[kind])
	if err != nil {
		return "", err
	}
	name := path.Base(c.File)
	if name == "." || name == "/" || name == ".." {
		return "", fail("%s: the metadata names no usable file: %q", kind, c.File)
	}
	return filepath.Join(p.top, filepath.FromSlash(strings.Trim(dir, "/")), name), nil
}

// writeChain writes the content atomically, unless the file exists with other content.
func writeChain(target string, c Chain) (string, *Error) {
	old, rerr := os.ReadFile(target)
	switch {
	case rerr == nil:
		return existing(target, old, c)
	case !errors.Is(rerr, fs.ErrNotExist):
		return "", fail("%s cannot be read: %v", target, rerr)
	}
	if err := writeAtomic(target, c.Content); err != nil {
		return "", fail("%s: %v", target, err)
	}
	return fmt.Sprintf("artefact: %s version %d written → %s", c.Kind, c.Version, target), nil
}

// existing is the answer for a target that already has content old.
func existing(target string, old []byte, c Chain) (string, *Error) {
	if protocol.ArtefactHash(old) == c.Hash {
		return fmt.Sprintf("artefact: %s unchanged (version %d) → %s", c.Kind, c.Version, target), nil
	}
	return "", fail("%s exists with other content (hash %s, version %d has %s); not overwritten",
		target, protocol.ArtefactHash(old), c.Version, c.Hash)
}

// writeAtomic writes data to target through a temporary file in the same directory.
func writeAtomic(target string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(target), ".fetch-*")
	if err != nil {
		return err
	}
	_, werr := tmp.Write(data)
	if cerr := tmp.Close(); werr == nil {
		werr = cerr
	}
	if werr == nil {
		werr = os.Chmod(tmp.Name(), 0o644)
	}
	if werr == nil {
		werr = os.Rename(tmp.Name(), target)
	}
	if werr != nil {
		_ = os.Remove(tmp.Name())
	}
	return werr
}

// withSkipped is line followed by one line per skipped author: of the chain written, and of every
// chain of the kind that had no trusted version (dropped), on success and on failure alike.
func withSkipped(line string, skipped []string) string {
	out := []string{line}
	for _, s := range skipped {
		if l := "artefact: " + s; !slices.Contains(out, l) {
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n")
}
