package protocol

import (
	"strings"
	"testing"
)

func TestClassify(t *testing.T) {
	type c = Comment
	tests := []struct {
		name     string
		comments []Comment
		want     State
	}{
		{"no header", []c{{Body: "hallo"}}, StateNone},
		{"question unanswered", []c{{Body: "🤖 Vraag"}}, StateQuestion},
		{"question answered", []c{{Body: "🤖 Vraag"}, {Body: "1a"}}, StateOther},
		{"answer before question", []c{{Body: "1a"}, {Body: "🤖 Vraag"}}, StateQuestion},
		{"answer with rocket", []c{{Body: "🤖 Vraag"}, {Body: "1a", Rockets: 1}}, StateQuestion},
		{"artefact after question", []c{{Body: "🤖 Vraag"}, {Body: "<!-- lighthouse:plan -->\nplan"}}, StateQuestion},
		{"legacy artefact after question", []c{{Body: "🤖 Vraag"}, {Body: "<!-- paia:plan -->"}}, StateQuestion},
		{"rebased after question", []c{{Body: "🤖 Vraag"}, {Body: "🤖 Herbaseerd"}}, StateQuestion},
		{"second question after answered first", []c{{Body: "🤖 Vraag"}, {Body: "1a"}, {Body: "🤖 Vraag"}}, StateQuestion},
		{"returned", []c{{Body: "🤖 Teruggegeven\nreden: x"}}, StateReturned},
		{"returned then started", []c{{Body: "🤖 Teruggegeven"}, {Body: "🤖 Gestart"}}, StateOther},
		{"unreadable header after question", []c{{Body: "🤖 Vraag"}, {Body: "🤖 Onbekend"}}, StateQuestion},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Classify(tt.comments).State; got != tt.want {
				t.Fatalf("State = %v, want %v", got, tt.want)
			}
		})
	}
}

// Red when IsAnswer stops recognising the map-planned machine line on a later line, or
// starts rejecting a human answer that only mentions it mid-line.
func TestIsAnswerSkipsMapPlannedComments(t *testing.T) {
	tests := []struct {
		name string
		body string
		want bool
	}{
		{"job question", "🗺 Kaart · map-planned\n<!-- lighthouse:map-planned kind=question topic=place off=c -->\n\nWaar?", false},
		{"job decision indented", "🗺 Map · map-planned\n  <!-- lighthouse:map-planned kind=decision topic=place -->\nNo item.", false},
		{"human mentions the marker mid-line", "b, zie <!-- lighthouse:map-planned --> hierboven", true},
		{"human answer", "b, onder intake", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsAnswer(tt.body); got != tt.want {
				t.Errorf("IsAnswer(%q) = %v, want %v", tt.body, got, tt.want)
			}
		})
	}
}

func TestClassifyCarriesLastHeader(t *testing.T) {
	got := Classify([]Comment{{Body: "🤖 Gestart"}, {Body: "🤖 Teruggegeven\nreden: x", URL: "u"}, {Body: "🤖 Herbaseerd"}})
	if got.State != StateReturned || got.Comment.URL != "u" || got.Header.Fields["reason"] != "x" {
		t.Fatalf("got %+v", got)
	}
	q := Classify([]Comment{{Body: "🤖 Vraag\n\ntekst"}})
	if q.Comment.Body != "🤖 Vraag\n\ntekst" {
		t.Fatalf("question body = %q", q.Comment.Body)
	}
}

const questionIn = "🤖 Vraag · fase plan\n\n**Vraag:** Welke?\n\n- **a)** dit\n\n**Zelf draaien:**\n```bash\n  echo  x\n\n```\n\n<sub>session …</sub>\n"

const questionBundle = "🤖 Vraag · fase plan\n\n**Waar:** w\n**Wat:** x\n\n**Vraag 1:** Eerste?\n- **1a)** dit\n\n**Vraag 2:** Tweede\nregel?\n- **2a)** dat\n\nAntwoord met de letter.\n<sub>session …</sub>\n"

const questionFree = "🤖 Vraag\n\n  Welke database?\n\n```bash\n  echo  x\n\n```\n<sub>session …</sub>"

func TestQuestionText(t *testing.T) {
	tests := []struct{ name, in, want string }{
		{"one question", questionIn, "Welke?"},
		{"crlf", strings.ReplaceAll(questionIn, "\n", "\r\n"), "Welke?"},
		{"bundle", questionBundle, "1. Eerste?\n2. Tweede\nregel?"},
		{"option without question", "🤖 Vraag\n\n- **a)** dit\n", "- **a)** dit"},
		{"free text", questionFree, "Welke database?\n```bash\n  echo  x\n\n```"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := QuestionText(tt.in); got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestClassifyInvestigatedIsOther(t *testing.T) {
	got := Classify([]Comment{{Body: RenderInvestigated("needs_session", "why", "body", testSession, "nl")}})
	if got.State != StateOther || got.Header.Kind != KindInvestigated {
		t.Errorf("Classify = state %v kind %v, want StateOther / KindInvestigated", got.State, got.Header.Kind)
	}
}

func TestClassifyHandledIsOther(t *testing.T) {
	returned := Comment{Body: "🤖 Teruggegeven\nreason: x"}
	handled := Comment{Body: RenderHandled("https://x/1#c", "klaar", "", "nl")}
	got := Classify([]Comment{returned, handled})
	if got.State != StateOther || got.Header.Kind != KindHandled {
		t.Errorf("Classify = state %v kind %v, want StateOther / KindHandled", got.State, got.Header.Kind)
	}
	if got := Classify([]Comment{returned, handled, returned}); got.State != StateReturned {
		t.Errorf("Classify after a new return = %v, want StateReturned", got.State)
	}
}

func TestIsAgentComment(t *testing.T) {
	cases := map[string]bool{
		"a) ja": false,
		"a) ja\n\n<sub>session 9d9a8198-e014-4550-879e-4b07882d71e9</sub>":                        true,
		"b\n\n🤖 Generated with [Claude Code](https://claude.com/claude-code)":                     true,
		"I saw this line:\n<sub>session 9d9a8198-e014-4550-879e-4b07882d71e9</sub>\nand disagree": false,
		"> 🤖 Generated with [Claude Code] is quoted":                                              false,
		"the session footer is <sub>session x</sub>":                                              false,
	}
	for body, want := range cases {
		if got := IsAgentComment(body); got != want {
			t.Errorf("IsAgentComment(%q) = %v, want %v", body, got, want)
		}
	}
}
