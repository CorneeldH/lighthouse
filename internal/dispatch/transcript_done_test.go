package dispatch

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/workplace"
)

// TestDecideResumedSubagent runs the decision rule on what ReadTranscript measures from a
// transcript in which SendMessage resumed a subagent that had already ended once (#299). While
// the resumed agent runs, the tick does not hand the run back on reason_no_handoff; once its
// second notification ends it, a session without handoff, question or PR is handed back as
// before. The input is the done-background-pending fixture with its transcript replaced, and
// the second case must equal done-no-handoff, with the transcript's last text as the return's
// detail (#624).
func TestDecideResumedSubagent(t *testing.T) {
	t.Parallel()
	fixtures := decideFixtures(t)
	cases := []struct {
		transcript string
		want       []Action
	}{
		{"background-resumed", []Action{}},
		{"background-resumed-ended", withDetail(fixtures["done-no-handoff"].Want, Detail{LastText: "Task 3 fixed.", LastTool: "SendMessage"})},
	}
	for _, c := range cases {
		t.Run(c.transcript, func(t *testing.T) {
			tr, err := workplace.ReadTranscript(filepath.Join("..", "workplace", "testdata", "transcript", c.transcript), "s")
			if err != nil {
				t.Fatal(err)
			}
			in := fixtures["done-background-pending"].Input
			run := in.Repos[0].Runs[5]
			run.Transcript = &tr
			in.Repos[0].Runs = map[int64]RunState{5: run}
			got := Decide(in)
			if !reflect.DeepEqual(got, c.want) {
				gotJSON, _ := json.MarshalIndent(got, "", "  ")
				wantJSON, _ := json.MarshalIndent(c.want, "", "  ")
				t.Errorf("Decide:\ngot  %s\nwant %s", gotJSON, wantJSON)
			}
		})
	}
}

// withDetail is want with detail on its return actions.
func withDetail(want []Action, detail Detail) []Action {
	out := append([]Action(nil), want...)
	for i := range out {
		if out[i].Kind == KindReturn {
			out[i].Detail = detail
		}
	}
	return out
}

// TestDecideUnmeasurableTranscript is run 19 of #514: a run in a kenn-forge container whose
// transcript is not on this host, ending its turn while a subagent runs. The forge says done, the
// transcript is nil because it is not measurable. That nil is no "no work after the Stop": the
// tick does not hand the run back on reason_no_handoff. Without the flag (no transcript at all,
// none yet) the nil still shows no work, and the run is handed back as before.
func TestDecideUnmeasurableTranscript(t *testing.T) {
	t.Parallel()
	fixtures := decideFixtures(t)
	cases := []struct {
		name         string
		unmeasurable bool
		want         []Action
	}{
		{"unmeasurable", true, []Action{}},
		{"no transcript", false, withDetail(fixtures["done-no-handoff"].Want, Detail{TextUnreadable: true})},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			in := fixtures["done-background-pending"].Input
			run := in.Repos[0].Runs[5]
			run.Transcript, run.TranscriptUnmeasurable = nil, c.unmeasurable
			in.Repos[0].Runs = map[int64]RunState{5: run}
			got := Decide(in)
			if !reflect.DeepEqual(got, c.want) {
				gotJSON, _ := json.MarshalIndent(got, "", "  ")
				wantJSON, _ := json.MarshalIndent(c.want, "", "  ")
				t.Errorf("Decide:\ngot  %s\nwant %s", gotJSON, wantJSON)
			}
		})
	}
}
