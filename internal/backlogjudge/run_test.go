package backlogjudge

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

// runFixture is a repo with one strategy document (ID strategie/S1), the testPlanning backlog
// (issues 1 and 3, open milestone 5) and a judge double that counts its calls.
type runFixture struct {
	db    *sql.DB
	src   Source
	log   *bytes.Buffer
	calls atomic.Int32
}

func newRunFixture(t *testing.T, exec func(ctx context.Context, prompt string) ([]byte, error)) *runFixture {
	t.Helper()
	root := t.TempDir()
	writeHeadings(t, root)
	write(t, root, "docs/strategie.md", "# S\n\n## Bewust niet\n\n- **S1** iets\n")
	f := &runFixture{db: openDB(t), log: &bytes.Buffer{}}
	f.src = Source{
		Repo: repo, Forge: planningForge{p: testPlanning()}, Root: root,
		Paths:    repoconfig.Paths{Strategy: "docs/strategie.md"},
		Language: "nl", Model: "test-model", Log: f.log,
	}
	if exec != nil {
		f.src.Exec = func(ctx context.Context, prompt string) ([]byte, error) {
			f.calls.Add(1)
			return exec(ctx, prompt)
		}
	}
	return f
}

func (f *runFixture) run(ctx context.Context) error {
	return Run(ctx, f.db, f.src, func() time.Time { return t0 })
}

func okOutput(t *testing.T) func(context.Context, string) ([]byte, error) {
	t.Helper()
	r := Result{Fits: []Fit{{Issue: 1, Milestone: 5, Reason: "past erbij", Basis: "strategie/S1"}}}
	out := envelope(t, r)
	return func(context.Context, string) ([]byte, error) { return out, nil }
}

func (f *runFixture) assertIdle(t *testing.T) State {
	t.Helper()
	st, err := ReadState(context.Background(), f.db, repo, t0)
	if err != nil || st.Running {
		t.Fatalf("state = %+v, err = %v, want a free slot", st, err)
	}
	return st
}

func (f *runFixture) stored(t *testing.T) (Stored, bool) {
	t.Helper()
	s, ok, err := Load(context.Background(), f.db, repo)
	if err != nil {
		t.Fatal(err)
	}
	return s, ok
}

// Red when the validated result is not stored with the model and time, or the slot stays taken.
func TestRunSavesValid(t *testing.T) {
	f := newRunFixture(t, okOutput(t))
	if err := f.run(context.Background()); err != nil {
		t.Fatal(err)
	}
	s, ok := f.stored(t)
	if !ok || s.Model != "test-model" || s.GeneratedAt != stamp(t0) || !strings.Contains(string(s.Payload), `"issue":1`) {
		t.Fatalf("stored = %+v, %v", s, ok)
	}
	if st := f.assertIdle(t); st.LastError != "" {
		t.Errorf("LastError = %q", st.LastError)
	}
}

// Red when an invalid output replaces the previous judgment or leaves no last_error.
func TestRunInvalidKeepsPrevious(t *testing.T) {
	f := newRunFixture(t, okOutput(t))
	if err := f.run(context.Background()); err != nil {
		t.Fatal(err)
	}
	first, _ := f.stored(t)
	bad := envelope(t, Result{Fits: []Fit{{Issue: 99, Milestone: 5, Reason: "x"}}})
	f.src.Exec = func(context.Context, string) ([]byte, error) { return bad, nil }
	if err := f.run(context.Background()); err == nil {
		t.Fatal("want an error")
	}
	got, _ := f.stored(t)
	if string(got.Payload) != string(first.Payload) {
		t.Errorf("payload replaced: %s", got.Payload)
	}
	if st := f.assertIdle(t); st.LastError == "" || strings.Contains(st.LastError, "\n") {
		t.Errorf("LastError = %q", st.LastError)
	}
	if !strings.Contains(f.log.String(), "backlog judgment") {
		t.Errorf("log = %q", f.log.String())
	}
}

// Red when Run does not refuse a held slot, or calls the judge anyway.
func TestRunBusy(t *testing.T) {
	f := newRunFixture(t, okOutput(t))
	mustTake(t, f.db, t0)
	if err := f.run(context.Background()); !errors.Is(err, ErrBusy) {
		t.Fatalf("err = %v, want ErrBusy", err)
	}
	if f.calls.Load() != 0 {
		t.Error("Exec was called")
	}
}

// Red when RunClaimed takes the slot again (ErrBusy) or leaves it taken.
func TestRunClaimedDoesNotClaim(t *testing.T) {
	f := newRunFixture(t, okOutput(t))
	c := mustTake(t, f.db, t0)
	if err := RunClaimed(context.Background(), f.db, c, f.src, func() time.Time { return t0 }); err != nil {
		t.Fatal(err)
	}
	if f.calls.Load() != 1 {
		t.Errorf("Exec calls = %d", f.calls.Load())
	}
	if _, ok := f.stored(t); !ok {
		t.Error("nothing stored")
	}
	f.assertIdle(t)
}

// Red when two runs both reach the judge.
func TestRunTwoConcurrent(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	ok := okOutput(t)
	f := newRunFixture(t, func(ctx context.Context, p string) ([]byte, error) {
		close(entered)
		<-release
		return ok(ctx, p)
	})
	var wg sync.WaitGroup
	first := make(chan error, 1)
	wg.Add(1)
	go func() { defer wg.Done(); first <- f.run(context.Background()) }()
	<-entered
	if err := f.run(context.Background()); !errors.Is(err, ErrBusy) {
		t.Errorf("second run err = %v, want ErrBusy", err)
	}
	close(release)
	wg.Wait()
	if err := <-first; err != nil {
		t.Errorf("first run: %v", err)
	}
	if f.calls.Load() != 1 {
		t.Errorf("Exec calls = %d, want 1", f.calls.Load())
	}
}

// Red when a nil Exec panics or leaves the slot taken.
func TestRunNilExec(t *testing.T) {
	f := newRunFixture(t, nil)
	err := f.run(context.Background())
	if err == nil || !strings.Contains(err.Error(), "no judge configured") {
		t.Fatalf("err = %v", err)
	}
	if st := f.assertIdle(t); !strings.Contains(st.LastError, "no judge configured") {
		t.Errorf("LastError = %q", st.LastError)
	}
}

// Red when a judge that waits on its context outlives the deadline.
func TestRunTimeBounded(t *testing.T) {
	f := newRunFixture(t, func(ctx context.Context, _ string) ([]byte, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	})
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- f.run(ctx) }()
	select {
	case err := <-done:
		if err == nil {
			t.Error("want an error")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not end within the timeout")
	}
	f.assertIdle(t)
}

// Red when no direction documents still calls the judge, saves, or drops the previous judgment.
func TestRunNoDirection(t *testing.T) {
	f := newRunFixture(t, okOutput(t))
	if err := f.run(context.Background()); err != nil {
		t.Fatal(err)
	}
	before, _ := f.stored(t)
	f.src.Paths = repoconfig.Paths{}
	f.calls.Store(0)
	if err := f.run(context.Background()); err != nil {
		t.Fatalf("err = %v, want nil", err)
	}
	if f.calls.Load() != 0 {
		t.Error("Exec was called")
	}
	after, _ := f.stored(t)
	if string(after.Payload) != string(before.Payload) {
		t.Errorf("payload changed: %s", after.Payload)
	}
	if st := f.assertIdle(t); st.LastError != "no direction documents: no judgment" {
		t.Errorf("LastError = %q", st.LastError)
	}
}

// Red when the skip line lands in the stored payload instead of src.Log.
func TestRunSkippedDocumentGoesToLog(t *testing.T) {
	f := newRunFixture(t, okOutput(t))
	f.src.Paths.Tenets = "docs/missing.md"
	if err := f.run(context.Background()); err != nil {
		t.Fatal(err)
	}
	s, _ := f.stored(t)
	if !strings.Contains(f.log.String(), "docs/missing.md") || strings.Contains(string(s.Payload), "missing.md") {
		t.Errorf("log = %q, payload = %s", f.log.String(), s.Payload)
	}
}

// Red when an empty backlog calls the judge or stores nothing.
func TestRunEmptyBacklog(t *testing.T) {
	f := newRunFixture(t, okOutput(t))
	f.src.Forge = planningForge{p: forge.Planning{}}
	if err := f.run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if f.calls.Load() != 0 {
		t.Error("Exec was called")
	}
	s, ok := f.stored(t)
	var r Result
	if !ok || json.Unmarshal(s.Payload, &r) != nil || string(s.Payload) != `{"groups":[],"fits":[],"new_milestones":[],"obsolete":[]}` {
		t.Errorf("stored = %+v, %v", s, ok)
	}
}

// Red when a deadline error from the judge leaves the slot taken or no last_error.
func TestRunTimeoutReleases(t *testing.T) {
	f := newRunFixture(t, func(context.Context, string) ([]byte, error) { return nil, context.DeadlineExceeded })
	if err := f.run(context.Background()); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v", err)
	}
	if st := f.assertIdle(t); st.LastError == "" {
		t.Error("LastError empty")
	}
}
