package sensitiverefs

import (
	"strings"
	"testing"
)

func TestFindingString(t *testing.T) {
	cases := []struct {
		f    Finding
		want string
	}{
		{Finding{Path: "a/b.txt", Line: 3, Kind: "ipv4"}, "a/b.txt:3: ipv4"},
		{Finding{Path: "acme/b.txt", Line: 7, Kind: "client", PathHidden: true}, "(path hidden):7: client"},
	}
	for _, c := range cases {
		if got := c.f.String(); got != c.want {
			t.Errorf("String() = %q, want %q", got, c.want)
		}
	}
}

func TestParseReport(t *testing.T) {
	got, err := parseReport([]byte(` [{"RuleID":"ipv4","File":"/r/a.txt","StartLine":2,"Secret":"10.0.0.1"}]`))
	if err != nil || len(got) != 1 || got[0].RuleID != "ipv4" || got[0].File != "/r/a.txt" || got[0].StartLine != 2 {
		t.Fatalf("parseReport = %+v, %v", got, err)
	}
	if got, err := parseReport([]byte("[]\n")); err != nil || len(got) != 0 {
		t.Errorf("empty array: %+v, %v", got, err)
	}
}

func TestParseReport_NotAnArrayIsError(t *testing.T) {
	for _, raw := range []string{"", "  \n", "null", `{"RuleID":"x"}`, "[{", "garbage"} {
		_, err := parseReport([]byte(raw))
		if err == nil {
			t.Errorf("%q: want error", raw)
			continue
		}
		if raw != "" && strings.TrimSpace(raw) != "" && strings.Contains(err.Error(), raw) {
			t.Errorf("%q: error repeats the report: %v", raw, err)
		}
	}
}
