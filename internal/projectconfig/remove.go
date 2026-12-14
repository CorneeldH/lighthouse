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
		m := keyLineRE.FindStringSubmatch(l)
		if m == nil {
			if t := tableLineRE.FindStringSubmatch(l); t != nil {
				table = strings.TrimSpace(t[1])
			} else if strings.HasPrefix(strings.TrimSpace(l), "[[") {
				table = ""
			}
			kept = append(kept, l)
			continue
		}
		end := valueEndLine(lines, i, m[2])
		if k, ok := removableKey(m[1], table, keys); ok {
			removed = append(removed, k)
		} else {
			kept = append(kept, lines[i:end+1]...)
		}
		i = end
	}
	if len(removed) == 0 {
		return src, nil, nil
	}
	return []byte(strings.Join(kept, "\n")), removed, nil
}

// removableKey reports the entry of keys that key name (inside table) is, if it has no Hint.
func removableKey(name, table string, keys []config.RemovedKey) (config.RemovedKey, bool) {
	for _, k := range keys {
		if k.Hint == "" && k.Table == table && k.Key == name {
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
