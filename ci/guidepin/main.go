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

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("guidepin", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	printBranch := fs.Bool("print-branch", false, "print the release branch of --tag")
	tag := fs.String("tag", "", "stable release tag, vMAJOR.MINOR.PATCH")
	source := fs.String("source", "", "checkout of the release branch")
	site := fs.String("site", "", "site directory to write the guide into")
	if err := fs.Parse(args); err != nil {
		return fail(stderr, err)
	}
	if *printBranch {
		branch, err := BranchOf(*tag)
		if err != nil {
			return fail(stderr, err)
		}
		_, _ = fmt.Fprintln(stdout, branch)
		return 0
	}
	if *source == "" || *site == "" {
		return fail(stderr, fmt.Errorf("--source and --site are required"))
	}
	if _, err := BranchOf(*tag); err != nil {
		return fail(stderr, err)
	}
	guide, err := os.ReadFile(filepath.Join(*source, sourceGuide))
	if err != nil {
		return fail(stderr, err)
	}
	stamped, err := Stamp(guide, *tag)
	if err != nil {
		return fail(stderr, err)
	}
	target := filepath.Join(*site, siteGuide)
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return fail(stderr, err)
	}
	if err := os.WriteFile(target, stamped, 0o644); err != nil {
		return fail(stderr, err)
	}
	return 0
}

// fail reports err on one line and returns the exit code of a verdict.
func fail(w io.Writer, err error) int {
	_, _ = fmt.Fprintln(w, "guidepin:", err)
	return 1
}
