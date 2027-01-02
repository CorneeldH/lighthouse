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
	first, rest, _ := strings.Cut(legacyPendingMarker, "\n")
	if first != `<!-- lighthouse: {"kind":"pending_action","key":"needs_action"} -->` {
		t.Errorf("first line = %q", first)
	}
	if !strings.Contains(rest, "De handeling blijft bewaard") {
		t.Errorf("body = %q, want the Dutch sentence", rest)
	}
	if !PendingOpen([]protocol.Comment{{Body: legacyPendingMarker}}) {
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
		{"marker then spec", []protocol.Comment{{Body: legacyPendingMarker}, spec}, true},
		{"marker then restored", []protocol.Comment{{Body: legacyPendingMarker}, restored}, false},
		{"restored then marker", []protocol.Comment{restored, {Body: legacyPendingMarker}}, true},
		{"marker quoted later in a line", []protocol.Comment{{Body: "see\n" + legacyPendingMarker}}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := PendingOpen(tt.cs); got != tt.want {
				t.Errorf("PendingOpen = %v, want %v", got, tt.want)
			}
		})
	}
}

// A block next to needs_action writes no marker: one edit, no comment, needs_action stays.
func TestApplyBlockWritesNoMarker(t *testing.T) {
	for _, block := range []string{KeyBlockedExternal, KeyBlockedIssue} {
		t.Run(block, func(t *testing.T) {
			f := &fakeForge{labels: []string{keyNeedsAction}}
			if _, err := Apply(context.Background(), f, 7, block, keyLabels); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(f.labels, []string{keyNeedsAction, block}) {
				t.Errorf("labels = %v, want needs_action and %s", f.labels, block)
			}
			if len(f.edits) != 1 || len(f.comments) != 0 {
				t.Errorf("edits %d, comments %d; want 1 and 0", len(f.edits), len(f.comments))
			}
		})
	}
}

// A failed label edit leaves the labels as they were; a second Apply finishes it, still no comment.
func TestApplyEditFailureThenRetry(t *testing.T) {
	f := &fakeForge{labels: []string{keyNeedsAction}, editErr: errors.New("down")}
	if _, err := Apply(context.Background(), f, 7, KeyBlockedExternal, keyLabels); err == nil {
		t.Fatal("Apply did not fail")
	}
	f.editErr = nil
	if _, err := Apply(context.Background(), f, 7, KeyBlockedExternal, keyLabels); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(f.labels, []string{keyNeedsAction, KeyBlockedExternal}) || len(f.comments) != 0 {
		t.Errorf("labels %v, comments %d; want both labels and no comment", f.labels, len(f.comments))
	}
}

// (c) Restore puts needs_action back once the block is gone, for either block.
func TestRestoreAfterTheBlock(t *testing.T) {
	for _, block := range []string{KeyBlockedIssue, KeyBlockedExternal} {
		t.Run(block, func(t *testing.T) { restoreAfter(t, block) })
	}
}

// restoreAfter takes block off an issue with a legacy marker, by hand,
// and checks that Restore puts needs_action back once, closing the marker.
func restoreAfter(t *testing.T, block string) {
	t.Helper()
	f := &fakeForge{labels: []string{keyNeedsAction}, comments: []protocol.Comment{{Body: legacyPendingMarker}}}
	f.labels = append(f.labels, block)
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

// (d) No open marker is nothing to do and writes nothing.
func TestRestoreNothingToDo(t *testing.T) {
	tests := []struct {
		name     string
		labels   []string
		comments []protocol.Comment
	}{
		{"no marker", nil, nil},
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

// A legacy open marker converts to the label once, also while a block label is on the issue.
func TestRestoreConvertsOpenMarkerWhileBlocked(t *testing.T) {
	f := &fakeForge{labels: []string{KeyBlockedExternal}, comments: []protocol.Comment{{Body: legacyPendingMarker}}}
	restored, err := Restore(context.Background(), f, 7, keyLabels)
	if err != nil || !restored {
		t.Fatalf("Restore = %v, %v; want true", restored, err)
	}
	if !reflect.DeepEqual(f.labels, []string{KeyBlockedExternal, keyNeedsAction}) {
		t.Errorf("labels = %v, want the block and needs_action", f.labels)
	}
	if got := pendingKinds(f.comments); !reflect.DeepEqual(got, []string{kindPending, kindRestored}) {
		t.Errorf("comments = %v, want marker then restored", got)
	}
	if again, err := Restore(context.Background(), f, 7, keyLabels); err != nil || again {
		t.Errorf("second Restore = %v, %v; want false", again, err)
	}
}

// (h) A human who sets needs_action closes the marker: a later Restore does nothing.
func TestApplyNeedsActionClosesTheMarker(t *testing.T) {
	f := &fakeForge{labels: []string{KeyBlockedExternal}, comments: []protocol.Comment{{Body: legacyPendingMarker}}}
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
	f := &fakeForge{comments: []protocol.Comment{{Body: legacyPendingMarker}}}
	restored, err := Restore(context.Background(), f, 7, keyLabels)
	if err != nil || !restored || !reflect.DeepEqual(f.labels, []string{keyNeedsAction}) {
		t.Errorf("Restore = %v, %v, labels %v; want needs_action back", restored, err, f.labels)
	}
}

// legacyPendingMarker is the marker comment older versions wrote when a block replaced needs_action.
const legacyPendingMarker = `<!-- lighthouse: {"kind":"pending_action","key":"needs_action"} -->` + "\nDe handeling blijft bewaard; needs_action komt terug zodra de blokkade weg is."
