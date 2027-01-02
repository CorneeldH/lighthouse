package issuecontradictions

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/forge/forgetest"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/runs"
	"github.com/CorneeldH/lighthouse/internal/scheduled"
)

const (
	jobLogin      = "lh-bot"
	decisionLabel = "needs_decision"
)

type rig struct {
	t   *testing.T
	srv *forgetest.Server
}

func newRig(t *testing.T) *rig {
	t.Helper()
	srv := forgetest.New(t)
	srv.Login = jobLogin
	srv.Issues = map[int]map[string]any{}
	r := &rig{t: t, srv: srv}
	r.issue(1, "someone", "een", "body een", "2-area:core")
	r.issue(2, "someone", "twee", "body twee")
	return r
}

// issue seeds an open issue.
func (r *rig) issue(n int, author, title, body string, labels ...string) {
	var ls []any
	for _, l := range labels {
		ls = append(ls, map[string]any{"name": l})
	}
	r.srv.Issues[n] = map[string]any{"number": n, "title": title, "state": "open", "body": body, "labels": ls,
		"created_at": "2026-12-01T05:00:00Z", "user": map[string]any{"login": author}}
}

// decision seeds the open decision issue of the job with fingerprint in its marker.
func (r *rig) decision(n int, fingerprint string) {
	m := scheduled.Marker{Kind: Name, Version: 1, Run: "contradictions-old", First: "2026-12-01", Scans: 1, Fingerprint: fingerprint}
	r.issue(n, jobLogin, Name, m.String()+"\n\n\nkandidaten", decisionLabel)
}

func (r *rig) env() scheduled.Env {
	c := forge.New("o/r", "secret-token")
	c.BaseURL = r.srv.URL()
	return scheduled.Env{
		Repo:     repoconfig.Repo{Slug: "o/r", Kind: "github", Language: "nl", Labels: repoconfig.Labels{NeedsSession: decisionLabel}},
		Schedule: repoconfig.Schedule{Name: Name, Job: Name},
		Now:      time.Date(2026, 12, 28, 7, 0, 0, 0, time.UTC),
		Forge:    c,
	}
}

// fingerprint is the fingerprint of the open issues as the forge lists them now.
func (r *rig) fingerprint() string {
	r.t.Helper()
	is, err := r.env().Forge.ListIssues(context.Background(), forge.IssueFilter{State: "open"})
	if err != nil {
		r.t.Fatal(err)
	}
	return Fingerprint(is)
}

func bind(t *testing.T) *Job {
	t.Helper()
	j, err := scheduled.Bind(New(), repoconfig.Schedule{Name: Name, Job: Name})
	if err != nil {
		t.Fatalf("Bind: %v", err)
	}
	return j.(*Job)
}

func gate(t *testing.T, r *rig, env scheduled.Env) scheduled.Verdict {
	t.Helper()
	v, err := bind(t).Gate(context.Background(), env)
	if err != nil {
		t.Fatalf("Gate: %v", err)
	}
	if len(r.srv.Posts) != 0 {
		t.Errorf("Gate wrote to the forge: %+v", r.srv.Posts)
	}
	return v
}

// doneRow is a closed, done run row of the schedule whose record carries v.
func doneRow(id int64, v scheduled.Verdict) runs.Row {
	return runs.Row{ID: id, Schedule: Name, Trigger: runs.TriggerScheduled, Outcome: runs.Done,
		Verdict: scheduled.Record{Verdict: v}.Encode()}
}

// Classification: behaviour. Fails if Gate runs the model although no issue changed since the
// fingerprint in the marker of the open decision issue, or writes to the forge.
func TestGateSkipsOnSameFingerprintInMarker(t *testing.T) {
	r := newRig(t)
	r.decision(9, r.fingerprint())
	v := gate(t, r, r.env())
	if v.Skip == "" {
		t.Fatalf("Verdict = %+v, want a skip", v)
	}
}

// Classification: behaviour. Fails if Gate skips after a change to an issue, or does not carry the
// new fingerprint in Verdict.Head (the next gate without a decision issue reads it there).
func TestGateRunsOnChangedFingerprint(t *testing.T) {
	r := newRig(t)
	r.decision(9, r.fingerprint())
	r.srv.Issues[2]["title"] = "twee, herschreven"
	want := r.fingerprint()
	v := gate(t, r, r.env())
	if v.Skip != "" || v.Head != want || v.RunID == "" {
		t.Fatalf("Verdict = %+v, want no skip, Head %s and a RunID", v, want)
	}
}

// Classification: behaviour. Fails if Gate without an open decision issue does not read the
// fingerprint of the last done run of this schedule, or counts an open, failed or other
// schedule's run: a failed run must measure again the next week.
func TestGateReadsLastDoneRunWithoutDecisionIssue(t *testing.T) {
	r := newRig(t)
	fp := r.fingerprint()
	t.Run("last done run has it", func(t *testing.T) {
		env := r.env()
		env.History = []runs.Row{doneRow(1, scheduled.Verdict{Head: "older"}), doneRow(2, scheduled.Verdict{Head: fp})}
		if v := gate(t, r, env); v.Skip == "" {
			t.Fatalf("Verdict = %+v, want a skip", v)
		}
	})
	t.Run("only failed, open or other runs have it", func(t *testing.T) {
		env := r.env()
		failed := doneRow(3, scheduled.Verdict{Head: fp})
		failed.Outcome = runs.Failed
		open := doneRow(4, scheduled.Verdict{Head: fp})
		open.Open, open.Outcome = true, ""
		other := doneRow(5, scheduled.Verdict{Head: fp})
		other.Schedule = "other"
		env.History = []runs.Row{doneRow(2, scheduled.Verdict{Head: "older"}), failed, open, other}
		if v := gate(t, r, env); v.Skip != "" || v.Head != fp {
			t.Fatalf("Verdict = %+v, want no skip and Head %s", v, fp)
		}
	})
	t.Run("no history", func(t *testing.T) {
		if v := gate(t, r, r.env()); v.Skip != "" || v.Head != fp {
			t.Fatalf("Verdict = %+v, want no skip and Head %s", v, fp)
		}
	})
}

// Classification: behaviour. Fails if the marker of an open decision issue with another
// fingerprint is overruled by an equal fingerprint in the history: the marker is the authority.
func TestGateMarkerWinsOverHistory(t *testing.T) {
	r := newRig(t)
	fp := r.fingerprint()
	r.decision(9, "other")
	env := r.env()
	env.History = []runs.Row{doneRow(1, scheduled.Verdict{Head: fp})}
	if v := gate(t, r, env); v.Skip != "" {
		t.Fatalf("Verdict = %+v, want no skip", v)
	}
}

// Classification: behaviour. Fails if a decision issue whose marker does not parse makes Gate
// skip: it carries no fingerprint, so the round must run and measure again.
func TestGateRunsOnMalformedMarker(t *testing.T) {
	r := newRig(t)
	r.issue(9, jobLogin, Name, `<!-- lighthouse: {"kind":"`+Name+`","fingerprint": -->`+"\n\nkandidaten", decisionLabel)
	fp := r.fingerprint()
	v := gate(t, r, r.env())
	if v.Skip != "" || v.Head != fp || v.RunID == "" {
		t.Fatalf("Verdict = %+v, want no skip, Head %s and a RunID", v, fp)
	}
}

// Classification: error path. Fails if Gate without a forge, without the decision label or on a
// forge error skips or runs instead of failing (the tick must keep the slot).
func TestGateErrors(t *testing.T) {
	r := newRig(t)
	noForge := r.env()
	noForge.Forge = nil
	noLabel := r.env()
	noLabel.Repo.Labels.NeedsSession = ""
	for name, env := range map[string]scheduled.Env{"no forge": noForge, "no label": noLabel} {
		if v, err := bind(t).Gate(context.Background(), env); err == nil {
			t.Errorf("%s: Gate = %+v, nil; want an error", name, v)
		}
	}
	for _, key := range []string{"GET /user", "GET /repos/o/r/issues"} {
		r := newRig(t)
		r.srv.Fail = map[string]int{key: 500}
		if v, err := bind(t).Gate(context.Background(), r.env()); err == nil {
			t.Errorf("%s: Gate = %+v, nil; want an error", key, v)
		}
	}
	if _, err := New().Gate(context.Background(), r.env()); err == nil {
		t.Error("the unconfigured job gated; want errUnbound")
	}
}

// Classification: behaviour. Fails if Launch hands the agent another toolset than the one of
// the params, or shares the slice with the config.
func TestLaunch(t *testing.T) {
	j := bind(t)
	p, err := j.Launch(scheduled.Verdict{RunID: "x"}, scheduled.Env{})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(p.Tools, j.cfg.tools) || p.MaxRuntime != j.cfg.maxRuntime || !strings.HasPrefix(p.Command, j.cfg.command) {
		t.Fatalf("plan = %+v, cfg = %+v", p, j.cfg)
	}
	p.Tools[0] = "Bash"
	if j.cfg.tools[0] == "Bash" {
		t.Error("Launch shares its Tools slice with the config")
	}
}

func TestRegistered(t *testing.T) {
	if j, ok := scheduled.Lookup(Name); !ok || j.Name() != Name {
		t.Fatalf("job %s is not registered", Name)
	}
}
