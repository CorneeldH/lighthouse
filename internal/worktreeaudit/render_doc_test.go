package worktreeaudit

import (
	"reflect"
	"testing"
)

func sessionFixture() (older, live, none Row, v View) {
	str := func(s string) *string { return &s }
	num := func(n int) *int { return &n }
	stamp := func(f float64) *float64 { return &f }
	older = Row{Name: "issue-1-a", Local: true, Worktree: str("/r/a"), SessionID: str("sess-a"), LastSession: stamp(100), PRNumber: num(1), PRState: str("open"), Unpushed: num(2)}
	live = Row{Name: "issue-2-b", Remote: true, Worktree: str("/r/b"), SessionID: str("sess-b"), LastSession: stamp(50), Live: true, PortBlock: str("20002")}
	none = Row{Name: "issue-3-c", Worktree: str("/r/c")}
	v = View{Policy: Policy{DefaultBranch: "main"}, Alive: func(int) *bool { return nil }}
	return older, live, none, v
}

// The session view keeps the order of the text (live first, then newest) and every field of a
// session row; a row without a session is left out.
func TestSessionRowsAreTheRowsOfTheSessionLines(t *testing.T) {
	older, live, none, v := sessionFixture()

	got := v.SessionRows([]Row{older, none, live})

	if len(got) != 2 || got[0].Name != "issue-2-b" || got[1].Name != "issue-1-a" {
		t.Fatalf("rows = %+v, want issue-2-b (live) then issue-1-a", got)
	}
	if b := got[0]; !b.Live || *b.SessionID != "sess-b" || *b.LastSession != 50 || !b.Remote || b.Local || *b.PortBlock != "20002" {
		t.Errorf("live row = %+v", b)
	}
	if a := got[1]; a.Live || *a.SessionID != "sess-a" || *a.LastSession != 100 || !a.Local || *a.PRNumber != 1 || *a.PRState != "open" || *a.Unpushed != 2 || *a.Worktree != "/r/a" {
		t.Errorf("older row = %+v", a)
	}
	if want := v.judge([]Row{older})[0].verdict.Render(); got[1].Verdict.Label != want {
		t.Errorf("label = %q, want %q", got[1].Verdict.Label, want)
	}
}

// An empty view, a verdict without modifiers and a refused --only are lists, never nil: the JSON
// says [] there.
func TestDocListsAreNeverNil(t *testing.T) {
	_, _, none, v := sessionFixture()

	if empty := v.SessionRows(nil); empty == nil || len(empty) != 0 {
		t.Errorf("empty view = %#v, want an empty non-nil list", empty)
	}
	if mods := v.CleanupRows([]Row{none})[0].Verdict.Modifiers; mods == nil {
		t.Error("modifiers of a verdict without any are nil, want []")
	}
	if !reflect.DeepEqual(v.OnlyResult(nil, "x", "/").Doc().Commands, []string{}) {
		t.Error("commands of a refused --only are not []")
	}
}
