package vulnscan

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
