package compare

import (
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/telemetry"
	"github.com/CorneeldH/lighthouse/internal/telemetry/reading"
)

const (
	modelA = "claude-opus-4"
	modelB = "claude-sonnet-4"
	tokKey = "tokens:" + modelA
)

func msg(model string, side bool, t telemetry.Tokens) reading.Message {
	return reading.Message{Model: model, Sidechain: side, Tokens: t}
}

func rd(msgs ...reading.Message) reading.Reading { return reading.Reading{Messages: msgs} }

func byField(diffs []Diff, field string) (Diff, bool) {
	for _, d := range diffs {
		if d.Field == field {
			return d, true
		}
	}
	return Diff{}, false
}

func TestCompareEqualReadingsNoDiff(t *testing.T) {
	r := rd(msg(modelA, false, telemetry.Tokens{Input: 1, Output: 2, CacheRead: 3, CacheWrite5m: 4}))
	r.Entries = []reading.Entry{{Version: "1.0", Branch: "b", Effort: "high", Writes: []string{"/x"}}}
	if got := Compare(r, r); len(got) != 0 {
		t.Fatalf("equal readings differ: %+v", got)
	}
}

func TestFingerprintValues(t *testing.T) {
	r := rd(
		msg(modelA, false, telemetry.Tokens{Input: 1, Output: 2, CacheRead: 3, CacheWrite5m: 4, CacheWrite1h: 5}),
		msg(modelA, true, telemetry.Tokens{Input: 10}),
	)
	r.Entries = []reading.Entry{{Version: "2", Branch: "b", Effort: "low", Writes: []string{"/b", "/a"}}, {Version: "1"}}
	fp := FingerprintOf(r)
	want := map[string]string{
		tokKey: "11/2/3/4/5", "models": modelA, "efforts": "low", "versions": "1,2",
		"branches": "b", "written_files": "/a,/b", "message_count": "2",
	}
	if len(fp) != len(want) {
		t.Fatalf("fingerprint = %v, want %v", fp, want)
	}
	for k, v := range want {
		if fp[k] != v {
			t.Errorf("%s = %q, want %q", k, fp[k], v)
		}
	}
}

func TestCompareCacheSplit(t *testing.T) {
	p := rd(msg(modelA, false, telemetry.Tokens{Input: 1, Output: 2, CacheWrite5m: 5, CacheWrite1h: 10}))
	a := rd(msg(modelA, false, telemetry.Tokens{Input: 1, Output: 2, CacheWrite5m: 15}))
	d, ok := byField(Compare(p, a), tokKey)
	if !ok {
		t.Fatal("no tokens diff")
	}
	if d.Parser != "1/2/0/5/10" || d.Agentsview != "1/2/0/15/0" {
		t.Errorf("values = %q / %q", d.Parser, d.Agentsview)
	}
	if !contains(d.Explanation, "1h") {
		t.Errorf("explanation = %q", d.Explanation)
	}
}

func TestCompareMissingSubagentTokens(t *testing.T) {
	main := msg(modelA, false, telemetry.Tokens{Input: 5})
	p := rd(main, msg(modelA, true, telemetry.Tokens{Input: 7}))
	a := rd(main)
	diffs := Compare(p, a)
	d, ok := byField(diffs, tokKey)
	if !ok || !contains(d.Explanation, "subagent") {
		t.Fatalf("tokens diff = %+v", d)
	}
	if c, _ := byField(diffs, "message_count"); !contains(c.Explanation, "subagent") {
		t.Errorf("message_count = %+v", c)
	}
}

func TestCompareNonSidechainUndercountUnexplained(t *testing.T) {
	m := msg(modelA, false, telemetry.Tokens{Input: 5})
	p := rd(m, m)
	a := rd(m)
	for _, f := range []string{tokKey, "message_count"} {
		d, ok := byField(Compare(p, a), f)
		if !ok || d.Explanation != "" {
			t.Errorf("%s = %+v, want unexplained diff", f, d)
		}
	}
}

func TestCompareUnknownDiffUnexplained(t *testing.T) {
	tk := telemetry.Tokens{Input: 5}
	diffs := Compare(rd(msg(modelA, false, tk)), rd(msg(modelB, false, tk)))
	if len(diffs) == 0 {
		t.Fatal("no diffs")
	}
	for _, d := range diffs {
		if d.Explanation != "" {
			t.Errorf("%s explained: %q", d.Field, d.Explanation)
		}
	}
}

func TestCompareVersionBranchAndWrites(t *testing.T) {
	p := reading.Reading{Entries: []reading.Entry{
		{Version: "1", Branch: "x", Writes: []string{"/a"}}, {Version: "2", Branch: "y", Writes: []string{"/b"}},
	}}
	a := reading.Reading{Entries: []reading.Entry{{Version: "2", Branch: "y", Writes: []string{"/a"}}}}
	diffs := Compare(p, a)
	for _, f := range []string{"versions", "branches", "written_files"} {
		d, ok := byField(diffs, f)
		if !ok || d.Explanation == "" {
			t.Errorf("%s = %+v, want explained diff", f, d)
		}
	}
	// a path only agentsview has is not explained
	d, _ := byField(Compare(a, p), "written_files")
	if d.Explanation != "" {
		t.Errorf("reverse written_files explained: %q", d.Explanation)
	}
}

func TestFingerprintDeterministic(t *testing.T) {
	m1 := msg(modelA, false, telemetry.Tokens{Input: 1})
	m2 := msg(modelB, true, telemetry.Tokens{Output: 2})
	e1 := reading.Entry{Version: "1", Writes: []string{"/a"}}
	e2 := reading.Entry{Version: "2", Writes: []string{"/b"}}
	x := reading.Reading{Messages: []reading.Message{m1, m2}, Entries: []reading.Entry{e1, e2}}
	y := reading.Reading{Messages: []reading.Message{m2, m1}, Entries: []reading.Entry{e2, e1}}
	fx, fy := FingerprintOf(x), FingerprintOf(y)
	if len(fx) != len(fy) {
		t.Fatalf("%v vs %v", fx, fy)
	}
	for k, v := range fx {
		if fy[k] != v {
			t.Errorf("%s: %q vs %q", k, v, fy[k])
		}
	}
}

func contains(s, sub string) bool { return strings.Contains(s, sub) }

func TestCompareCacheSplitWithDifferentTotalUnexplained(t *testing.T) {
	p := rd(msg(modelA, false, telemetry.Tokens{CacheWrite5m: 5, CacheWrite1h: 10}))
	a := rd(msg(modelA, false, telemetry.Tokens{CacheWrite5m: 14}))
	d, ok := byField(Compare(p, a), tokKey)
	if !ok || d.Explanation != "" {
		t.Fatalf("tokens diff = %+v, want unexplained", d)
	}
}

// An empty agentsview side is no subset: a field agentsview did not supply has no known cause.
func TestExplainEmptyAgentsviewUnexplained(t *testing.T) {
	for _, f := range []string{fieldVersions, fieldBranches, fieldWrittenFiles} {
		if got := Explain(f, "1,2", ""); got != "" {
			t.Errorf("Explain(%s, \"1,2\", \"\") = %q, want unexplained", f, got)
		}
	}
}

// agentsview keeps one version and branch per session: two values of its own are no such cause.
func TestExplainTwoAgentsviewVersionsUnexplained(t *testing.T) {
	for _, f := range []string{fieldVersions, fieldBranches} {
		if got := Explain(f, "1,2,3", "1,2"); got != "" {
			t.Errorf("Explain(%s, \"1,2,3\", \"1,2\") = %q, want unexplained", f, got)
		}
	}
	if got := Explain(fieldWrittenFiles, "/a,/b,/c", "/a,/b"); got == "" {
		t.Error("written_files with two agentsview paths of three is not explained")
	}
}
