package checkjson

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestEnvelopeEmptyFindingsIsArray(t *testing.T) {
	b, err := json.Marshal(New(nil, nil))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(b), `{"status":"ok","findings":[]}`; got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}

func TestNewTypedNilDetailsIsOmitted(t *testing.T) {
	b, err := json.Marshal(New(nil, map[string]int(nil)))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(b), `{"status":"ok","findings":[]}`; got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}

func TestNewStatusFindings(t *testing.T) {
	e := New([]Finding{{Key: "k", Message: "m"}}, map[string]int{"n": 1})
	if e.Status != StatusFindings {
		t.Fatalf("status = %q", e.Status)
	}
	b, _ := json.Marshal(e)
	want := `{"status":"findings","findings":[{"key":"k","path":"","line":0,"message":"m"}],"details":{"n":1}}`
	if string(b) != want {
		t.Fatalf("got %s, want %s", b, want)
	}
}

func TestEnvelopeCouldNotCheck(t *testing.T) {
	b, _ := json.Marshal(CouldNotCheck("x", nil))
	if got, want := string(b), `{"status":"could_not_check","findings":[],"reason":"x"}`; got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
	e := CouldNotCheck("x", []Finding{{Key: "k", Message: "m"}})
	if e.Status != StatusCouldNotCheck || e.Reason != "x" || len(e.Findings) != 1 {
		t.Fatalf("findings not kept: %+v", e)
	}
}

func TestParsePathLine(t *testing.T) {
	tests := []struct {
		in   string
		want Finding
	}{
		{"a/b.md:12: msg", Finding{Path: "a/b.md", Line: 12, Message: "msg"}},
		{"a/b.md: msg", Finding{Path: "a/b.md", Message: "msg"}},
		{"msg zonder pad", Finding{Message: "msg zonder pad"}},
		{"a/b.md:3: bad: thing: here", Finding{Path: "a/b.md", Line: 3, Message: "bad: thing: here"}},
		{"a/b.md: bad: thing", Finding{Path: "a/b.md", Message: "bad: thing"}},
	}
	for _, tt := range tests {
		if got := ParsePathLine(tt.in); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("ParsePathLine(%q) = %+v, want %+v", tt.in, got, tt.want)
		}
	}
}
