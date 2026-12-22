package protocol

import (
	"encoding/json"
	"maps"
	"os"
	"testing"
)

type headerCase struct {
	Name   string            `json:"name"`
	Body   string            `json:"body"`
	Kind   *string           `json:"kind"`
	Fields map[string]string `json:"fields"`
	// Session is checked only when the case has the key.
	Session *string `json:"session"`
}

// twin of test_shared_header_fixture: the fixture is the one pack/core/lib/protocol.py parsed
// before it was removed.
func TestParseHeaderSharedFixture(t *testing.T) {
	raw, err := os.ReadFile("../../tests/pack/fixtures/protocol/headers.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []headerCase
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) == 0 {
		t.Fatal("fixture has no cases")
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			header, ok := ParseHeader(c.Body)
			if c.Kind == nil {
				if ok {
					t.Fatalf("ParseHeader(%q) = %+v, want no header", c.Body, header)
				}
				return
			}
			if !ok {
				t.Fatalf("ParseHeader(%q) found no header, want kind %s", c.Body, *c.Kind)
			}
			if string(header.Kind) != *c.Kind {
				t.Fatalf("kind = %q, want %q", header.Kind, *c.Kind)
			}
			if c.Session != nil && header.Session != *c.Session {
				t.Errorf("session = %q, want %q", header.Session, *c.Session)
			}
			if c.Fields != nil && !maps.Equal(header.Fields, c.Fields) {
				t.Errorf("fields = %v, want %v", header.Fields, c.Fields)
			}
		})
	}
}

// An empty table would make every comment "not a header" and still pass the null cases.
func TestVariantsFromHeadings(t *testing.T) {
	want := map[Kind][]string{
		KindHandoff:  {"Handoff"},
		KindStarted:  {"Gestart", "Started"},
		KindQuestion: {"Vraag", "Question"},
		KindResumed:  {"Hervat", "Resumed"},
		KindDone:     {"Klaar", "Done"},
		KindReturned: {"Teruggegeven", "Returned"},
		KindRebased:  {"Herbaseerd", "Rebased"},
		KindParked:   {"Geparkeerd", "Parked"},
		KindHandled:  {"Afgehandeld", "Handled"},
		KindDecision: {"Besluit", "Decision"},
	}
	for kind, variants := range want {
		got := map[string]bool{}
		for _, v := range kindVariants() {
			if v.kind == kind {
				got[v.text] = true
			}
		}
		for _, v := range variants {
			if !got[v] {
				t.Errorf("kind %s lacks variant %q", kind, v)
			}
		}
	}
}

func TestParseHeaderRepair(t *testing.T) {
	for _, word := range []string{"Herstel", "Repair"} {
		header, ok := ParseHeader("🤖 " + word + "\nworktree: /w\nbranch: b\nstep: policy")
		if !ok {
			t.Fatalf("%s: no header", word)
		}
		if header.Kind != KindRepair {
			t.Errorf("%s: Kind = %q, want %q", word, header.Kind, KindRepair)
		}
		if header.Fields["step"] != "policy" {
			t.Errorf("%s: step = %q", word, header.Fields["step"])
		}
		if header.Session != "" {
			t.Errorf("%s: Session = %q", word, header.Session)
		}
	}
}
