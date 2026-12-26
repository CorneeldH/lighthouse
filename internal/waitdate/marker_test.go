package waitdate

import (
	"fmt"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/protocol"
)

const (
	testDate  = "2027-01-13"
	testDate2 = "2027-02-01"
)

// raw writes a wait marker line by hand, so a test can feed Parse what Render never writes.
func raw(version int, form, date string) string {
	return fmt.Sprintf(`<!-- lighthouse: {"kind":"wait_date","version":%d,"form":%q,"date":%q} -->`, version, form, date)
}

func TestRenderParseRoundTrip(t *testing.T) {
	line := Render(Wait{FormUntil, testDate})
	want := raw(1, "until", testDate)
	if line != want {
		t.Fatalf("Render = %q, want %q", line, want)
	}
	for _, w := range []Wait{{FormUntil, testDate}, {FormCheckOn, testDate2}} {
		got, ok := Parse(Render(w) + "\n\nmore text\nline 3")
		if !ok || got != w {
			t.Errorf("Parse(%v) = %v, %v", w, got, ok)
		}
	}
	none := Render(Wait{Form: FormNone})
	if none != `<!-- lighthouse: {"kind":"wait_date","version":1,"form":"none"} -->` {
		t.Errorf("none rendered as %q", none)
	}
	got, ok := Parse(none)
	if !ok || got.Form != FormNone || got.Date != "" {
		t.Errorf("Parse(none) = %v, %v", got, ok)
	}
}

func TestParseRejects(t *testing.T) {
	cases := map[string]string{
		"triage":       protocol.RenderTriageMarker(protocol.TriageMarker{Gate: "1"}),
		"version 2":    `<!-- lighthouse: {"kind":"wait_date","version":2,"form":"until","date":"2027-01-13"} -->`,
		"unknown form": `<!-- lighthouse: {"kind":"wait_date","version":1,"form":"later","date":"2027-01-13"} -->`,
		"bad date":     `<!-- lighthouse: {"kind":"wait_date","version":1,"form":"until","date":"2027-13-40"} -->`,
		"date + time":  `<!-- lighthouse: {"kind":"wait_date","version":1,"form":"until","date":"2027-01-13T10:00:00Z"} -->`,
		"not line 1":   "intro\n" + `<!-- lighthouse: {"kind":"wait_date","version":1,"form":"until","date":"2027-01-13"} -->`,
		"empty date":   `<!-- lighthouse: {"kind":"wait_date","version":1,"form":"until","date":""} -->`,
		"fired":        RenderFired(testDate),
		"none + date":  `<!-- lighthouse: {"kind":"wait_date","version":1,"form":"none","date":"2027-01-13"} -->`,
	}
	for name, body := range cases {
		if w, ok := Parse(body); ok {
			t.Errorf("%s: Parse accepted %v", name, w)
		}
	}
}

func cm(body string) protocol.Comment { return protocol.Comment{Body: body} }

func TestCurrentNewestWins(t *testing.T) {
	cs := []protocol.Comment{
		cm(Render(Wait{FormUntil, testDate})),
		cm(Render(Wait{FormCheckOn, "2027-01-20"})),
		cm("plain comment"),
		cm(Render(Wait{FormUntil, "2027-01-25"})),
	}
	w, c, ok := Current(cs)
	if !ok || w != (Wait{FormUntil, "2027-01-25"}) || c.Body != cs[3].Body {
		t.Fatalf("Current = %v, %v, %v", w, c, ok)
	}
}

func TestCurrentNoneClears(t *testing.T) {
	cs := []protocol.Comment{
		cm(Render(Wait{FormUntil, testDate})),
		cm(Render(Wait{Form: FormNone})),
	}
	if w, _, ok := Current(cs); ok {
		t.Fatalf("Current = %v, want not ok", w)
	}
}

func TestFiredRoundTrip(t *testing.T) {
	d, ok := ParseFired(RenderFired(testDate))
	if !ok || d != testDate {
		t.Fatalf("ParseFired = %q, %v", d, ok)
	}
	if _, ok := ParseFired(Render(Wait{FormUntil, testDate})); ok {
		t.Error("ParseFired accepted a wait marker")
	}
}
