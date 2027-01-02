package waitsweep

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/forge/forgetest"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/waitdate"
)

// Classification: wiring against a fake forge. These tests fail if the sweep releases on the day
// itself, fires twice for one date, counts an untrusted author, or lets one issue's error stop the
// next.

const (
	labelExternal = "blocked_external"
	labelAction   = "needs_action"
	labelSession  = "needs_session"
	userAdmin     = "admin"
	userBot       = "bot"
	userStranger  = "stranger"
	roleAdmin     = "admin"
	roleRead      = "read"
)

var testLabels = repoconfig.Labels{BlockedExternal: labelExternal, NeedsAction: labelAction, NeedsSession: labelSession, BlockedIssue: "blocked_issue"}

type fakeForge struct {
	forge.Forge
	labels      map[int][]string
	comments    map[int][]protocol.Comment
	roles       map[string]string
	failComment map[int]bool
	failAdd     bool  // EditIssue with AddLabels fails
	addErr      error // the error of a failing add; nil is a plain error
	listErr     error // returned by ListIssues
	commentsErr map[int]error
	anyLabel    bool // ListIssues ignores the label filter, as a forge that does not apply it
	nextID      int64
	posted      []int // issue numbers of every CreateComment
	edits       []forge.IssueEdit
}

func newForge() *fakeForge {
	return &fakeForge{labels: map[int][]string{}, comments: map[int][]protocol.Comment{},
		roles: map[string]string{userAdmin: roleAdmin, userStranger: roleRead}, failComment: map[int]bool{}}
}

func (f *fakeForge) add(nr int, author, body string) {
	f.nextID++
	f.comments[nr] = append(f.comments[nr], protocol.Comment{ID: f.nextID, Author: author, Body: body})
}

func (f *fakeForge) writes() int { return len(f.posted) + len(f.edits) }

func (f *fakeForge) Login(context.Context) (string, error) { return userBot, nil }
func (f *fakeForge) Role(_ context.Context, u string) (string, error) {
	return f.roles[u], nil
}
func (f *fakeForge) Comments(_ context.Context, nr int) ([]protocol.Comment, error) {
	if err := f.commentsErr[nr]; err != nil {
		return nil, err
	}
	return f.comments[nr], nil
}
func (f *fakeForge) Issue(_ context.Context, nr int) (forge.Issue, error) {
	return forge.Issue{Number: nr, Labels: slices.Clone(f.labels[nr])}, nil
}
func (f *fakeForge) ListIssues(_ context.Context, flt forge.IssueFilter) ([]forge.Issue, error) {
	if f.listErr != nil {
		return nil, f.listErr
	}
	var out []forge.Issue
	for nr, ls := range f.labels {
		if flt.Label == "" || f.anyLabel || slices.Contains(ls, flt.Label) {
			out = append(out, forge.Issue{Number: nr, Labels: slices.Clone(ls)})
		}
	}
	slices.SortFunc(out, func(a, b forge.Issue) int { return a.Number - b.Number })
	return out, nil
}
func (f *fakeForge) CreateComment(_ context.Context, nr int, body string) (protocol.Comment, error) {
	if f.failComment[nr] {
		return protocol.Comment{}, errors.New("boom")
	}
	f.posted = append(f.posted, nr)
	f.add(nr, userBot, body)
	return protocol.Comment{}, nil
}
func (f *fakeForge) EditIssue(_ context.Context, nr int, e forge.IssueEdit) (forge.Issue, error) {
	if f.failAdd && len(e.AddLabels) > 0 {
		return forge.Issue{}, cmp.Or(f.addErr, errors.New("no add"))
	}
	f.edits = append(f.edits, e)
	ls := f.labels[nr]
	ls = slices.DeleteFunc(ls, func(s string) bool { return slices.Contains(e.RemoveLabels, s) })
	for _, a := range e.AddLabels {
		if !slices.Contains(ls, a) {
			ls = append(ls, a)
		}
	}
	f.labels[nr] = ls
	return forge.Issue{}, nil
}

func marker(form waitdate.Form, date string) string {
	return waitdate.Render(waitdate.Wait{Form: form, Date: date})
}

func day(d int, hour, min int) time.Time {
	return time.Date(2027, time.January, d, hour, min, 0, 0, time.UTC)
}

func run(f *fakeForge, now time.Time) ([]string, bool) {
	return sweep(context.Background(), f, testLabels, now, time.UTC)
}

func TestUntilKeepsLabelOnTheDate(t *testing.T) {
	f := newForge()
	f.labels[1] = []string{labelExternal}
	f.add(1, userAdmin, marker(waitdate.FormUntil, "2027-01-13"))
	if lines, failed := run(f, day(13, 12, 0)); failed || f.writes() != 0 || len(lines) != 0 {
		t.Errorf("lines %v failed %v writes %d, want none", lines, failed, f.writes())
	}
}

func TestUntilReleasesTheDayAfter(t *testing.T) {
	f := newForge()
	f.labels[1] = []string{labelExternal}
	f.add(1, userAdmin, marker(waitdate.FormUntil, "2027-01-13"))
	if _, failed := run(f, day(14, 0, 5)); failed {
		t.Fatal("failed")
	}
	if len(f.posted) != 1 || len(f.edits) != 1 || !slices.Equal(f.edits[0].RemoveLabels, []string{labelExternal}) || len(f.edits[0].AddLabels) != 0 {
		t.Fatalf("comments %v edits %+v", f.posted, f.edits)
	}
	before := f.writes()
	run(f, day(14, 1, 0))
	if f.writes() != before {
		t.Error("a second sweep wrote again")
	}
}

func TestUntilKeepsNeedsSessionAndNeedsAction(t *testing.T) {
	f := newForge()
	f.labels[1] = []string{labelSession, labelAction, labelExternal}
	f.add(1, userAdmin, marker(waitdate.FormUntil, "2027-01-13"))
	run(f, day(14, 9, 0))
	if !slices.Contains(f.labels[1], labelSession) || !slices.Contains(f.labels[1], labelAction) || slices.Contains(f.labels[1], labelExternal) {
		t.Errorf("labels = %v", f.labels[1])
	}
	if len(f.edits) != 1 {
		t.Errorf("edits = %d, want only the removal", len(f.edits))
	}
}

func TestCheckOnFiresOnTheDate(t *testing.T) {
	f := newForge()
	f.labels[1] = []string{labelExternal}
	f.add(1, userAdmin, marker(waitdate.FormCheckOn, "2027-01-13"))
	if _, failed := run(f, day(13, 8, 0)); failed {
		t.Fatal("failed")
	}
	if len(f.edits) != 1 || !slices.Equal(f.edits[0].AddLabels, []string{labelAction}) || len(f.edits[0].RemoveLabels) != 0 {
		t.Fatalf("edits %+v", f.edits)
	}
	last := f.comments[1][len(f.comments[1])-1]
	if d, ok := waitdate.ParseFired(last.Body); !ok || d != "2027-01-13" {
		t.Errorf("fired comment = %q", last.Body)
	}
	// The needs_action the fire sets keeps the issue in the inbox, so the text names both labels.
	if !strings.Contains(last.Body, "`"+labelExternal+"`") || !strings.Contains(last.Body, "`"+labelAction+"`") {
		t.Errorf("fired comment %q does not name both labels", last.Body)
	}
	if !slices.Contains(f.labels[1], labelExternal) {
		t.Error("blocked_external was removed")
	}
}

func TestCheckOnDoesNotRepeat(t *testing.T) {
	f := newForge()
	f.labels[1] = []string{labelExternal}
	f.add(1, userAdmin, marker(waitdate.FormCheckOn, "2027-01-13"))
	run(f, day(13, 8, 0))
	before := f.writes()
	// A human takes needs_action away again; the date has fired and does not fire again.
	f.labels[1] = []string{labelExternal}
	run(f, day(15, 8, 0))
	if f.writes() != before {
		t.Errorf("writes %d -> %d", before, f.writes())
	}
}

func TestCheckOnNewDateFiresAgain(t *testing.T) {
	f := newForge()
	f.labels[1] = []string{labelExternal}
	f.add(1, userAdmin, marker(waitdate.FormCheckOn, "2027-01-13"))
	run(f, day(13, 8, 0))
	f.add(1, userAdmin, marker(waitdate.FormCheckOn, "2027-01-20"))
	before := len(f.posted)
	run(f, day(19, 8, 0))
	if len(f.posted) != before {
		t.Fatal("fired before the new date")
	}
	run(f, day(20, 8, 0))
	if len(f.posted) != before+1 {
		t.Errorf("comments %d, want %d", len(f.posted), before+1)
	}
}

func TestNewestMarkerWins(t *testing.T) {
	f := newForge()
	f.labels[1] = []string{labelExternal}
	f.add(1, userAdmin, marker(waitdate.FormUntil, "2027-01-13"))
	f.add(1, userAdmin, marker(waitdate.FormUntil, "2027-01-20"))
	run(f, day(15, 12, 0))
	if f.writes() != 0 {
		t.Error("released on an older date")
	}
	g := newForge()
	g.labels[1] = []string{labelExternal}
	g.add(1, userAdmin, marker(waitdate.FormUntil, "2027-01-20"))
	g.add(1, userAdmin, marker(waitdate.FormUntil, "2027-01-13"))
	run(g, day(14, 12, 0))
	if len(g.edits) != 1 {
		t.Errorf("edits %d, want a release", len(g.edits))
	}
}

func TestManuallyRemovedLabelNoAction(t *testing.T) {
	f := newForge()
	f.labels[1] = nil
	f.add(1, userAdmin, marker(waitdate.FormUntil, "2027-01-01"))
	run(f, day(14, 12, 0))
	if f.writes() != 0 {
		t.Error("wrote on an issue without the label")
	}
}

func TestUntrustedMarkerIgnored(t *testing.T) {
	f := newForge()
	f.labels[1] = []string{labelExternal}
	f.labels[2] = []string{labelExternal}
	f.add(1, userStranger, marker(waitdate.FormUntil, "2027-01-01"))
	f.add(2, "unknown", marker(waitdate.FormUntil, "2027-01-01"))
	run(f, day(14, 12, 0))
	if f.writes() != 0 {
		t.Error("acted on an untrusted marker")
	}
}

func TestUntrustedMarkerLeavesEarlierTrustedAlone(t *testing.T) {
	f := newForge()
	f.labels[1] = []string{labelExternal}
	f.add(1, userAdmin, marker(waitdate.FormUntil, "2027-01-20"))
	f.add(1, userStranger, marker(waitdate.FormUntil, "2027-01-01"))
	run(f, day(14, 12, 0))
	if f.writes() != 0 {
		t.Error("an untrusted marker overruled a trusted one")
	}
}

func TestErrorOnOneIssueDoesNotStopTheNext(t *testing.T) {
	f := newForge()
	for _, nr := range []int{1, 2} {
		f.labels[nr] = []string{labelExternal}
		f.add(nr, userAdmin, marker(waitdate.FormUntil, "2027-01-13"))
	}
	f.failComment[1] = true
	lines, failed := run(f, day(14, 12, 0))
	if !failed || len(lines) != 2 || !strings.HasPrefix(lines[0], "#1:") || !strings.HasPrefix(lines[1], "#2:") {
		t.Errorf("lines %v failed %v", lines, failed)
	}
	if slices.Contains(f.labels[2], labelExternal) || !slices.Contains(f.labels[1], labelExternal) {
		t.Errorf("labels = %v", f.labels)
	}
}

func TestStaleMarkerStillApplies(t *testing.T) {
	// Accepted risk: a label set again under an old trusted until marker is released at once.
	f := newForge()
	f.labels[1] = []string{labelExternal}
	f.add(1, userAdmin, marker(waitdate.FormUntil, "2026-06-01"))
	run(f, day(14, 12, 0))
	if len(f.edits) != 1 {
		t.Errorf("edits %d, want a release", len(f.edits))
	}
}

func TestFiredMarkerOwnLogin(t *testing.T) {
	f := newForge()
	f.labels[1] = []string{labelExternal}
	f.add(1, userAdmin, marker(waitdate.FormCheckOn, "2027-01-13"))
	f.add(1, userBot, waitdate.RenderFired("2027-01-13"))
	run(f, day(14, 8, 0))
	if f.writes() != 0 {
		t.Error("own fired comment did not count")
	}
	g := newForge()
	g.labels[1] = []string{labelExternal}
	g.add(1, userAdmin, marker(waitdate.FormCheckOn, "2027-01-13"))
	g.add(1, userStranger, waitdate.RenderFired("2027-01-13"))
	run(g, day(14, 8, 0))
	if len(g.posted) != 1 {
		t.Error("a fired comment of an untrusted third party counted")
	}
}

func TestNoMarkerNoWrites(t *testing.T) {
	f := newForge()
	f.labels[1] = []string{labelExternal}
	f.add(1, userAdmin, "gewoon een comment")
	run(f, day(14, 8, 0))
	if f.writes() != 0 {
		t.Error("wrote without a marker")
	}
}

func TestZoneDecidesTheDate(t *testing.T) {
	// 23:30 UTC on the 13th is already the 14th in Amsterdam.
	f := newForge()
	f.labels[1] = []string{labelExternal}
	f.add(1, userAdmin, marker(waitdate.FormUntil, "2027-01-13"))
	ams := time.FixedZone("ams", 3600)
	sweep(context.Background(), f, testLabels, day(13, 23, 30), ams)
	if len(f.edits) != 1 {
		t.Error("the local date was not used")
	}
}

func TestRestoreFailureGivesRecoveryHint(t *testing.T) {
	// The label is off after the release, so the next tick never lists the issue again: the line
	// must say how to get the saved action back.
	f := newForge()
	f.labels[1] = []string{labelExternal}
	f.failAdd = true
	f.add(1, userAdmin, marker(waitdate.FormUntil, "2027-01-13"))
	f.add(1, userBot, legacyPendingMarker)
	lines, failed := run(f, day(14, 9, 0))
	if !failed || len(lines) != 1 || !strings.Contains(lines[0], "lighthouse state restore 1") {
		t.Errorf("lines %v failed %v", lines, failed)
	}
}

func TestRestoreSuccessSaysSo(t *testing.T) {
	f := newForge()
	f.labels[1] = []string{labelExternal}
	f.add(1, userAdmin, marker(waitdate.FormUntil, "2027-01-13"))
	f.add(1, userBot, legacyPendingMarker)
	lines, failed := run(f, day(14, 9, 0))
	if failed || len(lines) != 1 || !strings.Contains(lines[0], "needs_action terug") || !slices.Contains(f.labels[1], labelAction) {
		t.Errorf("lines %v failed %v labels %v", lines, failed, f.labels[1])
	}
}

func TestLabelRecheckIgnoresCase(t *testing.T) {
	f := newForge()
	f.anyLabel = true
	f.labels[1] = []string{"Blocked_External"}
	f.add(1, userAdmin, marker(waitdate.FormUntil, "2027-01-13"))
	run(f, day(14, 9, 0))
	if len(f.edits) != 1 {
		t.Errorf("edits %d, want a release of the differently cased label", len(f.edits))
	}
}

// Intended: a check_on marker with the same date as one that already fired is a new request, so it
// fires again. Only a marker written before the fired comment is spent.
func TestCheckOnSameDateNewMarkerFiresAgain(t *testing.T) {
	f := newForge()
	f.labels[1] = []string{labelExternal}
	f.add(1, userAdmin, marker(waitdate.FormCheckOn, "2027-01-13"))
	run(f, day(13, 8, 0))
	f.add(1, userAdmin, marker(waitdate.FormCheckOn, "2027-01-13"))
	before := len(f.posted)
	run(f, day(14, 8, 0))
	if len(f.posted) != before+1 {
		t.Errorf("comments %d, want %d", len(f.posted), before+1)
	}
}

// transientErr is a real 503 of the GitHub client, so forge.IsTransient says yes to it.
func transientErr(t *testing.T) error {
	t.Helper()
	old := forge.RetryBackoff
	forge.RetryBackoff = 0
	t.Cleanup(func() { forge.RetryBackoff = old })
	srv := forgetest.New(t)
	srv.Fail = map[string]int{"GET /repos/o/r/issues/9": 503}
	gh, err := forge.Open(forge.Config{Repo: "o/r", Token: "t", BaseURL: srv.URL()})
	if err != nil {
		t.Fatal(err)
	}
	_, err = gh.Issue(context.Background(), 9)
	if !forge.IsTransient(err) {
		t.Fatalf("err = %v, want a transient one", err)
	}
	return err
}

// Red when a passing outage of the forge turns the tick red: the next tick reads it again.
func TestTransientErrorIsOnlyALine(t *testing.T) {
	outage := transientErr(t)
	f := newForge()
	f.listErr = outage
	if lines, failed := run(f, day(14, 9, 0)); failed || len(lines) != 1 {
		t.Errorf("list outage: lines %v failed %v; want one line, not failed", lines, failed)
	}
	g := newForge()
	for _, nr := range []int{1, 2} {
		g.labels[nr] = []string{labelExternal}
		g.add(nr, userAdmin, marker(waitdate.FormUntil, "2027-01-13"))
	}
	g.commentsErr = map[int]error{1: outage}
	lines, failed := run(g, day(14, 9, 0))
	if failed || len(lines) != 2 || !strings.HasPrefix(lines[0], "#1:") || slices.Contains(g.labels[2], labelExternal) {
		t.Errorf("comments outage: lines %v failed %v labels %v", lines, failed, g.labels)
	}
}

// Red when a non-transient list error stops counting as a failure.
func TestListErrorFails(t *testing.T) {
	f := newForge()
	f.listErr = errors.New("boom")
	if _, failed := run(f, day(14, 9, 0)); !failed {
		t.Error("failed = false, want true")
	}
}

// Red when an outage while giving the action back stops being red: no next tick retries it.
func TestTransientRestoreFailureStillFails(t *testing.T) {
	f := newForge()
	f.labels[1] = []string{labelExternal}
	f.failAdd, f.addErr = true, transientErr(t)
	f.add(1, userAdmin, marker(waitdate.FormUntil, "2027-01-13"))
	f.add(1, userBot, legacyPendingMarker)
	if lines, failed := run(f, day(14, 9, 0)); !failed || len(lines) != 1 {
		t.Errorf("lines %v failed %v; want one failed line", lines, failed)
	}
}

// legacyPendingMarker is the marker comment older versions wrote when a block replaced needs_action.
const legacyPendingMarker = `<!-- lighthouse: {"kind":"pending_action","key":"needs_action"} -->` + "\nDe handeling blijft bewaard; needs_action komt terug zodra de blokkade weg is."
