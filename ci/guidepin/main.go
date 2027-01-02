// Command guidepin pins the install guide of the site to a release.
//
// Calls, through `go run ./ci/guidepin`:
//
//   - `--print-branch --tag T` prints the release branch of the stable tag T (`release/v0.28`).
//   - `--tag T --source DIR --site DIR` reads the guide from the checkout of the release branch in
//     --source, stamps it with T and writes it into --site.
//
// Exit 1 with one line on stderr is any error; nothing is written then.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// options are the parsed flags of one call.
type options struct {
	printBranch       bool
	tag, source, site string
}

// parseArgs parses args; a positional argument or a missing --source/--site is an error.
func parseArgs(args []string) (options, error) {
	var o options
	fs := flag.NewFlagSet("guidepin", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.BoolVar(&o.printBranch, "print-branch", false, "print the release branch of --tag")
	fs.StringVar(&o.tag, "tag", "", "stable release tag, vMAJOR.MINOR.PATCH")
	fs.StringVar(&o.source, "source", "", "checkout of the release branch")
	fs.StringVar(&o.site, "site", "", "site directory to write the guide into")
	if err := fs.Parse(args); err != nil {
		return o, err
	}
	if fs.NArg() > 0 {
		return o, fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	if !o.printBranch && (o.source == "" || o.site == "") {
		return o, fmt.Errorf("--source and --site are required")
	}
	return o, nil
}

func run(args []string, stdout, stderr io.Writer) int {
	o, err := parseArgs(args)
	if err != nil {
		return fail(stderr, err)
	}
	branch, err := BranchOf(o.tag)
	if err != nil {
		return fail(stderr, err)
	}
	if o.printBranch {
		_, _ = fmt.Fprintln(stdout, branch)
		return 0
	}
	if err := pin(o); err != nil {
		return fail(stderr, err)
	}
	return 0
}

// pin reads the guide of the source checkout, stamps it and writes it into the site. Nothing is
// written when an earlier step fails.
func pin(o options) error {
	guide, err := os.ReadFile(filepath.Join(o.source, sourceGuide))
	if err != nil {
		return err
	}
	stamped, err := Stamp(guide, o.tag)
	if err != nil {
		return err
	}
	target := filepath.Join(o.site, siteGuide)
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	return os.WriteFile(target, stamped, 0o644)
}

// fail reports err on one line and returns the exit code of a verdict.
func fail(w io.Writer, err error) int {
	_, _ = fmt.Fprintln(w, "guidepin:", err)
	return 1
}
