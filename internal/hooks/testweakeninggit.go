package hooks

import (
	"bytes"
	"errors"
	"io/fs"
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/bashwrites"
	"github.com/CorneeldH/lighthouse/internal/manifest"
	"github.com/CorneeldH/lighthouse/internal/weakening"
)

// readManifestPaths is the set of paths lighthouse installed in root; no manifest is an empty set.
func readManifestPaths(root string) (map[string]bool, error) {
	m, err := manifest.Read(root)
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]bool{}, nil
	}
	if err != nil {
		return nil, err
	}
	paths := make(map[string]bool, len(m.Units))
	for _, u := range m.Units {
		paths[u.Path] = true
	}
	return paths, nil
}

// analyseCommit reads what sha changed (a root commit through --root) and returns its findings.
func analyseCommit(root, sha string, man map[string]bool, deadline time.Time) ([]weakening.Finding, error) {
	diff, err := bashwrites.Git(root, deadline, "-c", "core.quotepath=false", "diff-tree", "-p", "-U0",
		"--no-ext-diff", "--no-color", "-M", "-r", "--root", "--src-prefix=a/", "--dst-prefix=b/", sha)
	if err != nil {
		return nil, err
	}
	files, err := weakening.ParseDiff(bytes.NewReader(diff))
	if err != nil {
		return nil, err
	}
	subject, err := bashwrites.Git(root, deadline, "log", "-1", "--format=%s", sha)
	if err != nil {
		return nil, err
	}
	paths := make([]string, len(files))
	for i, f := range files {
		paths[i] = f.Path
	}
	blob := func(rev string) func(string) (string, error) {
		return func(p string) (string, error) {
			out, err := bashwrites.Git(root, deadline, "cat-file", "blob", rev+":"+p)
			return string(out), err
		}
	}
	return weakening.Analyse(weakening.Commit{
		SHA: sha, Subject: strings.TrimRight(string(subject), "\r\n"), Root: root,
		Paths: paths, Diff: files, Manifest: man,
		Old: blob(sha + "^"), New: blob(sha),
	})
}
