package dispatch

import (
	"testing"
	"time"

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
		if a.Detail != c.detail || a.TranscriptURL != c.url {
			t.Errorf("%s: Detail %q, TranscriptURL %q; want %q, %q", c.name, a.Detail, a.TranscriptURL, c.detail, c.url)
		}
		if a.Reason != "reason_no_handoff" || a.ReasonArg != "" {
			t.Errorf("%s: reason changed: %q %q", c.name, a.Reason, a.ReasonArg)
		}
	}
}
