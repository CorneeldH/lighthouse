package dispatch

import (
	"reflect"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/priorities"
)

func TestPriorityRunsMapsFieldsAndNeverNil(t *testing.T) {
	if got := PriorityRuns(nil); got == nil || len(got) != 0 {
		t.Errorf("PriorityRuns(nil) = %#v, want empty non-nil", got)
	}
	got := PriorityRuns([]RunView{{Repo: "a/b", Issue: 7, State: "open", Phase: "build", Title: "ignored"}})
	want := []priorities.Run{{Repo: "a/b", Issue: 7, State: "open", Phase: "build"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %#v, want %#v", got, want)
	}
}
