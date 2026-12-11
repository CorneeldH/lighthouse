package routemark

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/telemetry"
)

type fakeForge struct {
	forge.Forge
	comments    []protocol.Comment
	commentsErr error
	created     []string
}

func (f *fakeForge) Login(context.Context) (string, error) { return "bot", nil }
func (f *fakeForge) Comments(context.Context, int) ([]protocol.Comment, error) {
	return f.comments, f.commentsErr
}
func (f *fakeForge) CreateComment(_ context.Context, _ int, body string) (protocol.Comment, error) {
	f.created = append(f.created, body)
	return protocol.Comment{}, nil
}

func run(f *fakeForge, args ...string) (string, int, bool) {
	opened := false
	env := Env{
		Forge:    func(context.Context) (forge.Forge, error) { opened = true; return f, nil },
		Language: func() (string, error) { return "nl", nil },
	}
	var sb strings.Builder
	code := Run(context.Background(), env, args, &sb)
	return sb.String(), code, opened
}

func marked(author, body string) protocol.Comment {
	return protocol.Comment{Author: author, Body: body, CreatedAt: "2026-12-10T10:00:00Z"}
}

func TestBodyParsesAsMarker(t *testing.T) {
	body := Body(820, "4b", "nl")
	m, ok := protocol.ParseTriageMarker(body)
	if !ok || m.Gate != "4b" || m.Stop {
		t.Fatalf("marker = %+v ok=%v", m, ok)
	}
	if lines := strings.Split(body, "\n"); len(lines) < 2 || !strings.Contains(lines[1], "Poort 4b") {
		t.Errorf("line 2 = %q", body)
	}
}

func TestBodyCarriesSource(t *testing.T) {
	for language, want := range map[string]string{"nl": "vastgelegd door /lighthouse-start-issue", "en": "recorded by /lighthouse-start-issue"} {
		lines := strings.Split(Body(820, "4b", language), "\n")
		if len(lines) < 2 || !strings.HasSuffix(lines[1], "— "+want) {
			t.Errorf("%s: line 2 = %q", language, lines)
		}
	}
}

func TestRouteFromCommentsReadsBody(t *testing.T) {
	cs := []protocol.Comment{{Body: Body(820, "4b", "nl"), CreatedAt: "2026-12-10T10:00:00Z"}}
	if g, ok := telemetry.RouteFromComments(cs, time.Time{}); g != "4b" || !ok {
		t.Errorf("got %q %v", g, ok)
	}
}

func TestRunWritesOnce(t *testing.T) {
	f := &fakeForge{}
	out, code, _ := run(f, "820", "4b")
	if code != 0 || out != "route-mark: #820 4b written\n" || len(f.created) != 1 {
		t.Errorf("out=%q code=%d created=%d", out, code, len(f.created))
	}
}

func TestRunSkipsSameGate(t *testing.T) {
	f := &fakeForge{comments: []protocol.Comment{marked("bot", Body(820, "4b", "nl"))}}
	out, code, _ := run(f, "820", "4b")
	if code != 0 || out != "route-mark: #820 4b skipped — already marked\n" || len(f.created) != 0 {
		t.Errorf("out=%q code=%d created=%d", out, code, len(f.created))
	}
}

func TestRunWritesOnOtherGate(t *testing.T) {
	f := &fakeForge{comments: []protocol.Comment{marked("bot", Body(820, "4b", "nl"))}}
	if _, code, _ := run(f, "820", "4c"); code != 0 || len(f.created) != 1 {
		t.Errorf("code=%d created=%d", code, len(f.created))
	}
}

func TestRunIgnoresOtherAuthor(t *testing.T) {
	f := &fakeForge{comments: []protocol.Comment{marked("someone", Body(820, "4b", "nl"))}}
	if _, code, _ := run(f, "820", "4b"); code != 0 || len(f.created) != 1 {
		t.Errorf("code=%d created=%d", code, len(f.created))
	}
}

func TestRunWritesAfterStopMarker(t *testing.T) {
	stop := protocol.RenderTriageMarker(protocol.TriageMarker{Gate: "0", Stop: true, Blockers: []int{5}})
	f := &fakeForge{comments: []protocol.Comment{marked("bot", stop)}}
	if _, code, _ := run(f, "820", "4b"); code != 0 || len(f.created) != 1 {
		t.Errorf("code=%d created=%d", code, len(f.created))
	}
}

func TestRunWritesWhenNewestMarkerDiffers(t *testing.T) {
	old := marked("bot", Body(820, "4b", "nl"))
	newer := protocol.Comment{Author: "bot", Body: Body(820, "4c", "nl"), CreatedAt: "2026-12-11T10:00:00Z"}
	f := &fakeForge{comments: []protocol.Comment{newer, old}}
	if _, _, _ = run(f, "820", "4b"); len(f.created) != 1 {
		t.Errorf("created=%d", len(f.created))
	}
}

func TestRunRejectsGate(t *testing.T) {
	for _, args := range [][]string{{"820", "0"}, {"820", "invariant"}, {"820", "5"}, {"x", "4b"}, {"820"}} {
		f := &fakeForge{}
		out, code, opened := run(f, args...)
		if code != 1 || !strings.HasPrefix(out, "route-mark: usage: ") || opened || len(f.created) != 0 {
			t.Errorf("%v: out=%q code=%d opened=%v", args, out, code, opened)
		}
	}
}

func TestRunCommentsError(t *testing.T) {
	f := &fakeForge{commentsErr: errors.New("boom\nmore")}
	out, code, _ := run(f, "820", "4b")
	if code != 1 || !strings.HasPrefix(out, "route-mark: ERROR — ") || strings.Count(out, "\n") != 1 || len(f.created) != 0 {
		t.Errorf("out=%q code=%d", out, code)
	}
}

func TestRunConfigError(t *testing.T) {
	boom := errors.New("bad config")
	ok := func(context.Context) (forge.Forge, error) { return &fakeForge{}, nil }
	for name, env := range map[string]Env{
		"forge":    {Forge: func(context.Context) (forge.Forge, error) { return nil, boom }, Language: func() (string, error) { return "nl", nil }},
		"language": {Forge: ok, Language: func() (string, error) { return "", boom }},
	} {
		var sb strings.Builder
		code := Run(context.Background(), env, []string{"820", "4b"}, &sb)
		if code != 2 || !strings.HasPrefix(sb.String(), "route-mark: ERROR — ") {
			t.Errorf("%s: out=%q code=%d", name, sb.String(), code)
		}
	}
}

func TestRestartWithAnotherRoute(t *testing.T) {
	existing := marked("bot", Body(820, "4b", "nl"))
	f := &fakeForge{comments: []protocol.Comment{existing}}
	if _, code, _ := run(f, "820", "4c"); code != 0 || len(f.created) != 1 {
		t.Fatalf("code=%d created=%d", code, len(f.created))
	}
	written := protocol.Comment{Author: "bot", Body: f.created[0], CreatedAt: "2026-12-10T11:00:00Z"}
	got, ok := telemetry.RouteFromComments([]protocol.Comment{existing, written}, time.Time{})
	if got != "4c" || !ok {
		t.Errorf("route = %q, %v; want 4c", got, ok)
	}
}
