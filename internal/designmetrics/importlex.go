package designmetrics

import (
	"regexp"
	"slices"
	"strings"
)

// rawImport is one import as a lexer reads it: the line, the specifier as written and whether it
// is relative (JS/TS "./" or "../", Python a leading dot).
type rawImport struct {
	Line     int
	Spec     string
	Relative bool
	Names    string // Python `from … import`: the imported names, comma-joined; "*" is left out
}

// jsImportRe finds the opening quote of the literal specifier of an import, export … from,
// require(…) or import(…), in source whose comments and string contents are masked.
var jsImportRe = regexp.MustCompile(`\b(?:import\s*(?:[\w$*{}\s,]+?\s*from\s*)?|export\s*[\w$*{}\s,]*?\s*from\s*|require\s*\(\s*|import\s*\(\s*)(["'` + "`" + `])`)

// Python import statements, in source whose comments and strings are masked.
var (
	pyImportRe = regexp.MustCompile(`(?m)^[ \t]*import[ \t]+([\w. \t,]+)`)
	pyFromRe   = regexp.MustCompile(`(?m)^[ \t]*from[ \t]+(\.*[\w.]*)[ \t]+import[ \t]*(\([^)]*\)|[\w \t,*]+)`)
)

// jsImports returns the relative imports of JS/TS source with a literal specifier, in source order.
// A package name, an import inside a comment or string, and a dynamic specifier are not returned.
func jsImports(src string) []rawImport {
	masked, literals := maskJS(src)
	var out []rawImport
	for _, m := range jsImportRe.FindAllStringSubmatchIndex(masked, -1) {
		spec, ok := literals[m[2]]
		if !ok || !strings.HasPrefix(spec, "./") && !strings.HasPrefix(spec, "../") {
			continue
		}
		out = append(out, rawImport{Line: lineAt(src, m[2]), Spec: spec, Relative: true})
	}
	return out
}

// pyImports returns the modules of the import and from … import statements of Python source, in
// source order. `import a, b` gives one import per module.
func pyImports(src string) []rawImport {
	masked := maskPython(src)
	type found struct {
		at  int
		imp rawImport
	}
	var all []found
	for _, m := range pyImportRe.FindAllStringSubmatchIndex(masked, -1) {
		for _, item := range strings.Split(masked[m[2]:m[3]], ",") {
			if fields := strings.Fields(item); len(fields) > 0 {
				all = append(all, found{m[2], rawImport{Spec: fields[0]}})
			}
		}
	}
	for _, m := range pyFromRe.FindAllStringSubmatchIndex(masked, -1) {
		spec := masked[m[2]:m[3]]
		names := pyNames(masked[m[4]:m[5]])
		all = append(all, found{m[2], rawImport{Spec: spec, Relative: strings.HasPrefix(spec, "."), Names: names}})
	}
	slices.SortStableFunc(all, func(a, b found) int { return a.at - b.at })
	out := make([]rawImport, 0, len(all))
	for _, f := range all {
		f.imp.Line = lineAt(src, f.at)
		out = append(out, f.imp)
	}
	return out
}

// pyNames is the comma-joined names of a `from … import` list, aliases and "*" left out.
func pyNames(list string) string {
	var names []string
	for _, item := range strings.Split(strings.Trim(list, "() \t"), ",") {
		if f := strings.Fields(item); len(f) > 0 && f[0] != "*" {
			names = append(names, f[0])
		}
	}
	return strings.Join(names, ",")
}

// lineAt is the 1-based line of byte offset at.
func lineAt(src string, at int) int { return strings.Count(src[:at], "\n") + 1 }

// maskJS blanks comments and the contents of string literals (newlines kept, so offsets and lines
// stay), and returns the masked source with each literal's value by the offset of its opening quote.
func maskJS(src string) (string, map[int]string) {
	b := []byte(src)
	literals := map[int]string{}
	for i := 0; i < len(b); {
		switch {
		case strings.HasPrefix(src[i:], "//"):
			i = blank(b, i, lineEnd(src, i))
		case strings.HasPrefix(src[i:], "/*"):
			i = blank(b, i, blockEnd(src, i+2, "*/"))
		case b[i] == '"' || b[i] == '\'' || b[i] == '`':
			end, closed := jsLiteralEnd(src, i)
			if closed {
				literals[i] = src[i+1 : end-1]
				blank(b, i+1, end-1)
			} else {
				blank(b, i+1, end)
			}
			i = end
		default:
			i++
		}
	}
	return string(b), literals
}

// jsLiteralEnd is the offset just past the literal opened at i and whether it is closed. A ' or "
// literal ends at its line (a stray quote, as in JSX text, then blanks only the rest of that line); a
// template literal may span lines.
func jsLiteralEnd(src string, i int) (int, bool) {
	end := quotedEnd(src, i+1, src[i:i+1])
	if src[i] != '`' && end > lineEnd(src, i) {
		return lineEnd(src, i), false
	}
	return end, end > i+1 && src[end-1] == src[i]
}

// maskPython blanks comments and string literals, newlines kept.
func maskPython(src string) string {
	b := []byte(src)
	for i := 0; i < len(b); {
		switch {
		case b[i] == '#':
			i = blank(b, i, lineEnd(src, i))
		case strings.HasPrefix(src[i:], `"""`) || strings.HasPrefix(src[i:], `'''`):
			i = blank(b, i, blockEnd(src, i+3, src[i:i+3]))
		case b[i] == '"' || b[i] == '\'':
			i = blank(b, i, min(quotedEnd(src, i+1, src[i:i+1]), lineEnd(src, i)))
		default:
			i++
		}
	}
	return string(b)
}

// blank overwrites b[from:to] with spaces except newlines and returns to.
func blank(b []byte, from, to int) int {
	for j := from; j < to && j < len(b); j++ {
		if b[j] != '\n' {
			b[j] = ' '
		}
	}
	return to
}

// lineEnd is the offset of the newline that ends the line at i, or the end of src.
func lineEnd(src string, i int) int {
	if n := strings.IndexByte(src[i:], '\n'); n >= 0 {
		return i + n
	}
	return len(src)
}

// blockEnd is the offset just past the first close at or after from, or the end of src.
func blockEnd(src string, from int, close string) int {
	if n := strings.Index(src[from:], close); n >= 0 {
		return from + n + len(close)
	}
	return len(src)
}

// quotedEnd is the offset just past the quote that closes a literal opened before from; a
// backslash escapes the next byte. An unclosed literal ends at the end of src.
func quotedEnd(src string, from int, quote string) int {
	for j := from; j < len(src); j++ {
		switch src[j] {
		case '\\':
			j++
		case quote[0]:
			return j + 1
		}
	}
	return len(src)
}
