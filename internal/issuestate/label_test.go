package issuestate

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

var dashLabels = repoconfig.Labels{
	NeedsSession: "needs-session", BlockedIssue: "blocked-issue", BlockedExternal: "blocked-external", NeedsAction: "needs-action",
}

func TestSetLabel(t *testing.T) {
	tests := []struct {
		name    string
		current []string
		want    string
		edit    LabelEdit
	}{
		{"empty gets the label", nil, "needs_action", LabelEdit{Add: []string{"needs_action"}}},
		{"needs_session keeps needs_action", []string{"needs_action"}, "needs_session", LabelEdit{Add: []string{"needs_session"}}},
		{"needs_action keeps needs_session", []string{"needs_session"}, "needs_action", LabelEdit{Add: []string{"needs_action"}}},
		{"same label is no edit", []string{"needs_action"}, "needs_action", LabelEdit{}},
		{"blocked_issue removes blocked_external, keeps the rest",
			[]string{"needs_action", "2-area:x", "blocked_external"}, "blocked_issue",
			LabelEdit{Add: []string{"blocked_issue"}, Remove: []string{"blocked_external"}}},
		{"blocked_external loses to blocked_issue", []string{"blocked_issue"}, "blocked_external", LabelEdit{}},
		{"blocked_external is added without blocked_issue", []string{"needs_session"}, "blocked_external",
			LabelEdit{Add: []string{"blocked_external"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := SetLabel(tt.current, tt.want, keyLabels)
			if err != nil {
				t.Fatalf("SetLabel: %v", err)
			}
			if !reflect.DeepEqual(got, tt.edit) {
				t.Errorf("SetLabel = %#v, want %#v", got, tt.edit)
			}
		})
	}
}

func TestSetLabelExclusion(t *testing.T) {
	tests := []struct {
		name    string
		current []string
		want    string
		edit    LabelEdit
	}{
		{"blocked_external keeps needs_action", []string{keyNeedsAction}, KeyBlockedExternal,
			LabelEdit{Add: []string{KeyBlockedExternal}}},
		{"needs_action keeps blocked_external", []string{KeyBlockedExternal}, keyNeedsAction,
			LabelEdit{Add: []string{keyNeedsAction}}},
		{"needs_action keeps blocked_issue", []string{KeyBlockedIssue}, keyNeedsAction,
			LabelEdit{Add: []string{keyNeedsAction}}},
		{"both present: needs_action is no edit", []string{KeyBlockedIssue, keyNeedsAction}, keyNeedsAction, LabelEdit{}},
		{"both present: blocked_external adds nothing", []string{KeyBlockedIssue, keyNeedsAction}, KeyBlockedExternal, LabelEdit{}},
		{"needs_session leaves a block alone", []string{keyNeedsSession, KeyBlockedIssue}, keyNeedsSession, LabelEdit{}},
		{"blocked_issue keeps needs_action", []string{keyNeedsAction}, KeyBlockedIssue,
			LabelEdit{Add: []string{KeyBlockedIssue}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := SetLabel(tt.current, tt.want, keyLabels)
			if err != nil {
				t.Fatalf("SetLabel: %v", err)
			}
			if !reflect.DeepEqual(got, tt.edit) {
				t.Errorf("SetLabel = %#v, want %#v", got, tt.edit)
			}
		})
	}
}

// Two keys may share one label name: the shared label is one label, never removed as its own loser.
func TestSetLabelWithTwoKeysOnOneName(t *testing.T) {
	l := keyLabels
	l.NeedsSession, l.NeedsAction = "help", "help"
	got, err := SetLabel([]string{"help"}, "needs_action", l)
	if err != nil {
		t.Fatal(err)
	}
	if want := (LabelEdit{}); !reflect.DeepEqual(got, want) {
		t.Errorf("SetLabel = %#v, want %#v", got, want)
	}
}

func TestSetLabelRejectsAnUnknownKey(t *testing.T) {
	if _, err := SetLabel(nil, "needs-action", keyLabels); err == nil {
		t.Error("SetLabel(needs-action) gave no error")
	}
}

func TestSetLabelRejectsAKeyWithoutName(t *testing.T) {
	l := keyLabels
	l.NeedsAction = ""
	if _, err := SetLabel(nil, "needs_action", l); err == nil {
		t.Error("SetLabel(needs_action) with an empty name gave no error")
	}
}

func TestName(t *testing.T) {
	if n, ok := Name("blocked_external", keyLabels); n != "blocked_external" || !ok {
		t.Errorf("Name(blocked_external) = %q, %v", n, ok)
	}
	if _, ok := Name("blocked", keyLabels); ok {
		t.Error("Name(blocked) is ok")
	}
}

// fakeForge is the forge of Apply and Return: one issue with labels and one board item. Any
// method it does not override panics through the nil embed.
type fakeForge struct {
	forge.Forge
	labels  []string
	item    forge.BoardItem
	onBoard bool
	editErr error // returned by EditIssue after it applied AddLabels
	setErr  error // returned by SetStatus
	closed  bool  // Issue reports state closed
	// comments are the comments of the issue; CreateComment appends unless commentErr is set.
	comments    []protocol.Comment
	commentErr  error
	commentsErr error // returned by Comments

	roles map[string]string // login → repository role, for Role

	edits     []forge.IssueEdit
	itemCalls int
	statuses  []string
	calls     int // every forge call, whatever the method
}

func (f *fakeForge) Role(_ context.Context, user string) (string, error) {
	f.calls++
	return f.roles[user], nil
}

func (f *fakeForge) Issue(_ context.Context, nr int) (forge.Issue, error) {
	f.calls++
	if nr != 7 {
		return forge.Issue{}, errors.New("unexpected issue")
	}
	state := "open"
	if f.closed {
		state = "closed"
	}
	return forge.Issue{Number: 7, State: state, Labels: slices.Clone(f.labels)}, nil
}

func (f *fakeForge) EditIssue(_ context.Context, nr int, e forge.IssueEdit) (forge.Issue, error) {
	f.calls++
	if nr != 7 || e.Title != nil || e.Body != nil || e.Milestone != nil {
		return forge.Issue{}, errors.New("unexpected edit")
	}
	f.edits = append(f.edits, e)
	f.labels = append(f.labels, e.AddLabels...)
	if f.editErr != nil {
		return forge.Issue{}, f.editErr
	}
	f.labels = slices.DeleteFunc(f.labels, func(s string) bool { return slices.Contains(e.RemoveLabels, s) })
	return forge.Issue{Number: 7, Labels: slices.Clone(f.labels)}, nil
}

func (f *fakeForge) Comments(_ context.Context, nr int) ([]protocol.Comment, error) {
	f.calls++
	if nr != 7 {
		return nil, errors.New("unexpected issue")
	}
	if f.commentsErr != nil {
		return nil, f.commentsErr
	}
	return slices.Clone(f.comments), nil
}

func (f *fakeForge) CreateComment(_ context.Context, nr int, body string) (protocol.Comment, error) {
	f.calls++
	if nr != 7 {
		return protocol.Comment{}, errors.New("unexpected issue")
	}
	if f.commentErr != nil {
		return protocol.Comment{}, f.commentErr
	}
	c := protocol.Comment{ID: int64(len(f.comments) + 1), Body: body}
	f.comments = append(f.comments, c)
	return c, nil
}

func (f *fakeForge) IssueItem(_ context.Context, nr int) (forge.BoardItem, bool, error) {
	f.calls++
	f.itemCalls++
	if nr != 7 {
		return forge.BoardItem{}, false, errors.New("unexpected issue")
	}
	return f.item, f.onBoard, nil
}

func (f *fakeForge) SetStatus(_ context.Context, it forge.BoardItem, status string) error {
	f.calls++
	if it.ItemID != f.item.ItemID {
		return errors.New("unexpected item")
	}
	f.statuses = append(f.statuses, status)
	return f.setErr
}

func TestApplyWithoutChangeSendsNoEdit(t *testing.T) {
	f := &fakeForge{labels: []string{"needs_action"}}
	got, err := Apply(context.Background(), f, 7, "needs_action", keyLabels)
	if err != nil {
		t.Fatal(err)
	}
	if want := (LabelEdit{}); !reflect.DeepEqual(got, want) {
		t.Errorf("Apply = %#v, want %#v", got, want)
	}
	if len(f.edits) != 0 {
		t.Errorf("EditIssue calls = %d, want 0", len(f.edits))
	}
}

func TestApplySendsOneEditWithAddAndRemove(t *testing.T) {
	f := &fakeForge{labels: []string{"blocked_external", "2-area:x"}}
	if _, err := Apply(context.Background(), f, 7, "blocked_issue", keyLabels); err != nil {
		t.Fatal(err)
	}
	want := []forge.IssueEdit{{AddLabels: []string{"blocked_issue"}, RemoveLabels: []string{"blocked_external"}}}
	if !reflect.DeepEqual(f.edits, want) {
		t.Errorf("edits = %#v, want %#v", f.edits, want)
	}
}

func TestApplyAnUnknownKeyCallsNoForge(t *testing.T) {
	// A nil forge panics at any call: the key must stop Apply before the forge.
	if _, err := Apply(context.Background(), nil, 7, "needs-action", keyLabels); err == nil {
		t.Error("Apply(needs-action) gave no error")
	}
}

// A GitHub edit adds before it removes: a failed DELETE leaves two blocking labels. A second
// Apply with the same key finishes the edit, since SetLabel works from the current labels.
func TestApplyAfterAHalfWriteFinishesTheEdit(t *testing.T) {
	f := &fakeForge{labels: []string{"blocked_external"}, editErr: errors.New("DELETE failed")}
	got, err := Apply(context.Background(), f, 7, "blocked_issue", keyLabels)
	if err == nil {
		t.Fatal("Apply gave no error")
	}
	want := LabelEdit{Add: []string{"blocked_issue"}, Remove: []string{"blocked_external"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Apply = %#v, want %#v", got, want)
	}

	f.editErr, f.edits = nil, nil
	if _, err := Apply(context.Background(), f, 7, "blocked_issue", keyLabels); err != nil {
		t.Fatal(err)
	}
	wantEdits := []forge.IssueEdit{{RemoveLabels: []string{"blocked_external"}}}
	if !reflect.DeepEqual(f.edits, wantEdits) {
		t.Errorf("second edits = %#v, want %#v", f.edits, wantEdits)
	}
}

func TestSetLabelNeedsSessionKeepsBlock(t *testing.T) {
	got, err := SetLabel([]string{"blocked-issue"}, "needs_session", dashLabels)
	if err != nil {
		t.Fatal(err)
	}
	if want := (LabelEdit{Add: []string{"needs-session"}}); !reflect.DeepEqual(got, want) {
		t.Errorf("SetLabel = %#v, want %#v", got, want)
	}
}

func TestSetLabelBlockedIssueKeepsHumanLabels(t *testing.T) {
	got, err := SetLabel([]string{"needs-session", "needs-action", "blocked-external"}, "blocked_issue", dashLabels)
	if err != nil {
		t.Fatal(err)
	}
	if want := (LabelEdit{Add: []string{"blocked-issue"}, Remove: []string{"blocked-external"}}); !reflect.DeepEqual(got, want) {
		t.Errorf("SetLabel = %#v, want %#v", got, want)
	}
}

func TestSetLabelBlockedExternalLosesToIssue(t *testing.T) {
	got, err := SetLabel([]string{"blocked-issue"}, "blocked_external", dashLabels)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Add) != 0 || len(got.Remove) != 0 {
		t.Errorf("SetLabel = %#v, want an empty edit", got)
	}
}

// Review focus 4: an issue with all four labels names all four keys, in Keys order.
func TestMarksListsAll(t *testing.T) {
	names := []string{"needs-action", "x", "blocked-external", "blocked-issue", "needs-session"}
	want := []string{"needs_session", "blocked_issue", "blocked_external", "needs_action"}
	if got := Marks(names, dashLabels); !reflect.DeepEqual(got, want) {
		t.Errorf("Marks = %v, want %v", got, want)
	}
	if got := Marks([]string{"x"}, dashLabels); len(got) != 0 {
		t.Errorf("Marks(unrelated) = %v, want none", got)
	}
}

// areaLabel is a label ClearAction must leave alone.
const areaLabel = "2-area:server"

func TestClearActionRemovesOnlyNeedsAction(t *testing.T) {
	f := &fakeForge{labels: []string{keyNeedsAction, keyNeedsSession, areaLabel}}
	got, err := ClearAction(context.Background(), f, 7, keyLabels)
	if err != nil {
		t.Fatal(err)
	}
	if want := (LabelEdit{Remove: []string{keyNeedsAction}}); !reflect.DeepEqual(got, want) {
		t.Errorf("ClearAction = %#v, want %#v", got, want)
	}
	if want := []string{keyNeedsSession, areaLabel}; !reflect.DeepEqual(f.labels, want) {
		t.Errorf("labels = %v, want %v", f.labels, want)
	}
	if len(f.edits) != 1 {
		t.Errorf("EditIssue calls = %d, want 1", len(f.edits))
	}
}

func TestClearActionNoop(t *testing.T) {
	f := &fakeForge{labels: []string{keyNeedsSession, areaLabel}}
	got, err := ClearAction(context.Background(), f, 7, keyLabels)
	if err != nil {
		t.Fatal(err)
	}
	if want := (LabelEdit{}); !reflect.DeepEqual(got, want) {
		t.Errorf("ClearAction = %#v, want %#v", got, want)
	}
	if len(f.edits) != 0 {
		t.Errorf("EditIssue calls = %d, want 0", len(f.edits))
	}
}

func TestClearActionClosesPending(t *testing.T) {
	f := &fakeForge{labels: []string{keyNeedsAction}, comments: []protocol.Comment{{Body: legacyPendingMarker}}}
	if _, err := ClearAction(context.Background(), f, 7, keyLabels); err != nil {
		t.Fatal(err)
	}
	if got := pendingKinds(f.comments); !reflect.DeepEqual(got, []string{kindPending, kindRestored}) {
		t.Errorf("comments = %v, want marker then restored", got)
	}
	// Classification: logic. Red when a done report closes the marker with the text of a restore,
	// which says needs_action is back on the issue while ClearAction just took it off.
	if last := f.comments[len(f.comments)-1].Body; last != clearedComment {
		t.Errorf("closing comment = %q, want %q", last, clearedComment)
	}
	if _, err := ClearAction(context.Background(), f, 7, keyLabels); err != nil || len(f.comments) != 2 {
		t.Errorf("second ClearAction: err %v, %d comments; want no second closing comment", err, len(f.comments))
	}
}

// Red when a block removes needs_action or needs_action removes a block, in either order (#1298).
func TestSetLabelBlockKeepsNeedsAction(t *testing.T) {
	for _, block := range []string{KeyBlockedIssue, KeyBlockedExternal} {
		got, err := SetLabel([]string{keyNeedsAction}, block, keyLabels)
		if err != nil {
			t.Fatal(err)
		}
		if want := (LabelEdit{Add: []string{block}}); !reflect.DeepEqual(got, want) {
			t.Errorf("SetLabel(%s) = %#v, want %#v", block, got, want)
		}
	}
}

func TestSetLabelNeedsActionKeepsBlock(t *testing.T) {
	for _, block := range []string{KeyBlockedIssue, KeyBlockedExternal} {
		got, err := SetLabel([]string{block}, keyNeedsAction, keyLabels)
		if err != nil {
			t.Fatal(err)
		}
		if want := (LabelEdit{Add: []string{keyNeedsAction}}); !reflect.DeepEqual(got, want) {
			t.Errorf("SetLabel from %s = %#v, want %#v", block, got, want)
		}
	}
}

// Both orders through Apply: one EditIssue, no comment, both labels on the issue.
func TestApplyOrdersKeepBothLabels(t *testing.T) {
	for _, block := range []string{KeyBlockedIssue, KeyBlockedExternal} {
		for _, first := range []string{keyNeedsAction, block} {
			second := keyNeedsAction
			if first == keyNeedsAction {
				second = block
			}
			f := &fakeForge{labels: []string{first}}
			if _, err := Apply(context.Background(), f, 7, second, keyLabels); err != nil {
				t.Fatal(err)
			}
			if len(f.edits) != 1 || len(f.comments) != 0 || len(f.labels) != 2 {
				t.Errorf("%s then %s: edits %d, comments %d, labels %v; want 1, 0, both", first, second, len(f.edits), len(f.comments), f.labels)
			}
		}
	}
}
