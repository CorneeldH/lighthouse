package issuestate

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/protocol"
)

// pendingKinds is the pending marker kind of every comment, "" for a comment without one.
func pendingKinds(cs []protocol.Comment) []string {
	var out []string
	for _, c := range cs {
		out = append(out, pendingKind(c.Body))
	}
	return out
}

func TestPendingMarkerOpensTheComment(t *testing.T) {
	first, rest, _ := strings.Cut(PendingMarker(), "\n")
	if first != `<!-- lighthouse: {"kind":"pending_action","key":"needs_action"} -->` {
		t.Errorf("first line = %q", first)
	}
	if !strings.Contains(rest, "De handeling blijft bewaard") {
		t.Errorf("body = %q, want the Dutch sentence", rest)
	}
	if !PendingOpen([]protocol.Comment{{Body: PendingMarker()}}) {
		t.Error("PendingOpen(marker) = false")
	}
}

// (f) Another lighthouse marker is no pending marker; the last pending marker decides.
func TestPendingOpenReadsOnlyPendingMarkers(t *testing.T) {
	spec := protocol.Comment{Body: `<!-- lighthouse: {"kind":"spec","version":1,"part":1,"parts":1,"file":"w/x.md","hash":"0123456789ab","replaces":null} -->` + "\nhead"}
	restored := protocol.Comment{Body: pendingRestoredMarker()}
	tests := []struct {
		name string
		cs   []protocol.Comment
		want bool
	}{
		{"no comments", nil, false},
		{"spec only", []protocol.Comment{spec}, false},
		{"marker then spec", []protocol.Comment{{Body: PendingMarker()}, spec}, true},
		{"marker then restored", []protocol.Comment{{Body: PendingMarker()}, restored}, false},
		{"restored then marker", []protocol.Comment{restored, {Body: PendingMarker()}}, true},
		{"marker quoted later in a line", []protocol.Comment{{Body: "see\n" + PendingMarker()}}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := PendingOpen(tt.cs); got != tt.want {
				t.Errorf("PendingOpen = %v, want %v", got, tt.want)
			}
		})
	}
}

// (a) and (b): a block swaps needs_action for itself and posts one marker, a second block none.
func TestApplyBlockSavesTheActionOnce(t *testing.T) {
	f := &fakeForge{labels: []string{keyNeedsAction}}
	e, err := Apply(context.Background(), f, 7, KeyBlockedExternal, keyLabels)
	if err != nil {
		t.Fatal(err)
	}
	if !e.SavedAction || !reflect.DeepEqual(f.labels, []string{KeyBlockedExternal}) {
		t.Errorf("Apply = %#v, labels %v; want saved and only blocked_external", e, f.labels)
	}
	if got := pendingKinds(f.comments); !reflect.DeepEqual(got, []string{kindPending}) {
		t.Fatalf("comments = %v, want one pending marker", got)
	}
	f.labels = append(f.labels, keyNeedsAction) // a human sets needs_action next to the block by hand
	if _, err := Apply(context.Background(), f, 7, KeyBlockedIssue, keyLabels); err != nil {
		t.Fatal(err)
	}
	if len(f.comments) != 1 {
		t.Errorf("comments = %d after the second block, want 1", len(f.comments))
	}
	if !reflect.DeepEqual(f.labels, []string{KeyBlockedIssue}) {
		t.Errorf("labels = %v, want only blocked_issue", f.labels)
	}
}

// (g) A failed marker leaves needs_action; a second Apply posts it and swaps the label.
func TestApplyMarkerFailureKeepsNeedsAction(t *testing.T) {
	f := &fakeForge{labels: []string{keyNeedsAction}, commentErr: errors.New("down")}
	if _, err := Apply(context.Background(), f, 7, KeyBlockedExternal, keyLabels); err == nil {
		t.Fatal("Apply did not fail")
	}
	if len(f.edits) != 0 || !reflect.DeepEqual(f.labels, []string{keyNeedsAction}) {
		t.Fatalf("edits %v, labels %v; want no edit and needs_action", f.edits, f.labels)
	}
	f.commentErr = nil
	if _, err := Apply(context.Background(), f, 7, KeyBlockedExternal, keyLabels); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(f.labels, []string{KeyBlockedExternal}) || len(f.comments) != 1 {
		t.Errorf("labels %v, comments %d; want blocked_external and one marker", f.labels, len(f.comments))
	}
}

// A failed label edit after the marker: the second Apply posts no second marker and finishes.
func TestApplyEditFailureAfterTheMarker(t *testing.T) {
	f := &fakeForge{labels: []string{keyNeedsAction}, editErr: errors.New("down")}
	if _, err := Apply(context.Background(), f, 7, KeyBlockedExternal, keyLabels); err == nil {
		t.Fatal("Apply did not fail")
	}
	f.editErr = nil
	if _, err := Apply(context.Background(), f, 7, KeyBlockedExternal, keyLabels); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(f.labels, []string{KeyBlockedExternal}) || len(f.comments) != 1 {
		t.Errorf("labels %v, comments %d; want blocked_external and one marker", f.labels, len(f.comments))
	}
}

// (c) Restore puts needs_action back once the block is gone, for either block.
func TestRestoreAfterTheBlock(t *testing.T) {
	for _, block := range []string{KeyBlockedIssue, KeyBlockedExternal} {
		t.Run(block, func(t *testing.T) { restoreAfter(t, block) })
	}
}

// restoreAfter blocks an issue that carries needs_action with block, takes block off by hand
// and checks that Restore puts needs_action back once, closing the marker.
func restoreAfter(t *testing.T, block string) {
	t.Helper()
	f := &fakeForge{labels: []string{keyNeedsAction}}
	if _, err := Apply(context.Background(), f, 7, block, keyLabels); err != nil {
		t.Fatal(err)
	}
	f.labels = slices.DeleteFunc(f.labels, func(s string) bool { return s == block })
	restored, err := Restore(context.Background(), f, 7, keyLabels)
	if err != nil || !restored {
		t.Fatalf("Restore = %v, %v; want true", restored, err)
	}
	if !reflect.DeepEqual(f.labels, []string{keyNeedsAction}) {
		t.Errorf("labels = %v, want needs_action", f.labels)
	}
	if got := pendingKinds(f.comments); !reflect.DeepEqual(got, []string{kindPending, kindRestored}) {
		t.Errorf("comments = %v, want marker then restored", got)
	}
	if again, err := Restore(context.Background(), f, 7, keyLabels); err != nil || again {
		t.Errorf("second Restore = %v, %v; want false", again, err)
	}
}

// (d) and (e): no marker, or the block still there, is nothing to do and writes nothing.
func TestRestoreNothingToDo(t *testing.T) {
	tests := []struct {
		name     string
		labels   []string
		comments []protocol.Comment
	}{
		{"no marker", nil, nil},
		{"blocked_issue still there", []string{KeyBlockedIssue}, []protocol.Comment{{Body: PendingMarker()}}},
		{"blocked_external still there", []string{KeyBlockedExternal}, []protocol.Comment{{Body: PendingMarker()}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeForge{labels: tt.labels, comments: tt.comments}
			restored, err := Restore(context.Background(), f, 7, keyLabels)
			if err != nil || restored {
				t.Errorf("Restore = %v, %v; want false, nil", restored, err)
			}
			if len(f.edits) != 0 || len(f.comments) != len(tt.comments) {
				t.Errorf("edits %v, comments %d; want no write", f.edits, len(f.comments))
			}
		})
	}
}

// (h) A human who sets needs_action closes the marker: a later Restore does nothing.
func TestApplyNeedsActionClosesTheMarker(t *testing.T) {
	f := &fakeForge{labels: []string{KeyBlockedExternal}, comments: []protocol.Comment{{Body: PendingMarker()}}}
	if _, err := Apply(context.Background(), f, 7, keyNeedsAction, keyLabels); err != nil {
		t.Fatal(err)
	}
	if got := pendingKinds(f.comments); !reflect.DeepEqual(got, []string{kindPending, kindRestored}) {
		t.Fatalf("comments = %v, want marker then restored", got)
	}
	f.labels = nil // the human later takes needs_action off again
	if restored, err := Restore(context.Background(), f, 7, keyLabels); err != nil || restored {
		t.Errorf("Restore = %v, %v; want false", restored, err)
	}
}

// (i) Only the labels count: an open blocked_by relation does not keep needs_action away.
// The fake has no BlockedBy: a Restore that read the relation would panic.
func TestRestoreIgnoresAnOpenRelation(t *testing.T) {
	f := &fakeForge{comments: []protocol.Comment{{Body: PendingMarker()}}}
	restored, err := Restore(context.Background(), f, 7, keyLabels)
	if err != nil || !restored || !reflect.DeepEqual(f.labels, []string{keyNeedsAction}) {
		t.Errorf("Restore = %v, %v, labels %v; want needs_action back", restored, err, f.labels)
	}
}
