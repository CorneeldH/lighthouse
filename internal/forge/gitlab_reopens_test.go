package forge_test

import (
	"strconv"
	"testing"
	"time"
)

// GitLab does not promise an order for resource_state_events: Reopens walks them by creation
// time, so a newest-first answer still pairs each reopening with the close before it.
func TestGitLabReopensSortsEventsByTime(t *testing.T) {
	srv, f := gitlabOn(t, "g/p")
	at := func(h int) string { return time.Date(2026, 1, 1, h, 0, 0, 0, time.UTC).Format(time.RFC3339) }
	ev := func(state string, iid, h int) map[string]any {
		e := map[string]any{"state": state, "source_merge_request": nil, "created_at": at(h)}
		if iid != 0 {
			e["source_merge_request"] = map[string]any{"iid": iid, "references": map[string]any{"full": "g/p!" + strconv.Itoa(iid)}}
		}
		return e
	}
	srv.AddIssue(boardIssue(5, "opened", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)))
	srv.AddStateEvent(5, ev("reopened", 0, 2)) // newest first
	srv.AddStateEvent(5, ev("closed", 12, 1))
	got, err := f.Reopens(t.Context(), 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Closer != 12 || !got[0].At.Equal(time.Date(2026, 1, 1, 2, 0, 0, 0, time.UTC)) {
		t.Fatalf("Reopens = %+v, want one reopening at 02:00 closed by 12", got)
	}
}
