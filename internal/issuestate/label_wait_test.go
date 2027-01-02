package issuestate

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/waitdate"
)

const (
	trustedLogin  = "alice"
	strangerLogin = "mallory"
	untilDate     = "2027-01-13"
)

// fixedNow is the clock of these tests: 2026-12-26 local time.
func fixedNow() time.Time { return time.Date(2026, 12, 26, 12, 0, 0, 0, time.Local) }

func runLabel(t *testing.T, f *fakeForge, key string, opt LabelOptions) (int, string) {
	t.Helper()
	opt.Now = fixedNow
	var out bytes.Buffer
	code := Label(context.Background(), closedEnv(t, f), "7", key, opt, &out)
	return code, out.String()
}

func waitFake(labels []string, comments ...protocol.Comment) *fakeForge {
	return &fakeForge{labels: labels, comments: comments,
		roles: map[string]string{trustedLogin: "write", strangerLogin: "read"}}
}

func markerComment(author string, w waitdate.Wait) protocol.Comment {
	return protocol.Comment{ID: 1, Author: author, Body: waitdate.Render(w) + "\n\nx"}
}

// Red when Label stops posting the marker comment after the label, or writes another form.
func TestLabelWithUntilPostsOneMarkerComment(t *testing.T) {
	for _, tc := range []struct {
		name string
		opt  LabelOptions
		form string
		line string
	}{
		{"until", LabelOptions{Until: untilDate, UntilSet: true}, `form":"until"`, ", until " + untilDate},
		{"check_on", LabelOptions{CheckOn: untilDate, CheckOnSet: true}, `form":"check_on"`, ", check on " + untilDate},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := waitFake(nil)
			code, out := runLabel(t, f, KeyBlockedExternal, tc.opt)
			if code != 0 || !strings.HasSuffix(strings.TrimSpace(out), tc.line) {
				t.Errorf("Label = %d, %q; want 0 and suffix %q", code, out, tc.line)
			}
			assertOneMarker(t, f, tc.form)
		})
	}
}

func assertOneMarker(t *testing.T, f *fakeForge, form string) {
	t.Helper()
	if len(f.edits) != 1 || len(f.comments) != 1 {
		t.Fatalf("edits %d, comments %d; want 1 and 1", len(f.edits), len(f.comments))
	}
	first, _, _ := strings.Cut(f.comments[0].Body, "\n")
	if !strings.Contains(first, form) || !strings.Contains(first, untilDate) {
		t.Errorf("first line %q lacks %q and the date", first, form)
	}
}

// Red when Validate runs after open() or its error is not exit 2 with zero forge calls.
func TestLabelRefusesBadOptionsBeforeTheForge(t *testing.T) {
	for _, tc := range []struct {
		name string
		key  string
		opt  LabelOptions
	}{
		{"invalid", KeyBlockedExternal, LabelOptions{Until: "13-01-2027", UntilSet: true}},
		{"past", KeyBlockedExternal, LabelOptions{Until: "2020-01-01", UntilSet: true}},
		{"both", KeyBlockedExternal, LabelOptions{Until: untilDate, CheckOn: untilDate, UntilSet: true, CheckOnSet: true}},
		{"until on needs_action", keyNeedsAction, LabelOptions{Until: untilDate, UntilSet: true}},
		{"check-on on blocked_issue", KeyBlockedIssue, LabelOptions{CheckOn: untilDate, CheckOnSet: true}},
		{"empty value", KeyBlockedExternal, LabelOptions{UntilSet: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := waitFake(nil)
			code, out := runLabel(t, f, tc.key, tc.opt)
			oneError := strings.HasPrefix(out, "state: ERROR — ") && strings.Count(out, "\n") == 1
			if code != 2 || !oneError || f.calls != 0 {
				t.Errorf("Label = %d, %q, forge calls %d; want 2, one ERROR line, 0", code, out, f.calls)
			}
		})
	}
}

// Red when a plain label call starts posting a comment, or reads comments for a key but
// blocked_external.
func TestLabelWithoutOptions(t *testing.T) {
	old := markerComment(trustedLogin, waitdate.Wait{Form: waitdate.FormUntil, Date: untilDate})
	for _, tc := range []struct {
		name     string
		key      string
		comments []protocol.Comment
		want     int
	}{
		{"no earlier marker", KeyBlockedExternal, nil, 0},
		{"earlier trusted marker", KeyBlockedExternal, []protocol.Comment{old}, 1},
		{"earlier untrusted marker", KeyBlockedExternal,
			[]protocol.Comment{markerComment(strangerLogin, waitdate.Wait{Form: waitdate.FormUntil, Date: untilDate})}, 0},
		{"needs_session keeps the marker", keyNeedsSession, []protocol.Comment{old}, 0},
		{"blocked_issue keeps the marker", KeyBlockedIssue, []protocol.Comment{old}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := waitFake(nil, tc.comments...)
			if code, out := runLabel(t, f, tc.key, LabelOptions{}); code != 0 || strings.Contains(out, "until") {
				t.Fatalf("Label = %d, %q", code, out)
			}
			if got := len(f.comments) - len(tc.comments); got != tc.want {
				t.Fatalf("new comments = %d, want %d", got, tc.want)
			}
			if tc.want == 1 {
				assertFormNone(t, f.comments[len(f.comments)-1].Body)
			}
		})
	}
}

func assertFormNone(t *testing.T, body string) {
	t.Helper()
	w, ok := waitdate.Parse(body)
	if !ok || w.Form != waitdate.FormNone {
		t.Errorf("new comment parses as %+v, %v; want FormNone", w, ok)
	}
}

// Red when the comments are read after the label edit: a failed read then leaves the label set.
// With a date too, since the read decides whether a fired prompt is saved.
func TestLabelPlainBlockedExternalReadFailureChangesNothing(t *testing.T) {
	for _, opt := range []LabelOptions{{}, {Until: untilDate, UntilSet: true}} {
		f := waitFake(nil)
		f.commentsErr = errors.New("boom")
		code, out := runLabel(t, f, KeyBlockedExternal, opt)
		if code != 1 || !strings.Contains(out, "nothing was changed") || strings.Contains(out, "run it again") {
			t.Errorf("Label(%+v) = %d, %q; want 1 and a nothing-changed line", opt, code, out)
		}
		if len(f.edits) != 0 || len(f.comments) != 0 {
			t.Errorf("edits %d, comments %d; want none", len(f.edits), len(f.comments))
		}
	}
}

// Red when the date suffix is printed although the comment was not written.
func TestLabelCommentFailureHasNoDateSuffix(t *testing.T) {
	f := waitFake(nil)
	f.commentErr = errors.New("boom")
	code, out := runLabel(t, f, KeyBlockedExternal, LabelOptions{Until: untilDate, UntilSet: true})
	if code != 1 || strings.Contains(out, ", until") || !strings.Contains(out, "run it again") {
		t.Errorf("Label = %d, %q; want 1, no date suffix, a rerun hint", code, out)
	}
}

// Red when a new date also posts a FormNone comment over an earlier trusted date.
func TestLabelNewDateOverEarlierMarkerWritesOnlyTheNewMarker(t *testing.T) {
	old := markerComment(trustedLogin, waitdate.Wait{Form: waitdate.FormUntil, Date: "2027-01-02"})
	f := waitFake(nil, old)
	if code, out := runLabel(t, f, KeyBlockedExternal, LabelOptions{Until: untilDate, UntilSet: true}); code != 0 {
		t.Fatalf("Label = %d, %q", code, out)
	}
	if len(f.comments) != 2 {
		t.Fatalf("comments = %d, want 2", len(f.comments))
	}
	if w, _ := waitdate.Parse(f.comments[1].Body); w.Date != untilDate {
		t.Errorf("new marker %+v, want date %s", w, untilDate)
	}
}

const firedDate = "2026-12-20"

// defaultLabels are the label names Label uses in these tests (a lighthouse.toml without labels).
var defaultLabels = repoconfig.DefaultLabels()

// firedComments is a trusted check_on marker for firedDate and, after it, the tick's fired marker.
func firedComments(firstID int64) []protocol.Comment {
	checkOn := markerComment(trustedLogin, waitdate.Wait{Form: waitdate.FormCheckOn, Date: firedDate})
	checkOn.ID = firstID
	return []protocol.Comment{checkOn, {ID: firstID + 1, Author: "bot", Body: waitdate.RenderFired(firedDate) + "\n\nx"}}
}

// labelThenRelease runs `state label 7 blocked_external --until`, then takes blocked_external off
// as the sweep does on release and runs Restore.
func labelThenRelease(t *testing.T, f *fakeForge) bool {
	t.Helper()
	if code, out := runLabel(t, f, KeyBlockedExternal, LabelOptions{Until: untilDate, UntilSet: true}); code != 0 {
		t.Fatalf("Label = %d, %q", code, out)
	}
	f.labels = slices.DeleteFunc(f.labels, func(s string) bool { return s == defaultLabels.BlockedExternal })
	restored, err := Restore(context.Background(), f, 7, defaultLabels)
	if err != nil {
		t.Fatal(err)
	}
	return restored
}

// Red when a new date after a check_on fire leaves the fired needs_action on the issue, or
// writes a comment for it: the human answered the prompt by setting a new date.
func TestLabelAfterAFireRemovesThePrompt(t *testing.T) {
	f := waitFake([]string{defaultLabels.BlockedExternal, defaultLabels.NeedsAction}, firedComments(1)...)
	before := len(f.comments)
	if labelThenRelease(t, f) {
		t.Error("Restore = true, want nothing to restore")
	}
	if slices.Contains(pendingKinds(f.comments), kindPending) || slices.Contains(f.labels, defaultLabels.NeedsAction) {
		t.Errorf("pending kinds %v, labels %v; want no pending marker and no needs_action", pendingKinds(f.comments), f.labels)
	}
	if len(f.comments) != before+1 {
		t.Errorf("comments %d, want only the new date marker (%d)", len(f.comments), before+1)
	}
}

// Red when the fix also drops an action saved before the fire: that one must come back.
func TestLabelAfterAFireKeepsAnEarlierSavedAction(t *testing.T) {
	saved := protocol.Comment{ID: 1, Author: trustedLogin, Body: legacyPendingMarker}
	f := waitFake([]string{defaultLabels.BlockedExternal, defaultLabels.NeedsAction}, append([]protocol.Comment{saved}, firedComments(2)...)...)
	if !labelThenRelease(t, f) {
		t.Error("Restore = false, want the earlier saved action back")
	}
	if !slices.Contains(f.labels, defaultLabels.NeedsAction) {
		t.Errorf("labels %v, want needs_action", f.labels)
	}
}

// Red when a date is still posted or printed while blocked_issue keeps blocked_external off.
func TestLabelDateWithBlockedIssueSetsNoDate(t *testing.T) {
	f := waitFake([]string{defaultLabels.BlockedIssue})
	code, out := runLabel(t, f, KeyBlockedExternal, LabelOptions{Until: untilDate, UntilSet: true})
	if code != 0 || strings.Contains(out, ", until") || !strings.Contains(out, "krijgt geen datum") {
		t.Errorf("Label = %d, %q; want 0, no date suffix, a no-date line", code, out)
	}
	if len(f.comments) != 0 || len(f.edits) != 0 {
		t.Errorf("comments %d, edits %d; want none", len(f.comments), len(f.edits))
	}
}
