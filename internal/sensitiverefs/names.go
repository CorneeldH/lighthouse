// Package sensitiverefs checks a repository for references that must not be committed:
// patterns from a config in the repo and a per-repo list of names kept outside it.
package sensitiverefs

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/hostconfig"
)

// Name is one entry of the name list: a kind ("person", "client", ...) and the value to find.
type Name struct{ Kind, Value string }

var (
	// ErrMissing: neither the list file nor the CI secret exists.
	ErrMissing = errors.New("name list missing")
	// ErrEmpty: the list exists but holds no names.
	ErrEmpty = errors.New("name list empty")
)

// ParseError reports a malformed line. It carries the line number and never the line.
type ParseError struct{ Line int }

func (e *ParseError) Error() string {
	return fmt.Sprintf("name list: line %d is not 'kind: name'", e.Line)
}

// HostDir is the directory of host.toml, where the name lists live.
func HostDir() string { return filepath.Dir(hostconfig.Path()) }

// ListPath is the list file of a repo ("owner/repo") under hostDir.
func ListPath(hostDir, repo string) string {
	return filepath.Join(hostDir, "sensitive-refs", strings.ReplaceAll(repo, "/", "__")+".txt")
}

// ParseList reads lines 'kind: name'; blank lines and '#' lines are skipped.
func ParseList(r io.Reader) ([]Name, error) {
	var names []Name
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		kind, value, ok := strings.Cut(line, ":")
		kind, value = strings.TrimSpace(kind), strings.TrimSpace(value)
		if !ok || kind == "" || value == "" || strings.ContainsAny(kind, " \t") {
			return nil, &ParseError{Line: n}
		}
		names = append(names, Name{Kind: kind, Value: value})
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("name list: read failed: %w", err)
	}
	return names, nil
}

// LoadList reads the list file of repo under hostDir; only when that file does not exist
// does it parse ciSecret (the text of LIGHTHOUSE_SENSITIVE_REFS). A file always wins.
func LoadList(hostDir, repo, ciSecret string) ([]Name, error) {
	var src io.Reader
	f, err := os.Open(ListPath(hostDir, repo))
	switch {
	case err == nil:
		defer func() { _ = f.Close() }()
		src = f
	case errors.Is(err, os.ErrNotExist):
		if strings.TrimSpace(ciSecret) == "" {
			return nil, ErrMissing
		}
		src = strings.NewReader(ciSecret)
	default:
		return nil, fmt.Errorf("name list unreadable: %w", err)
	}
	names, err := ParseList(src)
	if err != nil {
		return nil, err
	}
	if len(names) == 0 {
		return nil, ErrEmpty
	}
	return names, nil
}

// StateMarker starts the file the tick leaves in the state directory in place of a list it
// could not read: `unreadable = "<reason>"`. LoadStateList reads it as a missing list.
const StateMarker = "unreadable = "

// RenderList writes names as the lines ParseList reads, one 'kind: name' per line.
func RenderList(names []Name) []byte {
	var b strings.Builder
	for _, n := range names {
		b.WriteString(n.Kind + ": " + n.Value + "\n")
	}
	return []byte(b.String())
}

// LoadStateList reads the copy of the list of repo that the tick left under stateDir
// (ListPath(stateDir, repo)), for a run that cannot read host.toml. No copy, or the marker of a
// list the tick could not read, is ErrMissing: a run never falls back to the CI secret.
func LoadStateList(stateDir, repo string) ([]Name, error) {
	data, err := os.ReadFile(ListPath(stateDir, repo))
	switch {
	case errors.Is(err, os.ErrNotExist):
		return nil, ErrMissing
	case err != nil:
		return nil, fmt.Errorf("name list unreadable: %w", err)
	case strings.HasPrefix(string(data), StateMarker):
		return nil, ErrMissing
	}
	names, err := ParseList(strings.NewReader(string(data)))
	if err != nil {
		return nil, err
	}
	if len(names) == 0 {
		return nil, ErrEmpty
	}
	return names, nil
}

// errEmptyValue: a name without a value would match at every word boundary.
var errEmptyValue = errors.New("name list: an entry has an empty name")

// Match reports whether line holds the name as a whole word, ignoring case. A word boundary
// is a non-letter, non-digit, non-underscore rune (Unicode-aware, unlike \b). An empty name
// matches nothing. Check compiles each name once through matcher instead.
func (n Name) Match(line string) bool {
	re, err := n.matcher()
	return err == nil && re.MatchString(line)
}

// matcher compiles the whole-word pattern of n; it refuses an empty value.
func (n Name) matcher() (*regexp.Regexp, error) {
	if n.Value == "" {
		return nil, errEmptyValue
	}
	return regexp.Compile(`(?i)(?:^|[^\p{L}\p{N}_])` + regexp.QuoteMeta(n.Value) + `(?:[^\p{L}\p{N}_]|$)`)
}
