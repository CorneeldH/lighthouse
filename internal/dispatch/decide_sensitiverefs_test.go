package dispatch

import (
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/protocol"
)

// Classification: pure logic (Decide) and io (the note in a temp state directory). These tests
// fail if a run whose forge write the sensitive-reference check refused is handed back with any
// other reason than reason_sensitive_refs, carries a ReasonArg, waits for an investigation, or is
// handed back that way also when it posted a Handoff or the note is of an earlier run; and if a
// repo whose name list is missing, or whose run would go to a node, still starts a run.

// refusedRun is done-no-handoff with a sensitive-refs note of run 5 at at.
func refusedRun(t *testing.T, at time.Time) Input {
	t.Helper()
	in := loadInput(t, "done-no-handoff")
	st := in.Repos[0].Runs[5]
	st.SensitiveRefs = &SensitiveRefs{Kind: SensitiveRefsRefused, Count: 1, At: at}
	in.Repos[0].Runs[5] = st
	return in
}

func TestRefusedWriteReturnsIssueWithFixedReason(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 10, 31, 10, 0, 0, 0, time.UTC)
	got := Decide(refusedRun(t, start.Add(time.Hour)))
	if want := []string{"return:" + reasonSensitiveRefs + ":"}; !reflect.DeepEqual(summary(got), want) {
		t.Fatalf("actions = %v, want %v", summary(got), want)
	}
	var ret Action
	for _, a := range got {
		if a.Kind == KindReturn {
			ret = a
		}
	}
	if ret.ReasonArg != "" || ret.RunID != 5 || ret.AwaitInvestigation {
		t.Errorf("return = %+v, want run 5 without ReasonArg and without an investigation", ret)
	}
	for _, language := range []string{"nl", "en"} {
		text := protocol.Heading(reasonSensitiveRefs, language)
		if text == reasonSensitiveRefs || strings.ContainsAny(text, "/@:") {
			t.Errorf("heading %s = %q, want a text of fixed words", language, text)
		}
	}
}

func TestRefusedWriteOfEarlierRunIsNoHandoff(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 10, 31, 10, 0, 0, 0, time.UTC)
	got := Decide(refusedRun(t, start.Add(-time.Minute)))
	if want := []string{"return:reason_no_handoff:"}; !reflect.DeepEqual(summary(got), want) {
		t.Errorf("actions = %v, want %v: a note from before the run's start is an earlier run's", summary(got), want)
	}
}

// A run that recovered and posted a valid Handoff is not handed back, note or not.
func TestRefusedWriteWithHandoffIsNotReturned(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 10, 31, 10, 0, 0, 0, time.UTC)
	cx := runCtx{row: refusedRun(t, start).Repos[0].History[0], handoff: true,
		state: RunState{SensitiveRefs: &SensitiveRefs{Kind: SensitiveRefsRefused, At: start.Add(time.Hour)}}}
	cx.stand, cx.hasStand = 2, true
	if _, ok := cx.sensitiveRefs(); ok {
		t.Error("a run with a Handoff was handed back on its note")
	}
	cx.handoff = false
	if _, ok := cx.sensitiveRefs(); !ok {
		t.Error("a done run without Handoff and with its note was not handed back")
	}
}

func TestSensitiveRefsNotInvestigated(t *testing.T) {
	t.Parallel()
	found := false
	for _, r := range notInvestigated {
		found = found || r == reasonSensitiveRefs
	}
	if !found {
		t.Errorf("notInvestigated = %v, want %s in it", notInvestigated, reasonSensitiveRefs)
	}
}

// deferReasons are the reasons of the defers in got, per schedule or issue.
func deferReasons(got []Action) map[string]string {
	out := map[string]string{}
	for _, a := range got {
		if a.Kind == KindDefer {
			key := a.Schedule
			if key == "" {
				key = "#" + strconv.Itoa(a.Issue)
			}
			out[key] = a.Reason
		}
	}
	return out
}

func TestDecideDefersRunsWhileNameListMissing(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, state string
		nodes       map[string]string
		kinds       []Kind
		reasons     map[string]string
	}{
		{"off", "", nil, []Kind{KindScheduledStart, KindStart}, map[string]string{}},
		{"on with a copy", SensitiveRefsOn, nil, []Kind{KindScheduledStart, KindStart}, map[string]string{}},
		{"missing", SensitiveRefsMissing, nil, []Kind{KindDefer, KindDefer},
			map[string]string{"codebase-map": DeferSensitiveRefsMissing, "#7": DeferSensitiveRefsMissing}},
		{"on, issue run on a node", SensitiveRefsOn, map[string]string{ProfileSoftware: "n1"}, []Kind{KindDefer, KindScheduledStart},
			map[string]string{"#7": DeferSensitiveRefsNode}},
		{"off, issue run on a node", "", map[string]string{ProfileSoftware: "n1"}, []Kind{KindScheduledStart, KindStart}, map[string]string{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			b := openBrakeWith(4, 4)
			b.Nodes = map[string]NodeSlots{"n1": {Name: "n1", Slots: 4}}
			in := scheduledInput(b)
			in.Repos[0].SensitiveRefs = c.state
			in.ProfileNodes = c.nodes
			got := Decide(in)
			if !reflect.DeepEqual(kinds(got), c.kinds) {
				t.Fatalf("kinds = %v, want %v", kinds(got), c.kinds)
			}
			if r := deferReasons(got); !reflect.DeepEqual(r, c.reasons) {
				t.Errorf("defer reasons = %v, want %v", r, c.reasons)
			}
		})
	}
}

const noteSession = "11111111-2222-4333-8444-555555555555"

// Classification: io (temp state directory). Fails when the note is not found at its path, keeps
// another field than version, kind and count, or does not count up.
func TestSensitiveRefsNote(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if n, err := ReadSensitiveRefs(dir, noteSession); n != nil || err != nil {
		t.Fatalf("no note: %+v, %v", n, err)
	}
	for _, kind := range []string{SensitiveRefsRefused, SensitiveRefsCouldNotCheck} {
		if err := NoteSensitiveRefs(dir, noteSession, kind); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(dir, "runs", noteSession, "sensitive-refs.json")
	raw, err := os.ReadFile(path)
	if err != nil || strings.TrimSpace(string(raw)) != `{"version":1,"kind":"could_not_check","count":2}` {
		t.Errorf("note at %s = %q, %v", path, raw, err)
	}
	n, err := ReadSensitiveRefs(dir, noteSession)
	if err != nil || *n != (SensitiveRefs{Kind: SensitiveRefsCouldNotCheck, Count: 2, At: n.At}) || n.At.IsZero() {
		t.Errorf("read = %+v, %v", n, err)
	}
}

// Classification: io. Fails when a note the controller cannot parse reads as no refusal, or a
// session id that is no file name is read.
func TestSensitiveRefsNoteUnreadable(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := SensitiveRefsPath(dir, noteSession)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if n, err := ReadSensitiveRefs(dir, noteSession); err != nil || n == nil || n.Kind != SensitiveRefsCouldNotCheck {
		t.Errorf("unreadable note = %+v, %v; want a could-not-check note", n, err)
	}
	if _, err := ReadSensitiveRefs(dir, "../x"); err == nil {
		t.Error("a session id that is no file name was read")
	}
}

// An investigation run that ends Done without a verdict after a refused write goes back with the
// same fixed reason, and is not investigated again.
func TestInvestigationRefusedWriteReturnsFixedReason(t *testing.T) {
	t.Parallel()
	in := loadInput(t, "investigate-settle-no-handoff")
	st := in.Repos[0].Runs[6]
	st.SensitiveRefs = &SensitiveRefs{Kind: SensitiveRefsCouldNotCheck, At: in.Now}
	in.Repos[0].Runs[6] = st
	if got, want := settleSummary(Decide(in)), []string{"return:" + reasonSensitiveRefs + ":"}; !reflect.DeepEqual(got, want) {
		t.Errorf("Decide = %q, want %q", got, want)
	}
}
