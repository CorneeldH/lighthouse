package dispatch

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/CorneeldH/lighthouse/internal/workplace"
)

// RunState is what a tick measured of one open run besides its stand. A run that is in
// RepoInput.Runs was measured; a field left zero found nothing.
type RunState struct {
	Gone       bool                  `json:"gone,omitempty"`       // the workplace no longer knows the workspace
	SessionAt  time.Time             `json:"session_at,omitzero"`  // forge updated_at of the run's session
	Transcript *workplace.Transcript `json:"transcript,omitempty"` // nil: not measurable
	// TranscriptUnmeasurable is true when the workplace should hold the transcript but could not
	// show it (a container run whose transcript is not on this host, #514). A forge stand done
	// then proves nothing: claude may have ended its turn for a background task.
	TranscriptUnmeasurable bool        `json:"transcript_unmeasurable,omitempty"`
	Permission             *Permission `json:"permission,omitempty"`
	// Unit is the process unit of the run's agent (#1159); nil: not measurable (another node, a
	// workplace without units, or a read that failed). Only a measured, inactive unit says the
	// agent is gone; the software profile's unit is Shared and needs NoSession as well (#1207).
	Unit *workplace.UnitState `json:"unit,omitempty"`
	// NoSession is true when the forge was read in this tick and names no session of the run's
	// workspace that is still working or waiting (#1207). It says nothing alone: with a shared
	// unit (the software profile) it proves the agent gone only together with a stopped unit.
	NoSession  bool        `json:"no_session,omitempty"`
	PostFailed *PostFailed `json:"post_failed,omitempty"` // the note of a failed post
	// After is the measure of the workspace of an investigation run (trigger investigate) in this
	// tick, which settle compares with the measure of its start (spec §B3, AC2); nil for any
	// other run, and for an investigation run nothing could be measured of.
	After *Measure `json:"after,omitempty"`
	// SensitiveRefs is the note the forge guard of the run's session left when it refused a write
	// (#1170); nil without one, and for a run on a node, whose state directory is not this one.
	SensitiveRefs *SensitiveRefs `json:"sensitive_refs,omitempty"`
}

// UnitStopped reports whether the unit of the run was measured and says the agent is gone: not
// running, and for a shared unit (software profile) also with no running session in the forge.
// An unmeasured unit, or one of two reads that did not both hold, says nothing.
func (s RunState) UnitStopped() bool {
	u := s.Unit
	return u != nil && !u.Active && (!u.Shared || s.NoSession)
}

// Measure is what the controller measured of the workspace of an investigation run: whether it is
// dirty, whether it has commits origin has not, and the sha of origin/<branch> ("" when origin
// has no such branch). OK is false when a part did not answer: then the other fields say nothing.
type Measure struct {
	Dirty     bool   `json:"dirty"`
	Unpushed  bool   `json:"unpushed"`
	RemoteSHA string `json:"remote_sha"`
	OK        bool   `json:"ok"`
}

// Permission is the permission prompt the session of a run last showed, as the
// permission-check hook wrote it.
type Permission struct {
	At     time.Time `json:"at"`
	Tool   string    `json:"tool"`
	Path   string    `json:"path"`
	Thread string    `json:"thread"` // "" the main transcript, else the subagent's file stem
	// Missing: the path did not exist when the session asked; Worktree: the repository root of
	// the session. A note from before these fields has neither: its path counts as existing.
	Missing  bool   `json:"missing,omitempty"`
	Worktree string `json:"worktree,omitempty"`
	// ResolvedPath is Path made absolute with its symlinks followed, as the hook resolved it where
	// the path lives; empty in an older note or when the hook could not resolve it.
	ResolvedPath string `json:"resolved_path,omitempty"`
	// ResolvedWorktree is Worktree with its symlinks followed: the root ResolvedPath is compared with.
	ResolvedWorktree string `json:"resolved_worktree,omitempty"`
	// Candidates are the files in the run's worktree that FindInWorktree gives for Path: measured
	// by the controller (gather), never written by the hook. Empty is "no hit" on self, and also
	// "not measured" for a run on a node (its worktree is on the node): Decide must not read an
	// empty list as "the file does not exist".
	Candidates []string `json:"candidates,omitempty"`
}

// OfRun reports whether the note belongs to the run that started at started: a resume reuses the
// session and its note, so a note from before the run's start is one of an earlier run.
func (p *Permission) OfRun(started time.Time) bool {
	return !p.At.Before(started)
}

// Searchable reports whether gather searches the run's worktree for the note's path: a missing
// path, of a session with a worktree, in a note of the run that started at started.
func (p *Permission) Searchable(started time.Time) bool {
	return p.Missing && p.Worktree != "" && p.OfRun(started)
}

// Duration is a time.Duration that reads and writes as text ("1h").
type Duration time.Duration

// MarshalText writes d as time.Duration.String does.
func (d Duration) MarshalText() ([]byte, error) {
	return []byte(time.Duration(d).String()), nil
}

// UnmarshalText reads d with time.ParseDuration.
func (d *Duration) UnmarshalText(b []byte) error {
	v, err := time.ParseDuration(string(b))
	if err != nil {
		return fmt.Errorf("dispatch: duration %q: %w", b, err)
	}
	*d = Duration(v)
	return nil
}

// permissionVersion is the version of the note the permission-check hook writes.
const permissionVersion = 1

// PermissionPath is <stateDir>/runs/<sessionID>/permission.json, the note ReadPermission
// reads. It checks nothing.
func PermissionPath(stateDir, sessionID string) string {
	return filepath.Join(stateDir, "runs", sessionID, "permission.json")
}

// ReadPermission reads <stateDir>/runs/<sessionID>/permission.json: the note the
// permission-check hook writes for the run whose LIGHTHOUSE_CONTROLLER_RUN is sessionID. No
// note is nil, nil; a note that does not parse, has another version or no time is an error.
func ReadPermission(stateDir, sessionID string) (*Permission, error) {
	if err := checkFileName(sessionID); err != nil {
		return nil, err
	}
	path := PermissionPath(stateDir, sessionID)
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("dispatch: permission note: %w", err)
	}
	p, err := ParsePermission(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return p, nil
}

// ParsePermission reads the bytes of a permission note, as the permission-check hook writes
// it, on this host or on a node. A note that does not parse, has another version or no time is
// an error.
func ParsePermission(data []byte) (*Permission, error) {
	var note struct {
		Version int `json:"version"`
		Permission
	}
	if err := json.Unmarshal(data, &note); err != nil {
		return nil, fmt.Errorf("dispatch: permission note: %w", err)
	}
	if note.Version != permissionVersion {
		return nil, fmt.Errorf("dispatch: permission note: version %d, want %d", note.Version, permissionVersion)
	}
	if note.At.IsZero() {
		return nil, errors.New("dispatch: permission note: no time")
	}
	return &note.Permission, nil
}

// checkFileName refuses a session id that would name another file than the run's own.
func checkFileName(sessionID string) error {
	if sessionID == "" || sessionID == "." || sessionID == ".." || filepath.Base(sessionID) != sessionID {
		return fmt.Errorf("dispatch: session id %q is no file name", sessionID)
	}
	return nil
}

// sensitiveRefsVersion is the version of the note the forge guard writes.
const sensitiveRefsVersion = 1

// Kinds of a sensitive-refs note: the guard found a pattern or a name, or could not check.
const (
	SensitiveRefsRefused       = "refused"
	SensitiveRefsCouldNotCheck = "could_not_check"
)

// SensitiveRefs is the note of the forge guard of a controller run: the kind of its last refusal
// and how many writes it refused. It holds only fixed fields, never a value, a line or a path.
// At is the modification time of the file, so a note of an earlier run on the same session is
// told apart (OfRun).
type SensitiveRefs struct {
	Kind  string    `json:"kind"`
	Count int       `json:"count"`
	At    time.Time `json:"at"`
}

// OfRun reports whether n is a note of the run that started at started; nil is none.
func (n *SensitiveRefs) OfRun(started time.Time) bool {
	return n != nil && !n.At.Before(started)
}

// sensitiveRefsFile is the file the guard writes; At is not in it.
type sensitiveRefsFile struct {
	Version int    `json:"version"`
	Kind    string `json:"kind"`
	Count   int    `json:"count"`
}

// SensitiveRefsPath is <stateDir>/runs/<sessionID>/sensitive-refs.json, the note
// ReadSensitiveRefs reads. It checks nothing.
func SensitiveRefsPath(stateDir, sessionID string) string {
	return filepath.Join(stateDir, "runs", sessionID, "sensitive-refs.json")
}

// ReadSensitiveRefs reads the note of the run whose LIGHTHOUSE_CONTROLLER_RUN is sessionID. No
// note is nil, nil. A note that does not parse or has another version still counts as a
// refusal (could not check): the guard wrote it, so a write of the run was refused.
func ReadSensitiveRefs(stateDir, sessionID string) (*SensitiveRefs, error) {
	if err := checkFileName(sessionID); err != nil {
		return nil, err
	}
	f, err := os.Open(SensitiveRefsPath(stateDir, sessionID))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("dispatch: sensitive-refs note: %w", err)
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return nil, fmt.Errorf("dispatch: sensitive-refs note: %w", err)
	}
	var note sensitiveRefsFile
	if err := json.NewDecoder(f).Decode(&note); err != nil || note.Version != sensitiveRefsVersion {
		return &SensitiveRefs{Kind: SensitiveRefsCouldNotCheck, At: info.ModTime()}, nil
	}
	return &SensitiveRefs{Kind: note.Kind, Count: note.Count, At: info.ModTime()}, nil
}

// NoteSensitiveRefs records one refused write of kind for the run sessionID: it replaces the note
// with the count of an earlier readable note plus one. The note holds only version, kind and count.
func NoteSensitiveRefs(stateDir, sessionID, kind string) error {
	if err := checkFileName(sessionID); err != nil {
		return err
	}
	count := 1
	if old, err := ReadSensitiveRefs(stateDir, sessionID); err == nil && old != nil {
		count = old.Count + 1
	}
	data, err := json.Marshal(sensitiveRefsFile{Version: sensitiveRefsVersion, Kind: kind, Count: count})
	if err != nil {
		return fmt.Errorf("dispatch: sensitive-refs note: %w", err)
	}
	if err := workplace.WriteFileAtomic(SensitiveRefsPath(stateDir, sessionID), append(data, '\n')); err != nil {
		return fmt.Errorf("dispatch: sensitive-refs note: %w", err)
	}
	return nil
}
