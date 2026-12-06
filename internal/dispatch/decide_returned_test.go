package dispatch

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/CorneeldH/lighthouse/internal/runs"
	"github.com/CorneeldH/lighthouse/internal/workplace"
)

// TestReturnedDetailAndLink: Detail from a last text of this run, the link only for a read
// transcript of a run on this host with a safe session and a template.
func TestReturnedDetailAndLink(t *testing.T) {
	const sid = "11111111-2222-4333-8444-555555555555"
	const tmpl = "http://av.test/sessions/{session}"
	start := time.Date(2026, 10, 31, 10, 0, 0, 0, time.UTC)
	link := "http://av.test/sessions/" + sid
	tr := func(text string, at time.Time) *workplace.Transcript {
		return &workplace.Transcript{LastText: text, LastTextAt: at}
	}
	cases := []struct {
		name, tmpl, node, session string
		tr                        *workplace.Transcript
		detail, url               string
	}{
		{"own host", tmpl, "", sid, tr("klaar.", start.Add(time.Hour)), "klaar.", link},
		{"text at start", tmpl, "", sid, tr("klaar.", start), "klaar.", link},
		{"text before start", tmpl, "", sid, tr("oud.", start.Add(-time.Minute)), "", link},
		{"text without time", tmpl, "", sid, tr("klaar.", time.Time{}), "", link},
		{"no text", tmpl, "", sid, tr("", time.Time{}), "", link},
		{"node", tmpl, "n1", sid, tr("klaar.", start.Add(time.Hour)), "klaar.", ""},
		{"no template", "", "", sid, tr("klaar.", start.Add(time.Hour)), "klaar.", ""},
		{"unsafe session", tmpl, "", "a/b", tr("klaar.", start.Add(time.Hour)), "klaar.", ""},
		{"no transcript", tmpl, "", sid, nil, "", ""},
	}
	for _, c := range cases {
		cx := runCtx{in: Input{TranscriptURL: c.tmpl},
			row:   runs.Row{ID: 5, SessionID: c.session, Node: c.node, StartedAt: start},
			state: RunState{Transcript: c.tr}}
		a := cx.returned("reason_no_handoff", "")
		if a.Detail.LastText != c.detail || a.TranscriptURL != c.url {
			t.Errorf("%s: Detail %q, TranscriptURL %q; want %q, %q", c.name, a.Detail.LastText, a.TranscriptURL, c.detail, c.url)
		}
		if a.Reason != "reason_no_handoff" || a.ReasonArg != "" {
			t.Errorf("%s: reason changed: %q %q", c.name, a.Reason, a.ReasonArg)
		}
	}
}

func TestDecideReturnedDetailParts(t *testing.T) {
	start := time.Date(2026, 10, 31, 10, 0, 0, 0, time.UTC)
	row := runs.Row{ID: 5, SessionID: "s1", StartedAt: start}
	ret := func(st RunState) Action { return runCtx{row: row, state: st}.returned("reason_no_handoff", "") }

	a := ret(RunState{
		Transcript: &workplace.Transcript{LastTool: "Bash — go test ./...", LastToolAt: start.Add(time.Minute)},
		Permission: &Permission{At: start.Add(time.Minute), Tool: "Edit", Path: "internal/foo.go"},
	})
	if a.Detail.LastTool != "Bash — go test ./..." || a.Detail.Permission != "Edit — internal/foo.go" || !a.RunReturn {
		t.Errorf("parts: %+v run_return %v", a.Detail, a.RunReturn)
	}

	a = ret(RunState{
		Transcript: &workplace.Transcript{LastTool: "Bash — old", LastToolAt: start.Add(-time.Minute)},
		Permission: &Permission{At: start.Add(-time.Minute), Tool: "Edit", Path: "x"},
	})
	if a.Detail.LastTool != "" {
		t.Errorf("LastTool before start: %q", a.Detail.LastTool)
	}
	if a.Detail.Permission != "" || a.Detail.TextUnreadable {
		t.Errorf("before start: %+v", a.Detail)
	}

	for name, st := range map[string]RunState{"nil": {}, "unmeasurable": {Transcript: &workplace.Transcript{}, TranscriptUnmeasurable: true}} {
		if a := ret(st); !a.Detail.TextUnreadable {
			t.Errorf("%s: TextUnreadable off", name)
		}
	}
	if a := ret(RunState{Gone: true}); !a.Detail.Gone {
		t.Error("Gone not carried")
	}

	a = ret(RunState{Transcript: &workplace.Transcript{LastTool: "Bash — cat <<EOF\nline2\n\tline3\n" + strings.Repeat("x", 300),
		LastToolAt: start.Add(time.Minute)}})
	if !strings.Contains(a.Detail.LastTool, "line2 line3") || strings.Contains(a.Detail.LastTool, "\n") || utf8.RuneCountInString(a.Detail.LastTool) > detailFieldRunes+1 {
		t.Errorf("not one capped line: %q", a.Detail.LastTool)
	}
}

// TestDecidePushRowReturnedHasNoSessionParts: a push row has no session, so no run return.
func TestDecidePushRowReturnedHasNoSessionParts(t *testing.T) {
	a := runCtx{row: runs.Row{ID: 5, StartedAt: time.Now()}, state: RunState{
		Transcript: &workplace.Transcript{LastText: "x", LastTextAt: time.Now().Add(time.Hour)},
		Permission: &Permission{At: time.Now().Add(time.Hour), Tool: "Edit", Path: "x"},
	}}.returned("reason_pusher_silent", "")
	if a.RunReturn || a.Detail != (Detail{}) {
		t.Errorf("RunReturn %v, Detail %+v", a.RunReturn, a.Detail)
	}
}
