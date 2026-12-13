package labelmigrate

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

var newLabels = repoconfig.Labels{
	BlockedIssue: "blocked-issue", BlockedExternal: "blocked-external",
	NeedsSession: "3-needs-session", NeedsAction: "3-needs-action",
}

var oldPrefixed = OldNames{"3-needs-mind", "3-needs-hands"}

// fakeForge is an in-memory forge with a label list; it counts its writes.
type fakeForge struct {
	forge.Forge
	labels []string
	writes int
	// failRename is the 1-based RenameLabel call that fails without renaming; 0 is never.
	failRename, renames int
	// dropOnRename renames to a name Labels does not list, as a forge that lost the write.
	dropOnRename bool
}

func (f *fakeForge) Labels(context.Context) ([]string, error) { return slices.Clone(f.labels), nil }

func (f *fakeForge) RenameLabel(_ context.Context, old, new string) error {
	f.renames++
	if f.renames == f.failRename {
		return errors.New("rename refused")
	}
	f.writes++
	i := slices.Index(f.labels, old)
	if i < 0 {
		return errors.New("404")
	}
	if f.dropOnRename {
		f.labels = slices.Delete(f.labels, i, i+1)
		return nil
	}
	f.labels[i] = new
	return nil
}

func newFake(labels ...string) *fakeForge { return &fakeForge{labels: labels} }

func TestPlanOnlyOldExists(t *testing.T) {
	f := newFake("3-needs-mind", "3-needs-hands", "bug")
	steps, err := BuildPlan(t.Context(), f, oldPrefixed, newLabels)
	if err != nil {
		t.Fatal(err)
	}
	want := []Step{
		{Kind: KindRename, Old: "3-needs-mind", New: "3-needs-session"},
		{Kind: KindRename, Old: "3-needs-hands", New: "3-needs-action"},
	}
	if !slices.Equal(steps, want) {
		t.Fatalf("plan = %v, want %v", steps, want)
	}
	if f.writes != 0 {
		t.Fatalf("BuildPlan wrote %d times", f.writes)
	}
}

// One pair renamed already (a run that failed half-way): only the other one is left.
func TestPlanOnePairDone(t *testing.T) {
	f := newFake("3-needs-session", "3-needs-hands")
	steps, err := BuildPlan(t.Context(), f, oldPrefixed, newLabels)
	if err != nil {
		t.Fatal(err)
	}
	if want := []Step{{Kind: KindRename, Old: "3-needs-hands", New: "3-needs-action"}}; !slices.Equal(steps, want) {
		t.Fatalf("plan = %v, want %v", steps, want)
	}
}

func TestPlanOnlyNewExists(t *testing.T) {
	f := newFake("3-needs-session", "3-needs-action", "bug")
	steps, err := BuildPlan(t.Context(), f, oldPrefixed, newLabels)
	if err != nil || len(steps) != 0 {
		t.Fatalf("plan = %v, %v; want empty, nil (a repeated run)", steps, err)
	}
}

func TestPlanBothExist(t *testing.T) {
	f := newFake("3-needs-mind", "3-needs-session", "3-needs-hands")
	steps, err := BuildPlan(t.Context(), f, oldPrefixed, newLabels)
	if err == nil || len(steps) != 0 {
		t.Fatalf("plan = %v, %v; want empty and an error", steps, err)
	}
	for _, n := range []string{"3-needs-mind", "3-needs-session"} {
		if !strings.Contains(err.Error(), n) {
			t.Errorf("error %q does not name %s", err, n)
		}
	}
	if f.writes != 0 {
		t.Fatalf("%d forge writes, want none", f.writes)
	}
}

func TestPlanNeitherExists(t *testing.T) {
	f := newFake("3-needs-session", "bug") // the hands pair has neither name: a typo in --old
	steps, err := BuildPlan(t.Context(), f, oldPrefixed, newLabels)
	if err == nil || len(steps) != 0 {
		t.Fatalf("plan = %v, %v; want empty and an error", steps, err)
	}
	if !strings.Contains(err.Error(), "3-needs-hands") || !strings.Contains(err.Error(), "3-needs-action") {
		t.Fatalf("error %q does not name both names", err)
	}
}

// A name that stays the same (an old value without the needs-mind suffix) is no rename; it only
// has to exist.
func TestPlanSameName(t *testing.T) {
	l := newLabels
	l.NeedsSession = "think"
	steps, err := BuildPlan(t.Context(), newFake("think", "3-needs-action"), OldNames{"think", "3-needs-hands"}, l)
	if err != nil || len(steps) != 0 {
		t.Fatalf("plan = %v, %v; want empty, nil", steps, err)
	}
	if _, err := BuildPlan(t.Context(), newFake("3-needs-action"), OldNames{"think", "3-needs-hands"}, l); err == nil {
		t.Fatal("want an error when the unchanged name is missing")
	}
}

func TestExecuteRenames(t *testing.T) {
	f := newFake("3-needs-mind", "3-needs-hands", "bug")
	steps, err := BuildPlan(t.Context(), f, oldPrefixed, newLabels)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := Execute(t.Context(), f, steps, newLabels, &out); err != nil {
		t.Fatal(err)
	}
	if want := []string{"3-needs-session", "3-needs-action", "bug"}; !slices.Equal(f.labels, want) {
		t.Fatalf("labels = %v, want %v", f.labels, want)
	}
	if want := "rename 3-needs-mind -> 3-needs-session\nrename 3-needs-hands -> 3-needs-action\n"; out.String() != want {
		t.Fatalf("out = %q, want %q", out.String(), want)
	}
	again, err := BuildPlan(t.Context(), f, oldPrefixed, newLabels)
	if err != nil || len(again) != 0 {
		t.Fatalf("second plan = %v, %v; want empty", again, err)
	}
}

func TestExecuteStopsAtFirstError(t *testing.T) {
	f := newFake("3-needs-mind", "3-needs-hands")
	f.failRename = 1
	steps, _ := BuildPlan(t.Context(), f, oldPrefixed, newLabels)
	err := Execute(t.Context(), f, steps, newLabels, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "rename refused") || f.renames != 1 {
		t.Fatalf("err = %v after %d renames, want the first failure and no second rename", err, f.renames)
	}
}

func TestPlanVerifiesBothNewAfterExecute(t *testing.T) {
	f := newFake("3-needs-mind", "3-needs-hands")
	f.dropOnRename = true
	steps, _ := BuildPlan(t.Context(), f, oldPrefixed, newLabels)
	err := Execute(t.Context(), f, steps, newLabels, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "3-needs-session") || !strings.Contains(err.Error(), "3-needs-action") {
		t.Fatalf("err = %v, want a verification error naming both new labels", err)
	}
	// An empty plan verifies too: Execute is the check that the forge holds both new names.
	if err := Execute(t.Context(), newFake("3-needs-session"), nil, newLabels, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "3-needs-action") {
		t.Fatalf("empty plan err = %v, want the missing 3-needs-action named", err)
	}
	if err := Execute(t.Context(), newFake("3-needs-session", "3-needs-action"), nil, newLabels, &bytes.Buffer{}); err != nil {
		t.Fatalf("empty plan on a migrated forge: %v", err)
	}
}
