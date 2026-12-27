package priorities

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/forge"
)

const (
	testRepo  = "o/r"
	descPrio1 = "Priority: 1"
	errFmt    = "err = %v"
)

// fakeMilestones keeps milestone descriptions in memory. EditMilestone call number failAt
// (1-based; 0 never) fails with failErr without writing; readErr fails every read.
type fakeMilestones struct {
	forge.Forge
	desc    map[int]string
	edits   int
	reads   int
	failAt  int
	failErr error
	readErr error
}

func (f *fakeMilestones) MilestoneByNumber(_ context.Context, number int) (forge.Milestone, error) {
	f.reads++
	if f.readErr != nil {
		return forge.Milestone{}, f.readErr
	}
	d, ok := f.desc[number]
	if !ok {
		return forge.Milestone{}, fmt.Errorf("milestone %d: not found", number)
	}
	return forge.Milestone{Number: number, State: "open", Description: d}, nil
}

func (f *fakeMilestones) EditMilestone(_ context.Context, number int, _, description, _ *string) (forge.Milestone, error) {
	f.edits++
	if f.edits == f.failAt {
		return forge.Milestone{}, f.failErr
	}
	f.desc[number] = *description
	return forge.Milestone{Number: number, State: "open", Description: *description}, nil
}

func intp(n int) *int { return &n }

func TestRankWritesAndReturnsWritten(t *testing.T) {
	f := &fakeMilestones{desc: map[int]string{3: descPrio1, 4: "no rank"}}
	patched := 0
	req := RanksRequest{Repo: testRepo, Changes: []RankChange{{Number: 3, From: intp(1), To: 2}, {Number: 4, To: 1}}}
	res, err := Rank(context.Background(), map[string]forge.Forge{testRepo: f}, req,
		func(func([]Repo) []Repo) bool { patched++; return true })
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(res.Written) != "[3 4]" || patched != 2 {
		t.Errorf("written=%v patched=%d", res.Written, patched)
	}
	if r, _ := ParseRank(f.desc[3]); r != 2 {
		t.Errorf("rank of 3 = %d", r)
	}
	if r, _ := ParseRank(f.desc[4]); r != 1 {
		t.Errorf("rank of 4 = %d", r)
	}
}

func TestRankUnknownRepo(t *testing.T) {
	f := &fakeMilestones{desc: map[int]string{}}
	_, err := Rank(context.Background(), map[string]forge.Forge{testRepo: f},
		RanksRequest{Repo: "x/y", Changes: []RankChange{{Number: 1, To: 1}}}, nil)
	if !errors.Is(err, ErrUnknownRepo) || err.Error() != `unknown repo "x/y"` {
		t.Errorf(errFmt, err)
	}
	if f.reads != 0 || f.edits != 0 {
		t.Errorf("forge called: reads=%d edits=%d", f.reads, f.edits)
	}
}

func TestRankStaleWritesNothing(t *testing.T) {
	f := &fakeMilestones{desc: map[int]string{3: "Priority: 5", 4: "Priority: 2", 5: "x"}}
	patched := 0
	req := RanksRequest{Repo: testRepo, Changes: []RankChange{
		{Number: 3, From: intp(1), To: 2}, {Number: 4, From: intp(2), To: 3}, {Number: 5, From: intp(7), To: 1}}}
	_, err := Rank(context.Background(), map[string]forge.Forge{testRepo: f}, req,
		func(func([]Repo) []Repo) bool { patched++; return true })
	var se *StaleError
	if !errors.As(err, &se) || fmt.Sprint(se.Numbers) != "[3 5]" {
		t.Fatalf(errFmt, err)
	}
	if err.Error() != "rank changed on the forge for milestones [3 5]" {
		t.Errorf("message = %q", err.Error())
	}
	if f.edits != 0 || patched != 1 {
		t.Errorf("edits=%d patched=%d", f.edits, patched)
	}
}

func TestRankWriteFailureNamesWritten(t *testing.T) {
	f := &fakeMilestones{desc: map[int]string{3: descPrio1, 4: "Priority: 2"}, failAt: 2, failErr: errors.New("boom")}
	req := RanksRequest{Repo: testRepo, Changes: []RankChange{{Number: 3, From: intp(1), To: 2}, {Number: 4, From: intp(2), To: 1}}}
	_, err := Rank(context.Background(), map[string]forge.Forge{testRepo: f}, req, nil)
	var we *WriteError
	if !errors.As(err, &we) || we.Number != 4 || fmt.Sprint(we.Written) != "[3]" {
		t.Fatalf(errFmt, err)
	}
	if err.Error() != "write milestone 4: boom; written=[3]" {
		t.Errorf("message = %q", err.Error())
	}
	if !errors.Is(err, we.Err) {
		t.Error("Unwrap does not reach Err")
	}
}

func TestRankReadFailureWritesNothing(t *testing.T) {
	f := &fakeMilestones{desc: map[int]string{3: descPrio1}, readErr: errors.New("down")}
	_, err := Rank(context.Background(), map[string]forge.Forge{testRepo: f},
		RanksRequest{Repo: testRepo, Changes: []RankChange{{Number: 3, From: intp(1), To: 2}}}, nil)
	if err == nil || !errors.Is(err, f.readErr) || err.Error() != "read milestone 3: down" {
		t.Errorf(errFmt, err)
	}
	if f.edits != 0 {
		t.Errorf("edits = %d", f.edits)
	}
}

func TestRankNilPatchIsFine(t *testing.T) {
	f := &fakeMilestones{desc: map[int]string{3: "Priority: 5"}}
	forges := map[string]forge.Forge{testRepo: f}
	_, err := Rank(context.Background(), forges,
		RanksRequest{Repo: testRepo, Changes: []RankChange{{Number: 3, From: intp(1), To: 2}}}, nil)
	var se *StaleError
	if !errors.As(err, &se) {
		t.Fatalf("stale: %v", err)
	}
	res, err := Rank(context.Background(), forges,
		RanksRequest{Repo: testRepo, Changes: []RankChange{{Number: 3, From: intp(5), To: 2}}}, nil)
	if err != nil || fmt.Sprint(res.Written) != "[3]" {
		t.Errorf("res=%v err=%v", res, err)
	}
}

// Production change that turns it red: RepoPatch patching another slug than its own, or
// dropping the change fn makes.
func TestRepoPatchChangesOnlyItsRepo(t *testing.T) {
	var gotSlug string
	planning := Repo{Slug: testRepo, Milestones: []Milestone{{Number: 3, Description: descPrio1}}}
	patch := RepoPatch(testRepo, func(slug string, fn func(Repo) Repo) bool {
		gotSlug = slug
		planning = fn(planning)
		return true
	})
	ok := patch(func(repos []Repo) []Repo { return WithDescription(repos, testRepo, 3, "Priority: 2") })
	if !ok || gotSlug != testRepo {
		t.Fatalf("patch = %v on %q, want true on %q", ok, gotSlug, testRepo)
	}
	if planning.Milestones[0].Description != "Priority: 2" {
		t.Errorf("description = %q, want Priority: 2", planning.Milestones[0].Description)
	}
}
