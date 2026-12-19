package telemetry

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/forge"
)

type fakeReopenLister struct {
	got []forge.Reopen
	err error
}

func (f fakeReopenLister) Reopens(context.Context, int) ([]forge.Reopen, error) { return f.got, f.err }

func TestForgeReopens(t *testing.T) {
	at := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	got, err := ForgeReopens(fakeReopenLister{got: []forge.Reopen{{At: at, Closer: 4}}})(context.Background(), 7)
	if err != nil || !reflect.DeepEqual(got, []Reopen{{At: at, Closer: 4}}) {
		t.Fatalf("got %v, %v", got, err)
	}
	boom := errors.New("boom")
	if _, err := ForgeReopens(fakeReopenLister{err: boom})(context.Background(), 7); !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
}
