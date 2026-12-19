package issuestate

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/protocol"
)

const (
	showNr    = "7"
	showReady = "ready"
)

// blockedForge is an inputForge whose issue has the given blockers.
type blockedForge struct {
	inputForge
	blockers []forge.Blocker
}

func (b blockedForge) BlockedBy(context.Context, int) ([]forge.Blocker, error) {
	return b.blockers, nil
}

func (blockedForge) Comments(context.Context, int) ([]protocol.Comment, error) { return nil, nil }

func showEnv(t *testing.T, blockers []forge.Blocker) Env {
	t.Helper()
	f := blockedForge{inputForge{&fakeForge{}}, blockers}
	env := closedEnv(t, f.fakeForge)
	env.Forge = func(context.Context) (forge.Forge, error) { return f, nil }
	env.Run = func(context.Context, string, int) (string, error) { return "", nil }
	return env
}

// Classification: logic. Red when Show stops handing the document to emit, or leaves out the
// state or blocked flag.
func TestShowJSON(t *testing.T) {
	for _, tc := range []struct {
		name     string
		blockers []forge.Blocker
		want     ShowDoc
	}{
		{"not blocked", nil, ShowDoc{Issue: 7, State: showReady, Blocked: false}},
		{"blocked", []forge.Blocker{{Issue: 5, State: "OPEN"}}, ShowDoc{Issue: 7, State: showReady, Blocked: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			var got []ShowDoc
			code := Show(context.Background(), showEnv(t, tc.blockers), showNr, &out, func(d ShowDoc) error {
				got = append(got, d)
				return nil
			})
			if code != 0 || len(got) != 1 || got[0] != tc.want {
				t.Errorf("Show = %d, docs %+v; want 0 and [%+v]", code, got, tc.want)
			}
			if out.Len() != 0 {
				t.Errorf("out = %q; want nothing next to emit", out.String())
			}
		})
	}
}

// Classification: logic. Red when a usage error with emit set goes to emit instead of the text line.
func TestShowJSONKeepsUsageText(t *testing.T) {
	var out bytes.Buffer
	called := false
	code := Show(context.Background(), showEnv(t, nil), "x", &out, func(ShowDoc) error { called = true; return nil })
	if code != 1 || called || out.Len() == 0 {
		t.Errorf("Show = %d, emit called %v, out %q; want 1, not called, a usage line", code, called, out.String())
	}
}

// Classification: logic. Red when the text line changes without emit.
func TestShowTextUnchanged(t *testing.T) {
	var out bytes.Buffer
	code := Show(context.Background(), showEnv(t, []forge.Blocker{{Issue: 5, State: "OPEN"}}), showNr, &out, nil)
	if code != 0 || out.String() != "state: #7 "+showReady+", blocked\n" {
		t.Errorf("Show = %d, %q", code, out.String())
	}
}

// Classification: logic. Red when an error of emit stops being an error line with exit 1.
func TestShowEmitErrorFails(t *testing.T) {
	var out bytes.Buffer
	code := Show(context.Background(), showEnv(t, nil), showNr, &out, func(ShowDoc) error { return errors.New("pipe closed") })
	if code != 1 || !strings.Contains(out.String(), "pipe closed") {
		t.Errorf("Show = %d, %q; want 1 and an error line with pipe closed", code, out.String())
	}
}
