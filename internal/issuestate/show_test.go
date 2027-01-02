package issuestate

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/waitdate"
)

const (
	showNr    = "7"
	showReady = "ready"
)

// blockedForge is an inputForge whose issue has the given blockers.
type blockedForge struct {
	inputForge
	blockers []forge.Blocker
}

func (b blockedForge) BlockedBy(context.Context, int) ([]forge.Blocker, error) {
	return b.blockers, nil
}

func (blockedForge) Comments(context.Context, int) ([]protocol.Comment, error) { return nil, nil }

func showEnv(t *testing.T, blockers []forge.Blocker) Env {
	t.Helper()
	f := blockedForge{inputForge{&fakeForge{}}, blockers}
	env := closedEnv(t, f.fakeForge)
	env.Forge = func(context.Context) (forge.Forge, error) { return f, nil }
	env.Run = func(context.Context, string, int) (string, error) { return "", nil }
	return env
}

// Classification: logic. Red when Show stops handing the document to emit, or leaves out the
// state or blocked flag.
func TestShowJSON(t *testing.T) {
	for _, tc := range []struct {
		name     string
		blockers []forge.Blocker
		want     ShowDoc
	}{
		{"not blocked", nil, ShowDoc{Issue: 7, State: showReady, Blocked: false}},
		{"blocked", []forge.Blocker{{Issue: 5, State: "OPEN"}}, ShowDoc{Issue: 7, State: showReady, Blocked: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			var got []ShowDoc
			code := Show(context.Background(), showEnv(t, tc.blockers), showNr, &out, func(d ShowDoc) error {
				got = append(got, d)
				return nil
			})
			if code != 0 || len(got) != 1 || got[0] != tc.want {
				t.Errorf("Show = %d, docs %+v; want 0 and [%+v]", code, got, tc.want)
			}
			if out.Len() != 0 {
				t.Errorf("out = %q; want nothing next to emit", out.String())
			}
		})
	}
}

// Classification: logic. Red when a usage error with emit set goes to emit instead of the text line.
func TestShowJSONKeepsUsageText(t *testing.T) {
	var out bytes.Buffer
	called := false
	code := Show(context.Background(), showEnv(t, nil), "x", &out, func(ShowDoc) error { called = true; return nil })
	if code != 1 || called || out.Len() == 0 {
		t.Errorf("Show = %d, emit called %v, out %q; want 1, not called, a usage line", code, called, out.String())
	}
}

// Classification: logic. Red when the text line changes without emit.
func TestShowTextUnchanged(t *testing.T) {
	var out bytes.Buffer
	code := Show(context.Background(), showEnv(t, []forge.Blocker{{Issue: 5, State: "OPEN"}}), showNr, &out, nil)
	if code != 0 || out.String() != "state: #7 "+showReady+", blocked\n" {
		t.Errorf("Show = %d, %q", code, out.String())
	}
}

// Classification: logic. Red when an error of emit stops being an error line with exit 1.
func TestShowEmitErrorFails(t *testing.T) {
	var out bytes.Buffer
	code := Show(context.Background(), showEnv(t, nil), showNr, &out, func(ShowDoc) error { return errors.New("pipe closed") })
	if code != 1 || !strings.Contains(out.String(), "pipe closed") {
		t.Errorf("Show = %d, %q; want 1 and an error line with pipe closed", code, out.String())
	}
}

// roleFailForge is a forge whose Role read fails.
type roleFailForge struct{ *fakeForge }

func (roleFailForge) BlockedBy(context.Context, int) ([]forge.Blocker, error) { return nil, nil }
func (roleFailForge) Role(context.Context, string) (string, error) {
	return "", errors.New("role down")
}

// waitShowForge is a forge whose Role and Comments are those of the fakeForge.
type waitShowForge struct{ *fakeForge }

func (waitShowForge) BlockedBy(context.Context, int) ([]forge.Blocker, error) { return nil, nil }

func showWaitEnv(t *testing.T, f forge.Forge, fk *fakeForge) Env {
	t.Helper()
	env := closedEnv(t, fk)
	env.Forge = func(context.Context) (forge.Forge, error) { return f, nil }
	env.Run = func(context.Context, string, int) (string, error) { return "", nil }
	return env
}

func showWait(t *testing.T, labels []string, cs ...protocol.Comment) (string, ShowDoc) {
	t.Helper()
	fk := waitFake(labels, cs...)
	var out bytes.Buffer
	var doc ShowDoc
	env := showWaitEnv(t, waitShowForge{fk}, fk)
	if code := Show(context.Background(), env, showNr, &out, func(d ShowDoc) error { doc = d; return nil }); code != 0 {
		t.Fatalf("Show json = %d, %q", code, out.String())
	}
	out.Reset()
	if code := Show(context.Background(), env, showNr, &out, nil); code != 0 {
		t.Fatalf("Show text = %d, %q", code, out.String())
	}
	return out.String(), doc
}

// Classification: logic. Red when Show stops reading the trusted marker of a blocked_external
// issue, or shows a date for an untrusted author or for an issue without the label.
func TestShowWaitDate(t *testing.T) {
	until := markerComment(trustedLogin, waitdate.Wait{Form: waitdate.FormUntil, Date: untilDate})
	checkOn := markerComment(trustedLogin, waitdate.Wait{Form: waitdate.FormCheckOn, Date: untilDate})
	stranger := markerComment(strangerLogin, waitdate.Wait{Form: waitdate.FormUntil, Date: untilDate})
	label := []string{dashLabels.BlockedExternal}
	for _, tc := range []struct {
		name   string
		labels []string
		cs     []protocol.Comment
		text   string
		form   string
		date   string
	}{
		{"until", label, []protocol.Comment{until}, "state: #7 ready, blocked, until " + untilDate + "\n", "until", untilDate},
		{"check_on", label, []protocol.Comment{checkOn}, "state: #7 ready, blocked, check on " + untilDate + "\n", "check_on", untilDate},
		{"untrusted author", label, []protocol.Comment{stranger}, "state: #7 ready, blocked\n", "", ""},
		{"without the label", nil, []protocol.Comment{until}, "state: #7 ready\n", "", ""},
		{"fired check_on", []string{dashLabels.BlockedExternal, dashLabels.NeedsAction}, []protocol.Comment{checkOn},
			// needs_action with a blocked_* label counts as blocked (issue 1298).
			"state: #7 needs_action, blocked, check on " + untilDate + "\n", "check_on", untilDate},
	} {
		t.Run(tc.name, func(t *testing.T) {
			text, doc := showWait(t, tc.labels, tc.cs...)
			if text != tc.text || doc.WaitForm != tc.form || doc.WaitDate != tc.date {
				t.Errorf("text %q, doc %+v; want %q, form %q, date %q", text, doc, tc.text, tc.form, tc.date)
			}
		})
	}
}

// Classification: logic. Red when a failed Role read makes the read-only show fail instead of
// dropping the date part.
func TestShowWaitDateDegradesWhenRoleFails(t *testing.T) {
	until := markerComment(trustedLogin, waitdate.Wait{Form: waitdate.FormUntil, Date: untilDate})
	fk := waitFake([]string{dashLabels.BlockedExternal}, until)
	var out bytes.Buffer
	code := Show(context.Background(), showWaitEnv(t, roleFailForge{fk}, fk), showNr, &out, nil)
	if code != 0 || out.String() != "state: #7 ready, blocked\n" {
		t.Errorf("Show = %d, %q; want 0 and no date part", code, out.String())
	}
}

// prForge is an inputForge whose OpenPRs returns prs or err and counts its calls.
type prForge struct {
	inputForge
	prs   []forge.OpenPR
	err   error
	calls *int
}

func (p prForge) OpenPRs(context.Context) ([]forge.OpenPR, error) {
	*p.calls++
	return p.prs, p.err
}

func showPR(t *testing.T, status string, prs []forge.OpenPR, err error) (string, int) {
	t.Helper()
	calls := 0
	f := prForge{inputForge{&fakeForge{onBoard: true, item: forge.BoardItem{Status: status, StatusName: status}}}, prs, err, &calls}
	var out bytes.Buffer
	if code := Show(context.Background(), labelModeEnv(t, f), showNr, &out, nil); code != 0 {
		t.Fatalf("Show = %d, %q", code, out.String())
	}
	return out.String(), calls
}

// Classification: logic. Red when show stops reading the open PRs of a Controller issue, matches
// another issue's branch, fails on an OpenPRs error, or reads the PRs for another status.
func TestShowControllerOpenPR(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status string
		prs    []forge.OpenPR
		err    error
		text   string
		calls  int
	}{
		{"branch with slug", statusController, []forge.OpenPR{{HeadRef: "issue-7-fix"}}, nil, "state: #7 active\n", 1},
		{"bare branch", statusController, []forge.OpenPR{{HeadRef: "issue-7"}}, nil, "state: #7 active\n", 1},
		{"other issue", statusController, []forge.OpenPR{{HeadRef: "issue-70-x"}}, nil, "state: #7 ready\n", 1},
		{"read fails", statusController, nil, errors.New("502"), "state: #7 ready\n", 1},
		{"not Controller", "To do", []forge.OpenPR{{HeadRef: "issue-7-fix"}}, nil, "state: #7 ready\n", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			text, calls := showPR(t, tc.status, tc.prs, tc.err)
			if text != tc.text || calls != tc.calls {
				t.Errorf("Show = %q after %d OpenPRs calls; want %q after %d", text, calls, tc.text, tc.calls)
			}
		})
	}
}

// Classification: pure-logic. Red when the branch match takes a longer issue number or drops the bare branch.
func TestOnIssueBranch(t *testing.T) {
	for ref, want := range map[string]bool{"issue-7": true, "issue-7-x": true, "issue-70": false, "issue-70-x": false, "fix-7": false} {
		if got := OnIssueBranch(7, ref); got != want {
			t.Errorf("OnIssueBranch(7, %q) = %v, want %v", ref, got, want)
		}
	}
}
