package runs

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"
)

func TestHistoryOpenAndClosed(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	first := claim("owner/a", 7, "start:7")
	first.Branch = "issue-7-x"
	first.Command, first.Prompt, first.Profile = "cmd", "prompt", "software"
	r1, err := Take(ctx, db, first)
	if err != nil {
		t.Fatal(err)
	}
	if err := Release(ctx, db, r1.ID, StartFailed, "x", time.Now()); err != nil {
		t.Fatal(err)
	}
	r2, err := Take(ctx, db, claim("owner/a", 7, "start:7"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Take(ctx, db, claim("owner/b", 3, "start:3")); err != nil {
		t.Fatal(err)
	}

	got, err := History(ctx, db, "owner/a")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("History = %d rows, want 2: %+v", len(got), got)
	}
	checkHistoryFirstRow(t, got[0], r1, first)
	checkHistorySecondRow(t, got[1], r2)
}

func checkHistoryFirstRow(t *testing.T, a Row, r1 Run, first Claim) {
	t.Helper()
	if a.ID != r1.ID || a.Open || a.Outcome != StartFailed || a.Reason != "x" {
		t.Errorf("first row: %+v", a)
	}
	if a.Issue != 7 || a.SessionID != first.SessionID || a.Mode != "start" || a.Trigger != "handoff" ||
		a.TriggerKey != "start:7" || a.Attempt != 1 || a.Command != "cmd" || a.Prompt != "prompt" ||
		a.Branch != "issue-7-x" || a.Profile != "software" || !a.StartedAt.Equal(first.Now) {
		t.Errorf("first row fields: %+v", a)
	}
}

func checkHistorySecondRow(t *testing.T, b Row, r2 Run) {
	t.Helper()
	if b.ID != r2.ID || !b.Open || b.Attempt != 2 || b.Outcome != "" {
		t.Errorf("second row: %+v", b)
	}
}

// ReleasePermission closes an issue run as returned and keeps the resume prompt of a permission
// stop in permission_prompt, which History reads back; a plain Release leaves it empty.
func TestReleasePermissionKeepsPrompt(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	const prompt = "Het pad bestaat niet.\n\n`/w/x.go`"
	stopped := takeAndClose(t, db, "start:7", func(id int64) error {
		return ReleasePermission(ctx, db, id, "wacht op permissie", PermissionClose{Prompt: prompt}, time.Now())
	})
	takeAndClose(t, db, "answer:9", func(id int64) error { return Release(ctx, db, id, Returned, "x", time.Now()) })
	got, err := History(ctx, db, "owner/a")
	if err != nil || len(got) != 2 {
		t.Fatalf("History = %+v (err %v), want two rows", got, err)
	}
	if r := got[0]; r.Open || r.Outcome != Returned || r.Reason != "wacht op permissie" || r.PermissionPrompt != prompt {
		t.Errorf("stopped row = %+v, want returned with the prompt %q", r, prompt)
	}
	if got[1].PermissionPrompt != "" {
		t.Errorf("plain row PermissionPrompt = %q, want empty", got[1].PermissionPrompt)
	}
	if err := ReleasePermission(ctx, db, stopped, "again", PermissionClose{Prompt: "other"}, time.Now()); !errors.Is(err, ErrNotOpen) {
		t.Errorf("second ReleasePermission = %v, want ErrNotOpen", err)
	}
}

// ReleasePermission keeps the decision key and the allow rule of the permission point next to the
// prompt, and History reads all three back; a plain Release leaves both empty. Red when the close
// writer, rowColumns or the scan dest drops either column.
func TestReleasePermissionKeepsDecisionAndRule(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	want := PermissionClose{Prompt: "ga door", Decision: "decision:permission:s:Edit:%2Fw%2Fx.go", AllowRule: "Edit(//w/x.go)"}
	takeAndClose(t, db, "start:7", func(id int64) error {
		return ReleasePermission(ctx, db, id, "permissie", want, time.Now())
	})
	takeAndClose(t, db, "answer:9", func(id int64) error { return Release(ctx, db, id, Returned, "x", time.Now()) })
	got, err := History(ctx, db, "owner/a")
	if err != nil || len(got) != 2 {
		t.Fatalf("History = %+v (err %v), want two rows", got, err)
	}
	r := got[0]
	if r.PermissionPrompt != want.Prompt || r.PermissionDecision != want.Decision || r.AllowRule != want.AllowRule {
		t.Errorf("stopped row = %q/%q/%q, want %+v", r.PermissionPrompt, r.PermissionDecision, r.AllowRule, want)
	}
	if got[1].PermissionDecision != "" || got[1].AllowRule != "" {
		t.Errorf("plain row = %q/%q, want empty", got[1].PermissionDecision, got[1].AllowRule)
	}
}

// The permission decision key written on an open row (right after its 🤖 Decision posted) shows in
// History while the row is open and survives a plain close by settle; a closed or unknown run is
// ErrNotOpen. Red when SetPermissionDecision writes nothing, or Release blanks the key.
func TestSetPermissionDecisionSurvivesPlainClose(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	const key = "decision:permission:s:Edit:%2Fw%2Fx.go"
	r, err := Take(ctx, db, claim("owner/a", 7, "start:7"))
	if err != nil {
		t.Fatal(err)
	}
	if err := SetPermissionDecision(ctx, db, r.ID, key); err != nil {
		t.Fatal(err)
	}
	if got, _ := History(ctx, db, "owner/a"); len(got) != 1 || !got[0].Open || got[0].PermissionDecision != key {
		t.Fatalf("open history = %+v, want the open row with the key", got)
	}
	if err := Release(ctx, db, r.ID, Question, "x", time.Now()); err != nil {
		t.Fatal(err)
	}
	if got, _ := History(ctx, db, "owner/a"); got[0].Open || got[0].PermissionDecision != key {
		t.Errorf("closed row = %+v, want the key kept", got[0])
	}
	if err := SetPermissionDecision(ctx, db, r.ID, key); !errors.Is(err, ErrNotOpen) {
		t.Errorf("closed run: err = %v, want ErrNotOpen", err)
	}
}

// takeAndClose claims a run of issue 7 in owner/a under key and closes it with release.
func takeAndClose(t *testing.T, db *sql.DB, key string, release func(id int64) error) int64 {
	t.Helper()
	r, err := Take(context.Background(), db, claim("owner/a", 7, key))
	if err != nil {
		t.Fatal(err)
	}
	if err := release(r.ID); err != nil {
		t.Fatalf("release %s: %v", key, err)
	}
	return r.ID
}
