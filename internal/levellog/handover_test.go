package levellog

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The lines of testdata/handover/three.jsonl, in order.
var threeLines = []string{"deleted-test: abc1234 a_test.go (1×)", "added-skip: def5678 b_test.go (2×)", "blocked"}

// claimedName is a claimed file as an earlier tick left it behind.
const claimedName = "level-log.1.claimed"

// runDirWith is a fresh run directory holding fixture under name.
func runDirWith(t *testing.T, fixture, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "handover", fixture))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// lineRecorder collects the lines handed to it; it fails from call failAt on (0: never).
type lineRecorder struct {
	lines  []string
	calls  int
	failAt int
}

func (r *lineRecorder) appendTo(e Entry) error {
	r.calls++
	if r.failAt > 0 && r.calls >= r.failAt {
		return errors.New("disk full")
	}
	r.lines = append(r.lines, e.Line)
	return nil
}

func dirNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func putCheckpoint(t *testing.T, dir, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, claimedName+".checkpoint"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Fails when Handover drops or reorders a line, loses the original time, or leaves the claimed
// file or its checkpoint behind.
func TestHandoverMovesAllLines(t *testing.T) {
	dir := runDirWith(t, "three.jsonl", RunFileName)
	var got []Entry
	moved, err := Handover(dir, func(e Entry) error { got = append(got, e); return nil })
	if err != nil || moved != 3 {
		t.Fatalf("Handover = %d, %v; want 3, nil", moved, err)
	}
	if len(got) != 3 || got[0].Component != "test-weakening-check" || got[2].Component != "main-commit-gate" {
		t.Fatalf("entries = %+v, want the three fixture lines", got)
	}
	if want := "2026-12-01T10:05:00Z"; got[1].At.UTC().Format("2006-01-02T15:04:05Z") != want {
		t.Errorf("At = %v, want the original %s", got[1].At, want)
	}
	for i, e := range got {
		if e.Line != threeLines[i] {
			t.Errorf("line %d = %q, want %q", i, e.Line, threeLines[i])
		}
	}
	if names := dirNames(t, dir); len(names) != 0 {
		t.Errorf("run dir holds %v, want nothing after a full handover", names)
	}
}

// Fails when a failed append does not stop at a checkpoint, or the next call starts over.
func TestHandoverFailureAfterNLinesResumesFromCheckpoint(t *testing.T) {
	dir := runDirWith(t, "three.jsonl", RunFileName)
	first := &lineRecorder{failAt: 3}
	moved, err := Handover(dir, first.appendTo)
	if err == nil || !strings.Contains(err.Error(), "disk full") || moved != 2 {
		t.Fatalf("Handover = %d, %v; want 2 and the append error", moved, err)
	}
	second := &lineRecorder{}
	if moved, err := Handover(dir, second.appendTo); err != nil || moved != 1 {
		t.Fatalf("second Handover = %d, %v; want 1, nil", moved, err)
	}
	if all := append(first.lines, second.lines...); !slices.Equal(all, threeLines) {
		t.Errorf("lines = %q, want each fixture line once, in order", all)
	}
	if names := dirNames(t, dir); len(names) != 0 {
		t.Errorf("run dir holds %v, want nothing", names)
	}
}

// Fails when a leftover claimed file is not resumed from its checkpoint: a crash then repeats more
// than the one line between an append and its checkpoint.
func TestHandoverCrashBeforeCleanupIsAtMostOneDuplicate(t *testing.T) {
	for name, tc := range map[string]struct {
		checkpoint string
		want       []string
	}{
		"crash before cleanup":                {"3\n", nil},
		"crash between append and checkpoint": {"2\n", []string{"blocked"}},
	} {
		t.Run(name, func(t *testing.T) {
			dir := runDirWith(t, "three.jsonl", claimedName)
			putCheckpoint(t, dir, tc.checkpoint)
			r := &lineRecorder{}
			if _, err := Handover(dir, r.appendTo); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(r.lines, tc.want) {
				t.Errorf("lines = %q, want %q", r.lines, tc.want)
			}
			if names := dirNames(t, dir); len(names) != 0 {
				t.Errorf("run dir holds %v, want nothing", names)
			}
		})
	}
}

// Fails when a handover leaves something a second pass moves again.
func TestSecondTickWritesNothingTwice(t *testing.T) {
	dir := runDirWith(t, "three.jsonl", RunFileName)
	r := &lineRecorder{}
	if _, err := Handover(dir, r.appendTo); err != nil {
		t.Fatal(err)
	}
	if moved, err := Handover(dir, r.appendTo); err != nil || moved != 0 {
		t.Fatalf("second Handover = %d, %v; want 0, nil", moved, err)
	}
	if !slices.Equal(r.lines, threeLines) {
		t.Errorf("lines = %q, want each fixture line once", r.lines)
	}
}

// Review Focus 5: a line that is no entry (garbage, or cut off) is reported with the path and its
// number, the other lines still move, and the file stays for a human, reported only once.
func TestHandoverUnreadableLineReportsAndContinues(t *testing.T) {
	dir := runDirWith(t, "bad-line.jsonl", RunFileName)
	r := &lineRecorder{}
	moved, err := Handover(dir, r.appendTo)
	if err == nil || moved != 2 {
		t.Fatalf("Handover = %d, %v; want 2 and an error", moved, err)
	}
	for _, want := range []string{dir, "line 2", "line 4"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q lacks %q", err, want)
		}
	}
	if !slices.Equal(r.lines, []string{"first", "third"}) {
		t.Errorf("lines = %q, want first and third", r.lines)
	}
	names := dirNames(t, dir)
	if len(names) != 1 || !strings.HasSuffix(names[0], ".unreadable") {
		t.Fatalf("run dir holds %v, want only the kept .unreadable file", names)
	}
	if moved, err := Handover(dir, r.appendTo); err != nil || moved != 0 {
		t.Errorf("second Handover = %d, %v; want 0, nil: the kept file is reported once", moved, err)
	}
}

// Review Focus 5: a checkpoint that holds no count stops that claimed file with the path and the
// reason, keeps it, and a new level-log.jsonl in the same run still moves.
func TestCorruptCheckpointReports(t *testing.T) {
	dir := runDirWith(t, "three.jsonl", claimedName)
	putCheckpoint(t, dir, "x\n")
	fresh, err := os.ReadFile(filepath.Join("testdata", "handover", "three.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, RunFileName), fresh, 0o644); err != nil {
		t.Fatal(err)
	}
	r := &lineRecorder{}
	moved, err := Handover(dir, r.appendTo)
	if err == nil || !strings.Contains(err.Error(), filepath.Join(dir, claimedName+".checkpoint")) ||
		!strings.Contains(err.Error(), "checkpoint") {
		t.Fatalf("Handover error = %v, want the checkpoint path and reason", err)
	}
	if moved != 3 || !slices.Equal(r.lines, threeLines) {
		t.Errorf("moved %d %q, want the three lines of the new level-log.jsonl", moved, r.lines)
	}
	if names := dirNames(t, dir); !slices.Equal(names, []string{claimedName, claimedName + ".checkpoint"}) {
		t.Errorf("run dir holds %v, want the claimed file and its checkpoint kept", names)
	}
}

// Review Focus 5: a bad line before a failed append is still known after the resume, so the
// file is kept, not removed. Fails when the verdict rests on the bad lines of the last call only.
func TestHandoverBadLineSurvivesFailedAppend(t *testing.T) {
	dir := runDirWith(t, "bad-line.jsonl", RunFileName)
	first := &lineRecorder{failAt: 2}
	if _, err := Handover(dir, first.appendTo); err == nil {
		t.Fatal("first Handover = nil error, want the append error")
	}
	second := &lineRecorder{}
	moved, err := Handover(dir, second.appendTo)
	if err == nil || !strings.Contains(err.Error(), "line 2") || moved != 1 {
		t.Fatalf("second Handover = %d, %v; want 1 and an error naming line 2", moved, err)
	}
	if all := append(first.lines, second.lines...); !slices.Equal(all, []string{"first", "third"}) {
		t.Errorf("lines = %q, want first and third once", all)
	}
	names := dirNames(t, dir)
	if len(names) != 1 || !strings.HasSuffix(names[0], ".unreadable") {
		t.Errorf("run dir holds %v, want only the kept .unreadable file", names)
	}
}

// A component longer than the logbook allows would make scanLog fail for the repo for good, so it
// is a bad line: reported, kept as .unreadable, never appended.
func TestHandoverLongComponentIsBadLine(t *testing.T) {
	dir := runDirWith(t, "long-component.jsonl", RunFileName)
	r := &lineRecorder{}
	moved, err := Handover(dir, r.appendTo)
	if err == nil || moved != 2 || !strings.Contains(err.Error(), "line 2") {
		t.Fatalf("Handover = %d, %v; want 2 and an error naming line 2", moved, err)
	}
	if !slices.Equal(r.lines, []string{"first", "third"}) {
		t.Errorf("lines = %q, want first and third", r.lines)
	}
	if names := dirNames(t, dir); len(names) != 1 || !strings.HasSuffix(names[0], ".unreadable") {
		t.Fatalf("run dir holds %v, want only the kept .unreadable file", names)
	}
}

// A claim that fails (here: level-log.jsonl is a symlink to itself, so Stat fails) must not strand
// the leftovers of earlier calls.
func TestHandoverFinishesLeftoversWhenClaimFails(t *testing.T) {
	dir := runDirWith(t, "three.jsonl", claimedName)
	if err := os.Symlink(RunFileName, filepath.Join(dir, RunFileName)); err != nil {
		t.Skip("symlinks are not available")
	}
	r := &lineRecorder{}
	moved, err := Handover(dir, r.appendTo)
	if moved != 3 || !slices.Equal(r.lines, threeLines) {
		t.Fatalf("moved %d %q, want the three leftover lines (err %v)", moved, r.lines, err)
	}
	if err == nil {
		t.Fatal("the failed claim is not reported")
	}
}

// outsideTarget is a fixture file outside the run directory, and a fresh run directory.
func outsideTarget(t *testing.T) (target, dir string) {
	t.Helper()
	outDir := runDirWith(t, "three.jsonl", "secret.jsonl")
	return filepath.Join(outDir, "secret.jsonl"), t.TempDir()
}

// Fails when the checkpoint is written through a predictable temp name that a container can
// pre-place as a symlink: the host would then overwrite the target.
func TestHandoverDoesNotWriteThroughASymlinkedTempFile(t *testing.T) {
	dir := runDirWith(t, "three.jsonl", claimedName)
	target, _ := outsideTarget(t)
	before, _ := os.ReadFile(target)
	for _, name := range []string{claimedName + ".checkpoint.tmp", claimedName + ".checkpoint"} {
		if err := os.Symlink(target, filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
		_, _ = Handover(dir, (&lineRecorder{}).appendTo)
		if after, _ := os.ReadFile(target); string(after) != string(before) {
			t.Fatalf("target through %s now holds %q, want it untouched", name, after)
		}
		_ = os.Remove(filepath.Join(dir, name))
		_ = os.Remove(filepath.Join(dir, claimedName+".unreadable"))
	}
}

// Fails when the host reads a symlinked logbook or claimed file, or drops the link.
func TestHandoverRefusesSymlinkedLogbookFiles(t *testing.T) {
	for _, name := range []string{RunFileName, claimedName} {
		t.Run(name, func(t *testing.T) {
			target, dir := outsideTarget(t)
			link := filepath.Join(dir, name)
			if err := os.Symlink(target, link); err != nil {
				t.Fatal(err)
			}
			r := &lineRecorder{}
			moved, err := Handover(dir, r.appendTo)
			if moved != 0 || len(r.lines) != 0 {
				t.Fatalf("Handover = %d, lines %q; want nothing read", moved, r.lines)
			}
			if got := fmt.Sprint(err); !strings.Contains(got, link+": not a regular file") {
				t.Errorf("err = %q, want it to name %s", got, link)
			}
			if _, err := os.Readlink(link); err != nil {
				t.Errorf("link %s was changed: %v", link, err)
			}
		})
	}
}

// Fails when a symlinked checkpoint is read as a line count: the claimed file must be kept.
func TestHandoverRefusesSymlinkedCheckpoint(t *testing.T) {
	dir := runDirWith(t, "three.jsonl", claimedName)
	target, _ := outsideTarget(t)
	if err := os.Symlink(target, filepath.Join(dir, claimedName+".checkpoint")); err != nil {
		t.Fatal(err)
	}
	r := &lineRecorder{}
	if _, err := Handover(dir, r.appendTo); err == nil || !strings.Contains(err.Error(), "not a regular file") || len(r.lines) != 0 {
		t.Fatalf("Handover err = %v, lines %q; want a refusal and nothing moved", err, r.lines)
	}
	if _, err := os.Stat(filepath.Join(dir, claimedName)); err != nil {
		t.Errorf("claimed file gone: %v", err)
	}
}
