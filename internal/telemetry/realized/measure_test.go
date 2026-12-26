package realized

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/store"
	"github.com/CorneeldH/lighthouse/internal/telemetry"
)

const (
	keyArtefacts = "round_artefacts"
	testRepo     = "o/r"
	testFile     = ".lighthouse/work/plans/p.md"
)

var testNow = time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)

func openDB(t *testing.T) *sql.DB {
	t.Helper()
	s, err := store.OpenShared(context.Background(), filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatalf("OpenShared: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s.DB
}

// planDoc is a plan with two sections.
func planDoc(a, b string) string {
	return "# Plan\n\n## Task 1\n\n" + a + "\n\n## Task 2\n\n" + b + "\n"
}

// version is the one-part comment of one version of the plan chain.
func version(t *testing.T, v int, content string) protocol.Comment {
	t.Helper()
	m := protocol.ArtefactMeta{Kind: "plan", Version: v, Part: 1, Parts: 1, File: testFile, Hash: protocol.ArtefactHash([]byte(content))}
	body, err := protocol.RenderArtefact(m, content, "en", testRepo)
	if err != nil {
		t.Fatalf("RenderArtefact: %v", err)
	}
	return protocol.Comment{ID: int64(v), Body: body}
}

func writeJSON(t *testing.T, path string, v any) {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// attempt is the directory of one record: record.json, plan.md and the round files.
type attempt struct {
	dir string
	rec map[string]any
}

// newAttempt writes a record whose rounds read the versions with the given contents and whose
// plan.md is final.
func newAttempt(t *testing.T, final string, reviewed ...string) *attempt {
	t.Helper()
	a := &attempt{dir: t.TempDir()}
	hashes := make([]any, len(reviewed))
	for i, c := range reviewed {
		hashes[i] = protocol.ArtefactHash([]byte(c))
	}
	a.rec = map[string]any{"kind": "plan", "plan": testFile, keyArtefacts: hashes}
	if err := os.WriteFile(filepath.Join(a.dir, "plan.md"), []byte(final), 0o644); err != nil {
		t.Fatal(err)
	}
	return a
}

func (a *attempt) round(t *testing.T, n int, sections ...string) {
	t.Helper()
	fs := make([]any, len(sections))
	for i, s := range sections {
		fs[i] = map[string]any{"plan_section": s}
	}
	writeJSON(t, filepath.Join(a.dir, fmt.Sprintf("round-%d.json", n)), map[string]any{"findings": fs})
}

func (a *attempt) decisions(t *testing.T, n int, rows ...map[string]any) {
	t.Helper()
	writeJSON(t, filepath.Join(a.dir, fmt.Sprintf("round-%d.decisions.json", n)), rows)
}

func (a *attempt) write(t *testing.T) string {
	t.Helper()
	path := filepath.Join(a.dir, "record.json")
	writeJSON(t, path, a.rec)
	return path
}

func addFinding(t *testing.T, db *sql.DB, issue int, key, decision, recordPath string) int64 {
	t.Helper()
	id, _, err := telemetry.RecordFinding(context.Background(), db, telemetry.FindingRecord{
		Origin: telemetry.Origin{Source: "index", SourceID: fmt.Sprintf("%d:%s", issue, key), RecordedAt: testNow},
		Repo:   testRepo, Issue: issue, Component: "plan_review", FindingKey: key, Severity: "MAJOR",
		Decision: decision, RecordPath: recordPath, RecordSum: "x",
	})
	if err != nil {
		t.Fatalf("RecordFinding: %v", err)
	}
	return id
}

type scoreRow struct{ Subject, Label, Annotator, Kind string }

func scores(t *testing.T, db *sql.DB) []scoreRow {
	t.Helper()
	rs, err := db.Query(`SELECT subject_id, label, annotator_kind, subject_kind FROM scores
		WHERE name = 'adopted_realized' ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rs.Close() }()
	var out []scoreRow
	for rs.Next() {
		var r scoreRow
		if err := rs.Scan(&r.Subject, &r.Label, &r.Annotator, &r.Kind); err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	return out
}

func wantNotMeasurable(t *testing.T, db *sql.DB) {
	t.Helper()
	if got := scores(t, db); len(got) != 1 || got[0].Label != LabelNotMeasurable {
		t.Fatalf("scores %+v, want one not_measurable", got)
	}
}

func measure(t *testing.T, db *sql.DB, cs []protocol.Comment, issue int) string {
	t.Helper()
	var out bytes.Buffer
	if err := Measure(context.Background(), db, cs, testRepo, issue, testNow, &out); err != nil {
		t.Fatalf("Measure: %v", err)
	}
	return out.String()
}

// Two adopted findings: task 1 changed (yes), task 2 not (no); a rejected one is skipped.
// Red when Measure writes for the rejected finding, mislabels, or writes another annotator or kind.
func TestMeasureWritesOneScorePerAdoptedFinding(t *testing.T) {
	db := openDB(t)
	reviewed := planDoc("old one", "same two")
	final := planDoc("new one", "same two")
	a := newAttempt(t, final, reviewed)
	a.round(t, 1, "Task 1", "Task 2", "Task 2")
	path := a.write(t)
	id1 := addFinding(t, db, 7, "r1-f1", "adopted", path)
	id2 := addFinding(t, db, 7, "r1-f2", "adopted", path)
	addFinding(t, db, 7, "r1-f3", "rejected", path)
	cs := []protocol.Comment{version(t, 1, reviewed), version(t, 2, final)}

	out := measure(t, db, cs, 7)

	got := scores(t, db)
	want := []scoreRow{{fmt.Sprint(id1), "yes", "CODE", "finding"}, {fmt.Sprint(id2), "no", "CODE", "finding"}}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("scores %+v, want %+v", got, want)
	}
	if !strings.Contains(out, "realized #7 r1-f1: yes — ") || !strings.Contains(out, "realized #7 r1-f2: no — ") {
		t.Errorf("output %q lacks the lines of the two findings", out)
	}
}

// The second measurement keeps the first verdict, also when the comments now say otherwise.
// Red when a verdict is overwritten or written twice.
func TestMeasureIsIdempotent(t *testing.T) {
	db := openDB(t)
	reviewed, final := planDoc("old", "b"), planDoc("new", "b")
	a := newAttempt(t, final, reviewed)
	a.round(t, 1, "Task 1")
	addFinding(t, db, 7, "r1-f1", "adopted", a.write(t))
	measure(t, db, []protocol.Comment{version(t, 1, reviewed), version(t, 2, final)}, 7)

	out := measure(t, db, nil, 7)

	if got := scores(t, db); len(got) != 1 || got[0].Label != "yes" {
		t.Errorf("scores %+v, want the first yes only", got)
	}
	if out != "" {
		t.Errorf("second measurement printed %q, want nothing", out)
	}
}

// A record without round_artefacts (old record, tracked document) is not measurable, with a reason.
func TestMeasureRecordWithoutRoundArtefacts(t *testing.T) {
	db := openDB(t)
	a := newAttempt(t, planDoc("a", "b"))
	delete(a.rec, keyArtefacts)
	a.round(t, 1, "Task 1")
	addFinding(t, db, 7, "r1-f1", "adopted", a.write(t))

	out := measure(t, db, nil, 7)

	wantNotMeasurable(t, db)
	if !strings.Contains(out, "realized #7 r1-f1: not_measurable — record has no round_artefacts") {
		t.Errorf("output %q does not name round_artefacts", out)
	}
}

// A null entry for the round is not measurable either.
func TestMeasureNullRoundEntry(t *testing.T) {
	db := openDB(t)
	a := newAttempt(t, planDoc("a", "b"))
	a.rec[keyArtefacts] = []any{nil}
	a.round(t, 1, "Task 1")
	addFinding(t, db, 7, "r1-f1", "adopted", a.write(t))

	measure(t, db, nil, 7)

	wantNotMeasurable(t, db)
}

// A finding of round 2 is compared with the version round 2 read, not with the one of round 1.
// Red when the entry of round 1 is used: then the section differs from the last and says yes.
func TestMeasureUsesTheVersionOfTheRoundOfTheFinding(t *testing.T) {
	db := openDB(t)
	v1, v2 := planDoc("first", "b"), planDoc("second", "b")
	final := v2
	a := newAttempt(t, final, v1, v2)
	a.round(t, 1, "Task 1")
	a.round(t, 2, "Task 1")
	path := a.write(t)
	addFinding(t, db, 7, "r2-f1", "adopted", path)
	cs := []protocol.Comment{version(t, 1, v1), version(t, 2, v2)}

	measure(t, db, cs, 7)

	if got := scores(t, db); len(got) != 1 || got[0].Label != "no" {
		t.Fatalf("scores %+v, want one no", got)
	}
}

// A missing round file leaves the section unknown: unknown, no panic.
func TestMeasureMissingRoundFileIsUnknown(t *testing.T) {
	db := openDB(t)
	reviewed, final := planDoc("a", "b"), planDoc("c", "b")
	a := newAttempt(t, final, reviewed)
	addFinding(t, db, 7, "r1-f1", "adopted", a.write(t))

	out := measure(t, db, []protocol.Comment{version(t, 1, reviewed), version(t, 2, final)}, 7)

	if got := scores(t, db); len(got) != 1 || got[0].Label != "unknown" {
		t.Fatalf("scores %+v, want one unknown", got)
	}
	if !strings.Contains(out, "round-1.json") {
		t.Errorf("output %q does not name the missing file", out)
	}
}

// A finding_key that is not r<n>-f<m> is unknown, with a reason.
func TestMeasureOddFindingKeyIsUnknown(t *testing.T) {
	db := openDB(t)
	a := newAttempt(t, planDoc("a", "b"))
	addFinding(t, db, 7, "weird", "adopted", a.write(t))

	out := measure(t, db, nil, 7)

	if got := scores(t, db); len(got) != 1 || got[0].Label != "unknown" {
		t.Fatalf("scores %+v, want one unknown", got)
	}
	if !strings.Contains(out, "weird") {
		t.Errorf("output %q does not name the key", out)
	}
}

// An issue without adopted findings writes nothing and is no error.
func TestMeasureWithoutAdoptedFindings(t *testing.T) {
	db := openDB(t)
	a := newAttempt(t, planDoc("a", "b"))
	addFinding(t, db, 7, "r1-f1", "rejected", a.write(t))

	if out := measure(t, db, nil, 7); out != "" {
		t.Errorf("output %q, want none", out)
	}
	if measure(t, db, nil, 99); len(scores(t, db)) != 0 {
		t.Errorf("scores written for an issue without adopted findings")
	}
}

// The reason of the decision counts: a reference to another issue makes yes without a change.
func TestMeasureReadsTheDecisionReason(t *testing.T) {
	db := openDB(t)
	doc := planDoc("a", "b")
	a := newAttempt(t, doc, doc)
	a.round(t, 1, "Task 1")
	a.decisions(t, 1, map[string]any{"finding_id": "r1-f1", "decision": "adopted", "reason": "moved to #40"})
	addFinding(t, db, 7, "r1-f1", "adopted", a.write(t))

	measure(t, db, []protocol.Comment{version(t, 1, doc)}, 7)

	if got := scores(t, db); len(got) != 1 || got[0].Label != "yes" {
		t.Fatalf("scores %+v, want one yes", got)
	}
}

// HasUnscored is true only for an adopted finding of a plan or spec review of that issue that has
// no adopted_realized score yet. Red when a scored finding still counts, or a rejected one does.
func TestHasUnscored(t *testing.T) {
	db := openDB(t)
	a := newAttempt(t, planDoc("a", "b"))
	addFinding(t, db, 7, "r1-f1", "rejected", a.write(t))
	addFinding(t, db, 8, "r1-f1", "adopted", a.write(t))
	addFinding(t, db, 10, "r1-f1", "adopted", a.write(t))
	measure(t, db, nil, 10) // scores the finding of #10 (not_measurable)
	for issue, want := range map[int]bool{7: false, 8: true, 9: false, 10: false} {
		got, err := HasUnscored(context.Background(), db, testRepo, issue)
		if err != nil || got != want {
			t.Errorf("HasUnscored(#%d) = %v, %v; want %v", issue, got, err, want)
		}
	}
}

// A record that cannot be read gives no score, only a line, so a later run retries; once it can
// be read the verdict is written. Red when an unreadable record writes a permanent not_measurable.
func TestMeasureUnreadableRecordWritesNoScore(t *testing.T) {
	db := openDB(t)
	reviewed, final := planDoc("old", "b"), planDoc("new", "b")
	a := newAttempt(t, final, reviewed)
	a.round(t, 1, "Task 1")
	path := a.write(t)
	addFinding(t, db, 7, "r1-f1", "adopted", path)
	moved := path + ".moved"
	if err := os.Rename(path, moved); err != nil {
		t.Fatal(err)
	}
	cs := []protocol.Comment{version(t, 1, reviewed), version(t, 2, final)}

	out := measure(t, db, cs, 7)

	if got := scores(t, db); len(got) != 0 {
		t.Fatalf("scores %+v, want none", got)
	}
	if !strings.Contains(out, "realized #7 r1-f1: not judged") || !strings.Contains(out, "record unreadable") {
		t.Errorf("output %q does not say why", out)
	}
	if err := os.Rename(moved, path); err != nil {
		t.Fatal(err)
	}
	measure(t, db, cs, 7)
	if got := scores(t, db); len(got) != 1 || got[0].Label != LabelYes {
		t.Errorf("after the record is back: scores %+v, want one yes", got)
	}
}

// The copy of the document next to the record that cannot be read also gives no score.
func TestMeasureUnreadableDocumentWritesNoScore(t *testing.T) {
	db := openDB(t)
	a := newAttempt(t, planDoc("a", "b"), planDoc("a", "b"))
	a.round(t, 1, "Task 1")
	path := a.write(t)
	addFinding(t, db, 7, "r1-f1", "adopted", path)
	if err := os.Remove(filepath.Join(a.dir, "plan.md")); err != nil {
		t.Fatal(err)
	}

	out := measure(t, db, nil, 7)

	if got := scores(t, db); len(got) != 0 {
		t.Fatalf("scores %+v, want none", got)
	}
	if !strings.Contains(out, "plan.md next to the record is unreadable") {
		t.Errorf("output %q does not say why", out)
	}
}

// A readable record whose version is not in the chain stays a genuine not_measurable score.
func TestMeasureVersionNotInChainIsStored(t *testing.T) {
	db := openDB(t)
	a := newAttempt(t, planDoc("a", "b"), planDoc("a", "b"))
	a.round(t, 1, "Task 1")
	addFinding(t, db, 7, "r1-f1", "adopted", a.write(t))

	measure(t, db, nil, 7)

	wantNotMeasurable(t, db)
}
