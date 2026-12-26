package issuestate

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

// keyLabels names every blocking label after its key, so a case can list keys as names.
var keyLabels = repoconfig.Labels{
	BlockedIssue: "blocked_issue", BlockedExternal: "blocked_external",
	NeedsSession: "needs_session", NeedsAction: "needs_action",
	LocationPrefix: "1-loc:", AreaPrefix: "2-area:",
}

type stateCase struct {
	Name     string   `json:"name"`
	Closed   bool     `json:"closed"`
	Labels   []string `json:"labels"`
	Status   string   `json:"status"`
	Run      string   `json:"run"`
	Blockers []struct {
		Issue int    `json:"issue"`
		State string `json:"state"`
	} `json:"blockers"`
	OpenQuestion bool   `json:"open_question"`
	QuestionNeed string `json:"question_need"`
	OpenPR       bool   `json:"open_pr"`
	Waiting      bool   `json:"waiting"`
	Want         struct {
		State      string `json:"state"`
		Blocked    bool   `json:"blocked"`
		Controller bool   `json:"controller"`
	} `json:"want"`
}

func TestOfCases(t *testing.T) {
	raw, err := os.ReadFile("../../tests/pack/fixtures/issue-state/cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []stateCase
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) == 0 {
		t.Fatal("no cases in the fixture")
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			in := Input{Closed: c.Closed, Labels: c.Labels, Status: c.Status, Run: c.Run, OpenQuestion: c.OpenQuestion, QuestionNeed: c.QuestionNeed, OpenPR: c.OpenPR, Waiting: c.Waiting}
			for _, b := range c.Blockers {
				in.Blockers = append(in.Blockers, forge.Blocker{Issue: b.Issue, State: b.State})
			}
			want := Result{State: State(c.Want.State), Blocked: c.Want.Blocked, Controller: c.Want.Controller}
			if got := Of(in, keyLabels); got != want {
				t.Errorf("Of = %+v, want %+v", got, want)
			}
		})
	}
}

func TestOfIgnoresKeysTheRepoLacks(t *testing.T) {
	// An empty label name is never present, even when the issue carries an empty label.
	got := Of(Input{Labels: []string{""}}, repoconfig.Labels{})
	if want := (Result{State: Ready}); got != want {
		t.Errorf("Of = %+v, want %+v", got, want)
	}
}

// Production change that turns it red: stopping on an open blocker without a label (or on a
// blocked_issue with an open blocker) turns those rows into a stop; dropping the blocked_external
// Blockers, or the blocked_issue stop without an open blocker, loses that stop; checking
// blocked_issue before needs_session stops a needs_session issue; returning no stop for a
// blocked_issue with an open blocker before looking at blocked_external loses the external stop
// of an issue that carries both labels.
func TestGateZero(t *testing.T) {
	l := repoconfig.Labels{
		BlockedIssue: "3-blocked-issue", BlockedExternal: "3-blocked-external",
		NeedsSession: "3-needs-session", NeedsAction: "3-needs-action",
	}
	open5 := []forge.Blocker{{Issue: 5, State: "OPEN"}}
	tests := []struct {
		name     string
		labels   []string
		blockers []forge.Blocker
		want     Stop
		stop     bool
	}{
		{"external label", []string{"3-blocked-external"}, nil, Stop{Label: "3-blocked-external"}, true},
		{"external label with open blocker keeps the blockers", []string{"3-blocked-external"}, open5, Stop{Label: "3-blocked-external", Blockers: []int{5}}, true},
		{"open blocker no label", nil, open5, Stop{}, false},
		{"open blocker with needs-session", []string{"3-needs-session"}, open5, Stop{}, false},
		{"blocked-issue with needs-session routes on", []string{"3-needs-session", "3-blocked-issue"}, nil, Stop{}, false},
		{"blocked-external with needs-session routes on", []string{"3-needs-session", "3-blocked-external"}, open5, Stop{}, false},
		{"blocked-issue with open blocker", []string{"3-blocked-issue"}, open5, Stop{}, false},
		{"blocked-issue closed blocker only (lapsed)", []string{"3-blocked-issue"}, []forge.Blocker{{Issue: 5, State: "CLOSED"}}, Stop{Label: "3-blocked-issue"}, true},
		{"blocked-issue no relation (unlinked)", []string{"3-blocked-issue"}, nil, Stop{Label: "3-blocked-issue"}, true},
		{"both labels with open blocker: external stays a stop", []string{"3-blocked-issue", "3-blocked-external"}, open5, Stop{Label: "3-blocked-external", Blockers: []int{5}}, true},
		{"closed blockers only", nil, []forge.Blocker{{Issue: 5, State: "CLOSED"}}, Stop{}, false},
		{"nothing", nil, nil, Stop{}, false},
		{"blocked-issue before blocked-external", []string{"3-blocked-external", "3-blocked-issue"}, nil, Stop{Label: "3-blocked-issue"}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, stop := GateZero(tt.labels, tt.blockers, l)
			if stop != tt.stop || !reflect.DeepEqual(got, tt.want) {
				t.Errorf("GateZero = %+v, %v; want %+v, %v", got, stop, tt.want, tt.stop)
			}
		})
	}
}

func TestOpenBlockers(t *testing.T) {
	tests := []struct {
		name string
		in   []forge.Blocker
		want []int
	}{
		{"mixed", []forge.Blocker{{Issue: 5, State: "OPEN"}, {Issue: 6, State: "CLOSED"}, {Issue: 7, State: "OPEN"}}, []int{5, 7}},
		{"none", nil, nil},
		{"closed only", []forge.Blocker{{Issue: 6, State: "CLOSED"}}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := OpenBlockers(tt.in); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("OpenBlockers = %#v, want %#v", got, tt.want)
			}
		})
	}
}
