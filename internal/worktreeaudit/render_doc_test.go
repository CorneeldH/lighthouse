package worktreeaudit

import (
	"encoding/json"
	"reflect"
	"strings"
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

// A branch of the issue without a merged PR is never cleanable, also when its row alone is safe:
// the downgrade empties the commands, says why, and the JSON shows commands as [].
func TestIssueWithoutMergedPRIsNotCleanableInTheDoc(t *testing.T) {
	zero := 0
	row := NewRow("issue-9-x")
	one := 1
	row.Local, row.Unpushed, row.UniqueFiles, row.OwnCommits = true, &zero, []string{}, &one
	dirty := false
	row.Dirty = &dirty
	v := View{Policy: Policy{DefaultBranch: "main"}, Alive: func(int) *bool { return nil }}
	if !v.OnlyResult([]Row{row}, "issue-9-x", "/elsewhere").Cleanable {
		t.Fatal("fixture row is not cleanable on its own")
	}

	res := v.IssueResult([]Row{row}, 9, []string{"issue-9-x"}, true, "/elsewhere")

	raw, err := json.Marshal(res.Doc())
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"cleanable":false`, `"reason":"no merged PR"`, `"commands":[]`} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("doc %s lacks %s", raw, want)
		}
	}
}

// The lock of a row is in its doc: the text prints the pid of a stale or server lock.
func TestRowDocCarriesTheLock(t *testing.T) {
	pid, reason := 4242, "claude agent bridge-x"
	row := NewRow("issue-4-l")
	row.Local, row.Locked, row.LockPID, row.LockReason = true, true, &pid, &reason
	dead := false
	v := View{Policy: Policy{DefaultBranch: "main"}, Alive: func(int) *bool { return &dead }}

	got := v.CleanupRows([]Row{row})[0]

	if !got.Locked || got.LockPID == nil || *got.LockPID != 4242 || got.LockReason == nil || *got.LockReason != reason {
		t.Errorf("lock fields = %v %v %v, want true 4242 %q", got.Locked, got.LockPID, got.LockReason, reason)
	}
}

// A row with a stale or server lock is judged safe, but the text leaves it out of the cleanup
// commands and --only refuses it: its doc must not say safe either. An unlocked safe row does.
func TestRowDocSafeExcludesLockedRows(t *testing.T) {
	pid, server := 4242, "claude agent bridge-x"
	zero := 0
	base := func(name string) Row {
		r := NewRow(name)
		one := 1
		r.Local, r.Unpushed, r.UniqueFiles, r.OwnCommits = true, &zero, []string{}, &one
		return r
	}
	stale, srv, free := base("a-stale"), base("b-server"), base("c-free")
	stale.Locked, stale.LockPID = true, &pid
	srv.Locked, srv.LockPID, srv.LockReason = true, &pid, &server
	dead := false
	v := View{Policy: Policy{DefaultBranch: "main"}, Alive: func(int) *bool { return &dead }}

	got := v.CleanupRows([]Row{stale, srv, free})

	for i, want := range []bool{false, false, true} {
		if got[i].Verdict.Safe != want {
			t.Errorf("%s: safe = %v, want %v (verdict %q)", got[i].Name, got[i].Verdict.Safe, want, got[i].Verdict.Label)
		}
	}
}
