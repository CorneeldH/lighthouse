package scratch

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Session is one Claude Code session with its directories under the scratch root.
type Session struct {
	ID string // the session id, a UUID
	// Dirs holds the scratchpad first: the project directories carry the session id, which is
	// what finds the scratchpad again after a removal that failed halfway.
	Dirs []string
}

const (
	// userPrefix marks the per-user directories of Claude Code directly under the scratch root.
	userPrefix = "claude-"
	// shortDir holds the scratchpads by short id: claude-<uid>/s/<short id>/scratchpad.
	shortDir = "s"
	// projectPrefix starts every project directory: the path of the project with / as -.
	projectPrefix = "-"
)

var sessionIDPattern = regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)

// shortID is the directory name Claude Code gives the scratchpad of a session: the first eight
// bytes of the SHA-256 of the session id, modulo 10^12, in twelve digits. Claude Code does not
// document it; it was measured on version 2.1.358 (#1255). When another version names the
// directory otherwise, no session matches it and it is kept.
func shortID(id string) string {
	sum := sha256.Sum256([]byte(id))
	return fmt.Sprintf("%012d", binary.BigEndian.Uint64(sum[:8])%1_000_000_000_000)
}

// TranscriptIDs returns the session ids that have a transcript under the Claude Code
// configuration directory (projects/<project>/<session id>.jsonl).
func TranscriptIDs(configDir string) []string {
	projects := filepath.Join(configDir, "projects")
	dirs, err := subdirs(projects, func(string) bool { return true })
	if err != nil {
		return nil
	}
	var ids []string
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if id, ok := strings.CutSuffix(e.Name(), ".jsonl"); ok && sessionIDPattern.MatchString(id) {
				ids = append(ids, id)
			}
		}
	}
	return ids
}

// sessions lists the sessions under root with their directories, real directories at every
// level: claude-<uid>/<project>/<session id> and claude-<uid>/s/<short id>. A short id is only
// taken when it belongs to a session id from a project directory or from known. A directory that
// cannot be read is left out and its error joined, next to the sessions of the others.
func sessions(root string, known []string) ([]Session, error) {
	users, err := subdirs(root, func(n string) bool { return strings.HasPrefix(n, userPrefix) })
	if err != nil {
		return nil, err
	}
	var out []Session
	var errs []error
	for _, user := range users {
		found, err := userSessions(user, known)
		out = append(out, found...)
		errs = append(errs, err)
	}
	return out, errors.Join(errs...)
}

// userSessions lists the sessions under one claude-<uid> directory.
func userSessions(user string, known []string) ([]Session, error) {
	ids, projectDirs, projectErr := projectSessions(user)
	short, shortErr := shortDirs(user)
	var out []Session
	seen := map[string]bool{}
	for _, id := range append(ids, known...) {
		if seen[id] {
			continue
		}
		seen[id] = true
		dirs := projectDirs[id]
		if dir, ok := short[shortID(id)]; ok {
			dirs = append([]string{dir}, dirs...)
		}
		if len(dirs) > 0 {
			out = append(out, Session{ID: id, Dirs: dirs})
		}
	}
	return out, errors.Join(projectErr, shortErr)
}

// projectSessions returns the session ids in the project directories of user, in directory
// order, and the directories of each: a session that changed project has more than one.
func projectSessions(user string) ([]string, map[string][]string, error) {
	projects, err := subdirs(user, func(n string) bool { return strings.HasPrefix(n, projectPrefix) })
	if err != nil {
		return nil, nil, err
	}
	var ids []string
	var errs []error
	dirs := map[string][]string{}
	for _, project := range projects {
		found, err := subdirs(project, sessionIDPattern.MatchString)
		errs = append(errs, err)
		for _, dir := range found {
			id := filepath.Base(dir)
			ids = append(ids, id)
			dirs[id] = append(dirs[id], dir)
		}
	}
	return ids, dirs, errors.Join(errs...)
}

// shortDirs maps the short ids of user to their directories; none without an s directory.
func shortDirs(user string) (map[string]string, error) {
	base := filepath.Join(user, shortDir)
	if ok, err := realDir(base); err != nil || !ok {
		return nil, err
	}
	found, err := subdirs(base, func(string) bool { return true })
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(found))
	for _, dir := range found {
		out[filepath.Base(dir)] = dir
	}
	return out, nil
}
