// Command changelog parses changelog fragments in `changelog.d/*.md` and checks that a PR adds
// one.
//
// A fragment is a markdown file with a one-line front matter (`type: <t>`) and the text of the
// entry. The release workflow merges the fragments into CHANGELOG.md; see docs/releasing.md.
//
// Calls, all through `go run ./ci/changelog <command>`:
//
//   - `check --base B --head H` runs on every PR. It needs at least one fragment added in
//     `B...H` and refuses any fragment that does not parse. With `--require-type T` it needs an
//     added fragment of type T instead of any type.
//   - `release --version vX.Y.Z [--date YYYY-MM-DD]` writes the section into CHANGELOG.md, removes
//     the fragments and prints the tag. Nothing releasable, or a version that has a tag, is exit 1.
//   - `released` prints the fragment names an earlier `chore(release): vX.Y.Z` commit removed.
//   - `next --kind K [--branch B]` prints the next dev, rc, test, minor, major or patch tag.
//   - `sync --tag T --source DIR` copies the section of T into --root and removes its fragments.
//   - `reconcile --branch B --now T --pr-open BOOL --pr-closed-by-hand BOOL` prints the action for a
//     release branch: none, tag-rc, open-release-pr, close-release-pr, open-patch-pr, release-tip, recover or blocked.
//   - `split --kind minor|major` prints `split B RC`, `merge B RC` or `skip REASON`.
//   - `milestone-release --description T` prints yes when T has a line `Release: ja`, else no.
//   - `notes <tag>` prints the CHANGELOG.md section of a tag.
//
// Every call takes `--root` (default `.`). The positional tag of `notes` may stand before or
// after it.
//
// Exit codes of the binary: 0 is ok, 1 is a verdict (no new fragment, a broken fragment, a
// release that must not happen, no section for the tag), 2 is COULD NOT CHECK (git failed, no
// release tag) or a usage error. `go run` turns any nonzero exit into 1 and prints
// `exit status N` on stderr; no workflow tells 1 from 2.
//
// The line splitting of CHANGELOG.md breaks only on `\r\n`, `\r` and `\n`; unlike Python's
// `str.splitlines` it does not break on `\v`, `\f`, `\x1c` to `\x1e`, `\x85`, U+2028 or U+2029.
//
// A value in a message is quoted with single quotes, as the Python script did. For a value with
// a `'` or a non-printable character (a BOM) this differs from Python's `repr`: Go neither
// switches to double quotes nor escapes. The OS detail after `cannot read: ` is Go's, not Python's.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// say and sayf write a message. A failed write to stdout or stderr has nowhere to be reported.
func say(w io.Writer, a ...any) { _, _ = fmt.Fprintln(w, a...) }

func sayf(w io.Writer, format string, a ...any) { _, _ = fmt.Fprintf(w, format, a...) }

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

const usageText = "usage: changelog <check|release|released|next|sync|reconcile|split|milestone-release|notes> [flags]"

// parseFlags parses args into fs. A positional argument is returned in order; `--root` may come
// after one. Errors and help text go to stderr.
func parseFlags(fs *flag.FlagSet, args []string) (positional []string, code int, done bool) {
	for {
		if err := fs.Parse(args); err != nil {
			if err == flag.ErrHelp {
				return nil, 0, true
			}
			return nil, 2, true
		}
		if fs.NArg() == 0 {
			return positional, 0, false
		}
		positional = append(positional, fs.Arg(0))
		args = fs.Args()[1:]
	}
}

// cli is one call of the binary: the flag set of its command and the streams to report on.
type cli struct {
	name           string
	fs             *flag.FlagSet
	root           *string
	stdout, stderr io.Writer
}

// usageError prints the message, then the usage, as a flag parse error does; exit 2.
func (c *cli) usageError(msg string) int {
	sayf(c.stderr, "%s: %s\n", c.name, msg)
	say(c.stderr, usageText)
	c.fs.Usage()
	return 2
}

// couldNotCheck reports an error that is no verdict; exit 2.
func (c *cli) couldNotCheck(err error) int {
	sayf(c.stderr, "COULD NOT CHECK: %v\n", err)
	return 2
}

// parseNoPositional parses the flags of a command that takes no positional argument. done is
// true when the call is over, with code as its exit code.
func (c *cli) parseNoPositional(args []string) (code int, done bool) {
	pos, code, done := parseFlags(c.fs, args)
	if done {
		return code, true
	}
	if len(pos) > 0 {
		return c.usageError("unexpected argument '" + pos[0] + "'"), true
	}
	return 0, false
}

func run(args []string, stdout, stderr io.Writer) int {
	name := "changelog"
	if len(args) > 0 {
		name += " " + args[0]
	}
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	c := &cli{name: name, fs: fs, root: fs.String("root", ".", "repository root"), stdout: stdout, stderr: stderr}
	if len(args) == 0 {
		return c.usageError("a command is required")
	}
	rest := args[1:]
	switch args[0] {
	case "check":
		return c.check(rest)
	case "release":
		return c.release(rest)
	case "next":
		return c.next(rest)
	case "sync":
		return c.sync(rest)
	case "reconcile":
		return c.reconcile(rest)
	case "split":
		return c.split(rest)
	case "milestone-release":
		return c.milestoneRelease(rest)
	case "released":
		return c.released(rest)
	case "notes":
		return c.notes(rest)
	}
	return c.usageError("unknown command '" + args[0] + "'")
}

func (c *cli) check(args []string) int {
	base := c.fs.String("base", "", "base revision")
	head := c.fs.String("head", "", "head revision")
	requireType := c.fs.String("require-type", "", "also require an added fragment of this type")
	if code, done := c.parseNoPositional(args); done {
		return code
	}
	if *base == "" || *head == "" {
		return c.usageError("--base and --head are required")
	}
	if *requireType != "" && !contains(types, *requireType) {
		return c.usageError("invalid --require-type '" + *requireType + "' (want " + strings.Join(types, ", ") + ")")
	}
	return runCheck(*c.root, *base, *head, *requireType, c.stderr)
}

func (c *cli) release(args []string) int {
	version := c.fs.String("version", "", "version to release, vX.Y.Z")
	date := c.fs.String("date", time.Now().Format("2006-01-02"), "release date")
	if code, done := c.parseNoPositional(args); done {
		return code
	}
	if *version == "" {
		return c.usageError("--version is required")
	}
	if _, ok := parseTag(*version); !ok {
		return c.usageError("invalid --version '" + *version + "' (want vX.Y.Z)")
	}
	return runRelease(*c.root, *version, *date, c.stdout, c.stderr)
}

func (c *cli) next(args []string) int {
	kind := c.fs.String("kind", "", "dev, rc, test, minor, major or patch")
	branch := c.fs.String("branch", "", "release branch, release/vX.Y (rc and patch)")
	if code, done := c.parseNoPositional(args); done {
		return code
	}
	if !contains(nextKind, *kind) {
		return c.usageError("--kind is required: " + strings.Join(nextKind, ", "))
	}
	tags, err := allTags(*c.root)
	if err != nil {
		return c.couldNotCheck(err)
	}
	branches, err := releaseBranches(*c.root)
	if err != nil {
		return c.couldNotCheck(err)
	}
	tag, err := nextTag(*kind, *branch, tags, branches)
	if err == nil {
		say(c.stdout, tag)
		return 0
	}
	if _, ok := err.(*releaseError); ok {
		say(c.stderr, err)
		return 1
	}
	return c.usageError(err.Error())
}

func (c *cli) sync(args []string) int {
	tag := c.fs.String("tag", "", "release tag, vX.Y.Z")
	source := c.fs.String("source", "", "checkout of the tag")
	if code, done := c.parseNoPositional(args); done {
		return code
	}
	if _, ok := parseTag(*tag); !ok || *source == "" {
		return c.usageError("--tag vX.Y.Z and --source are required")
	}
	err := syncTag(*c.root, *source, *tag, c.stderr)
	switch err.(type) {
	case nil:
		return 0
	case *releaseError:
		say(c.stderr, err)
		return 1
	}
	return c.couldNotCheck(err)
}

func (c *cli) reconcile(args []string) int {
	branch := c.fs.String("branch", "", "release branch, release/vX.Y")
	nowFlag := c.fs.String("now", "", "the time to judge by, RFC 3339 (default: now)")
	prOpen := c.fs.String("pr-open", "false", "true when a release PR is open")
	closedByHand := c.fs.String("pr-closed-by-hand", "false", "true when the last release PR was closed by hand")
	prStale := c.fs.String("pr-stale", "false", "true when the open release PR was cut before the newest commit of the branch")
	if code, done := c.parseNoPositional(args); done {
		return code
	}
	if branchRe.FindString(*branch) == "" {
		return c.usageError("--branch release/vX.Y is required")
	}
	now := time.Now()
	if *nowFlag != "" {
		var err error
		if now, err = time.Parse(time.RFC3339, *nowFlag); err != nil {
			return c.usageError("invalid --now '" + *nowFlag + "' (want RFC 3339)")
		}
	}
	open, errOpen := strconv.ParseBool(*prOpen)
	hand, errHand := strconv.ParseBool(*closedByHand)
	stale, errStale := strconv.ParseBool(*prStale)
	if errOpen != nil || errHand != nil || errStale != nil {
		return c.usageError("--pr-open, --pr-closed-by-hand and --pr-stale take true or false")
	}
	state, err := loadState(*c.root, *branch)
	if err != nil {
		return c.couldNotCheck(err)
	}
	state.ReleasePROpen, state.ReleasePRClosedByHand, state.ReleasePRStale = open, hand, stale
	say(c.stdout, decide(state, now))
	return 0
}

func (c *cli) split(args []string) int {
	kind := c.fs.String("kind", "", "minor or major")
	if code, done := c.parseNoPositional(args); done {
		return code
	}
	if *kind != "minor" && *kind != "major" {
		return c.usageError("--kind minor or major is required")
	}
	verdict, err := decideSplit(*c.root, *kind)
	switch err.(type) {
	case nil:
		say(c.stdout, verdict)
		return 0
	case *releaseError, *fragmentError:
		say(c.stderr, err)
		return 1
	}
	return c.couldNotCheck(err)
}

func (c *cli) milestoneRelease(args []string) int {
	description := c.fs.String("description", "", "the milestone description")
	if code, done := c.parseNoPositional(args); done {
		return code
	}
	if milestoneRelease(*description) {
		say(c.stdout, "yes")
	} else {
		say(c.stdout, "no")
	}
	return 0
}

func (c *cli) released(args []string) int {
	if code, done := c.parseNoPositional(args); done {
		return code
	}
	released, err := releasedFragments(*c.root)
	if err != nil {
		return c.couldNotCheck(err)
	}
	names := make([]string, 0, len(released))
	for n := range released {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		say(c.stdout, n)
	}
	return 0
}

func (c *cli) notes(args []string) int {
	pos, code, done := parseFlags(c.fs, args)
	if done {
		return code
	}
	if len(pos) != 1 {
		return c.usageError("exactly one <tag> is required")
	}
	return runNotes(*c.root, pos[0], c.stdout, c.stderr)
}

func runCheck(root, base, head, requireType string, stderr io.Writer) int {
	added, err := addedFragments(root, base, head)
	if err != nil {
		sayf(stderr, "COULD NOT CHECK: %v\n", err)
		return 2
	}
	if _, err := readFragments(filepath.Join(root, fragmentDir)); err != nil {
		say(stderr, err)
		return 1
	}
	if requireType != "" {
		return checkRequireType(root, added, requireType, stderr)
	}
	if len(added) == 0 {
		sayf(stderr, "no new fragment in %s/: add one (see docs/releasing.md), "+
			"type `security` for a fix of a known vulnerability, type `internal` if the change needs no changelog entry\n", fragmentDir)
		return 1
	}
	return 0
}

// checkRequireType is a verdict (exit 1) unless one of the added fragments has type typ. A
// fragment of another type, or one not added in the range, does not count.
func checkRequireType(root string, added []string, typ string, stderr io.Writer) int {
	for _, p := range added {
		if f, err := parseFragment(filepath.Join(root, p)); err == nil && f.typ == typ {
			return 0
		}
	}
	sayf(stderr, "no new fragment of type `%s`: add %s/<branch>.md with `type: %s` "+
		"(a `/` in the branch name becomes `-`, see docs/releasing.md)\n", typ, fragmentDir, typ)
	return 1
}

func runRelease(root, version, date string, stdout, stderr io.Writer) int {
	tags, err := releaseTags(root)
	if err != nil {
		sayf(stderr, "COULD NOT CHECK: %v\n", err)
		return 2
	}
	released, err := releasedFragments(root)
	if err != nil {
		sayf(stderr, "COULD NOT CHECK: %v\n", err)
		return 2
	}
	tag, err := release(root, version, date, tags, released, stderr)
	switch err.(type) {
	case nil:
		say(stdout, tag)
		return 0
	case *releaseError, *fragmentError:
		say(stderr, err)
		return 1
	}
	sayf(stderr, "COULD NOT CHECK: %v\n", err)
	return 2
}

func runNotes(root, tag string, stdout, stderr io.Writer) int {
	p := filepath.Join(root, "CHANGELOG.md")
	text, err := os.ReadFile(p)
	if err != nil {
		sayf(stderr, "%s: cannot read: %v\n", p, err)
		return 1
	}
	body, ok := extractSection(string(text), tag)
	if !ok {
		sayf(stderr, "no section for %s in %s\n", tag, p)
		return 1
	}
	say(stdout, body)
	return 0
}
