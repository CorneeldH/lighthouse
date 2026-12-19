package issuestate

import (
	"slices"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

func statusLabels() repoconfig.Labels {
	return repoconfig.Labels{StatusToDo: "3-to-do", StatusInProgress: "3-in-progress", StatusController: "3-controller"}
}

func TestSetStatusEditReplacesOldLabel(t *testing.T) {
	e, err := SetStatusEdit([]string{"3-to-do", "bug"}, "Controller", statusLabels())
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(e.Add, []string{"3-controller"}) || !slices.Equal(e.Remove, []string{"3-to-do"}) {
		t.Errorf("edit = %+v", e)
	}
}

func TestSetStatusEditIdempotent(t *testing.T) {
	e, err := SetStatusEdit([]string{"3-controller", "bug"}, "Controller", statusLabels())
	if err != nil {
		t.Fatal(err)
	}
	if len(e.Add) != 0 || len(e.Remove) != 0 {
		t.Errorf("edit = %+v, want empty", e)
	}
}

func TestSetStatusEditRepairsTwoLabels(t *testing.T) {
	e, err := SetStatusEdit([]string{"3-to-do", "3-controller"}, "Controller", statusLabels())
	if err != nil {
		t.Fatal(err)
	}
	if len(e.Add) != 0 || !slices.Equal(e.Remove, []string{"3-to-do"}) {
		t.Errorf("edit = %+v", e)
	}
}

func TestSetStatusEditDoneRemovesAll(t *testing.T) {
	e, err := SetStatusEdit([]string{"3-to-do", "3-controller", "bug"}, "Done", statusLabels())
	if err != nil {
		t.Fatal(err)
	}
	if len(e.Add) != 0 || !slices.Equal(e.Remove, []string{"3-to-do", "3-controller"}) {
		t.Errorf("edit = %+v", e)
	}
}

func TestSetStatusEditUnknownNameIsError(t *testing.T) {
	if _, err := SetStatusEdit(nil, "On hold", statusLabels()); err == nil {
		t.Error("want an error for On hold")
	}
}

func TestKeysUnchanged(t *testing.T) {
	for _, k := range Keys {
		if slices.Contains(StatusKeys, k) {
			t.Errorf("Keys contains status key %q", k)
		}
	}
}

func TestStatusLabelsOrder(t *testing.T) {
	got := StatusLabels([]string{"3-controller", "bug", "3-to-do"}, statusLabels())
	if !slices.Equal(got, []string{"3-to-do", "3-controller"}) {
		t.Errorf("got %v", got)
	}
}

func TestStatusNameAndBoardStatus(t *testing.T) {
	l := statusLabels()
	for i, k := range StatusKeys {
		n, ok := StatusName(k, l)
		if !ok || n != l.Status()[i] {
			t.Errorf("StatusName(%q) = %q, %v", k, n, ok)
		}
	}
	if _, ok := StatusName("nope", l); ok {
		t.Error("unknown key must not be ok")
	}
	if _, ok := StatusName("status_todo", repoconfig.Labels{}); ok {
		t.Error("empty name must not be ok")
	}
	want := []string{"To do", "In progress", "Controller"}
	for i, k := range StatusKeys {
		if got := BoardStatus(k); got != want[i] {
			t.Errorf("BoardStatus(%q) = %q", k, got)
		}
	}
	if BoardStatus("nope") != "" {
		t.Error("unknown key must give empty")
	}
}

// Classification: pure. Fails when the match is case-sensitive: the existing spelling would be
// removed and re-added.
func TestSetStatusEditIsCaseInsensitive(t *testing.T) {
	e, err := SetStatusEdit([]string{"3-Controller", "3-TO-DO"}, "Controller", statusLabels())
	if err != nil {
		t.Fatal(err)
	}
	if len(e.Add) != 0 || !slices.Equal(e.Remove, []string{"3-TO-DO"}) {
		t.Errorf("edit = %+v, want only 3-TO-DO removed", e)
	}
	if got := StatusLabels([]string{"3-CONTROLLER"}, statusLabels()); !slices.Equal(got, []string{"3-CONTROLLER"}) {
		t.Errorf("StatusLabels = %v", got)
	}
}
