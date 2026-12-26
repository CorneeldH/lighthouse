package priorities

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"
)

// noRuns reads no runs and no waiting issues.
func noRuns(context.Context) ([]Run, []Waiting, error) { return nil, nil, nil }

func TestLoadEmptyListsAreArrays(t *testing.T) {
	res, err := Load(context.Background(),
		func(context.Context) ([]Repo, error) { return nil, nil },
		noRuns)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	b, err := json.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(b), `{"repos":[],"runs":[],"waiting":[],"sources":[]}`; got != want {
		t.Errorf("json = %s, want %s", got, want)
	}
}

func TestLoadReadErrorPassesThrough(t *testing.T) {
	boom := errors.New("boom")
	called := false
	_, err := Load(context.Background(),
		func(context.Context) ([]Repo, error) { return nil, boom },
		func(context.Context) ([]Run, []Waiting, error) { called = true; return nil, nil, nil })
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want boom", err)
	}
	if errors.As(err, new(*RunsError)) {
		t.Errorf("read error must not be a RunsError")
	}
	if called {
		t.Errorf("runs called after a failed read")
	}
}

func TestLoadRunsErrorIsRunsError(t *testing.T) {
	boom := errors.New("state unreadable")
	_, err := Load(context.Background(),
		func(context.Context) ([]Repo, error) { return []Repo{{Slug: "a/b"}}, nil },
		func(context.Context) ([]Run, []Waiting, error) { return nil, nil, boom })
	var re *RunsError
	if !errors.As(err, &re) {
		t.Fatalf("err = %v, want *RunsError", err)
	}
	if !errors.Is(err, boom) {
		t.Errorf("RunsError does not unwrap to the cause")
	}
	if err.Error() != "state unreadable" {
		t.Errorf("Error() = %q, want the cause text", err.Error())
	}
}

// Production change that turns it red: WithRuns dropping the sources or the repos it is given,
// or not wrapping a runs error in *RunsError.
func TestWithRunsKeepsReposAndSources(t *testing.T) {
	sources := []SourceStatus{{Slug: "a/b", State: StateOff}}
	res, err := WithRuns(context.Background(), []Repo{{Slug: "a/b"}}, sources,
		noRuns)
	if err != nil {
		t.Fatalf("WithRuns: %v", err)
	}
	if len(res.Repos) != 1 || len(res.Sources) != 1 || res.Sources[0].State != StateOff || res.Runs == nil {
		t.Errorf("result = %+v, want the repo, the source and runs []", res)
	}
	_, err = WithRuns(context.Background(), nil, nil, func(context.Context) ([]Run, []Waiting, error) { return nil, nil, errors.New("db") })
	if !errors.As(err, new(*RunsError)) {
		t.Errorf("err = %v, want *RunsError", err)
	}
}

// Production change that turns it red: WithRuns dropping the waiting list the callback returns.
func TestWithRunsKeepsWaiting(t *testing.T) {
	want := []Waiting{{Repo: "a/b", Issue: 4, On: "issue", Numbers: []int{2}}}
	res, err := WithRuns(context.Background(), nil, nil,
		func(context.Context) ([]Run, []Waiting, error) { return nil, want, nil })
	if err != nil || !reflect.DeepEqual(res.Waiting, want) {
		t.Errorf("waiting = %+v, %v; want %+v", res.Waiting, err, want)
	}
}
