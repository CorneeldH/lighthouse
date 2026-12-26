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
	"github.com/CorneeldH/lighthouse/internal/sensitiverefs"
)

// secretScanTemplate is the block inside the packs; it is also the script unit of the secret-scan component.
const secretScanTemplate = "core/scripts/secret-scan-block.sh"

const gitleaksPath = ".gitleaks.toml"

// gitleaksSeed is the .gitleaks.toml init seeds when the repository has none.
const gitleaksSeed = "# Seeded by `lighthouse init`; this file belongs to the repo and is never overwritten again. See secret-scan.md in the lighthouse documentation.\n" +
	secretscan.DefaultConfig

const sensitiveRefsPath = ".sensitive-refs.toml"

// sensitiveRefsSeed is the .sensitive-refs.toml init seeds when the repository has none and sensitive-refs is on.
const sensitiveRefsSeed = "# Seeded by `lighthouse init`; this file belongs to the repo and is never overwritten again. See sensitive-refs.md in the lighthouse documentation.\n" +
	sensitiverefs.SeedConfig

// scanSetup is what the pre-push scans need from the packs and the stands.
type scanSetup struct {
	scan          levels.Stand // the stand of secret-scan
	block         levels.Stand // the stand of the shared pre-push block: on when any scan in it is on
	sensitiveRefs levels.Stand // the stand of sensitive-refs, "" when the packs do not ship its call
	template      string       // the block to write, with the sensitive-refs call only while that stand is on
	shipped       bool         // packsFS ships the block at all
}

// secretScanSetup reads the block from packsFS and sets it up for the stands of resolved. The block is on when
// secret-scan, vuln-scan or sensitive-refs is on: all three gates run from it. Packs without the template (an older
// pack/ of another branch) leave the secret scan alone: not applicable is not off, so neither the shared pre-push
// hook nor .gitleaks.toml is touched.
func secretScanSetup(packsFS fs.FS, resolved levels.Resolved) scanSetup {
	b, err := fs.ReadFile(packsFS, secretScanTemplate)
	if err != nil {
		return scanSetup{}
	}
	s := scanSetup{scan: resolved.Stand("secret-scan"), shipped: true}
	s.sensitiveRefs = sensitiveRefsStand(string(b), resolved)
	s.template, _ = secretscan.Render(string(b), s.sensitiveRefs == levels.StandOn)
	s.block = s.scan
	if resolved.Stand("vuln-scan") == levels.StandOn || s.sensitiveRefs == levels.StandOn {
		s.block = levels.StandOn
	}
	return s
}

// sensitiveRefsStand is the stand of sensitive-refs for the block tpl: "" when tpl has no call to it, and off when
// no level or [components] names it. Unlike Resolved.Stand an unnamed component is not on here: the call refuses
// a push without a name list, so only a stand someone set adds it.
func sensitiveRefsStand(tpl string, resolved levels.Resolved) levels.Stand {
	if _, ok := secretscan.Render(tpl, false); !ok {
		return ""
	}
	if s, named := resolved.Components["sensitive-refs"]; named {
		return s
	}
	return levels.StandOff
}

// gitleaksPlan seeds .gitleaks.toml into the plan, once: an existing file is the project's and is never written, also
// with --force.
func gitleaksPlan(load func(string) (*planned, error)) error {
	return seedOnce(load, gitleaksPath, gitleaksSeed)
}

// sensitiveRefsPlan seeds .sensitive-refs.toml into the plan, once, like gitleaksPlan.
func sensitiveRefsPlan(load func(string) (*planned, error)) error {
	return seedOnce(load, sensitiveRefsPath, sensitiveRefsSeed)
}

// scanSeedsPlan seeds the config of each scan whose stand is on.
func scanSeedsPlan(seeds seeding, load func(string) (*planned, error)) error {
	if seeds.secretScanStand == levels.StandOn {
		if err := gitleaksPlan(load); err != nil {
			return err
		}
	}
	if seeds.sensitiveRefsStand == levels.StandOn {
		return sensitiveRefsPlan(load)
	}
	return nil
}

// seedOnce plans content at rel unless the file exists: then it is the project's and is never written.
func seedOnce(load func(string) (*planned, error), rel, content string) error {
	p, err := load(rel)
	if err != nil {
		return err
	}
	if !p.existed {
		p.new, p.mode = []byte(content), 0o644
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
