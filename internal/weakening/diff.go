package weakening

import (
	"bufio"
	"errors"
	"io"
	"strconv"
	"strings"
)

// maxLineBytes is the longest content line kept; a longer one is cut, not fatal.
const maxLineBytes = 64 << 10

// FileDiff is the change of one path in a commit.
type FileDiff struct {
	Path    string // path after the change (before it for a deleted file)
	OldPath string // set for a rename
	// Added and Removed hold the content lines without the +/- marker.
	// AddedAt[i] is the line number of Added[i] in the new file and RemovedAt[i]
	// that of Removed[i] in the old file, taken from the hunk headers.
	Added, Removed     []string
	AddedAt, RemovedAt []int
	Binary             bool
	// Created and Deleted mark a file that has no old or no new version.
	Created, Deleted bool
}

// Commit is one commit under analysis.
type Commit struct {
	SHA, Subject, Root string
	Paths              []string
	Diff               []FileDiff
	Manifest           map[string]bool
	// Old and New read a file's content in the parent and in the commit.
	Old func(path string) (string, error)
	New func(path string) (string, error)
}

// ParseDiff reads the output of
// git diff-tree -p -U0 --no-ext-diff --no-color -M -r --root --src-prefix=a/ --dst-prefix=b/
// run with core.quotepath=false. Anything before the first "diff --git" line
// (the commit id) is ignored.
func ParseDiff(r io.Reader) ([]FileDiff, error) {
	br := bufio.NewReaderSize(r, 64<<10)
	p := &parser{}
	for {
		line, err := readLine(br)
		eof := errors.Is(err, io.EOF)
		if err != nil && !eof {
			return nil, err
		}
		if eof && line == "" {
			return p.files, nil
		}
		p.feed(line)
		if eof { // a last line without newline
			return p.files, nil
		}
	}
}

// parser holds the state between the lines of one diff.
type parser struct {
	files        []FileDiff
	inHunk       bool
	oldNo, newNo int
}

func (p *parser) feed(line string) {
	if strings.HasPrefix(line, "diff --git ") {
		p.files = append(p.files, FileDiff{Path: headerPath(strings.TrimPrefix(line, "diff --git "))})
		p.inHunk = false
		return
	}
	if len(p.files) == 0 { // the commit id before the first file
		return
	}
	cur := &p.files[len(p.files)-1]
	switch {
	case p.inHunk && line != "" && strings.ContainsRune("+- \\", rune(line[0])):
		addContent(cur, line, &p.oldNo, &p.newNo)
	case strings.HasPrefix(line, "@@ "):
		p.inHunk = true
		p.oldNo, p.newNo = hunkStarts(line)
	case !p.inHunk:
		headerLine(cur, line)
	}
}

// addContent records one hunk body line and advances the line counters.
func addContent(f *FileDiff, line string, oldNo, newNo *int) {
	switch line[0] {
	case '+':
		f.Added = append(f.Added, line[1:])
		f.AddedAt = append(f.AddedAt, *newNo)
		*newNo++
	case '-':
		f.Removed = append(f.Removed, line[1:])
		f.RemovedAt = append(f.RemovedAt, *oldNo)
		*oldNo++
	}
}

// headerLine handles the extended header lines of one file.
func headerLine(f *FileDiff, line string) {
	switch {
	case strings.HasPrefix(line, "rename from "):
		f.OldPath = unquote(strings.TrimPrefix(line, "rename from "))
	case strings.HasPrefix(line, "rename to "):
		f.Path = unquote(strings.TrimPrefix(line, "rename to "))
	case strings.HasPrefix(line, "new file mode "):
		f.Created = true
	case strings.HasPrefix(line, "deleted file mode "):
		f.Deleted = true
	case strings.HasPrefix(line, "Binary files "), strings.HasPrefix(line, "GIT binary patch"):
		f.Binary = true
	}
}

// hunkStarts reads "@@ -a[,b] +c[,d] @@ ..." and returns a and c.
func hunkStarts(line string) (oldStart, newStart int) {
	fields := strings.Fields(line)
	if len(fields) < 3 {
		return 0, 0
	}
	return startOf(fields[1]), startOf(fields[2])
}

func startOf(s string) int {
	s = strings.TrimLeft(s, "-+")
	if i := strings.IndexByte(s, ','); i >= 0 {
		s = s[:i]
	}
	n, _ := strconv.Atoi(s)
	return n
}

// headerPath extracts the path from `a/X b/X` (each side possibly C-quoted).
// For a rename the two sides differ and the rename lines override this result.
func headerPath(rest string) string {
	if strings.HasPrefix(rest, `"`) {
		first, _, ok := cutQuoted(rest)
		if !ok {
			return ""
		}
		return trimPrefixAB(unquote(first))
	}
	if i := strings.Index(rest, ` "b/`); i >= 0 && strings.HasSuffix(rest, `"`) {
		return trimPrefixAB(unquote(rest[i+1:]))
	}
	n := (len(rest) - len("a/ b/")) / 2
	if n > 0 && len(rest) == 2*n+len("a/ b/") && rest[2:2+n] == rest[len(rest)-n:] {
		return rest[2 : 2+n]
	}
	return "" // ambiguous: a rename supplies its own lines
}

func trimPrefixAB(p string) string {
	if len(p) > 2 && (p[:2] == "a/" || p[:2] == "b/") {
		return p[2:]
	}
	return p
}

// cutQuoted splits a leading C-quoted token from s.
func cutQuoted(s string) (token, rest string, ok bool) {
	for i := 1; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '"':
			return s[:i+1], strings.TrimPrefix(s[i+1:], " "), true
		}
	}
	return "", "", false
}

// unquote undoes git's C-quoting; an unquoted string is returned as is.
func unquote(s string) string {
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		if u, err := strconv.Unquote(s); err == nil {
			return u
		}
	}
	return s
}

// readLine reads one line without its newline, keeping at most maxLineBytes
// of it; the rest of a longer line is dropped. A final line without newline
// is returned together with io.EOF.
func readLine(br *bufio.Reader) (string, error) {
	var buf []byte
	for {
		chunk, err := br.ReadSlice('\n')
		if err == nil {
			chunk = chunk[:len(chunk)-1]
		}
		if room := maxLineBytes - len(buf); room > 0 {
			buf = append(buf, chunk[:min(room, len(chunk))]...)
		}
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		line := string(buf)
		return line, err
	}
}
