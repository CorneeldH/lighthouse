package evidence

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/deadline"
)

const (
	// evidenceRemoteRef is the remote-tracking ref of the screenshot branch on origin.
	evidenceRemoteRef = "refs/remotes/origin/lighthouse-evidence"
	// evidenceFetchSpec fetches only that branch, forced: the remote tip decides, not a stale ref.
	evidenceFetchSpec = "+refs/heads/lighthouse-evidence:" + evidenceRemoteRef
	// trailerKey is the trailer `evidence publish` writes with the Command cell.
	trailerKey = "Evidence-Command:"
	// gitTimeout bounds one git call of the provenance check.
	gitTimeout = 120 * time.Second
)

// provenance checks the commit of a screenshot link against origin/lighthouse-evidence. The branch
// is fetched once per run, on the first check; a failed fetch makes every check Unmeasurable.
type provenance struct {
	cwd      string
	fetched  bool
	fetchErr string
}

// gitOutput runs git in cwd without a prompt and returns stdout, or an error with stderr.
func gitOutput(cwd string, args ...string) ([]byte, error) {
	return gitEnvOutput(cwd, nil, args...)
}

// gitEnvOutput is gitOutput with env on top of the environment.
func gitEnvOutput(cwd string, env []string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), gitTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", cwd}, args...)...)
	cmd.Env = append(append(append(os.Environ(), subEnv...), "GIT_TERMINAL_PROMPT=0"), env...)
	deadline.InOwnGroup(cmd)
	cmd.Cancel = func() error { deadline.KillGroup(cmd); return nil }
	cmd.WaitDelay = probeWaitDelay
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return out, fmt.Errorf("%w: %s", err, msg)
		}
		return out, err
	}
	return out, nil
}

// fetch fetches the branch on the first call and remembers the outcome.
func (p *provenance) fetch() string {
	if !p.fetched {
		p.fetched = true
		if _, err := gitOutput(p.cwd, "fetch", "--quiet", "--no-tags", "origin", evidenceFetchSpec); err != nil {
			p.fetchErr = "cannot fetch origin/lighthouse-evidence: " + oneLine(err.Error())
		}
	}
	return p.fetchErr
}

// oneLine joins the lines of text with "; ".
func oneLine(text string) string {
	return strings.Join(strings.FieldsFunc(text, func(r rune) bool { return r == '\n' || r == '\r' }), "; ")
}

// check is ("", "") when sha is on origin/lighthouse-evidence, adds or changes path itself and
// carries an Evidence-Command trailer equal (as argv) to command; otherwise the outcome and the
// step that failed: Unmeasurable when the branch cannot be fetched, Invalid for the rest.
func (p *provenance) check(sha, path, command string) (outcome, reason string) {
	if reason := p.fetch(); reason != "" {
		return Unmeasurable, reason
	}
	for _, step := range []func(string, string, string) string{p.onBranch, p.addsPath, p.sameCommand} {
		if reason := step(sha, path, command); reason != "" {
			return Invalid, reason
		}
	}
	return "", ""
}

// onBranch is "" when sha is an ancestor of (or is) the fetched branch tip.
func (p *provenance) onBranch(sha, _, _ string) string {
	if _, err := gitOutput(p.cwd, "merge-base", "--is-ancestor", sha, evidenceRemoteRef); err != nil {
		return "screenshot commit " + sha + " is not on origin/lighthouse-evidence"
	}
	return ""
}

// addsPath is "" when the commit itself adds or modifies path; a root commit counts against the
// empty tree.
func (p *provenance) addsPath(sha, path, _ string) string {
	out, err := gitOutput(p.cwd, "-c", "core.quotePath=false", "diff-tree", "--root", "--no-commit-id",
		"--name-only", "-r", "-z", "--diff-filter=AM", sha)
	if err == nil && slices.Contains(strings.Split(string(out), "\x00"), path) {
		return ""
	}
	return "screenshot commit " + sha + " does not add or change " + path
}

// sameCommand is "" when the Evidence-Command trailer of the commit splits to the argv of command.
func (p *provenance) sameCommand(sha, _, command string) string {
	out, err := gitOutput(p.cwd, "show", "-s", "--format=%B", sha)
	if err != nil {
		return "cannot read the message of screenshot commit " + sha
	}
	value, err := commandTrailer(string(out))
	if err != nil {
		return "screenshot commit " + sha + " has no Evidence-Command trailer"
	}
	want, reason := SplitCommand(command)
	got, trailerReason := SplitCommand(value)
	if reason != "" || trailerReason != "" || !slices.Equal(want, got) {
		return "the Evidence-Command trailer of screenshot commit " + sha + " is not the Command cell"
	}
	return ""
}

var errNoTrailer = errors.New("no trailer")

// commandTrailer is the value of the last Evidence-Command line of message.
func commandTrailer(message string) (string, error) {
	lines := strings.Split(message, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if value, ok := strings.CutPrefix(strings.TrimSpace(lines[i]), trailerKey); ok {
			return strings.TrimSpace(value), nil
		}
	}
	return "", errNoTrailer
}
