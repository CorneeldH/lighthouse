package initcmd

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/CorneeldH/lighthouse/internal/gitpath"
	"github.com/CorneeldH/lighthouse/internal/levels"
	"github.com/CorneeldH/lighthouse/internal/secretscan"
)

// secretScanTemplate is the block inside the packs; it is also the script unit of the secret-scan component.
const secretScanTemplate = "core/scripts/secret-scan-block.sh"

const gitleaksPath = ".gitleaks.toml"

// gitleaksSeed is the .gitleaks.toml init seeds when the repository has none.
const gitleaksSeed = "# Seeded by `lighthouse init`; this file belongs to the repo and is never overwritten again. See secret-scan.md in the lighthouse documentation.\n" +
	secretscan.DefaultConfig

// secretScanSetup returns the stand of secret-scan, the stand of the shared pre-push block, the block from packsFS,
// and whether packsFS ships the scan at all. The block is on when secret-scan or vuln-scan is on: both gates run
// from it. Packs without the template (an older pack/ of another branch) leave the secret scan alone: not applicable
// is not off, so neither the shared pre-push hook nor .gitleaks.toml is touched.
func secretScanSetup(packsFS fs.FS, resolved levels.Resolved) (scan, block levels.Stand, template string, shipped bool) {
	b, err := fs.ReadFile(packsFS, secretScanTemplate)
	if err != nil {
		return "", "", "", false
	}
	scan = resolved.Stand("secret-scan")
	block = scan
	if resolved.Stand("vuln-scan") == levels.StandOn {
		block = levels.StandOn
	}
	return scan, block, string(b), true
}

// gitleaksPlan seeds .gitleaks.toml into the plan, once: an existing file is the project's and is never written, also
// with --force.
func gitleaksPlan(load func(string) (*planned, error)) error {
	p, err := load(gitleaksPath)
	if err != nil {
		return err
	}
	if !p.existed {
		p.new, p.mode = []byte(gitleaksSeed), 0o644
	}
	return nil
}

// reconcilePrePush brings the secret-scan block in pre-push of the common git dir of root in line with stand: on
// writes it, off removes it and the legacy block of the former install script. It never fails init: what it cannot
// do is one line on o.Err, like its result.
func reconcilePrePush(root string, stand levels.Stand, block string, o Options) {
	on := stand == levels.StandOn
	gitDir, err := commonGitDir(root)
	if err != nil {
		if on {
			_, _ = fmt.Fprintf(o.Err, "secret-scan block: COULD NOT CHECK — %v; the secret scan is not installed\n", err)
		} else {
			_, _ = fmt.Fprintf(o.Err, "secret-scan block: not checked — %v\n", err)
		}
		return
	}
	set, err := hooksPathSet(root)
	switch {
	case err != nil:
		if on {
			_, _ = fmt.Fprintf(o.Err, "secret-scan block: COULD NOT CHECK — git config core.hooksPath: %v; the secret scan is not installed\n", err)
		} else {
			_, _ = fmt.Fprintf(o.Err, "secret-scan block: not checked — git config core.hooksPath: %v\n", err)
		}
		return
	case set:
		// Git does not read .git/hooks then; a block there would never count as installed.
		if on {
			_, _ = fmt.Fprintln(o.Err, "COULD NOT CHECK — core.hooksPath is set; the secret scan is not installed")
		}
		return
	}
	hook := filepath.Join(gitDir, "hooks", "pre-push")
	if !on {
		removeBlock(hook, o)
		return
	}
	cur, existed, err := readHookFile(hook)
	if err != nil {
		_, _ = fmt.Fprintf(o.Err, "secret-scan block: COULD NOT CHECK — %v; the secret scan is not installed\n", err)
		return
	}
	next := secretscan.Upsert(cur, block)
	if existed && next == cur && executable(hook) {
		_, _ = fmt.Fprintln(o.Err, "secret-scan block unchanged")
		return
	}
	if err := writeHookFile(hook, next); err != nil {
		_, _ = fmt.Fprintf(o.Err, "secret-scan block: COULD NOT CHECK — %v; the secret scan is not installed\n", err)
		return
	}
	_, _ = fmt.Fprintln(o.Err, "secret-scan block installed")
}

// removePrePushBlock takes the secret-scan block, new or legacy, out of pre-push of the common git dir of root and
// leaves the rest of the hook; uninstall calls it whatever core.hooksPath says.
func removePrePushBlock(root string, o Options) {
	gitDir, err := commonGitDir(root)
	if err != nil {
		_, _ = fmt.Fprintf(o.Err, "secret-scan block: not checked — %v\n", err)
		return
	}
	removeBlock(filepath.Join(gitDir, "hooks", "pre-push"), o)
}

// removeBlock takes every secret-scan block, new or legacy, out of the hook at path and reports it on o.Err.
func removeBlock(hook string, o Options) {
	cur, _, err := readHookFile(hook)
	if err != nil {
		_, _ = fmt.Fprintf(o.Err, "secret-scan block: COULD NOT CHECK — %v\n", err)
		return
	}
	if !secretscan.Has(cur) && !secretscan.HasLegacy(cur) {
		return
	}
	if err := writeHookFile(hook, secretscan.Remove(cur)); err != nil {
		_, _ = fmt.Fprintf(o.Err, "secret-scan block: COULD NOT CHECK — %v\n", err)
		return
	}
	_, _ = fmt.Fprintln(o.Err, "secret-scan block removed")
}

// commonGitDir is the git dir shared by every worktree of the repository at root.
func commonGitDir(root string) (string, error) {
	out, err := exec.Command("git", "-C", root, "rev-parse", "--path-format=absolute", "--git-common-dir").Output()
	if err != nil {
		return "", fmt.Errorf("no common git dir for %s", root)
	}
	dir := gitpath.Native(string(out))
	if dir == "" {
		return "", fmt.Errorf("no common git dir for %s", root)
	}
	return dir, nil
}

// hooksPathSet reports whether core.hooksPath is set for the repository at root.
func hooksPathSet(root string) (bool, error) {
	out, err := exec.Command("git", "-C", root, "config", "--get", "core.hooksPath").Output()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return len(out) > 0, nil
	case errors.As(err, &exit) && exit.ExitCode() == 1:
		return false, nil // the key is not set
	default:
		return false, err
	}
}

// readHookFile reads the hook at p; a missing hook is empty.
func readHookFile(p string) (string, bool, error) {
	b, err := os.ReadFile(p)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "", false, nil
	case err != nil:
		return "", false, err
	}
	return string(b), true, nil
}

// writeHookFile writes content to the hook at p with mode 0755. Content that is no more than the shebang Upsert adds
// removes the hook: what remains after the block was written by init alone.
func writeHookFile(p, content string) error {
	if content == "" || content == "#!/bin/sh\n" {
		if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(p, []byte(content), 0o755); err != nil {
		return err
	}
	if !execBits {
		return nil
	}
	return os.Chmod(p, 0o755)
}

// executable reports whether git can run the hook at p; without exec bits every file counts.
func executable(p string) bool {
	if !execBits {
		return true
	}
	info, err := os.Stat(p)
	return err == nil && info.Mode().Perm()&0o111 != 0
}
