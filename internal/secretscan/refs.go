package secretscan

import (
	"bufio"
	"fmt"
	"io"
	"strings"
)

// RefLine is one line of the pre-push hook's stdin.
type RefLine struct{ LocalRef, LocalSHA, RemoteRef, RemoteSHA string }

// Route says what a push carries and how each part is scanned.
type Route struct {
	Checkpoints map[string]string // checkpoint ref -> local sha
	Tips        []string          // distinct local shas to scan as a commit range
	Excludes    []string          // "^<sha>" per remote sha the remote has and we know
	Labels      []string          // "<local_ref> -> <remote_ref>" per scanned ref
}

// Blocked is an entire ref headed for a remote that is not the checkpoint remote.
type Blocked struct{ Msg string }

func (b *Blocked) Error() string { return b.Msg }

// ParseRefLines reads `<local ref> <local sha> <remote ref> <remote sha>` lines;
// empty lines are skipped and missing trailing fields are empty, as with `read -r`.
func ParseRefLines(r io.Reader) ([]RefLine, error) {
	var out []RefLine
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) == 0 {
			continue
		}
		var l RefLine
		l.LocalRef = f[0]
		if len(f) > 1 {
			l.LocalSHA = f[1]
		}
		if len(f) > 2 {
			l.RemoteRef = f[2]
		}
		if len(f) > 3 {
			l.RemoteSHA = f[3]
		}
		out = append(out, l)
	}
	return out, sc.Err()
}

// IsDeletion reports a line that deletes the remote ref: it sends no commit.
func (l RefLine) IsDeletion() bool { return l.LocalRef == "" || allZeros(l.LocalSHA) }

// IsEntire reports a line with an entire ref on either side.
func (l RefLine) IsEntire() bool { return isEntireRef(l.LocalRef) || isEntireRef(l.RemoteRef) }

func isEntireRef(ref string) bool {
	return strings.HasPrefix(ref, "refs/entire/") || strings.HasPrefix(ref, "refs/heads/entire/")
}

func isCheckpointRef(ref string) bool { return strings.HasPrefix(ref, "refs/entire/") }

// allZeros reports whether s holds only '0' (an empty s counts, as in the shell case).
func allZeros(s string) bool { return strings.Trim(s, "0") == "" }

// Classify routes the ref lines of a push. Deletions are skipped; an entire ref
// (on either side) to a remote that is not the checkpoint remote is a *Blocked.
// hasCommit tells whether a remote sha is a commit known locally.
func Classify(lines []RefLine, checkpointRemote bool, remote, url string, hasCommit func(sha string) bool) (Route, error) {
	route := Route{Checkpoints: map[string]string{}}
	seen := map[string]bool{}
	for _, l := range lines {
		if l.IsDeletion() {
			continue
		}
		if l.IsEntire() && !checkpointRemote {
			return Route{}, &Blocked{Msg: fmt.Sprintf(
				"pre-push: BLOCKED — %s -> %s is an entire ref, and '%s' (%s) is not the checkpoint remote.\n"+
					"          Checkpoints hold agent transcripts; they go only to the private checkpoint remote.",
				l.LocalRef, l.RemoteRef, remote, url)}
		}
		if isCheckpointRef(l.LocalRef) || isCheckpointRef(l.RemoteRef) {
			route.Checkpoints[l.LocalRef] = l.LocalSHA
			continue
		}
		remoteRef := l.RemoteRef
		if remoteRef == "" {
			remoteRef = "?"
		}
		route.Labels = append(route.Labels, l.LocalRef+" -> "+remoteRef)
		if !seen[l.LocalSHA] {
			seen[l.LocalSHA] = true
			route.Tips = append(route.Tips, l.LocalSHA)
		}
		if !allZeros(l.RemoteSHA) && hasCommit(l.RemoteSHA) {
			route.Excludes = append(route.Excludes, "^"+l.RemoteSHA)
		}
	}
	return route, nil
}
