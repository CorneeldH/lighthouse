package hubsync

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

const (
	hubV1      = "v1"
	hubV2      = "v2"
	keyA       = "a"
	keyB       = "b"
	fileKeyLog = "abc"
)

func wantRows(t *testing.T, s State, want int64) {
	t.Helper()
	got, err := s.RowsCursor()
	if err != nil || got != want {
		t.Errorf("RowsCursor = %d, %v; want %d", got, err, want)
	}
}

func wantLog(t *testing.T, s State, key string, want int64) {
	t.Helper()
	got, err := s.LogCursor(key)
	if err != nil || got != want {
		t.Errorf("LogCursor(%s) = %d, %v; want %d", key, got, err, want)
	}
}

func TestCursorDefaultsToZeroAndPersists(t *testing.T) {
	s := State{Dir: filepath.Join(t.TempDir(), "state")}
	wantRows(t, s, 0)
	if err := s.SetRowsCursor(42); err != nil {
		t.Fatal(err)
	}
	if err := s.SetLogCursor(fileKeyLog, 7); err != nil {
		t.Fatal(err)
	}
	wantRows(t, s, 42)
	wantLog(t, s, fileKeyLog, 7)
	wantLog(t, s, "other", 0)
}

func TestCursorFileIsPrivate(t *testing.T) {
	s := State{Dir: filepath.Join(t.TempDir(), "state")}
	if err := s.SetLogCursor(fileKeyLog, 7); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(s.Dir, "log-"+fileKeyLog+".cursor"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v, want 0600", info.Mode().Perm())
	}
}

func TestCursorPerDBKey(t *testing.T) {
	dir := t.TempDir()
	a, b := State{Dir: dir, DBKey: keyA}, State{Dir: dir, DBKey: keyB}
	if err := a.SetRowsCursor(5); err != nil {
		t.Fatal(err)
	}
	if got, _ := b.RowsCursor(); got != 0 {
		t.Errorf("other DB cursor = %d, want 0", got)
	}
	if got, _ := a.RowsCursor(); got != 5 {
		t.Errorf("cursor = %d, want 5", got)
	}
}

func TestCursorCorruptFileIsZero(t *testing.T) {
	s := State{Dir: t.TempDir()}
	if err := os.WriteFile(filepath.Join(s.Dir, "rows.cursor"), []byte("{nope"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := s.RowsCursor(); err != nil || got != 0 {
		t.Errorf("RowsCursor = %d, %v; want 0, nil", got, err)
	}
}

func quarantined(version string) Quarantined {
	return Quarantined{
		Item:       Item{Seq: 3, Table: tabFindings, Source: "s", SourceID: "1", Fields: map[string]any{"n": "x"}},
		HubVersion: version,
		Reason:     "bad",
	}
}

func TestQuarantineSameVersionStays(t *testing.T) {
	s := State{Dir: t.TempDir()}
	if err := s.AddQuarantine(quarantined(hubV1)); err != nil {
		t.Fatal(err)
	}
	same, err := s.ReleaseOn(hubV1)
	if err != nil || len(same) != 0 {
		t.Fatalf("same version released %v, %v; want none", same, err)
	}
}

func TestQuarantineReleaseOnVersionChange(t *testing.T) {
	s := State{Dir: t.TempDir()}
	if err := s.AddQuarantine(quarantined(hubV1)); err != nil {
		t.Fatal(err)
	}
	got, err := s.ReleaseOn(hubV2)
	if err != nil || len(got) != 1 {
		t.Fatalf("ReleaseOn = %+v, %v", got, err)
	}
	if got[0].Item.SourceID != "1" || got[0].Reason != "bad" {
		t.Errorf("released = %+v", got[0])
	}
	if left, _ := s.Quarantine(); len(left) != 1 {
		t.Fatalf("after ReleaseOn %d entries, want 1", len(left))
	}
	if err := s.Remove(got); err != nil {
		t.Fatal(err)
	}
	if left, _ := s.Quarantine(); len(left) != 0 {
		t.Errorf("after Remove %d entries, want 0", len(left))
	}
}

func TestQuarantineRemoveKeepsOthers(t *testing.T) {
	s := State{Dir: t.TempDir()}
	keep, drop := quarantined(hubV1), quarantined(hubV2)
	drop.Item.SourceID = "2"
	for _, q := range []Quarantined{keep, drop} {
		if err := s.AddQuarantine(q); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Remove([]Quarantined{drop}); err != nil {
		t.Fatal(err)
	}
	left, _ := s.Quarantine()
	if len(left) != 1 || left[0].Item.SourceID != "1" {
		t.Errorf("left = %+v, want only the first", left)
	}
}

func TestTryLockSecondCallSkips(t *testing.T) {
	s := State{Dir: t.TempDir()}
	unlock, ok, err := s.TryLock()
	if err != nil || !ok {
		t.Fatalf("first TryLock = %v, %v", ok, err)
	}
	if _, ok2, err := s.TryLock(); err != nil || ok2 {
		t.Fatalf("second TryLock = %v, %v; want false, nil", ok2, err)
	}
	unlock()
	unlock2, ok3, err := s.TryLock()
	if err != nil || !ok3 {
		t.Fatalf("TryLock after unlock = %v, %v", ok3, err)
	}
	unlock2()
}

func TestRefusalRoundTrip(t *testing.T) {
	s := State{Dir: t.TempDir()}
	if _, ok, err := s.Refused(); err != nil || ok {
		t.Fatalf("fresh Refused = %v, %v", ok, err)
	}
	want := Refusal{Status: 409, Detail: "protocol", At: time.Date(2026, 5, 1, 10, 0, 0, 0, time.UTC)}
	if err := s.SetRefusal(want); err != nil {
		t.Fatal(err)
	}
	got, ok, err := s.Refused()
	if err != nil || !ok {
		t.Fatalf("Refused = %v, %v", ok, err)
	}
	if got.Status != want.Status || got.Detail != want.Detail || !got.At.Equal(want.At) {
		t.Errorf("Refused = %+v, want %+v", got, want)
	}
}

func TestRefusalClear(t *testing.T) {
	s := State{Dir: t.TempDir()}
	if err := s.SetRefusal(Refusal{Status: 400}); err != nil {
		t.Fatal(err)
	}
	if err := s.ClearRefusal(); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := s.Refused(); ok {
		t.Error("Refused after Clear = true")
	}
	if err := s.ClearRefusal(); err != nil {
		t.Errorf("second ClearRefusal: %v", err)
	}
}

func TestQuarantineCorruptFileIsKeptOnAdd(t *testing.T) {
	s := State{Dir: t.TempDir()}
	junk := []byte("[{broken")
	if err := os.WriteFile(filepath.Join(s.Dir, "quarantine.json"), junk, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.AddQuarantine(quarantined(hubV1)); err != nil {
		t.Fatal(err)
	}
	kept, err := os.ReadFile(filepath.Join(s.Dir, "quarantine.json.corrupt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(kept) != string(junk) {
		t.Errorf("corrupt copy = %q, want %q", kept, junk)
	}
	if list, _ := s.Quarantine(); len(list) != 1 {
		t.Errorf("after add %d entries, want 1", len(list))
	}
}
