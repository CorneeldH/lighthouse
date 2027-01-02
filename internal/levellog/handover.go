package levellog

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// The files of a handover next to RunFileName in a run directory: a claimed file
// (level-log.<UnixNano>.claimed), its checkpoint (<claimed>.checkpoint, the number of lines
// handled, in decimal) and a claimed file kept for a human because it held a line that is no
// entry (level-log.<UnixNano>.unreadable). Next to RunsFileName they start with gate-runs.
const (
	claimedSuffix    = ".claimed"
	checkpointSuffix = ".checkpoint"
	unreadableSuffix = ".unreadable"
)

// runDirLog is one of the logbooks a controller run keeps in its run directory: its file, the
// prefix of its claimed files and how a line of it reads.
type runDirLog[E any] struct {
	file, prefix string
	parse        func(line []byte) (E, bool)
}

var (
	catchLog = runDirLog[Entry]{file: RunFileName, prefix: "level-log.", parse: parseEntry}
	runsLog  = runDirLog[RunEntry]{file: RunsFileName, prefix: "gate-runs.", parse: parseRunEntry}
)

// appendError is a failed appendTo: the handover of the whole run directory stops there, so the
// next call resumes from the checkpoint.
type appendError struct{ err error }

func (e appendError) Error() string { return e.err.Error() }
func (e appendError) Unwrap() error { return e.err }

// Handover moves the logbook of a controller run in runDir to appendTo, line by line, and is
// safe to repeat. It first finishes the claimed files an earlier call left, each from its
// checkpoint, then claims a non-empty RunFileName by renaming it (a hook that writes later makes
// a new one) and moves that. After every successful append the checkpoint holds the number of
// lines handled, so a crash repeats at most the one line between an append and its checkpoint; a
// file that is done goes away with its checkpoint. A line that is no entry is reported with its
// number and the file is kept as .unreadable, a checkpoint that holds no count keeps its claimed
// file; both are reported and the rest goes on. A failed append stops the run directory. moved
// counts the lines appendTo took; err joins one error per problem, each naming its path.
func Handover(runDir string, appendTo func(Entry) error) (moved int, err error) {
	return catchLog.handover(runDir, appendTo)
}

// HandoverRuns is Handover for the run logbook of a controller run, RunsFileName.
func HandoverRuns(runDir string, appendTo func(RunEntry) error) (moved int, err error) {
	return runsLog.handover(runDir, appendTo)
}

// handover moves the logbook l in runDir to appendTo; see Handover.
func (l runDirLog[E]) handover(runDir string, appendTo func(E) error) (moved int, err error) {
	claimed, err := l.claimedFiles(runDir)
	if err != nil {
		return 0, err
	}
	fresh, claimErr := l.claim(runDir)
	if fresh != "" {
		claimed = append(claimed, fresh)
	}
	// A failed claim does not strand the leftovers: they are finished first and the claim error
	// is reported with theirs.
	errs := []error{claimErr}
	for _, path := range claimed {
		n, err := l.finishClaimed(path, appendTo)
		moved += n
		if err == nil {
			continue
		}
		errs = append(errs, err)
		if errors.As(err, new(appendError)) {
			break
		}
	}
	return moved, errors.Join(errs...)
}

// claim renames a non-empty logbook file in runDir to a new claimed file and returns its path; ""
// when there is nothing to claim.
func (l runDirLog[E]) claim(runDir string) (string, error) {
	path := filepath.Join(runDir, l.file)
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) || (err == nil && info.Size() == 0) {
		return "", nil
	}
	if err == nil && !info.Mode().IsRegular() {
		err = errNotRegular(path)
	}
	if err != nil {
		return "", err
	}
	claimed := filepath.Join(runDir, fmt.Sprintf("%s%d%s", l.prefix, time.Now().UnixNano(), claimedSuffix))
	if err := os.Rename(path, claimed); err != nil {
		return "", err
	}
	return claimed, nil
}

// claimedPass is the handover of one claimed file: done lines handled (the checkpoint) and moved
// of them taken by appendTo.
type claimedPass[E any] struct {
	path, checkpoint string
	parse            func([]byte) (E, bool)
	appendTo         func(E) error
	done, moved      int
}

// finishClaimed moves the lines of the claimed file at path from its checkpoint on. It reads the
// file again until no line is new, so a hook that wrote through a handle it opened before the
// claim is still read, up to the moment of the last read; a write that lands between that read
// and the removal is lost (a window of microseconds). Then it removes the file and its checkpoint,
// or keeps it as .unreadable when any of its lines, also one before the checkpoint, is no entry.
func (l runDirLog[E]) finishClaimed(path string, appendTo func(E) error) (moved int, err error) {
	p := claimedPass[E]{path: path, checkpoint: path + checkpointSuffix, parse: l.parse, appendTo: appendTo}
	if p.done, err = readCheckpoint(p.checkpoint); err != nil {
		return 0, err
	}
	for {
		lines, err := readFileLines(path)
		if err != nil {
			return p.moved, err
		}
		if p.done >= len(lines) {
			return p.moved, closeClaimed(path, p.checkpoint, l.badLines(path, lines))
		}
		for _, line := range lines[p.done:] {
			if err := p.moveLine(line); err != nil {
				return p.moved, err
			}
		}
	}
}

// moveLine hands the next line to appendTo, unless it is no entry, and then moves the checkpoint
// past it. A failed append leaves the checkpoint. The verdict on bad lines is badLines, over the
// whole file, so it survives a resume.
func (p *claimedPass[E]) moveLine(line []byte) error {
	if e, ok := p.parse(line); ok {
		if err := p.appendTo(e); err != nil {
			return appendError{fmt.Errorf("%s: line %d: %w", p.path, p.done+1, err)}
		}
		p.moved++
	}
	p.done++
	return writeCheckpoint(p.checkpoint, p.done)
}

// badLines is one error per line of the claimed file at path that is no entry.
func (l runDirLog[E]) badLines(path string, lines [][]byte) []error {
	var bad []error
	for i, line := range lines {
		if _, ok := l.parse(line); !ok {
			bad = append(bad, fmt.Errorf("%s: line %d is no logbook entry", path, i+1))
		}
	}
	return bad
}

// closeClaimed removes a finished claimed file and its checkpoint; with bad lines it keeps the
// file as .unreadable and returns them.
func closeClaimed(path, checkpoint string, bad []error) error {
	if len(bad) == 0 {
		if err := os.Remove(path); err != nil {
			return err
		}
	} else {
		kept := strings.TrimSuffix(path, claimedSuffix) + unreadableSuffix
		if err := os.Rename(path, kept); err != nil {
			return err
		}
		bad = append(bad, fmt.Errorf("kept as %s", kept))
	}
	if err := os.Remove(checkpoint); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return errors.Join(bad...)
}

// readCheckpoint is the number of lines handled; 0 without a checkpoint.
func readCheckpoint(path string) (int, error) {
	raw, err := readRegular(path)
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil || n < 0 {
		return 0, fmt.Errorf("%s: checkpoint holds no line count: %q", path, bytes.TrimSpace(raw))
	}
	return n, nil
}

// writeCheckpoint replaces the checkpoint at path with n, through a rename so a crash never
// leaves half a number.
func writeCheckpoint(path string, n int) error {
	f, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	_, err = f.WriteString(strconv.Itoa(n) + "\n")
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(f.Name(), path)
	}
	if err != nil {
		_ = os.Remove(f.Name())
	}
	return err
}

// errNotRegular is the error for a path in a run directory that is not a regular file. The run
// directory is written by a container, so a symlink there must never be followed by the host.
func errNotRegular(path string) error {
	return fmt.Errorf("%s: not a regular file, left in place", path)
}

// readRegular reads the file at path, but refuses anything that is not a regular file, a symlink
// above all. It opens first and compares the handle with the Lstat of the path, so a swap between
// the check and the read is caught too.
func readRegular(path string) ([]byte, error) {
	before, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !before.Mode().IsRegular() {
		return nil, errNotRegular(path)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	after, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !after.Mode().IsRegular() || !os.SameFile(before, after) {
		return nil, errNotRegular(path)
	}
	return io.ReadAll(f)
}

// readFileLines are the lines of the file at path; a last line without a newline counts.
func readFileLines(path string) ([][]byte, error) {
	raw, err := readRegular(path)
	if err != nil {
		return nil, err
	}
	raw = bytes.TrimSuffix(raw, []byte("\n"))
	if len(raw) == 0 {
		return nil, nil
	}
	return bytes.Split(raw, []byte("\n")), nil
}

// maxComponent caps the component of a handed-over line: the first line is cut to maxLine, the
// component is not, and one line past the scanner's limit makes scanLog fail for the repo for good.
const maxComponent = 100

// parseEntry reads one logbook line; ok is false for a line that does not parse, has no component
// or has a component longer than maxComponent.
func parseEntry(line []byte) (Entry, bool) {
	var e Entry
	if json.Unmarshal(line, &e) != nil || e.Component == "" || len(e.Component) > maxComponent {
		return Entry{}, false
	}
	return e, true
}

// Pending says runDir holds logbook lines for Handover: a claimed file, or a non-empty
// RunFileName.
func Pending(runDir string) bool { return catchLog.pending(runDir) }

// PendingRuns says runDir holds run lines for HandoverRuns: a claimed file, or a non-empty
// RunsFileName.
func PendingRuns(runDir string) bool { return runsLog.pending(runDir) }

func (l runDirLog[E]) pending(runDir string) bool {
	if claimed, _ := l.claimedFiles(runDir); len(claimed) > 0 {
		return true
	}
	return nonEmpty(filepath.Join(runDir, l.file))
}

// claimedFiles are the claimed files in runDir, oldest first.
func (l runDirLog[E]) claimedFiles(runDir string) ([]string, error) {
	// Not filepath.Glob: a backslash or bracket in runDir would be read as a pattern.
	entries, err := os.ReadDir(runDir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if n := e.Name(); len(n) > len(l.prefix)+len(claimedSuffix) && strings.HasPrefix(n, l.prefix) && strings.HasSuffix(n, claimedSuffix) {
			out = append(out, filepath.Join(runDir, n))
		}
	}
	return out, nil
}
