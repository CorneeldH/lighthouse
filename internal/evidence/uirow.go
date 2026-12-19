package evidence

import (
	"fmt"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/prbody"
)

// rowContext is what a row of Run needs beyond the row itself: the issue and forge repo an image
// link must name, the provenance check of the run, the UI setup (nil under --before-pr) and the
// UI form, read at most once.
type rowContext struct {
	issue int
	repo  prbody.Repo
	prov  *provenance
	setup *setupState
	ui    uiFunc
}

// newRowContext builds the context of one run from the loaded configuration.
func newRowContext(c *config.Config, issue int, cwd string, beforePR bool) (*rowContext, error) {
	repo, err := forgeRepo(c)
	if err != nil {
		return nil, err
	}
	rc := &rowContext{issue: issue, repo: repo, prov: &provenance{cwd: cwd}, ui: memoUI(loadUI)}
	if !beforePR {
		rc.setup = &setupState{cwd: cwd}
	}
	return rc, nil
}

// forgeRepo is the forge repo of `[forge]`: kind, repo and host.
func forgeRepo(c *config.Config) (prbody.Repo, error) {
	var repo prbody.Repo
	for _, f := range []struct {
		key string
		dst *string
	}{{"forge.kind", &repo.Kind}, {"forge.repo", &repo.Slug}, {"forge.host", &repo.Host}} {
		v, err := optionalString(c, f.key)
		if err != nil {
			return prbody.Repo{}, err
		}
		*f.dst = v
	}
	return repo, nil
}

// memoUI calls load once and returns its answer every time.
func memoUI(load uiFunc) uiFunc {
	var (
		done bool
		cfg  *uiConfig
		err  error
	)
	return func() (*uiConfig, error) {
		if !done {
			done = true
			cfg, err = load()
		}
		return cfg, err
	}
}

// prepare applies the rules of the UI form to a row inside the allowlist, before it runs: the
// image part belongs to a UI row and needs provenance, and a UI row needs its setup. A non-empty
// outcome ends the row. A nil rc (RunRow) cannot check an image part.
func (rc *rowContext) prepare(row prbody.Row, argv []string) (string, string, error) {
	_, _, link, hasImage := prbody.SplitImage(row.Result)
	if rc == nil {
		if hasImage {
			return Unmeasurable, "cannot check the image part outside evidence run", nil
		}
		return "", "", nil
	}
	builtIn, err := checkBuiltIn(argv, configTestDir)
	if err != nil {
		return "", "", err
	}
	isUI, err := rc.isUIRow(argv, builtIn, hasImage)
	if err != nil {
		return "", "", err
	}
	if hasImage {
		if outcome, detail, err := rc.checkImage(row, link, isUI); err != nil || outcome != "" {
			return outcome, detail, err
		}
	}
	if !isUI || rc.setup == nil {
		return "", "", nil
	}
	return rc.ensureSetup()
}

// isUIRow is true for a row the UI form allows: builtIn is the refusal of the built-in forms
// ("" when they allow the cell, which can still be a UI row, ui_test_dir under tests/). A config
// that cannot be read changes nothing, except for an image part.
func (rc *rowContext) isUIRow(argv []string, builtIn string, hasImage bool) (bool, error) {
	if builtIn != "" {
		return true, nil // inside the allowlist only through the UI form
	}
	cfg, err := rc.ui()
	if err != nil {
		if hasImage {
			return false, err
		}
		return false, nil
	}
	if cfg == nil {
		return false, nil
	}
	_, isUI := cfg.match(argv)
	return isUI, nil
}

// checkImage is "" when the image part of a row has a valid link with provenance.
func (rc *rowContext) checkImage(row prbody.Row, link string, isUI bool) (string, string, error) {
	if !isUI {
		cfg, err := rc.ui()
		if err != nil {
			return "", "", err
		}
		if cfg == nil {
			return Invalid, "image part without evidence.ui_command", nil
		}
		return Invalid, "image part on a row that is not the UI form", nil
	}
	if rc.repo.Slug == "" {
		return Unmeasurable, "cannot check the image link: no forge.repo", nil
	}
	sha, path, reason := prbody.ParseImageLink(link, rc.repo, rc.issue)
	if reason != "" {
		return Invalid, "image link: " + reason, nil
	}
	outcome, reason := rc.prov.check(sha, path, row.Command)
	return outcome, reason, nil
}

// ensureSetup runs the UI setup once and turns its failure into Unmeasurable.
func (rc *rowContext) ensureSetup() (string, string, error) {
	cfg, err := rc.ui()
	if err != nil || cfg == nil {
		return "", "", err
	}
	if reason := rc.setup.ensure(cfg.Setup); reason != "" {
		return Unmeasurable, reason, nil
	}
	return "", "", nil
}

// setupState runs `evidence.ui_setup` once per run, before the first UI row, and remembers why it
// failed.
type setupState struct {
	cwd    string
	done   bool
	reason string
}

// ensure runs setup on the first call; the reason is "" when every command exited 0.
func (s *setupState) ensure(setup [][]string) string {
	if !s.done {
		s.done = true
		s.reason = runSetup(setup, s.cwd)
	}
	return s.reason
}

// runSetup runs each command as argv, without a shell, in order, under setupTimeout and the
// output limit, and stops at the first that fails. No commands is a failure: the UI test would
// run unprepared.
func runSetup(setup [][]string, cwd string) string {
	if len(setup) == 0 {
		return "evidence.ui_setup is empty: the UI test is not prepared"
	}
	for _, argv := range setup {
		name := "ui_setup `" + strings.Join(argv, " ") + "`: "
		got := runCapped(argv, cwd, setupTimeout)
		if got.reason != "" {
			return name + got.reason
		}
		if got.code != 0 {
			return name + fmt.Sprintf("exit code %d", got.code)
		}
	}
	return ""
}
