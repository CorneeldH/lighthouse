// Package fnmatch matches a name against a glob with the semantics of Python's fnmatch.fnmatchcase.
package fnmatch

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
)

// globs caches the translated pattern per glob.
var globs sync.Map

// Match reports whether name matches glob with the semantics of Python's
// fnmatch.fnmatchcase: "*" also matches "/", "[!...]" negates, and the rest is literal.
func Match(glob, name string) bool {
	if re, ok := globs.Load(glob); ok {
		return re.(*regexp.Regexp).MatchString(name)
	}
	re := regexp.MustCompile(translateGlob(glob))
	globs.Store(glob, re)
	return re.MatchString(name)
}

// translateGlob is fnmatch.translate for RE2.
func translateGlob(glob string) string {
	pat := []rune(glob)
	var out strings.Builder
	out.WriteString(`^(?s:`)
	for i := 0; i < len(pat); {
		c := pat[i]
		i++
		switch c {
		case '*':
			for i < len(pat) && pat[i] == '*' {
				i++
			}
			out.WriteString(`.*`)
		case '?':
			out.WriteString(`.`)
		case '[':
			class, next, ok := globClass(pat, i)
			if !ok {
				out.WriteString(`\[`)
				continue
			}
			out.WriteString(class)
			i = next
		default:
			out.WriteString(regexp.QuoteMeta(string(c)))
		}
	}
	out.WriteString(`)\z`)
	return out.String()
}

// globClass translates the bracket expression whose body starts at pat[i], as
// fnmatch.translate does in Python 3.12; ok is false when the bracket does not close, and next
// is the index after the closing "]".
func globClass(pat []rune, i int) (class string, next int, ok bool) {
	j := i
	if j < len(pat) && pat[j] == '!' {
		j++
	}
	if j < len(pat) && pat[j] == ']' {
		j++
	}
	for j < len(pat) && pat[j] != ']' {
		j++
	}
	if j >= len(pat) {
		return "", 0, false
	}
	chunks := classChunks(pat, i, j)
	negate := len(chunks[0]) > 0 && chunks[0][0] == '!'
	if negate {
		chunks[0] = chunks[0][1:]
	}
	var body strings.Builder
	for k, chunk := range chunks {
		if k > 0 {
			body.WriteString("-")
		}
		for _, r := range chunk {
			body.WriteString(classRune(r))
		}
	}
	switch {
	case body.Len() == 0 && !negate:
		return `[^\x00-\x{10FFFF}]`, j + 1, true // an empty set matches nothing
	case body.Len() == 0:
		return `.`, j + 1, true
	case negate:
		return "[^" + body.String() + "]", j + 1, true
	}
	return "[" + body.String() + "]", j + 1, true
}

// classChunks splits the bracket body pat[i:j] at the hyphens that make a range, and drops
// the empty ranges, as fnmatch.translate does. Consecutive chunks join into a range: the last
// rune of one and the first rune of the next.
func classChunks(pat []rune, i, j int) [][]rune {
	if !slices.Contains(pat[i:j], '-') {
		return [][]rune{slices.Clone(pat[i:j])}
	}
	var chunks [][]rune
	k := i + 1
	if pat[i] == '!' {
		k = i + 2
	}
	for {
		at := -1
		if k < j {
			if d := slices.Index(pat[k:j], '-'); d >= 0 {
				at = k + d
			}
		}
		if at < 0 {
			break
		}
		chunks = append(chunks, slices.Clone(pat[i:at]))
		i = at + 1
		k = at + 3
	}
	if chunk := pat[i:j]; len(chunk) > 0 {
		chunks = append(chunks, slices.Clone(chunk))
	} else {
		chunks[len(chunks)-1] = append(chunks[len(chunks)-1], '-')
	}
	for k := len(chunks) - 1; k > 0; k-- {
		if chunks[k-1][len(chunks[k-1])-1] > chunks[k][0] {
			chunks[k-1] = append(chunks[k-1][:len(chunks[k-1])-1], chunks[k][1:]...)
			chunks = slices.Delete(chunks, k, k+1)
		}
	}
	return chunks
}

// classRune is r as a literal inside an RE2 character class.
func classRune(r rune) string {
	if 'a' <= r && r <= 'z' || 'A' <= r && r <= 'Z' || '0' <= r && r <= '9' {
		return string(r)
	}
	return fmt.Sprintf(`\x{%x}`, r)
}
