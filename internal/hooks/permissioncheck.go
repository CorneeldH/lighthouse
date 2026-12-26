package hooks

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/dirglob"
	"github.com/CorneeldH/lighthouse/internal/hook"
)

func init() { hook.Register("permission-check", permissionCheck) }

const (
	permPrefix   = "permission-check: COULD NOT CHECK — "
	commandChars = 80
)

var (
	permissionKinds = map[string]bool{"permission_prompt": true, "worker_permission_prompt": true}
	pathKeys        = []string{"file_path", "path", "notebook_path"}
	toUse           = regexp.MustCompile(`to use (\S+)`)
)

// permissionCheck notes a permission prompt of a controller run in
// <LIGHTHOUSE_STATE_DIR>/runs/<run>/permission.json, so the dispatcher can tell a session
// waiting for a permission from a silent one. Notification hook: always code 0, never output;
// a note that cannot be written says COULD NOT CHECK on stderr.
func permissionCheck(_ context.Context, root string, _ string, p hook.Payload) hook.Result {
	run := os.Getenv("LIGHTHOUSE_CONTROLLER_RUN")
	if !uuidShape.MatchString(run) {
		return hook.Result{}
	}
	state := os.Getenv("LIGHTHOUSE_STATE_DIR")
	if state == "" {
		return hook.Result{Stderr: permPrefix + "LIGHTHOUSE_STATE_DIR is empty\n"}
	}
	if err := notePermission(filepath.Join(state, "runs", run, "permission.json"), root, p.Raw, time.Now()); err != nil {
		return hook.Result{Stderr: permPrefix + strings.ReplaceAll(err.Error(), "\n", " ") + "\n"}
	}
	return hook.Result{}
}

// permissionNote is the file the dispatcher reads; the field order is the contract's. Missing and
// Worktree came later: a note without them is one whose path counts as existing.
type permissionNote struct {
	Version  int    `json:"version"`
	At       string `json:"at"`
	Tool     string `json:"tool"`
	Path     string `json:"path"`
	Thread   string `json:"thread"`
	Message  string `json:"message"`
	Missing  bool   `json:"missing,omitempty"`
	Worktree string `json:"worktree,omitempty"`
	// ResolvedPath is Path made absolute with its symlinks followed, for the permission floor;
	// empty when the path cannot be resolved (a bad tool, no base, a ".." element).
	ResolvedPath string `json:"resolved_path,omitempty"`
	// ResolvedWorktree is Worktree with its symlinks followed, the root ResolvedPath is compared with;
	// empty when it cannot be resolved.
	ResolvedWorktree string `json:"resolved_worktree,omitempty"`
}

// notePermission writes the note for a permission prompt; any other payload writes nothing.
// worktree is the repository root of the session; without one the payload's cwd stands in.
func notePermission(target, worktree string, raw []byte, now time.Time) error {
	var payload any
	if err := json.Unmarshal(raw, &payload); err != nil {
		return err
	}
	data, ok := payload.(map[string]any)
	if !ok {
		return nil
	}
	if kind, _ := data["notification_type"].(string); !permissionKinds[kind] {
		return nil
	}
	message, _ := data["message"].(string)
	var found *toolUseAt
	if transcript, _ := data["transcript_path"].(string); transcript != "" {
		found = newestToolUse(transcript)
	}
	if found == nil {
		found = &toolUseAt{}
		if m := toUse.FindStringSubmatch(message); m != nil {
			found.tool = m[1]
		}
	}
	if worktree == "" {
		worktree, _ = data["cwd"].(string)
	}
	return writeNote(target, permissionNote{
		Version: 1,
		// Milliseconds, as transcript lines have them: the tool_use behind the prompt is
		// usually written in the same second.
		At:               now.UTC().Format("2006-01-02T15:04:05.000Z"),
		Tool:             found.tool,
		Path:             found.path,
		Thread:           found.thread,
		Message:          message,
		Missing:          missingPath(found.tool, found.path, worktree),
		Worktree:         worktree,
		ResolvedPath:     resolvedPath(found.tool, found.path, worktree),
		ResolvedWorktree: resolvedWorktree(worktree),
	})
}

// fileTools are the built-in tools whose path is local. Any other tool (Bash, an MCP tool with a
// path of its own) never has a missing path: its prompt needs the allow rule.
var fileTools = map[string]bool{
	"Read": true, "Edit": true, "MultiEdit": true, "Write": true, "NotebookEdit": true, "Glob": true, "Grep": true,
}

// missingPath reports whether the path a file tool asked for does not exist, here and now: an
// allow rule does not help then. A Write makes its file, so for it only the directory counts. An
// error other than "does not exist" says nothing: not missing.
func missingPath(tool, path, base string) bool {
	if !fileTools[tool] || path == "" {
		return false
	}
	if !filepath.IsAbs(path) {
		if base == "" {
			return false
		}
		path = filepath.Join(base, path)
	}
	if tool == "Write" {
		path = filepath.Dir(path)
	}
	_, err := os.Stat(path)
	return errors.Is(err, fs.ErrNotExist)
}

// resolvedPath is the absolute path of a file tool with every symlink followed: the longest
// existing prefix goes through EvalSymlinks, the rest (a file the tool will make) is appended. It
// is "" for another tool, an empty path, a relative path without base, a path with a ".." element
// (lexical cleaning would hide where a link leads), a prefix that cannot be resolved, and an
// existing directory: a rule on it may cover the whole subtree, so the floor leaves it unresolved.
func resolvedPath(tool, path, base string) string {
	if !fileTools[tool] || path == "" {
		return ""
	}
	if !filepath.IsAbs(path) {
		if base == "" {
			return ""
		}
		path = filepath.Join(base, path)
	}
	if slices.Contains(strings.Split(filepath.ToSlash(path), "/"), "..") {
		return ""
	}
	return resolveExisting(filepath.Clean(path))
}

// resolveExisting follows the symlinks of the longest existing prefix of the clean absolute path
// and appends the rest; "" when that prefix cannot be resolved, or is the whole path and a directory.
func resolveExisting(path string) string {
	rest := ""
	for prefix := path; ; prefix = filepath.Dir(prefix) {
		if _, err := os.Lstat(prefix); err == nil {
			real, err := filepath.EvalSymlinks(prefix)
			if err != nil || rest == "" && isDir(real) {
				return ""
			}
			return filepath.Join(real, rest)
		}
		if prefix == filepath.Dir(prefix) {
			return ""
		}
		rest = filepath.Join(filepath.Base(prefix), rest)
	}
}

// resolvedWorktree is the worktree with its symlinks followed; "" when it is empty, not
// absolute or cannot be resolved.
func resolvedWorktree(worktree string) string {
	if worktree == "" || !filepath.IsAbs(worktree) {
		return ""
	}
	real, err := filepath.EvalSymlinks(worktree)
	if err != nil {
		return ""
	}
	return real
}

type toolUseAt struct {
	at                 time.Time
	tool, path, thread string
}

// newestToolUse is the newest tool_use (by timestamp) in transcript and in
// <transcript without its suffix>/subagents/*.jsonl; nil without one. On a tie the later one
// read wins, the subagent files in name order after the main transcript.
func newestToolUse(transcript string) *toolUseAt {
	best := newestIn(transcript, "", nil)
	base := filepath.Base(transcript)
	stem := transcript
	if ext := filepath.Ext(base); ext != base {
		stem = strings.TrimSuffix(transcript, ext)
	}
	files, _ := dirglob.Glob(stem, "subagents/*.jsonl")
	for _, f := range files {
		best = newestIn(f, strings.TrimSuffix(filepath.Base(f), ".jsonl"), best)
	}
	return best
}

// newestIn is the newest tool_use of file, if not older than best; an unreadable file or a bad
// line is skipped.
func newestIn(file, thread string, best *toolUseAt) *toolUseAt {
	b, err := os.ReadFile(file)
	if err != nil {
		return best
	}
	text := strings.ReplaceAll(strings.ReplaceAll(string(b), "\r\n", "\n"), "\r", "\n")
	for _, line := range strings.Split(text, "\n") {
		var entry struct {
			Type      string `json:"type"`
			Timestamp any    `json:"timestamp"`
			Message   struct {
				Content []any `json:"content"`
			} `json:"message"`
		}
		if json.Unmarshal([]byte(line), &entry) != nil || entry.Type != "assistant" {
			continue
		}
		at := moment(entry.Timestamp)
		for _, c := range entry.Message.Content {
			block, _ := c.(map[string]any)
			if block["type"] != "tool_use" {
				continue
			}
			name, ok := block["name"].(string)
			input, isMap := block["input"].(map[string]any)
			if !ok || !isMap {
				continue
			}
			if best == nil || !at.Before(best.at) {
				best = &toolUseAt{at: at, tool: name, path: toolPath(name, input), thread: thread}
			}
		}
	}
	return best
}

// moment is the timestamp of a transcript line; the zero time, older than all, when it has none.
// A time without an offset is UTC.
func moment(v any) time.Time {
	s, ok := v.(string)
	if !ok {
		return time.Time{}
	}
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t
	}
	for _, layout := range []string{"2006-01-02T15:04:05.999999999", "2006-01-02 15:04:05.999999999Z07:00",
		"2006-01-02 15:04:05.999999999", "2006-01-02T15:04", "2006-01-02"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t
		}
	}
	return time.Time{}
}

// toolPath is the first 80 characters of a Bash command, else the first path argument.
func toolPath(name string, input map[string]any) string {
	if name == "Bash" {
		command, _ := input["command"].(string)
		if r := []rune(command); len(r) > commandChars {
			return string(r[:commandChars])
		}
		return command
	}
	for _, key := range pathKeys {
		if s, ok := input[key].(string); ok {
			return s
		}
	}
	return ""
}

// writeNote writes note atomically with mode 0600: a tmp file in the same dir, then rename.
func writeNote(target string, note permissionNote) error {
	dir := filepath.Dir(target)
	if err := os.MkdirAll(dir, 0o777); err != nil {
		return err
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(note); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".permission-*.tmp")
	if err != nil {
		return err
	}
	_, werr := tmp.Write(buf.Bytes())
	cerr := tmp.Close()
	err = errors.Join(werr, cerr)
	if err == nil {
		err = os.Chmod(tmp.Name(), 0o600)
	}
	if err == nil {
		err = os.Rename(tmp.Name(), target)
	}
	if err != nil {
		_ = os.Remove(tmp.Name())
	}
	return err
}
