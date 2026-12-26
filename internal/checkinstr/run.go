// Package checkinstr is `lighthouse check-instructions`: the generic deterministic checks over
// the instruction layer of a repo, 1, 2, 3, 4, 5, 7, 8, 10, 11, 14 and 15. The numbers come from
// the source; 6, 9, 12 and 13 are project-specific and are not in here.
//
// Output contract, three outcomes and not two:
//
//	ok       the check measured and found nothing
//	FAIL     the check measured and found something -> exit 1
//	SKIPPED  the check could not measure here. Exit 0, but loud: the absence of a signal is
//	         not a negative result.
//
// If the command as a whole cannot measure (no repo root, broken lighthouse.toml), then
// `check-instructions: COULD NOT CHECK — <reason>` on stderr and exit 3.
package checkinstr

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/config"
)

const (
	ceilingKey = "project.instructions_word_ceiling"
	mirrorKey  = "paths.mirror_exceptions"
)

// CouldNotCheck prints why the command as a whole cannot measure and returns its exit code, 3.
func CouldNotCheck(errOut io.Writer, reason string) int {
	_, _ = fmt.Fprintf(errOut, "check-instructions: COULD NOT CHECK — %s\n", reason)
	return couldNotCheck
}

// couldNotCheck is the exit code of a command that cannot measure.
const couldNotCheck = 3

// repo is what every check reads: the paths and the two config values.
type repo struct {
	root         string
	claudeSkills string
	agentsSkills string
	personal     string
	ceiling      int
	// mirrorExceptions is the absolute path of `[paths] mirror_exceptions`, "" when not set.
	mirrorExceptions string
}

// report prints the outcome lines and counts the findings.
type report struct {
	out      io.Writer
	findings int
	// failures and skips keep every FAIL and SKIPPED message, for Collect. A failure holds its
	// detail lines behind a newline.
	failures, skips []string
}

func (r *report) ok(msg string) { _, _ = fmt.Fprintf(r.out, "ok    %s\n", msg) }

func (r *report) skip(msg string) {
	r.skips = append(r.skips, msg)
	_, _ = fmt.Fprintf(r.out, "SKIPPED  %s\n", msg)
}

func (r *report) fail(msg string) {
	_, _ = fmt.Fprintf(r.out, "FAIL  %s\n", msg)
	r.findings++
	r.failures = append(r.failures, msg)
}

// line prints text as is: the detail under a FAIL.
func (r *report) line(text string) {
	_, _ = io.WriteString(r.out, text)
	if n := len(r.failures); n > 0 {
		r.failures[n-1] += "\n" + strings.TrimSuffix(text, "\n")
	}
}

// Result is what Collect measured: the FAIL messages (a detail follows the head behind a newline),
// the SKIPPED messages, and, when the exit is 3, why the check could not run.
type Result struct {
	Findings []string
	Skipped  []string
	Reason   string
}

// Run runs checks 1, 2, 3, 11, 4, 5, 7, 8, 14, 15 and 10, in that order, on the repo at root.
// personal is the directory of the personal skills (check 5). Exit 1 on at least one FAIL,
// 2 when the repo cannot be measured at all.
func Run(root, personal string, out, errOut io.Writer) int {
	res, code := runSteps(root, personal, out, errOut)
	if code == couldNotCheck {
		return CouldNotCheck(errOut, res.Reason)
	}
	return code
}

// Collect runs the same checks as Run and returns what they found instead of printing it. On
// exit 3 it writes the COULD NOT CHECK line to errOut, as Run does, and the reason is in Reason.
func Collect(root, personal string, errOut io.Writer) (Result, int) {
	res, code := runSteps(root, personal, io.Discard, errOut)
	if code == couldNotCheck {
		CouldNotCheck(errOut, res.Reason)
	}
	return res, code
}

// runSteps is the one list of checks behind Run and Collect. It never prints the COULD NOT CHECK
// line; the reason is in the Result.
func runSteps(root, personal string, out, errOut io.Writer) (Result, int) {
	rp, reason := openRepo(root, personal)
	if reason != "" {
		return Result{Reason: reason}, couldNotCheck
	}
	r := &report{out: out}
	checkDuplicateName(rp, r)
	checkByteIdentical(rp, r)
	checkMirror(rp, r)
	checkMirrorContent(rp, r, errOut)
	checkOverlap(rp, r)
	checkShadow(rp, r)
	checkScoping(rp, r)
	checkPairing(rp, r)
	checkHookNames(rp, r)
	checkLists(rp, r)
	checkSize(rp, r)
	res := Result{Findings: r.failures, Skipped: r.skips}
	if r.findings > 0 {
		_, _ = fmt.Fprintf(out, "\n%d finding(s).\n", r.findings)
		return res, 1
	}
	return res, 0
}

// PrintMirrorExceptions prints the current mirror differences in the form of
// `[paths] mirror_exceptions` (exit 0). When git could not compare a pair it prints what it
// had, then `SKIPPED  diff could not compare a skill pair` on stderr, and exits 4.
func PrintMirrorExceptions(root string, out, errOut io.Writer) int {
	rp, code := open(root, "", errOut)
	if code != 0 {
		return code
	}
	diffs, err := mirrorDifferences(rp, errOut)
	_, _ = io.WriteString(out, diffs)
	if err != nil {
		_, _ = io.WriteString(errOut, "SKIPPED  diff could not compare a skill pair\n")
		return 4
	}
	return 0
}

// open is openRepo that prints the reason and returns the exit code 3.
func open(root, personal string, errOut io.Writer) (*repo, int) {
	rp, reason := openRepo(root, personal)
	if reason != "" {
		return nil, CouldNotCheck(errOut, reason)
	}
	return rp, 0
}

// openRepo checks the root and reads both config values before any output: every outcome after a
// broken config would rest on a guess. A non-empty reason says why the repo cannot be measured.
func openRepo(root, personal string) (rp *repo, reason string) {
	if !isDir(root) {
		return nil, fmt.Sprintf("repository root '%s' is not a directory", root)
	}
	rp = &repo{
		root:         root,
		claudeSkills: root + "/.claude/skills",
		agentsSkills: root + "/.agents/skills",
		personal:     personal,
	}
	path := os.Getenv("LIGHTHOUSE_TOML")
	if path == "" {
		path = strings.TrimRight(root, "/") + "/lighthouse.toml"
	}
	c, err := config.Load(path)
	if err != nil {
		return nil, "config: " + err.Error()
	}
	ceiling, _, err := configValue(c, ceilingKey)
	if err != nil {
		return nil, "config: " + err.Error()
	}
	if rp.ceiling, err = strconv.Atoi(ceiling); err != nil {
		return nil, fmt.Sprintf("config: %s is %q, not a whole number", ceilingKey, ceiling)
	}
	mirror, set, err := configValue(c, mirrorKey)
	if err != nil {
		return nil, "config: " + err.Error()
	}
	if set {
		rp.mirrorExceptions = exceptionsPath(root, mirror)
	}
	return rp, ""
}

// exceptionsPath resolves the configured exceptions file against root. An absolute value
// (a leading slash, as in the script, or a native absolute path such as C:\…) stays as is; a
// relative one is joined with "/" so it appears in messages as the script printed it.
func exceptionsPath(root, value string) string {
	if strings.HasPrefix(value, "/") || filepath.IsAbs(value) {
		return value
	}
	return root + "/" + value
}

// configValue is the value of key as `lighthouse config <key>` prints it, its lines joined;
// set is false when the key is not set.
func configValue(c *config.Config, key string) (value string, set bool, err error) {
	v, err := config.Lookup(c, key)
	if errors.Is(err, config.ErrNotSet) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	lines, err := config.Lines(key, v)
	if err != nil {
		return "", false, err
	}
	return strings.Join(lines, "\n"), true, nil
}

// isFile is `test -f`: a regular file, a symlink followed.
func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

// isDir is `test -d`: a directory, a symlink followed.
func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
