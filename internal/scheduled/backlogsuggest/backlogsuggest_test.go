package backlogsuggest_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/backlogjudge"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/scheduled"
	"github.com/CorneeldH/lighthouse/internal/scheduled/backlogsuggest"
	"github.com/CorneeldH/lighthouse/internal/store"
)

// Classification: io (SQLite, temp repo, fake forge and judge). These tests fail if the job is
// not Direct, gates a slot away, runs without a forge or judge, stores nothing for a valid
// judgment, hides an invalid one, or treats a held slot or a repo without direction as a failure.

const slug = "o/r"

type planningForge struct {
	forge.Forge
}

func (planningForge) Planning(context.Context) (forge.Planning, error) {
	return forge.Planning{
		Issues:     []forge.PlanIssue{{Number: 1, Title: "none"}},
		Milestones: []forge.MilestoneCount{{Milestone: forge.Milestone{Number: 5, Title: "M5", Description: "pitch"}}},
	}, nil
}

func job(t *testing.T) scheduled.Direct {
	t.Helper()
	d, ok := backlogsuggest.New().(scheduled.Direct)
	if !ok {
		t.Fatal("job is no scheduled.Direct")
	}
	return d
}

func openDB(t *testing.T) *store.Store {
	t.Helper()
	s, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

// env is a repo with one strategy document (ID strategie/S1) when withDirection.
func env(t *testing.T, withDirection bool, judge scheduled.Env) scheduled.Env {
	t.Helper()
	root := t.TempDir()
	heads, err := os.ReadFile("../../../pack/core/headings.toml")
	if err != nil {
		t.Fatal(err)
	}
	put := func(rel, text string) {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	put(".lighthouse/headings.toml", string(heads))
	repo := repoconfig.Repo{Dir: root, Slug: slug, Language: "nl"}
	if withDirection {
		put("docs/strategie.md", "# S\n\n## Bewust niet\n\n- **S1** iets\n")
		repo.Paths = repoconfig.Paths{Strategy: "docs/strategie.md"}
	}
	judge.Repo = repo
	judge.Now = time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC)
	return judge
}

func okJudge(calls *atomic.Int32) func(context.Context, string) ([]byte, error) {
	out, _ := json.Marshal(map[string]any{"is_error": false, "structured_output": backlogjudge.Result{
		Fits: []backlogjudge.Fit{{Issue: 1, Milestone: 5, Reason: "x", Basis: "strategie/S1"}},
	}})
	return func(context.Context, string) ([]byte, error) { calls.Add(1); return out, nil }
}

func TestJobIsDirect(t *testing.T) {
	j := backlogsuggest.New()
	if j.Name() != "backlog-suggest" {
		t.Errorf("Name = %q", j.Name())
	}
	if _, ok := scheduled.Lookup(backlogsuggest.Name); !ok {
		t.Error("job is not registered")
	}
	if _, ok := j.(scheduled.Direct); !ok {
		t.Errorf("%T is no scheduled.Direct", j)
	}
}

func TestGateAlwaysRuns(t *testing.T) {
	v, err := job(t).Gate(context.Background(), scheduled.Env{})
	if err != nil || v.Skip != "" {
		t.Errorf("Gate = %+v, %v; want no skip", v, err)
	}
}

func TestRunNoForge(t *testing.T) {
	var calls atomic.Int32
	e := env(t, true, scheduled.Env{})
	e.Judge = okJudge(&calls)
	err := job(t).Run(context.Background(), openDB(t).DB, e)
	if err == nil || !strings.Contains(err.Error(), "no forge") || calls.Load() != 0 {
		t.Errorf("err = %v, calls = %d; want a no-forge error and no judge call", err, calls.Load())
	}
}

func TestRunNilJudge(t *testing.T) {
	e := env(t, true, scheduled.Env{Forge: planningForge{}})
	err := job(t).Run(context.Background(), openDB(t).DB, e)
	if err == nil || !strings.Contains(err.Error(), "no judge") {
		t.Errorf("err = %v; want a no-judge error", err)
	}
}

func TestRunCallsJudge(t *testing.T) {
	var calls atomic.Int32
	s := openDB(t)
	e := env(t, true, scheduled.Env{Forge: planningForge{}, Judge: okJudge(&calls)})
	if err := job(t).Run(context.Background(), s.DB, e); err != nil {
		t.Fatal(err)
	}
	st, ok, err := backlogjudge.Load(context.Background(), s.DB, slug)
	if err != nil || !ok || calls.Load() != 1 || !strings.Contains(string(st.Payload), `"issue":1`) {
		t.Errorf("stored = %+v, %v, %v, calls = %d; want one stored judgment", st, ok, err, calls.Load())
	}
}

func TestRunBusyIsDone(t *testing.T) {
	var calls atomic.Int32
	s := openDB(t)
	e := env(t, true, scheduled.Env{Forge: planningForge{}, Judge: okJudge(&calls)})
	if _, ok, err := backlogjudge.TakeSlot(context.Background(), s.DB, slug, e.Now); err != nil || !ok {
		t.Fatalf("TakeSlot = %v, %v", ok, err)
	}
	if err := job(t).Run(context.Background(), s.DB, e); err != nil {
		t.Errorf("Run = %v, want nil for a held slot", err)
	}
	if calls.Load() != 0 {
		t.Error("judge was called")
	}
}

func TestRunInvalidJudgmentFails(t *testing.T) {
	bad, _ := json.Marshal(map[string]any{"is_error": false, "structured_output": backlogjudge.Result{
		Fits: []backlogjudge.Fit{{Issue: 99, Milestone: 0, Reason: "x"}},
	}})
	e := env(t, true, scheduled.Env{Forge: planningForge{}, Judge: func(context.Context, string) ([]byte, error) { return bad, nil }})
	if err := job(t).Run(context.Background(), openDB(t).DB, e); err == nil {
		t.Error("Run = nil, want an error for an invalid judgment")
	}
}

func TestRunJudgeErrorFails(t *testing.T) {
	e := env(t, true, scheduled.Env{Forge: planningForge{}, Judge: func(context.Context, string) ([]byte, error) { return nil, errors.New("boom") }})
	if err := job(t).Run(context.Background(), openDB(t).DB, e); err == nil {
		t.Error("Run = nil, want the judge error")
	}
}

func TestRunNoDirectionIsDone(t *testing.T) {
	var calls atomic.Int32
	e := env(t, false, scheduled.Env{Forge: planningForge{}, Judge: okJudge(&calls)})
	if err := job(t).Run(context.Background(), openDB(t).DB, e); err != nil || calls.Load() != 0 {
		t.Errorf("err = %v, calls = %d; want nil and no judge call", err, calls.Load())
	}
}
