package vulnscan

import (
	"fmt"
	"sort"
)

// Verdict splits the head findings: New ones fail the scan, Accepted ones are covered by an
// accept rule, Existing counts those the base already had.
type Verdict struct {
	New, Accepted []Finding
	Existing      int
}

// Compare matches a head finding to a base finding of the same lockfile and package that shares
// an ID or alias, so an upgrade within one advisory is not new. The accept rules should be the
// active ones; a rule matches when its ID is any ID or alias of the finding.
func Compare(base, head []Finding, accept []Accept) Verdict {
	var v Verdict
	for _, f := range head {
		switch {
		case inBase(base, f):
			v.Existing++
		case accepted(accept, f):
			v.Accepted = append(v.Accepted, f)
		default:
			v.New = append(v.New, f)
		}
	}
	return v
}

func inBase(base []Finding, f Finding) bool {
	for _, b := range base {
		if b.Lockfile == f.Lockfile && b.Package == f.Package && sharesAlias(b.Aliases, f.Aliases) {
			return true
		}
	}
	return false
}

func sharesAlias(a, b []string) bool {
	set := make(map[string]bool, len(a))
	for _, x := range a {
		set[x] = true
	}
	for _, y := range b {
		if set[y] {
			return true
		}
	}
	return false
}

func accepted(accept []Accept, f Finding) bool {
	for _, a := range accept {
		if sharesAlias([]string{a.ID}, f.Aliases) {
			return true
		}
	}
	return false
}

// Fixed is the reverse of Compare: the base findings that head no longer has, matched on lockfile,
// package and a shared ID or alias. An advisory replaced by another one counts as fixed.
func Fixed(base, head []Finding) []Finding {
	var out []Finding
	for _, b := range base {
		if !inBase(head, b) {
			out = append(out, b)
		}
	}
	return out
}

const fixesNone = "fixes: none"

// FixLines is the stdout of `vuln-scan fixed`: one "fixes: <id> <package> <lockfile>" line per fix,
// sorted and without duplicates, or the single line "fixes: none".
func FixLines(fixed []Finding) []string {
	seen := map[string]bool{}
	var lines []string
	for _, f := range fixed {
		line := fmt.Sprintf("fixes: %s %s %s", f.ID, f.Package, f.Lockfile)
		if !seen[line] {
			seen[line] = true
			lines = append(lines, line)
		}
	}
	if len(lines) == 0 {
		return []string{fixesNone}
	}
	sort.Strings(lines)
	return lines
}
