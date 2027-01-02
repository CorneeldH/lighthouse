package dispatch

import (
	"testing"

	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/runs"
)

// sessionRows are the agent run 5 of issue 7 on node n1 with session5, and after it the
// processless decision row 6 of that session (no profile, no node).
func sessionRows() []runs.Row {
	return []runs.Row{
		{ID: 5, Issue: 7, SessionID: session5, Profile: ProfileSoftware, Node: "n1", Branch: "issue-7-x"},
		{ID: 6, Issue: 7, SessionID: session5, Command: cmdDecision, Branch: "issue-7-x"},
	}
}

// The run of a session is the agent run, never the decision row that shares its session. Red when
// lastRunOf stops skipping processless rows: a resume or investigation would run with an empty
// node and profile.
func TestLastRunOfSkipsDecisionRow(t *testing.T) {
	t.Parallel()
	row, ok := lastRunOf(sessionRows(), 7, session5)
	if !ok || row.ID != 5 {
		t.Errorf("lastRunOf = %+v, %v; want run 5", row, ok)
	}
}

// A Returned without a session is investigated on the last run that ran a process, not on a
// decision row. Red when investigationOf's fallback skips only push rows.
func TestInvestigationOfSkipsDecisionRow(t *testing.T) {
	t.Parallel()
	c := issueCtx{repo: RepoInput{DefaultBranch: "main", History: sessionRows()}, it: Item{Issue: 7}}
	inv, ok := c.investigationOf(&parsed{Header: protocol.Header{}})
	if !ok || !inv.hasRow || inv.row.ID != 5 {
		t.Errorf("investigationOf = %+v, %v; want run 5", inv, ok)
	}
}
