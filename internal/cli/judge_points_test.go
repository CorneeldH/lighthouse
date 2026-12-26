package cli

import (
	"slices"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/hostconfig"
)

// Red when a decision point that runs a judge has no [dispatch.judges.<point>] table (hostconfig
// rejects it), or hostconfig accepts a point whose agent decider is no judge. The judge points are
// the settable points where an agent decider needs the question judge instead of reviewers.
func TestJudgePointsMatchDecision(t *testing.T) {
	var want []string
	for _, p := range decision.Points() {
		if !p.Settable || !slices.Contains(p.Allowed, decision.KindAgent) {
			continue
		}
		body := "[decisions." + p.Name + "]\ndecider = \"agent\"\n"
		if p.Name == decision.PointAdopt {
			body += "kinds = [\"reflect\"]\n"
		}
		s, err := decision.ParseSettings([]byte(body))
		if err != nil {
			t.Fatal(err)
		}
		// With a judge and no reviewers an agent holds exactly for the judge points.
		if k, _ := decision.Effective(p.Name, s, nil, &hostconfig.QuestionJudge{}); k == decision.KindAgent {
			want = append(want, p.Name)
		}
	}
	slices.Sort(want)
	got := hostconfig.JudgePoints()
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("hostconfig judge points = %v, decision judge points = %v", got, want)
	}
}
