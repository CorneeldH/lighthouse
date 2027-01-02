package vulnscan

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
)

// Blocked is the exit code of Run that stops a push or fails CI: a new finding or COULD NOT CHECK.
const Blocked = 10

const remedy = "          choose a version without this advisory, or accept it in [vuln_scan] of lighthouse.toml through a merged PR"

// Range is what one ref of a push, or one CI run, adds: the commits from Base to Head. An empty
// Base means there is no base to compare with; such a range is measured, never blocked.
// DefaultBase, the merge-base of Head with the default branch, is a second base: a finding that is
// already there is not new either, so a merge of the default branch into a branch that is already
// pushed does not block on what the default branch brought in. It is set only beside a Base.
type Range struct{ Base, DefaultBase, Head string }

// Run checks the ranges (steps 4-8 of spec #615, 5.4) and returns 0 or Blocked. A range without a
// trigger path needs neither osv-scanner nor the config. The accept list and the exclude globs
// come only from lighthouse.toml at acceptRef, never from the pushed tree or the worktree; a
// missing acceptRef is an empty config. prefix starts the blocking lines ("pre-push" or
// "vuln-scan"); every message goes to errOut.
func Run(ctx context.Context, deps Deps, toplevel string, ranges []Range, acceptRef string, today time.Time, prefix string, errOut io.Writer) int {
	r := runner{ctx: ctx, deps: deps, toplevel: toplevel, acceptRef: acceptRef, prefix: prefix, errOut: errOut}
	return r.run(ranges, today)
}

type runner struct {
	ctx                         context.Context
	deps                        Deps
	toplevel, acceptRef, prefix string
	errOut                      io.Writer
}

func (r runner) run(ranges []Range, today time.Time) int {
	triggered, err := r.triggered(ranges)
	if err != nil {
		return r.fail(err, hasBase(ranges))
	}
	if len(triggered) == 0 {
		return 0
	}
	blocking := hasBase(triggered)
	if err := CheckScanner(r.deps); err != nil {
		return r.fail(err, blocking)
	}
	cfg, err := r.config(r.acceptRef)
	if err != nil {
		return r.fail(err, blocking)
	}
	scope, err := ScopeFor(r.toplevel, r.acceptRef, cfg.Exclude)
	if err != nil {
		return r.fail(scanFailed("scope: %v", err), blocking)
	}
	exit := 0
	for _, rg := range triggered {
		if code := r.scan(rg, scope, cfg.Active(today)); code != 0 {
			exit = code
		}
	}
	return exit
}

func hasBase(ranges []Range) bool {
	for _, rg := range ranges {
		if rg.Base != "" {
			return true
		}
	}
	return false
}

// triggered keeps the distinct ranges that touch a trigger path of the scope without exclude:
// the exclude globs live in the config, which a range without a trigger never reads.
func (r runner) triggered(ranges []Range) ([]Range, error) {
	scope, err := ScopeFor(r.toplevel, r.acceptRef, nil)
	if err != nil {
		return nil, scanFailed("scope: %v", err)
	}
	seen := map[Range]bool{}
	var out []Range
	for _, rg := range ranges {
		if seen[rg] {
			continue
		}
		seen[rg] = true
		ok, err := r.isTriggered(rg, scope)
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, rg)
		}
	}
	return out, nil
}

// isTriggered: a change of a trigger path between base and head, or, without a base, a lockfile
// in the head.
func (r runner) isTriggered(rg Range, scope Scope) (bool, error) {
	if rg.Base == "" {
		lockfiles, err := Lockfiles(r.toplevel, rg.Head, scope)
		if err != nil {
			return false, scanFailed("%v", err)
		}
		return len(lockfiles) > 0, nil
	}
	out, err := gitOutput(r.ctx, r.toplevel, "diff", "--name-only", "--no-renames", "-z", rg.Base, rg.Head, "--")
	if err != nil {
		return false, scanFailed("git diff %s %s: %v", rg.Base, rg.Head, err)
	}
	for _, p := range strings.Split(string(out), "\x00") {
		if p != "" && scope.IsTrigger(p) {
			return true, nil
		}
	}
	return false, nil
}

// config reads [vuln_scan] at acceptRef. A missing ref is an empty config with a note: stricter,
// never greener. A table that cannot be read is a *CouldNotCheck.
func (r runner) config(acceptRef string) (Config, error) {
	if _, err := gitOutput(r.ctx, r.toplevel, "rev-parse", "--verify", "--quiet", acceptRef+"^{commit}"); err != nil {
		r.say("vuln-scan: no %s; no accept list or exclude applied", acceptRef)
		return Config{}, nil
	}
	cfg, err := ConfigAt(r.toplevel, acceptRef)
	if err != nil {
		return Config{}, &CouldNotCheck{ReasonBadAccept, fmt.Sprintf("cannot read [vuln_scan] on %s: %v", acceptRef, err)}
	}
	return cfg, nil
}

// scan compares one range and reports it; a range without a base is measured only.
func (r runner) scan(rg Range, scope Scope, accept []Accept) int {
	if rg.Base == "" {
		r.measure(rg.Head, scope, accept)
		return 0
	}
	base, err := r.baseFindings(rg, scope)
	if err != nil {
		return r.fail(err, true)
	}
	head, err := ScanTree(r.ctx, r.deps, r.toplevel, rg.Head, scope, true)
	if err != nil {
		return r.fail(err, true)
	}
	v := Compare(base, head.Findings, accept)
	r.sayMeasurement(v.Existing, v.Accepted, accept)
	if len(v.New) == 0 {
		return 0
	}
	for _, f := range v.New {
		r.say("%s: BLOCKED — %s: %s %s: %s (%s) [vuln-scan/%s]", r.prefix, f.Lockfile, f.Package, f.Version, f.ID, f.Call, ReasonNewAdvisory)
	}
	r.say("%s", remedy)
	return Blocked
}

// baseFindings is the union of the findings at Base and at DefaultBase.
func (r runner) baseFindings(rg Range, scope Scope) ([]Finding, error) {
	bases := []string{rg.Base}
	if rg.DefaultBase != "" && rg.DefaultBase != rg.Base {
		bases = append(bases, rg.DefaultBase)
	}
	var out []Finding
	for _, b := range bases {
		rep, err := ScanTree(r.ctx, r.deps, r.toplevel, b, scope, false)
		if err != nil {
			return nil, err
		}
		out = append(out, rep.Findings...)
	}
	return out, nil
}

// measure scans head without a base: every finding counts as existing, and nothing blocks.
func (r runner) measure(head string, scope Scope, accept []Accept) {
	rep, err := ScanTree(r.ctx, r.deps, r.toplevel, head, scope, true)
	if err != nil {
		r.fail(err, false)
		return
	}
	r.say("vuln-scan: no base to compare %s with; measured only", short(head))
	v := Compare(nil, rep.Findings, accept)
	r.sayMeasurement(len(v.New), v.Accepted, accept)
}

func short(sha string) string {
	if len(sha) > 12 {
		return sha[:12]
	}
	return sha
}

func (r runner) sayMeasurement(existing int, accepted []Finding, accept []Accept) {
	line := fmt.Sprintf("vuln-scan: %d existing advisory(ies) not blocking; %d accepted", existing, len(accepted))
	if rules := acceptedRules(accepted, accept); len(rules) > 0 {
		line += " (" + strings.Join(rules, ", ") + ")"
	}
	r.say("%s", line)
}

// acceptedRules names each rule that covers an accepted finding, once: "<id> until <date>".
func acceptedRules(accepted []Finding, accept []Accept) []string {
	seen := map[string]bool{}
	var out []string
	for _, f := range accepted {
		for _, a := range accept {
			s := a.ID + " until " + a.Until.Format("2006-01-02")
			if sharesAlias([]string{a.ID}, f.Aliases) && !seen[s] {
				seen[s] = true
				out = append(out, s)
			}
		}
	}
	return out
}

// fail reports err: with blocking a COULD NOT CHECK and Blocked, without (no base anywhere) one
// note line and 0.
func (r runner) fail(err error, blocking bool) int {
	reason := ReasonScanFailed
	var cnc *CouldNotCheck
	if errors.As(err, &cnc) {
		reason = cnc.Reason
	}
	if !blocking {
		r.say("vuln-scan: not measured (no base to compare with): %v", err)
		return 0
	}
	r.say("%s: COULD NOT CHECK — %v; that is not a green light [vuln-scan/%s]", r.prefix, err, reason)
	return Blocked
}

func (r runner) say(format string, a ...any) { _, _ = fmt.Fprintf(r.errOut, format+"\n", a...) }

// CouldNotCheckFixed starts the line that `vuln-scan fixed` prints when it cannot scan.
const CouldNotCheckFixed = "COULD NOT CHECK — vuln-scan fixed: "

// Fixes lists the findings that head removes from the merge-base of base and head: the advisories a
// Dependabot PR closes. A range without a trigger path fixes nothing and needs no tool. The scope
// and the excludes are those of Run, read at acceptRef. It returns 0, or Blocked after a line
// CouldNotCheckFixed on errOut: a scan that cannot run is never "no fix".
func Fixes(ctx context.Context, deps Deps, toplevel, base, head, acceptRef string, errOut io.Writer) ([]Finding, int) {
	r := runner{ctx: ctx, deps: deps, toplevel: toplevel, acceptRef: acceptRef, errOut: errOut}
	fixed, err := r.fixes(base, head)
	if err != nil {
		r.say("%s%v", CouldNotCheckFixed, err)
		return nil, Blocked
	}
	return fixed, 0
}

func (r runner) fixes(base, head string) ([]Finding, error) {
	out, err := gitOutput(r.ctx, r.toplevel, "merge-base", base, head)
	if err != nil {
		return nil, scanFailed("git merge-base %s %s: %v", base, head, err)
	}
	rg := Range{Base: strings.TrimSpace(string(out)), Head: head}
	triggered, err := r.triggered([]Range{rg})
	if err != nil || len(triggered) == 0 {
		return nil, err
	}
	if err := CheckScanner(r.deps); err != nil {
		return nil, err
	}
	cfg, err := r.config(r.acceptRef)
	if err != nil {
		return nil, err
	}
	scope, err := ScopeFor(r.toplevel, r.acceptRef, cfg.Exclude)
	if err != nil {
		return nil, scanFailed("scope: %v", err)
	}
	before, err := ScanTree(r.ctx, r.deps, r.toplevel, rg.Base, scope, false)
	if err != nil {
		return nil, err
	}
	after, err := ScanTree(r.ctx, r.deps, r.toplevel, rg.Head, scope, false)
	if err != nil {
		return nil, err
	}
	return Fixed(before.Findings, after.Findings), nil
}
