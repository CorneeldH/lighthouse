package projectconfig

import (
	"regexp"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/config"
)

var (
	tableLineRE = regexp.MustCompile(`^\s*\[([^\[\]]+)\]\s*(#.*)?$`)
	keyLineRE   = regexp.MustCompile(`^\s*([A-Za-z0-9_-]+)\s*=(.*)$`)
)

// RemoveKeys deletes the `key = value` lines (also a multi-line array or string) of the keys
// that have no Hint, from their plain [table]. Every other byte stays. A table left with only
// its header stays. It returns the keys it removed, in file order.
func RemoveKeys(src []byte, keys []config.RemovedKey) (out []byte, removed []config.RemovedKey, err error) {
	lines := strings.Split(string(src), "\n")
	kept := make([]string, 0, len(lines))
	table := ""
	for i := 0; i < len(lines); i++ {
		l := lines[i]
		if m := tableLineRE.FindStringSubmatch(l); m != nil {
			table = strings.TrimSpace(m[1])
		} else if k, ok := removableKey(l, table, keys); ok {
			i = valueEndLine(lines, i, keyLineRE.FindStringSubmatch(l)[2])
			removed = append(removed, k)
			continue
		} else if strings.HasPrefix(strings.TrimSpace(l), "[[") {
			table = ""
		}
		kept = append(kept, l)
	}
	if len(removed) == 0 {
		return src, nil, nil
	}
	return []byte(strings.Join(kept, "\n")), removed, nil
}

// removableKey reports the entry of keys that line l (inside table) assigns, if it has no Hint.
func removableKey(l, table string, keys []config.RemovedKey) (config.RemovedKey, bool) {
	m := keyLineRE.FindStringSubmatch(l)
	if m == nil {
		return config.RemovedKey{}, false
	}
	for _, k := range keys {
		if k.Hint == "" && k.Table == table && k.Key == m[1] {
			return k, true
		}
	}
	return config.RemovedKey{}, false
}

// valueEndLine is the index of the last line of the value that starts on lines[i] with the
// text rest after the equals sign.
func valueEndLine(lines []string, i int, rest string) int {
	q := strings.TrimSpace(rest)
	for _, d := range []string{`"""`, `'''`} {
		if strings.HasPrefix(q, d) {
			return multilineStringEnd(lines, i, q[3:], d)
		}
	}
	depth := bracketDepth(rest, 0)
	for depth > 0 && i+1 < len(lines) {
		i++
		depth = bracketDepth(lines[i], depth)
	}
	return i
}

func multilineStringEnd(lines []string, i int, after, delim string) int {
	if strings.Contains(after, delim) {
		return i
	}
	for j := i + 1; j < len(lines); j++ {
		if strings.Contains(lines[j], delim) {
			return j
		}
	}
	return i
}

// bracketDepth walks s from depth and returns the array depth at its end; brackets inside
// quoted strings and after a comment sign do not count.
func bracketDepth(s string, depth int) int {
	var quote byte
	for j := 0; j < len(s); j++ {
		c := s[j]
		switch {
		case quote != 0:
			if c == '\\' && quote == '"' {
				j++
			} else if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '#':
			return depth
		case c == '[':
			depth++
		case c == ']':
			depth--
		}
	}
	return depth
}
