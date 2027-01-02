package dispatch

import (
	"reflect"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/priorities"
)

func TestPriorityRunsMapsFieldsAndNeverNil(t *testing.T) {
	t.Parallel()
	if got := PriorityRuns(nil); got == nil || len(got) != 0 {
		t.Errorf("PriorityRuns(nil) = %#v, want empty non-nil", got)
	}
	got := PriorityRuns([]RunView{{Repo: "a/b", Issue: 7, State: "open", Phase: "build", Title: "ignored"}})
	want := []priorities.Run{{Repo: "a/b", Issue: 7, State: "open", Phase: "build"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %#v, want %#v", got, want)
	}
}

func TestPriorityWaitingMapsFieldsAndNeverNil(t *testing.T) {
	t.Parallel()
	if got := PriorityWaiting(nil); got == nil || len(got) != 0 {
		t.Errorf("PriorityWaiting(nil) = %#v, want empty non-nil", got)
	}
	got := PriorityWaiting([]WaitingView{{Repo: "a/b", Issue: 7, Title: "ignored", On: "issue", Numbers: []int{3}}, {Repo: "a/b", Issue: 8}})
	want := []priorities.Waiting{{Repo: "a/b", Issue: 7, On: "issue", Numbers: []int{3}}, {Repo: "a/b", Issue: 8, Numbers: []int{}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %#v, want %#v", got, want)
	}
}
