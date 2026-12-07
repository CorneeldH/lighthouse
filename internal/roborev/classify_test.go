package roborev

import (
	"reflect"
	"strings"
	"testing"
)

// Python's splitlines also breaks on \r, \v, \f and the Unicode separators, so a review with
// such a character yields the same lines as the script.
func TestSplitLinesBreaksLikePython(t *testing.T) {
	got := splitLines("a\r\nb\rc\x0bd e\n\nf\n")
	want := []string{"a", "b", "c", "d", "e", "", "f"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("splitLines = %q, want %q", got, want)
	}
}

func TestClassifyJSONKeyOrder(t *testing.T) {
	obj := Classify("## roborev: Review Complete (`abc1234`)\n\n### Low\n\n- no location here\n").JSON()
	if got, want := obj.Keys(), []string{"verdict", "sha", "kind", "findings"}; !reflect.DeepEqual(got, want) {
		t.Errorf("keys = %v, want %v", got, want)
	}
	list, _ := obj.Get("findings")
	first := list.([]any)[0].(interface{ Keys() []string })
	if got, want := first.Keys(), []string{"path", "line", "severity", "text"}; !reflect.DeepEqual(got, want) {
		t.Errorf("finding keys = %v, want %v", got, want)
	}
}

func TestCountCodeLinesIgnoresMalformedEntries(t *testing.T) {
	if got := CountCodeLines("1\t2\tx.go\x00garbage\x00a\tb\ty.go\x00"); got != 3 {
		t.Errorf("CountCodeLines = %d, want 3", got)
	}
}

func TestClassifyReadsAgentFromLogLine(t *testing.T) {
	const sha = "0123456789abcdef0123456789abcdef01234567"
	body := "## roborev: Review Passed (`" + sha + "`)\n\nNo issues found.\n"
	logged := "2026/11/22 14:31:33 ci review: ref=a..b agents=[claude-code] types=[default] reasoning=thorough\n" + body
	if got := Classify(logged).Agent; got != "claude-code" {
		t.Errorf("Agent = %q, want claude-code", got)
	}
	if got := Classify(body).Agent; got != "" {
		t.Errorf("Agent without log line = %q, want empty", got)
	}
}

func TestClassifyIgnoresAgentLookalike(t *testing.T) {
	const sha = "0123456789abcdef0123456789abcdef01234567"
	raw := "## roborev: Review Passed (`" + sha + "`)\n\nci review: ref=a..b agents=[x --> y] in a body line\n"
	if got := Classify(raw).Agent; got != "" {
		t.Errorf("Agent = %q, want empty", got)
	}
}

func TestClassifyIgnoresAgentLineWithoutTimestamp(t *testing.T) {
	const sha = "0123456789abcdef0123456789abcdef01234567"
	raw := "## roborev: Review Passed (`" + sha + "`)\n\nci review: ref=a..b agents=[codex]\n"
	if got := Classify(raw).Agent; got != "" {
		t.Errorf("Agent = %q, want empty", got)
	}
}

func TestClassifySkipReasons(t *testing.T) {
	long := strings.Repeat("é", 250)
	cases := []struct{ name, raw, want string }{
		{"empty output", "", "review faalde: geen output"},
		{"only blank lines", " \n\t\n", "review faalde: geen output"},
		{"first non-log line", "2026/11/22 14:31:33 start\n\n  boom here  \nlater\n", "review faalde: boom here"},
		{"only log lines keeps the first", "2026/11/22 14:31:33 one\n2026/11/22 14:31:34 two\n", "review faalde: 2026/11/22 14:31:33 one"},
		{"cut on 200 runes", long, "review faalde: " + strings.Repeat("é", 200)},
		{"unknown kind", "## roborev: Review Failed (`abc1234`)\n", "review faalde: Review Failed"},
		{"complete without findings", "## roborev: Review Complete (`abc1234`)\n\nnothing parsable\n", "review faalde: bevindingen onleesbaar"},
		{"combined without findings", "## roborev: Combined Review (`abc1234`)\n", "review faalde: bevindingen onleesbaar"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := Classify(c.raw)
			if got.Verdict != "skip" || got.Reason != c.want {
				t.Errorf("Classify = (%q, %q), want skip %q", got.Verdict, got.Reason, c.want)
			}
		})
	}
}

func TestClassifyDoneKinds(t *testing.T) {
	for _, kind := range []string{"Review Complete", "Combined Review"} {
		got := Classify("## roborev: " + kind + " (`abc1234`)\n\n### High\n\n- a.go:3: fix it\n")
		if got.Verdict != "done" || got.Sha != "abc1234" || got.Kind != kind || len(got.Findings) != 1 {
			t.Errorf("%s: %+v", kind, got)
		}
	}
	got := Classify("## roborev: Review Passed (`abc1234`)\n\n### High\n\n- a.go:3: ignored\n")
	if got.Verdict != "done" || got.Kind != "Review Passed" || got.Findings != nil {
		t.Errorf("passed: %+v", got)
	}
}
