package weakening

import (
	"fmt"
	"strings"
	"unicode"
)

// shortSHALen is the length of the commit id in a log line.
const shortSHALen = 7

// Line formats the finding as one log line:
// "<case>: <sha7> <path> (<n>×)[ <names>]", or "<case>: <sha7> <subject>" for
// fix-without-test. Control characters (a newline in a path or subject) become
// a space so the line stays a single line.
func (f Finding) Line(sha string) string {
	if len(sha) > shortSHALen {
		sha = sha[:shortSHALen]
	}
	head := f.Case + ": " + sha + " "
	if f.Case == "fix-without-test" {
		return head + flatten(f.Subject)
	}
	line := fmt.Sprintf("%s%s (%d×)", head, flatten(f.Path), f.Count)
	if len(f.Names) > 0 {
		names := make([]string, len(f.Names))
		for i, n := range f.Names {
			names[i] = flatten(n)
		}
		line += " " + strings.Join(names, ", ")
	}
	return line
}

// flatten replaces every control character by a space.
func flatten(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
}
