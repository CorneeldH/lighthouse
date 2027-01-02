// Command vulnwatch keeps one rolling issue of the known vulnerabilities in what lighthouse releases.
//
// The daily workflow runs govulncheck on main and on the latest release and calls
// `go run ./ci/vulnwatch --scan main=FILE --scan release=FILE [--release-tag TAG] [--dry-run]`.
// `--scan` may repeat for one target (one file per platform); the findings are merged. A scan file
// that is missing or unreadable makes its whole target unchecked: the issue is left as it is.
//
// Exit codes: 0 is ok, 2 is COULD NOT CHECK (a scan, the forge, the config) or a usage error.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/protocol"
)

const defaultRepo = "CorneeldH/lighthouse"

var kindNames = map[Kind]string{None: "None", Create: "Create", Update: "Update", Close: "Close"}

var targets = []string{"main", "release"}

// issues is the part of forge.Forge this command uses.
type issues interface {
	FindByMarker(ctx context.Context, marker string) ([]forge.Item, error)
	CreateIssue(ctx context.Context, in forge.NewIssue) (forge.Issue, error)
	UpdateIssueBody(ctx context.Context, number int, body string) error
	CreateComment(ctx context.Context, number int, body string) (protocol.Comment, error)
	CloseIssue(ctx context.Context, number int, comment string) error
}

func main() {
	repo := os.Getenv("GITHUB_REPOSITORY")
	if repo == "" {
		repo = defaultRepo
	}
	f := forge.New(repo, os.Getenv("GH_TOKEN"))
	os.Exit(run(context.Background(), os.Args[1:], ".", f, os.Stdout, os.Stderr))
}

func say(w io.Writer, format string, a ...any) { _, _ = fmt.Fprintf(w, format+"\n", a...) }

// scanFlag collects the repeatable --scan target=file.
type scanFlag map[string][]string

func (s scanFlag) String() string { return "" }

func (s scanFlag) Set(v string) error {
	target, file, ok := strings.Cut(v, "=")
	if !ok || file == "" || (target != "main" && target != "release") {
		return fmt.Errorf("--scan wants main=FILE or release=FILE, got %q", v)
	}
	s[target] = append(s[target], file)
	return nil
}

type options struct {
	scans      scanFlag
	releaseTag string
	dryRun     bool
}

func parseArgs(args []string, stderr io.Writer) (options, bool) {
	o := options{scans: scanFlag{}}
	fs := flag.NewFlagSet("vulnwatch", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Var(o.scans, "scan", "`target=file` of a govulncheck JSON scan; target is main or release; repeatable")
	fs.StringVar(&o.releaseTag, "release-tag", "", "tag of the scanned release")
	fs.BoolVar(&o.dryRun, "dry-run", false, "read the forge and print the action, write nothing")
	if err := fs.Parse(args); err != nil || fs.NArg() > 0 {
		return o, false
	}
	for _, t := range targets {
		if len(o.scans[t]) == 0 {
			say(stderr, "vulnwatch: --scan %s=FILE is required", t)
			return o, false
		}
	}
	return o, true
}

// readScan reads and parses one scan file.
func readScan(target, path string) ([]Finding, error) {
	f, err := os.Open(filepath.Clean(path))
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return parseScan(target, f)
}

// collect builds the State of this run; a target with any unreadable file is Unchecked.
func collect(o options, stderr io.Writer) State {
	s := State{ReleaseTag: o.releaseTag}
	var all [][]Finding
	for _, target := range targets {
		var found [][]Finding
		var failed error
		for _, path := range o.scans[target] {
			fs, err := readScan(target, path)
			if err != nil {
				failed = err
				break
			}
			found = append(found, fs)
		}
		if failed != nil {
			say(stderr, "vulnwatch: COULD NOT CHECK %s: %v", target, failed)
			s.Unchecked = append(s.Unchecked, target)
			continue
		}
		all = append(all, found...)
	}
	sort.Strings(s.Unchecked)
	s.Findings = merge(all...)
	return s
}

// botAndLabels reads ci.bot_login and labels.needs_action from lighthouse.toml under root.
func botAndLabels(root string) (bot, needsAction string, err error) {
	c, err := config.Load(filepath.Join(root, "lighthouse.toml"))
	if err != nil {
		return "", "", err
	}
	b, err := config.Lookup(c, "ci.bot_login")
	if err != nil {
		return "", "", fmt.Errorf("ci.bot_login: %w", err)
	}
	n, err := config.Lookup(c, "labels.needs_action")
	if err != nil {
		return "", "", fmt.Errorf("labels.needs_action: %w", err)
	}
	bot, _ = b.(string)
	needsAction, _ = n.(string)
	if bot == "" {
		return "", "", fmt.Errorf("ci.bot_login is empty")
	}
	return bot, needsAction, nil
}

// apply carries out act; a Close writes the body before it closes.
func apply(ctx context.Context, f issues, act Action, needsAction string) error {
	switch act.Kind {
	case Create:
		_, err := f.CreateIssue(ctx, forge.NewIssue{Title: act.Title, Body: act.Body, Labels: []string{"2-area:meta", needsAction}})
		return err
	case Update, Close:
		if err := f.UpdateIssueBody(ctx, act.Number, act.Body); err != nil {
			return err
		}
		if act.Kind == Close {
			return f.CloseIssue(ctx, act.Number, act.Comment)
		}
		if act.Comment != "" {
			_, err := f.CreateComment(ctx, act.Number, act.Comment)
			return err
		}
	}
	return nil
}

func run(ctx context.Context, args []string, root string, f issues, stdout, stderr io.Writer) int {
	o, ok := parseArgs(args, stderr)
	if !ok {
		return 2
	}
	bot, needsAction, err := botAndLabels(root)
	if err != nil {
		say(stderr, "vulnwatch: COULD NOT CHECK config: %v", err)
		return 2
	}
	state := collect(o, stderr)
	code := 0
	if len(state.Unchecked) > 0 {
		code = 2
	}
	found, err := f.FindByMarker(ctx, marker)
	if err != nil {
		say(stderr, "vulnwatch: COULD NOT CHECK forge: %v", err)
		return 2
	}
	act := decide(ownIssues(found, bot), state)
	say(stdout, "vulnwatch: %s: %s", kindNames[act.Kind], act.Reason)
	if o.dryRun {
		return code
	}
	if err := apply(ctx, f, act, needsAction); err != nil {
		say(stderr, "vulnwatch: COULD NOT CHECK forge: %v", err)
		return 2
	}
	return code
}
