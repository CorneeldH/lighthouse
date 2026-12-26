package server

import (
	"slices"
	"strings"
)

// reposNone is the value of the repos parameter that asks for no repo; an empty value would
// not do, huma reads it as absent.
const reposNone = "none"

// slugList splits a comma-separated parameter into its slugs: trimmed, without empty ones and
// without repeats.
func slugList(v string) []string {
	var out []string
	for s := range strings.SplitSeq(v, ",") {
		if s = strings.TrimSpace(s); s != "" && !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}

// askedRepos is the repos the repos parameter v asks for: all for an absent or empty value,
// none for reposNone, else the slugs listed (an unknown one is ignored further on).
func askedRepos(v string, all []string) []string {
	switch strings.TrimSpace(v) {
	case "":
		return all
	case reposNone:
		return nil
	}
	return slugList(v)
}

// visibleRepos is every repo of all except those the hidden parameter lists.
func visibleRepos(hidden string, all []string) []string {
	skip := slugList(hidden)
	return slices.DeleteFunc(slices.Clone(all), func(s string) bool { return slices.Contains(skip, s) })
}
