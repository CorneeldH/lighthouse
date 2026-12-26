package protocol

import (
	"strings"
	"testing"
)

const testSession = "0b7e3c1a-1111-4222-8333-444455556666"
const (
	fieldNote     = "note"
	fieldReturned = "returned"
)

func TestRenderStartedFields(t *testing.T) {
	min := RenderStarted(Started{Session: testSession, Worktree: "wt", Command: "/c", Start: "now"}, "en")
	want := "🤖 Started\nsession: " + testSession + "\nworktree: wt\ncommand: /c\nstart: now\n\n<sub>session " + testSession + "</sub>"
	if min != want {
		t.Errorf("minimal =\n%q\nwant\n%q", min, want)
	}
	full := RenderStarted(Started{
		Session: testSession, Worktree: "wt", Command: "/c", Start: "now",
		Branch: "b", Skip: "s", Runner: "r", Workspace: "ws",
	}, "nl")
	want = "🤖 Gestart\nsession: " + testSession + "\nworktree: wt\ncommand: /c\nstart: now\n" +
		"branch: b\nskip: s\nrunner: r\nworkspace: ws\n\n<sub>session " + testSession + "</sub>"
	if full != want {
		t.Errorf("full =\n%q\nwant\n%q", full, want)
	}
}

func TestRenderReturnedDetail(t *testing.T) {
	got := RenderReturned("two  words\nhere", testSession, "", "out ``` <sub>x</sub>\n", "en", false)
	want := "🤖 Returned\nreason: two words here\nsession: " + testSession +
		"\n\n```\nout ''' &lt;sub&gt;x</sub>\n```\n\n<sub>session " + testSession + "</sub>"
	if got != want {
		t.Errorf("got\n%q\nwant\n%q", got, want)
	}
	bare := RenderReturned("why", "", "", "", "en", false)
	if bare != "🤖 Returned\nreason: why" {
		t.Errorf("without session and detail = %q", bare)
	}
}

func TestRenderDoneNote(t *testing.T) {
	got := RenderDone(testSession, "https://x/pr/1", "  note  ", "en")
	want := "🤖 Done\nsession: " + testSession + "\npr: https://x/pr/1\n\nnote\n\n<sub>session " + testSession + "</sub>"
	if got != want {
		t.Errorf("got %q want %q", got, want)
	}
	if strings.Contains(RenderDone(testSession, "u", " ", "en"), "\n\n\n") {
		t.Error("an empty note leaves a gap")
	}
}

func TestParseHeaderOfRendered(t *testing.T) {
	meta := QuestionMeta{Issue: 1, Title: "T", IssueURL: "u", Session: testSession, Worktree: "w"}
	fields := QuestionFields{Phase: "p", Where: "w", What: "x", Questions: []Question{{Question: "q?"}}}
	for _, language := range []string{"nl", "en"} {
		for _, c := range []struct {
			kind Kind
			body string
		}{
			{KindStarted, RenderStarted(Started{Session: testSession, Worktree: "w", Command: "c", Start: "s"}, language)},
			{KindResumed, RenderResumed(testSession, 7, language)},
			{KindDone, RenderDone(testSession, "u", "n", language)},
			{KindReturned, RenderReturned("r", testSession, "", "d", language, false)},
			{KindQuestion, RenderQuestion(meta, fields, language)},
		} {
			header, ok := ParseHeader(c.body)
			if !ok || header.Kind != c.kind || header.Session != testSession {
				t.Errorf("%s %s: ParseHeader = %+v (%v), want kind %s session %s", language, c.kind, header, ok, c.kind, testSession)
			}
		}
	}
	if header, _ := ParseHeader(RenderResumed(testSession, 7, "en")); header.Fields["answer"] != "7" {
		t.Errorf("answer field = %q", header.Fields["answer"])
	}
}

func TestFooterLeavesOutEmptyExtras(t *testing.T) {
	if got := Footer("s", "", "a", ""); got != "<sub>session s · a</sub>" {
		t.Errorf("Footer = %q", got)
	}
}

func TestRenderParked(t *testing.T) {
	got := RenderParked([]string{"o/r#5 (In progress)", "x/y#9"}, "nl")
	want := "🤖 Geparkeerd\nblocked_by: o/r#5 (In progress), x/y#9\nstays: controller"
	if got != want {
		t.Errorf("RenderParked = %q, want %q", got, want)
	}
	h, ok := ParseHeader(got)
	if !ok || h.Kind != KindParked || h.Fields["blocked_by"] != "o/r#5 (In progress), x/y#9" {
		t.Errorf("ParseHeader = %+v, %v", h, ok)
	}
	if h, ok := ParseHeader(RenderParked([]string{"o/r#5"}, "en")); !ok || h.Kind != KindParked || h.Session != "" {
		t.Errorf("en: ParseHeader = %+v, %v", h, ok)
	}
}

func TestRenderReturnedTranscript(t *testing.T) {
	url := "http://av.test/sessions/" + testSession
	got := RenderReturned("why", testSession, url, "d", "en", false)
	want := "🤖 Returned\nreason: why\nsession: " + testSession + "\ntranscript: " + url +
		"\n\n```\nd\n```\n\n<sub>session " + testSession + "</sub>"
	if got != want {
		t.Errorf("got\n%q\nwant\n%q", got, want)
	}
	h, ok := ParseHeader(got)
	if !ok || h.Fields["reason"] != "why" || h.Fields["transcript"] != url || h.Session != testSession {
		t.Errorf("ParseHeader = %+v, %v", h, ok)
	}
}

func TestRenderInvestigatedParses(t *testing.T) {
	for _, language := range []string{"nl", "en"} {
		got := RenderInvestigated("needs_action", "tests red", "run the build by hand", testSession, language)
		h, ok := ParseHeader(got)
		if !ok || h.Kind != KindInvestigated || h.Fields["label"] != "needs_action" || h.Fields["cause"] != "tests red" || h.Session != testSession {
			t.Errorf("%s: ParseHeader = %+v (%v)", language, h, ok)
		}
		if !strings.Contains(got, "run the build by hand") {
			t.Errorf("%s: body missing: %q", language, got)
		}
	}
}

func TestRenderReturnedNoTranscriptLine(t *testing.T) {
	for language, line := range map[string]string{
		"nl": "transcript: geen link beschikbaar voor deze node",
		"en": "transcript: no link available for this node",
	} {
		got := RenderReturned("why", testSession, "", "", language, true)
		if !strings.Contains(got, "\nsession: "+testSession+"\n"+line+"\n") {
			t.Errorf("%s: got %q, want line %q", language, got, line)
		}
		if h, ok := ParseHeader(got); !ok || h.Session != testSession {
			t.Errorf("%s: ParseHeader = %+v, %v", language, h, ok)
		}
	}
}

func TestRenderHandledParses(t *testing.T) {
	for _, language := range []string{"nl", "en"} {
		got := RenderHandled("https://x/1#c", "klaar", "", language)
		h, ok := ParseHeader(got)
		if !ok || h.Kind != KindHandled || h.Fields[fieldReturned] != "https://x/1#c" || h.Fields[fieldNote] != "klaar" {
			t.Errorf("%s: ParseHeader = %+v (%v)", language, h, ok)
		}
		if strings.Contains(got, "session:") {
			t.Errorf("%s: session line without session: %q", language, got)
		}
	}
}

func TestRenderReturnedURLWinsOverNone(t *testing.T) {
	url := "http://av.test/sessions/" + testSession
	if got, want := RenderReturned("why", testSession, url, "d", "en", true), RenderReturned("why", testSession, url, "d", "en", false); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestRenderReturnedUnchangedWithoutNone(t *testing.T) {
	got := RenderReturned("why", testSession, "", "d", "en", false)
	want := "🤖 Returned\nreason: why\nsession: " + testSession + "\n\n```\nd\n```\n\n<sub>session " + testSession + "</sub>"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestRenderHandledLeavesOutEmptyReturnedAndFoldsNote(t *testing.T) {
	got := RenderHandled("", "a\n  b", testSession, "nl")
	h, _ := ParseHeader(got)
	if _, has := h.Fields[fieldReturned]; has {
		t.Errorf("returned field present: %q", got)
	}
	if h.Fields[fieldNote] != "a b" || h.Session != testSession {
		t.Errorf("note %q session %q", h.Fields[fieldNote], h.Session)
	}
	if !strings.Contains(got, Footer(testSession)) {
		t.Errorf("footer missing: %q", got)
	}
}

func TestRenderParkedStaysOnController(t *testing.T) {
	got := RenderParked([]string{"o/r#5 (In progress)"}, "nl")
	if !strings.HasSuffix(got, "\nstays: controller") {
		t.Errorf("RenderParked = %q, want suffix stays: controller", got)
	}
	h, ok := ParseHeader(got)
	if !ok || !ParkedStaysOnController(h) {
		t.Errorf("ParkedStaysOnController(%+v) = false, want true", h)
	}
	legacy, ok := ParseHeader("🤖 Geparkeerd\nblocked_by: o/r#5")
	if !ok || ParkedStaysOnController(legacy) {
		t.Errorf("legacy comment: ParkedStaysOnController(%+v) = true, want false", legacy)
	}
}
