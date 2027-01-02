package cli

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/gitpath"
	"github.com/CorneeldH/lighthouse/internal/levels"
	"github.com/CorneeldH/lighthouse/internal/secretscan"
	"github.com/CorneeldH/lighthouse/internal/vulnscan"
)

// vsCouldNotCheck says COULD NOT CHECK in the shape of the vuln-scan gate, with prefix ("pre-push" or
// "vuln-scan"), and blocks: a scan that cannot run never lets a push or a CI run through.
func vsCouldNotCheck(prefix string) func(errOut io.Writer, msg string) error {
	return func(errOut io.Writer, msg string) error {
		_, _ = fmt.Fprintf(errOut, "%s: COULD NOT CHECK — %s; that is not a green light [vuln-scan/%s]\n",
			prefix, msg, vulnscan.ReasonScanFailed)
		return &exitError{code: vulnscan.Blocked, err: errSilent}
	}
}

func vsUsage(prefix string) func(cmd *cobra.Command, msg string) error {
	couldNotCheck := vsCouldNotCheck(prefix)
	return func(cmd *cobra.Command, msg string) error { return couldNotCheck(cmd.ErrOrStderr(), msg) }
}

// newVulnScanCommand is the hidden `lighthouse vuln-scan`, which the pre-push hook block of pack/core and CI call.
func newVulnScanCommand() *cobra.Command { return newVulnScanCommandWith(vulnscan.DefaultDeps()) }

func newVulnScanCommandWith(deps vulnscan.Deps) *cobra.Command {
	usage := vsUsage("vuln-scan")
	cmd := scanGateCommand(&cobra.Command{
		Annotations: agentNotes(annJSON, whyParentJSON, annExample, whyParentExample),
		Use:         "vuln-scan",
		Short:       "Block a push or a CI run that adds a vulnerable dependency",
		Hidden:      true,
		Long:        "Exit: 0 go on | 10 blocked (a new advisory, or COULD NOT CHECK).",
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				return usage(cmd, fmt.Sprintf("unknown subcommand %q", args[0]))
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			return usage(cmd, "a subcommand is required (pre-push, range, fixed)")
		},
	}, usage)
	cmd.AddCommand(newVulnScanPrePushCommand(deps), newVulnScanRangeCommand(deps), newVulnScanFixedCommand(deps))
	return cmd
}

func newVulnScanPrePushCommand(deps vulnscan.Deps) *cobra.Command {
	usage := vsUsage("pre-push")
	return scanGateCommand(&cobra.Command{
		Use:         "pre-push <remote> <url>",
		Annotations: agentNotes(annStdin, "payload", annJSON, whyPrePushJSON),
		Short:       "The pre-push hook: ref lines on stdin, as git gives them",
		Long: "The pre-push hook: ref lines on stdin, as git gives them.\n\n" +
			"Exit: 0 go on, also when the gate is off | 10 blocked: a new advisory, wrong usage or COULD NOT\n" +
			"CHECK.",
		Example: "  printf 'refs/heads/b %s refs/heads/b %040d\\n' \"$(git rev-parse HEAD)\" 0 |\n" +
			"    lighthouse vuln-scan pre-push origin \"$(git remote get-url origin)\"",
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) != 2 {
				return usage(cmd, fmt.Sprintf("pre-push expects <remote> <url>, got %d arguments", len(args)))
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			return scanGateRun(cmd, vsCouldNotCheck("pre-push"), func(in io.Reader, errOut io.Writer) (int, error) {
				return vulnPrePush(cmd.Context(), deps, args[0], in, errOut)
			})
		},
	}, usage)
}

func newVulnScanRangeCommand(deps vulnscan.Deps) *cobra.Command {
	usage := vsUsage("vuln-scan")
	var acceptRef string
	cmd := scanGateCommand(&cobra.Command{
		Annotations: agentNotes(annJSON, "a CI step: the job reads the exit code and the report is for the log", annExit, whyParentExit),
		Example:     "  lighthouse vuln-scan range \"$BASE\" \"$HEAD\" --accept-ref \"origin/$DEFAULT\"",
		Use:         "range <base> <head> --accept-ref <ref>",
		Short:       "CI: what <head> adds to <base>, with the accept list of <ref> (the default branch)",
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) != 2 {
				return usage(cmd, fmt.Sprintf("range expects <base> <head>, got %d arguments", len(args)))
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if acceptRef == "" {
				return usage(cmd, "range needs --accept-ref <ref>, the tip of the default branch, never <base>")
			}
			return scanGateRun(cmd, vsCouldNotCheck("vuln-scan"), func(_ io.Reader, errOut io.Writer) (int, error) {
				return vulnRange(cmd.Context(), deps, args[0], args[1], acceptRef, errOut)
			})
		},
	}, usage)
	cmd.Flags().StringVar(&acceptRef, "accept-ref", "", "the ref whose lighthouse.toml holds the accept list and exclude")
	return cmd
}

// vsFixedCouldNotCheck says COULD NOT CHECK in the shape of `vuln-scan fixed` and exits with the blocking code: a
// job that reads the fixes never takes a scan that could not run for "no fix".
func vsFixedCouldNotCheck(errOut io.Writer, msg string) error {
	_, _ = fmt.Fprintln(errOut, vulnscan.CouldNotCheckFixed+msg)
	return &exitError{code: vulnscan.Blocked, err: errSilent}
}

func newVulnScanFixedCommand(deps vulnscan.Deps) *cobra.Command {
	usage := func(cmd *cobra.Command, msg string) error { return vsFixedCouldNotCheck(cmd.ErrOrStderr(), msg) }
	var acceptRef string
	cmd := scanGateCommand(&cobra.Command{
		Annotations: agentNotes(annJSON, "a CI step: the job reads the fixes: lines on stdout, the report is for the log"),
		Example:     "  lighthouse vuln-scan fixed \"$BASE\" \"$HEAD\" --accept-ref \"origin/$DEFAULT\"",
		Use:         "fixed <base> <head> --accept-ref <ref>",
		Short:       "CI: the advisories <head> removes from the merge-base with <base>, as fixes: lines",
		Long: "Stdout: `fixes: none`, or one `fixes: <advisory-id> <package> <lockfile>` line per fix.\n\n" +
			"Exit: 0 | 10 COULD NOT CHECK (no osv-scanner, a scan error, wrong usage).",
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) != 2 {
				return usage(cmd, fmt.Sprintf("fixed expects <base> <head>, got %d arguments", len(args)))
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if acceptRef == "" {
				return usage(cmd, "fixed needs --accept-ref <ref>, the tip of the default branch, never <base>")
			}
			return scanGateRun(cmd, vsFixedCouldNotCheck, func(_ io.Reader, errOut io.Writer) (int, error) {
				return vulnFixed(cmd.Context(), deps, args[0], args[1], acceptRef, cmd.OutOrStdout(), errOut)
			})
		},
	}, usage)
	cmd.Flags().StringVar(&acceptRef, "accept-ref", "", "the ref whose lighthouse.toml holds the exclude")
	return cmd
}

// vulnFixed prints to out what head removes from the merge-base with base. The component off, on the default branch
// as well, is `fixes: none` like a range without a trigger path.
func vulnFixed(ctx context.Context, deps vulnscan.Deps, base, head, acceptRef string, out, errOut io.Writer) (int, error) {
	toplevel, on, err := vsToplevel()
	if err != nil {
		return 0, err
	}
	if _, err := ssGit(toplevel, "rev-parse", "--verify", "--quiet", acceptRef+"^{commit}"); err != nil {
		return 0, fmt.Errorf("--accept-ref %s is not a commit here; without it the stand and the scope of the PR itself would decide", acceptRef)
	}
	fixed := []vulnscan.Finding(nil)
	if on || vulnscan.OnAt(toplevel, acceptRef) {
		tip, err := ssGit(toplevel, "rev-parse", "--verify", "--quiet", head+"^{commit}")
		if err != nil || tip == "" {
			return 0, fmt.Errorf("head %s is not a commit", head)
		}
		var code int
		if fixed, code = vulnscan.Fixes(ctx, deps, toplevel, base, tip, acceptRef, errOut); code != 0 {
			return code, nil
		}
	}
	_, _ = fmt.Fprintln(out, strings.Join(vulnscan.FixLines(fixed), "\n"))
	return 0, nil
}

// vulnPrePush scans what each ref line of a push adds; the accept list comes from <remote>/<default branch>. A
// <remote> that git gives as a URL becomes the named remote with that URL.
func vulnPrePush(ctx context.Context, deps vulnscan.Deps, remote string, in io.Reader, errOut io.Writer) (int, error) {
	toplevel, on, err := vsToplevel()
	if err != nil {
		return 0, err
	}
	def, err := vsDefaultBranch()
	if err != nil {
		return 0, err
	}
	acceptRef := vsRemoteName(toplevel, remote) + "/" + def
	if !on && !vulnscan.OnAt(toplevel, acceptRef) {
		return 0, nil
	}
	lines, err := secretscan.ParseRefLines(in)
	if err != nil {
		return 0, fmt.Errorf("could not read the ref lines: %w", err)
	}
	ranges := prePushRanges(toplevel, acceptRef, "refs/heads/"+def, lines)
	return vulnscan.Run(ctx, deps, toplevel, ranges, acceptRef, vsToday(), "pre-push", errOut), nil
}

// prePushRanges gives a range per ref line that sends commits; deletions and entire refs do not count. The base is
// the merge-base with the remote sha when that commit is local, otherwise with remoteDefault, otherwise with
// localDefault (a URL without a named remote, a remote never fetched). The merge-base with that default ref is always
// a second base, so what a merge of the default branch brings in is not new. localDefault does not count where its
// merge-base is the head itself: the first push of the default branch has no base.
func prePushRanges(toplevel, remoteDefault, localDefault string, lines []secretscan.RefLine) []vulnscan.Range {
	var out []vulnscan.Range
	for _, l := range lines {
		if l.IsDeletion() || l.IsEntire() {
			continue
		}
		defaults := []string{remoteDefault}
		if mb := vsBase(toplevel, l.LocalSHA, localDefault); mb != l.LocalSHA {
			defaults = append(defaults, localDefault)
		}
		out = append(out, vsRange(l.LocalSHA, vsBase(toplevel, l.LocalSHA, append([]string{l.RemoteSHA}, defaults...)...),
			vsBase(toplevel, l.LocalSHA, defaults...)))
	}
	return out
}

// vsRemoteName is remote itself when it names a remote, otherwise the first remote whose fetch or push URL is remote
// (git gives the hook the URL of `git push <url>`); remote unchanged when none matches.
func vsRemoteName(toplevel, remote string) string {
	out, err := ssGit(toplevel, "remote", "-v")
	if err != nil {
		return remote
	}
	byURL := ""
	for _, line := range strings.Split(out, "\n") {
		// "<name>\t<url> (fetch)": the URL may hold spaces, so split on the tab, not on whitespace.
		name, rest, ok := strings.Cut(line, "\t")
		if !ok {
			continue
		}
		if name == remote {
			return remote
		}
		url := strings.TrimSuffix(strings.TrimSuffix(rest, " (fetch)"), " (push)")
		if url == remote && byURL == "" {
			byURL = name
		}
	}
	if byURL != "" {
		return byURL
	}
	return remote
}

// vsRange is the range from base to head with defaultBase as second base; without a base there is none.
func vsRange(head, base, defaultBase string) vulnscan.Range {
	if base == "" {
		defaultBase = ""
	}
	return vulnscan.Range{Base: base, DefaultBase: defaultBase, Head: head}
}

// vulnRange scans what head adds to base in CI. A base that is no commit (a new branch, a force-push) falls back to
// the merge-base with acceptRef. The merge-base with acceptRef is also a second base, except when it is head itself:
// then this run is the push to the default branch, whose before is the only base.
func vulnRange(ctx context.Context, deps vulnscan.Deps, base, head, acceptRef string, errOut io.Writer) (int, error) {
	toplevel, on, err := vsToplevel()
	if err != nil || (!on && !vulnscan.OnAt(toplevel, acceptRef)) {
		return 0, err
	}
	tip, err := ssGit(toplevel, "rev-parse", "--verify", "--quiet", head+"^{commit}")
	if err != nil || tip == "" {
		return 0, fmt.Errorf("head %s is not a commit", head)
	}
	defaultBase := vsBase(toplevel, tip, acceptRef)
	if defaultBase == tip {
		defaultBase = ""
	}
	rg := vsRange(tip, vsCIBase(toplevel, tip, base, acceptRef), defaultBase)
	return vulnscan.Run(ctx, deps, toplevel, []vulnscan.Range{rg}, acceptRef, vsToday(), "vuln-scan", errOut), nil
}

// vsCIBase is the base of a CI run. When before is no commit and the fallback to acceptRef gives the pushed tip
// itself (a force-push to the default branch, its first push), there is no base: the run measures, never skips.
func vsCIBase(toplevel, tip, before, acceptRef string) string {
	if b := vsBase(toplevel, tip, before, acceptRef); b != tip {
		return b
	}
	return ""
}

// vsBase is the merge-base of head with the first of candidates that is a local commit sharing history with head;
// "" when there is none.
func vsBase(toplevel, head string, candidates ...string) string {
	for _, c := range candidates {
		if c == "" {
			continue
		}
		if _, err := ssGit(toplevel, "cat-file", "-e", c+"^{commit}"); err != nil {
			continue
		}
		if mb, err := ssGit(toplevel, "merge-base", head, c); err == nil && mb != "" {
			return mb
		}
	}
	return ""
}

// vsToplevel finds the work tree and whether the component vuln-scan is on there. Off means exit 0, silently, only
// when it is off on the default branch as well (vulnscan.OnAt).
func vsToplevel() (string, bool, error) {
	out, err := ssGit(".", "rev-parse", "--show-toplevel")
	toplevel := gitpath.Native(out)
	if err != nil || toplevel == "" {
		return "", false, fmt.Errorf("not inside a work tree")
	}
	installed, _, err := levels.ReadInstalled(toplevel)
	if err != nil {
		return "", false, err
	}
	return toplevel, installed.Stand("vuln-scan") != levels.StandOff, nil
}

func vsDefaultBranch() (string, error) {
	var out, errOut bytes.Buffer
	if code := config.Run([]string{"forge.default_branch"}, &out, &errOut); code != 0 {
		return "", fmt.Errorf("cannot read forge.default_branch: %s", strings.TrimSpace(errOut.String()))
	}
	return strings.TrimSpace(out.String()), nil
}

// vsToday is midnight UTC of today: an accept rule counts through its until date.
func vsToday() time.Time {
	y, m, d := time.Now().UTC().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}
