package cli

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/checkpointscan"
	"github.com/CorneeldH/lighthouse/internal/gitpath"
	"github.com/CorneeldH/lighthouse/internal/levels"
	"github.com/CorneeldH/lighthouse/internal/secretscan"
)

// ssBlocked is the one exit code of `secret-scan pre-push` that blocks a push. The hook block reads every other
// non-zero code as a binary that does not know the subcommand.
const ssBlocked = 10

// prePushDeps is what `secret-scan pre-push` reaches outside the repository for; tests pass fakes.
type prePushDeps struct {
	lookGitleaks       func() (string, error)
	runGitleaksVersion func() (string, error)
	runBounded         func(argv []string, limits checkpointscan.Limits, cwd string) (checkpointscan.Run, error)
}

func defaultPrePushDeps() prePushDeps {
	return prePushDeps{
		lookGitleaks: func() (string, error) { return exec.LookPath("gitleaks") },
		runGitleaksVersion: func() (string, error) {
			out, err := exec.Command("gitleaks", "version").Output()
			return string(out), err
		},
		runBounded: checkpointscan.RunBounded,
	}
}

// ssCouldNotCheck says COULD NOT CHECK and blocks: a scan that cannot run never lets a push through.
func ssCouldNotCheck(errOut io.Writer, msg string) error {
	_, _ = fmt.Fprintf(errOut, "pre-push: COULD NOT CHECK — %s\n", msg)
	return &exitError{code: ssBlocked, err: errSilent}
}

func ssUsage(cmd *cobra.Command, msg string) error { return ssCouldNotCheck(cmd.ErrOrStderr(), msg) }

// scanGateRun runs fn and makes its result the exit code of cmd: any error, a panic included, goes to couldNotCheck,
// which says COULD NOT CHECK and returns the blocking exit. The scan subcommands of the pre-push hook block share it.
// With rec the run goes to the run logbook; nil records nothing.
func scanGateRun(cmd *cobra.Command, couldNotCheck func(errOut io.Writer, msg string) error, rec *gateRecorder, fn func(in io.Reader, errOut io.Writer) (int, error)) (err error) {
	errOut := cmd.ErrOrStderr()
	run := rec.start(errOut)
	// run.end is deferred first, so it runs last: after a panic is recovered.
	defer run.end()
	defer func() {
		if r := recover(); r != nil {
			err = couldNotCheck(errOut, fmt.Sprintf("panic: %v", r))
		}
	}()
	code, ferr := fn(cmd.InOrStdin(), run.errOut)
	run.result(code, ferr)
	if ferr != nil {
		return couldNotCheck(errOut, ferr.Error())
	}
	if code != 0 {
		return &exitError{code: code}
	}
	return nil
}

// scanGateCommand sends the flag errors of cmd to usage, so a wrong call blocks instead of exiting 1.
func scanGateCommand(cmd *cobra.Command, usage func(cmd *cobra.Command, msg string) error) *cobra.Command {
	cmd.SetFlagErrorFunc(func(c *cobra.Command, err error) error { return usage(c, err.Error()) })
	return cmd
}

// newSecretScanCommand is the hidden `lighthouse secret-scan`, which the pre-push hook block of pack/core calls.
func newSecretScanCommand() *cobra.Command { return newSecretScanCommandWith(defaultPrePushDeps()) }

func newSecretScanCommandWith(deps prePushDeps) *cobra.Command {
	cmd := scanGateCommand(&cobra.Command{
		Annotations: agentNotes(annJSON, whyParentJSON, annExample, whyParentExample),
		Use:         gateSecretScan,
		Short:       "Scan what a push sends for secrets (for the pre-push hook)",
		Hidden:      true,
		Long:        "Exit: 0 go on | 10 blocked (a finding, an entire rule, or COULD NOT CHECK).",
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				return ssUsage(cmd, fmt.Sprintf("unknown subcommand %q", args[0]))
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			return ssUsage(cmd, "a subcommand is required (pre-push)")
		},
	}, ssUsage)
	cmd.AddCommand(newSecretScanPrePushCommand(deps))
	return cmd
}

func newSecretScanPrePushCommand(deps prePushDeps) *cobra.Command {
	return scanGateCommand(&cobra.Command{
		Use:         "pre-push <remote> <url>",
		Annotations: agentNotes(annStdin, "payload", annJSON, whyPrePushJSON),
		Short:       "The pre-push hook: ref lines on stdin, as git gives them",
		Long: "The pre-push hook: ref lines on stdin, as git gives them.\n\n" +
			"Exit: 0 go on, also when the gate is off | 10 blocked: a finding, an entire rule, wrong usage or\n" +
			"COULD NOT CHECK.",
		Example: "  printf 'refs/heads/b %s refs/heads/b %040d\\n' \"$(git rev-parse HEAD)\" 0 |\n" +
			"    lighthouse secret-scan pre-push origin \"$(git remote get-url origin)\"",
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) != 2 {
				return ssUsage(cmd, fmt.Sprintf("pre-push expects <remote> <url>, got %d arguments", len(args)))
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			rec := newGateRecorder(gateSecretScan, ssBlocked)
			return scanGateRun(cmd, ssCouldNotCheck, rec, func(in io.Reader, errOut io.Writer) (int, error) {
				return prePush(deps, rec, args[0], args[1], in, errOut)
			})
		},
	}, ssUsage)
}

// ssGit runs git in dir and returns its trimmed stdout.
func ssGit(dir string, args ...string) (string, error) {
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).Output()
	return strings.TrimSpace(string(out)), err
}

// secretScanStart finds the work tree and decides on the stand of secret-scan in components.toml whether pre-push
// is done already: exit 0 without output when the gate is not on, exit 10 when the work tree or the file cannot be
// read. The pre-push block is shared with vuln-scan, so it runs also when only that gate is on: this subcommand
// sets its own component aside.
func secretScanStart(rec *gateRecorder, errOut io.Writer) (toplevel string, code int, done bool) {
	out, err := ssGit(".", "rev-parse", "--show-toplevel")
	toplevel = gitpath.Native(out)
	if err != nil || toplevel == "" {
		_, _ = fmt.Fprintf(errOut, "pre-push: COULD NOT CHECK — not inside a work tree.\n")
		return "", ssBlocked, true
	}
	installed, _, err := levels.ReadInstalled(toplevel)
	if err != nil {
		_, _ = fmt.Fprintf(errOut, "pre-push: COULD NOT CHECK — could not read %s: %v\n", levels.InstalledPath, err)
		return "", ssBlocked, true
	}
	off := installed.Stand(gateSecretScan) != levels.StandOn
	if off {
		rec.off()
	}
	return toplevel, 0, off
}

// prePush is the Go port of the former pre-push shell script of this repository, in its order and with its
// messages; a block of that script (exit 1) is exit 10 here.
func prePush(deps prePushDeps, rec *gateRecorder, remote, url string, in io.Reader, errOut io.Writer) (int, error) {
	say := func(format string, a ...any) { _, _ = fmt.Fprintf(errOut, format, a...) }
	couldNotCheck := func(msg string) (int, error) {
		say("pre-push: COULD NOT CHECK — %s\n", msg)
		return ssBlocked, nil
	}

	toplevel, code, done := secretScanStart(rec, errOut)
	if done {
		return code, nil
	}
	settings, err := checkpointscan.ReadEntireSettings(toplevel)
	if err != nil {
		say("%s: COULD NOT CHECK — %v\n", ckPrefix, err)
		return couldNotCheck(fmt.Sprintf("could not read %s/.entire/settings*.json.", toplevel))
	}
	if settings.SelfPush {
		say("pre-push: BLOCKED — entire may push checkpoints by itself here.\n" +
			"          It does so with 'git push --no-verify', past this scan (#194).\n" +
			"          Set strategy_options.push_sessions to false in .entire/settings.json.\n")
		return ssBlocked, nil
	}

	lines, err := secretscan.ParseRefLines(in)
	if err != nil {
		return couldNotCheck(fmt.Sprintf("could not read the ref lines: %v", err))
	}
	hasCommit := func(sha string) bool {
		_, err := ssGit(toplevel, "cat-file", "-e", sha+"^{commit}")
		return err == nil
	}
	route, err := secretscan.Classify(lines, checkpointscan.IsCheckpointRemote(settings, remote, url), remote, url, hasCommit)
	var blocked *secretscan.Blocked
	if errors.As(err, &blocked) {
		say("%s\n", blocked.Msg)
		return ssBlocked, nil
	}
	if err != nil {
		return 0, err
	}
	refs := len(route.Checkpoints) + len(route.Tips)
	if refs == 0 {
		return 0, nil
	}

	gitleaks, err := deps.lookGitleaks()
	if err != nil {
		say("pre-push: gitleaks is not installed, so this push cannot be scanned for secrets.\n"+
			"          install: https://github.com/gitleaks/gitleaks#installing (CI pins %s)\n", secretscan.GitleaksVersion)
		return couldNotCheck(fmt.Sprintf("refusing to push %d ref(s) to '%s' (%s).", refs, remote, url))
	}
	version, err := deps.runGitleaksVersion()
	if err != nil {
		return couldNotCheck(fmt.Sprintf("'gitleaks version' failed: %v; %s is pinned", err, secretscan.GitleaksVersion))
	}
	if err := secretscan.CheckVersion(version); err != nil {
		return couldNotCheck(err.Error())
	}

	cfg, cleanup, err := secretscan.ConfigPath(toplevel)
	if err != nil {
		return couldNotCheck(fmt.Sprintf("cannot use the gitleaks config: %v", err))
	}
	defer cleanup()

	if len(route.Checkpoints) > 0 {
		var buf bytes.Buffer
		rc, err := runScan(remote, cfg, false, false, route.Checkpoints, &buf, &buf)
		if err != nil {
			_, _ = fmt.Fprintf(&buf, "%s: COULD NOT CHECK — %v\n", ckPrefix, err)
			rc = 2
		}
		out := strings.TrimRight(buf.String(), "\n")
		if rc != 0 {
			return ssBlock(errOut, rc, "checkpoints", out, nil), nil
		}
		sayNoCeiling(errOut, out)
	}

	if len(route.Tips) > 0 {
		logOpts := strings.Join(append(append([]string{}, route.Tips...), route.Excludes...), " ")
		exclusion, err := checkpointscan.RemoteExclusion(toplevel, remote)
		if err != nil {
			return couldNotCheck(fmt.Sprintf("could not read the URLs of remote '%s'.", remote))
		}
		if len(exclusion) > 0 {
			logOpts += " --not " + strings.Join(exclusion, " ")
		}
		argv := []string{gitleaks, "git", toplevel, "--log-opts=" + logOpts, "--config", cfg,
			"--no-banner", "--redact", "--exit-code", "1"}
		rc, out := boundedGitleaks(deps, argv)
		if rc != 0 {
			return ssBlock(errOut, rc, "commits", out, route.Labels), nil
		}
		sayNoCeiling(errOut, out)
	}
	return 0, nil
}

// boundedGitleaks runs argv bounded and returns what `lighthouse checkpoint-scan run-bounded` returned to the
// shell hook: rc 0 or 1 from gitleaks, 2 for a ceiling hit or any failure, and its output with the trailing
// newlines dropped, as `$(...)` drops them.
func boundedGitleaks(deps prePushDeps, argv []string) (int, string) {
	var buf bytes.Buffer
	rc := 2
	limits, err := checkpointscan.LoadLimits()
	if err == nil {
		var run checkpointscan.Run
		run, err = deps.runBounded(argv, limits, "")
		if err == nil {
			buf.WriteString(run.Output)
			switch {
			case run.CeilingHit:
				_, _ = fmt.Fprintf(&buf, "%s: ABORTED at memory ceiling (%s); raise host.scan_memory_max\n", ckPrefix, limits.MemoryMax)
			case run.ReturnCode == 0 || run.ReturnCode == 1:
				rc = run.ReturnCode
			default:
				err = fmt.Errorf("%s exited %d", filepath.Base(argv[0]), run.ReturnCode)
			}
		}
	}
	if err != nil {
		_, _ = fmt.Fprintf(&buf, "%s: COULD NOT CHECK — %v\n", ckPrefix, err)
	}
	return rc, strings.TrimRight(buf.String(), "\n")
}

// sayNoCeiling passes on, from a scan that passed, only the lines that say why it had no memory ceiling.
func sayNoCeiling(errOut io.Writer, out string) {
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, ckPrefix+": no memory ceiling") {
			_, _ = fmt.Fprintln(errOut, line)
		}
	}
}

// ssBlock reports a scan that did not pass and returns the exit code: rc 1 is a finding (or gitleaks failing the
// way it fails on findings), any other rc a scan that did not complete.
func ssBlock(errOut io.Writer, rc int, what, out string, labels []string) int {
	say := func(s string) { _, _ = io.WriteString(errOut, s+"\n") }
	switch {
	case rc == 1:
		say("pre-push: BLOCKED — gitleaks found a secret (or could not scan) in the " + what + " this push sends:")
		for _, l := range labels {
			say("          " + l)
		}
		say(out)
		say("          Rotate the secret, then rewrite the commit or drop the checkpoint before pushing.")
		say("          A false positive belongs in .gitleaks.toml, so CI agrees with this hook.")
	case strings.HasPrefix(out, "pre-push: BLOCKED"):
		// A refusal of the scan's own (the bulk volume): it says what to do.
		say(out)
	default:
		say("pre-push: BLOCKED — the scan did not complete:")
		say(out)
	}
	return ssBlocked
}
