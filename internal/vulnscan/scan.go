package vulnscan

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const scannerName = "osv-scanner"

// Deps are the calls ScanTree and CheckScanner make to the outside, replaceable in tests.
type Deps struct {
	LookPath func(string) (string, error)
	// Run runs name in dir and returns its stdout and exit code. err is set only when the command
	// could not run at all (not found, cancelled); a non-zero exit is not an error.
	Run func(ctx context.Context, name string, args []string, dir string) (stdout []byte, exit int, err error)
}

// DefaultDeps runs real commands.
func DefaultDeps() Deps {
	return Deps{LookPath: exec.LookPath, Run: runCommand}
}

func runCommand(ctx context.Context, name string, args []string, dir string) ([]byte, int, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	err := cmd.Run()
	var ee *exec.ExitError
	if errors.As(err, &ee) && ctx.Err() == nil {
		return stdout.Bytes(), ee.ExitCode(), nil
	}
	return stdout.Bytes(), 0, err
}

// CheckScanner finds osv-scanner and checks it is the pinned version.
func CheckScanner(deps Deps) error {
	bin, err := deps.LookPath(scannerName)
	if err != nil {
		return &CouldNotCheck{ReasonNoScanner, fmt.Sprintf("%s not found on the PATH; install version %s from %s", scannerName, OSVScannerVersion, InstallURL)}
	}
	out, _, err := deps.Run(context.Background(), bin, []string{"--version"}, "")
	if err != nil {
		return &CouldNotCheck{ReasonWrongVersion, fmt.Sprintf("%s --version failed: %v", scannerName, err)}
	}
	if err := CheckVersion(string(out)); err != nil {
		return &CouldNotCheck{ReasonWrongVersion, err.Error()}
	}
	return nil
}

// Lockfiles lists the lockfiles of the scope in the tree of commit.
func Lockfiles(toplevel, commit string, scope Scope) ([]string, error) {
	out, err := gitOutput(context.Background(), toplevel, "ls-tree", "-r", "-z", "--name-only", commit)
	if err != nil {
		return nil, fmt.Errorf("git ls-tree %s: %w", commit, err)
	}
	var found []string
	for _, p := range strings.Split(string(out), "\x00") {
		if p != "" && scope.IsLockfile(p) {
			found = append(found, p)
		}
	}
	return found, nil
}

func gitOutput(ctx context.Context, dir string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("%w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return out, nil
}

// ScanTree scans the tree of commit (never the worktree): it extracts it to a temporary directory,
// all of it with callAnalysis, otherwise only the lockfiles, and runs osv-scanner once per lockfile
// with an empty config, so the repository's own osv-scanner.toml cannot filter anything. The first
// lockfile that fails gives a *CouldNotCheck.
func ScanTree(ctx context.Context, deps Deps, toplevel, commit string, scope Scope, callAnalysis bool) (Report, error) {
	lockfiles, err := Lockfiles(toplevel, commit, scope)
	if err != nil {
		return Report{}, scanFailed("%v", err)
	}
	if len(lockfiles) == 0 {
		return Report{}, nil
	}
	tmp, err := os.MkdirTemp("", "lighthouse-vuln-scan-")
	if err != nil {
		return Report{}, scanFailed("temporary directory: %v", err)
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	tree, cfg, err := prepare(ctx, toplevel, commit, tmp, lockfiles, callAnalysis)
	if err != nil {
		return Report{}, err
	}
	bin, err := deps.LookPath(scannerName)
	if err != nil {
		return Report{}, &CouldNotCheck{ReasonNoScanner, scannerName + " not found on the PATH"}
	}
	var all Report
	for _, lf := range lockfiles {
		rep, err := scanLockfile(ctx, deps, bin, tree, cfg, lf, callAnalysis)
		if err != nil {
			return Report{}, err
		}
		all.Findings = append(all.Findings, rep.Findings...)
	}
	return all, nil
}

// prepare makes the extracted tree and the empty config file inside tmp.
func prepare(ctx context.Context, toplevel, commit, tmp string, lockfiles []string, callAnalysis bool) (tree, cfg string, err error) {
	// Resolved, so the paths osv-scanner reports lie under the root ParseReport gets.
	root, err := filepath.EvalSymlinks(tmp)
	if err != nil {
		return "", "", scanFailed("temporary directory: %v", err)
	}
	cfg = filepath.Join(root, "empty-config.toml")
	if err := os.WriteFile(cfg, nil, 0o600); err != nil {
		return "", "", scanFailed("empty config: %v", err)
	}
	tree = filepath.Join(root, "tree")
	only := lockfiles
	if callAnalysis {
		only = nil
	}
	if err := extract(ctx, toplevel, commit, tree, only); err != nil {
		return "", "", scanFailed("extracting %s: %v", commit, err)
	}
	return tree, cfg, nil
}

func scanFailed(format string, a ...any) error {
	return &CouldNotCheck{ReasonScanFailed, fmt.Sprintf(format, a...)}
}

func scanLockfile(ctx context.Context, deps Deps, bin, tree, cfg, lockfile string, callAnalysis bool) (Report, error) {
	args := []string{"scan", "source", "--format", "json", "--config=" + cfg}
	if callAnalysis {
		args = append(args, "--call-analysis=go")
	} else {
		args = append(args, "--no-call-analysis=go")
	}
	args = append(args, "--lockfile="+filepath.Join(tree, filepath.FromSlash(lockfile)))
	out, exit, err := deps.Run(ctx, bin, args, tree)
	if err != nil {
		return Report{}, scanFailed("%s on %s: %v", scannerName, lockfile, err)
	}
	switch exit {
	case 0, 1:
		rep, err := ParseReport(out, tree)
		if err != nil {
			return Report{}, scanFailed("%s: %v", lockfile, err)
		}
		return rep, nil
	case 128:
		return Report{}, nil
	case 129:
		return Report{}, &CouldNotCheck{ReasonDatabaseUnreachable, fmt.Sprintf("%s could not reach the vulnerability database (scanning %s)", scannerName, lockfile)}
	case 127:
		return Report{}, &CouldNotCheck{ReasonLockfileUnread, fmt.Sprintf("%s could not read lockfile %s", scannerName, lockfile)}
	}
	return Report{}, scanFailed("%s exited %d on %s", scannerName, exit, lockfile)
}

// extract writes the files of commit (only the given paths when set) under dest.
func extract(ctx context.Context, toplevel, commit, dest string, only []string) error {
	args := []string{"archive", "--format=tar", commit}
	if len(only) > 0 {
		args = append(args, "--")
		for _, p := range only {
			args = append(args, ":(literal)"+p)
		}
	}
	data, err := gitOutput(ctx, toplevel, args...)
	if err != nil {
		return err
	}
	tr := tar.NewReader(bytes.NewReader(data))
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := writeEntry(tr, hdr, dest); err != nil {
			return err
		}
	}
}

func writeEntry(tr *tar.Reader, hdr *tar.Header, dest string) error {
	if hdr.Typeflag != tar.TypeReg {
		return nil // directories are made on demand; links and the pax header are not needed
	}
	target := filepath.Join(dest, filepath.FromSlash(hdr.Name))
	if rel, err := filepath.Rel(dest, target); err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return fmt.Errorf("archive entry %q leaves the target directory", hdr.Name)
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(f, tr)
	if closeErr := f.Close(); copyErr == nil {
		copyErr = closeErr
	}
	return copyErr
}
