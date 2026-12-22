package settingspr

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/deps"
	"github.com/CorneeldH/lighthouse/internal/initcmd"
	"github.com/CorneeldH/lighthouse/internal/manifest"
	"github.com/CorneeldH/lighthouse/internal/pins"
	"github.com/CorneeldH/lighthouse/internal/version"
)

// noChanges is how `init --upgrade` ends when it has nothing to write.
const noChanges = "No changes.\n"

// initOptions are the options of every in-process `init --upgrade` of settingspr: no forge, no
// question, no tool run, no host.toml, and nothing written outside the worktree at dir.
func initOptions(d Deps, dir string, out, errOut *bytes.Buffer) initcmd.Options {
	// .git of a linked worktree is a file, so nothing can exist below it.
	nowhere := filepath.Join(dir, ".git", "no-such-dir")
	return initcmd.Options{
		Dir: dir, Upgrade: true, Yes: true, WorktreeOnly: true,
		Packs: d.Packs,
		Deps: deps.Checker{
			LookPath: func(name string) (string, error) { return name, nil },
			Run:      func(string, ...string) error { return nil },
			Home:     nowhere,
		},
		PinEnv: func(root string) pins.Env {
			return pins.Env{
				Root:             root,
				Run:              func(context.Context, string, ...string) (string, error) { return "", nil },
				InstalledPlugins: filepath.Join(nowhere, "installed_plugins.json"),
			}
		},
		HostTOML:    filepath.Join(nowhere, "host.toml"),
		Hostname:    func() (string, error) { return "", errors.New("not asked") },
		TailscaleIP: func() (string, error) { return "", errors.New("not asked") },
		In:          strings.NewReader(""),
		Out:         out,
		Err:         errOut,
	}
}

// runInit runs `init --upgrade` in dir and returns its exit code, stdout and stderr.
func runInit(d Deps, dir string) (code int, out, errOut string) {
	var o, e bytes.Buffer
	code = d.initRun(initOptions(d, dir, &o, &e))
	return code, o.String(), strings.TrimSpace(e.String())
}

// packProof runs `init --upgrade` on the round without a change (spec of #873, *Zelfde pack*):
// only `No changes.` shows that this binary embeds the pack the branch already has. The outcome
// goes into the status cache; a failed proof is a 409.
func packProof(d Deps, repo Repo, r *round) error {
	code, out, errOut := runInit(d, r.loc.wt)
	reason := ""
	switch {
	case code != 0:
		reason = "the pack proof failed: init --upgrade: " + initError(errOut)
	case !strings.HasSuffix(out, noChanges):
		reason = packDiffers(r)
	}
	d.Status.update(repo.Slug, func(c *Cached) { c.PackOK, c.PackReason = reason == "", reason })
	if reason != "" {
		return errorf(http.StatusConflict, "%s", reason)
	}
	return nil
}

// packDiffers says that the pack of this binary differs from the round's, with the version
// origin/<default> carries when it can be read.
func packDiffers(r *round) string {
	theirs := ""
	if v, err := manifest.OriginVersion(r.main.ctx, r.main.run, r.loc.root, r.loc.defaultBranch); err == nil {
		theirs = fmt.Sprintf(" (version %s on origin/%s)", v, r.loc.defaultBranch)
	}
	return fmt.Sprintf("the pack of this lighthouse (version %s) differs from the pack of the repository%s; upgrade the repository first (/lighthouse-upgrade)", version.String(), theirs)
}

// initError is the error of a failed init run: its `lighthouse init:` lines, without the notes
// and warnings around them; all of errOut when it has none.
func initError(errOut string) string {
	var lines []string
	for _, line := range strings.Split(errOut, "\n") {
		if msg, ok := strings.CutPrefix(line, "lighthouse init: "); ok {
			lines = append(lines, msg)
		}
	}
	if len(lines) == 0 {
		return errOut
	}
	return strings.Join(lines, "; ")
}
