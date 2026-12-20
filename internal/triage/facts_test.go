package triage

import (
	"regexp"
	"slices"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/routemark"
)

var testLabels = repoconfig.Labels{
	BlockedIssue: "3-blocked-issue", BlockedExternal: "3-blocked-external",
	NeedsSession: "3-needs-session", NeedsAction: "3-needs-action",
}

var testCfg = repoconfig.Triage{MilestonesOnly: true, WaitForNight: true, MaxForwarded: 5, MaxJudgments: 15}

// facts is a candidate that passes every rule.
func facts() Facts {
	return Facts{
		Number: 7, State: "open", Author: "someone", AuthorTrusted: true,
		Milestone: &forge.Milestone{Number: 1, Title: "M1", State: "open"},
	}
}

func trusted(body string) Comment { return Comment{ID: 1, Body: body, Trusted: true} }

func TestCandidate(t *testing.T) {
	closed := &forge.Milestone{Number: 1, State: "closed"}
	exclude := regexp.MustCompile("(ON-HOLD|TO-?DO|DONE)$")
	withExclude := testCfg
	withExclude.MilestoneTitleExclude = exclude
	offExclude := repoconfig.Triage{MilestoneTitleExclude: exclude}
	closedDone := &forge.Milestone{Number: 1, Title: "Foo - DONE", State: "closed"}
	titled := func(title string) func(*Facts) {
		return func(f *Facts) { f.Milestone = &forge.Milestone{Number: 1, Title: title, State: "open"} }
	}
	tests := []struct {
		name string
		mod  func(*Facts)
		cfg  repoconfig.Triage
		want Skip
	}{
		{"open milestone", func(*Facts) {}, testCfg, SkipNone},
		{"no milestone", func(f *Facts) { f.Milestone = nil }, testCfg, SkipMilestone},
		{"closed milestone", func(f *Facts) { f.Milestone = closed }, testCfg, SkipMilestone},
		{"no milestone, milestones_only off", func(f *Facts) { f.Milestone = nil }, repoconfig.Triage{}, SkipNone},
		{"closed milestone, milestones_only off", func(f *Facts) { f.Milestone = closed }, repoconfig.Triage{}, SkipNone},
		{"title ON-HOLD excluded", titled("Foo - ON-HOLD"), withExclude, SkipMilestone},
		{"title without suffix", titled("Foo"), withExclude, SkipNone},
		{"title DONE, milestones_only off", titled("Foo - DONE"), offExclude, SkipMilestone},
		{"closed milestone DONE, milestones_only off", func(f *Facts) { f.Milestone = closedDone }, offExclude, SkipMilestone},
		{"title TODO without dash", titled("nexus: x TODO"), withExclude, SkipMilestone},
		{"title lower case", titled("Foo - on-hold"), withExclude, SkipNone},
		{"no milestone, exclude, milestones_only off", func(f *Facts) { f.Milestone = nil }, offExclude, SkipNone},
		{"title ON-HOLD, no key", titled("Foo - ON-HOLD"), testCfg, SkipNone},
		{"closed issue", func(f *Facts) { f.State = "closed" }, testCfg, SkipMilestone},
		{"status empty", func(f *Facts) { f.Status = "" }, testCfg, SkipNone},
		{"status To do", func(f *Facts) { f.Status = "To do" }, testCfg, SkipNone},
		{"status In progress", func(f *Facts) { f.Status = "In progress" }, testCfg, SkipStatus},
		{"status Controller", func(f *Facts) { f.Status = "Controller" }, testCfg, SkipStatus},
		{"status On hold", func(f *Facts) { f.Status = "On hold" }, testCfg, SkipStatus},
		{"status unlisted", func(f *Facts) { f.Status = "unknown:d1" }, testCfg, SkipStatus},
		{"archived item", func(f *Facts) { f.Status, f.Archived = "To do", true }, testCfg, SkipArchived},
		{"lighthouse marker 4b", func(f *Facts) {
			f.Comments = []Comment{trusted(`<!-- lighthouse: {"kind":"triage","version":1,"gate":"4b"} -->`)}
		}, testCfg, SkipMarker},
		{"paia marker", func(f *Facts) {
			f.Comments = []Comment{trusted(`<!-- paia: {"soort":"triage","versie":1,"poort":"4b"} -->`)}
		}, testCfg, SkipMarker},
		{"paia-form lighthouse marker with a label3 stop", func(f *Facts) {
			f.Comments = []Comment{trusted(`<!-- lighthouse: {"kind":"triage","version":1,"gate":"4c","label3":"3-needs-session"} -->`)}
			f.Labels = []string{"3-needs-session"}
		}, testCfg, SkipMarker},
		{"stop marker with nothing left to hold", func(f *Facts) {
			f.Comments = []Comment{trusted(`<!-- lighthouse: {"kind":"triage","version":1,"gate":"4b","blockers":[],"label3":null} -->`)}
		}, testCfg, SkipNone},
		{"trusted handoff", func(f *Facts) { f.Comments = []Comment{trusted(handoff)} }, testCfg, SkipChain},
		{"foreign handoff", func(f *Facts) { f.Comments = []Comment{{ID: 1, Body: handoff}} }, testCfg, SkipNone},
		{"running work", func(f *Facts) { f.Work = []string{"PR #3"} }, testCfg, SkipWork},
		{"lapsed marker", func(f *Facts) {
			f.Comments = []Comment{trusted(`<!-- lighthouse: {"kind":"triage","version":1,"gate":"0","blockers":[114],"label":null} -->`)}
			f.Blockers = []forge.Blocker{{Issue: 114, State: "CLOSED"}}
		}, testCfg, SkipNone},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := facts()
			tt.mod(&f)
			if got := Candidate(f, tt.cfg, testLabels); got != tt.want {
				t.Errorf("Candidate = %q, want %q", got, tt.want)
			}
		})
	}
}

const handoff = "🤖 Handoff\nSkill: x\n\nbody"

func TestCandidateIgnoresUntrustedMarker(t *testing.T) {
	f := facts()
	f.Comments = []Comment{{ID: 1, Body: `<!-- lighthouse: {"kind":"triage","version":1,"gate":"4b"} -->`}}
	if got := Candidate(f, testCfg, testLabels); got != SkipNone {
		t.Errorf("Candidate = %q, want none", got)
	}
}

// A route marker written by start-issue carries no stop, so it never lapses: triage leaves the
// issue alone, also with an open blocker and a needs label: a stop-less marker never lapses.
func TestCandidateSkipsRouteMark(t *testing.T) {
	tests := []struct {
		name string
		mod  func(*Facts)
	}{
		{"open milestone", func(*Facts) {}},
		{"open blocker and needs label", func(f *Facts) {
			f.Blockers = []forge.Blocker{{Issue: 5, State: "OPEN"}}
			f.Labels = []string{"3-needs-session"}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := facts()
			f.Status = "To do"
			f.Comments = []Comment{trusted(routemark.Body(820, "4b", "nl"))}
			tt.mod(&f)
			if got := Candidate(f, testCfg, testLabels); got != SkipMarker {
				t.Errorf("Candidate = %q, want %q", got, SkipMarker)
			}
		})
	}
}

// An old gate-0 marker written for an open blocker no longer holds: the issue is a candidate again.
//
// Production change that turns it red: MarkerHolds without the gate-0 early return keeps the
// marker alive on the open blocker, so Candidate returns SkipMarker.
func TestCandidateOldGate0MarkerWithOpenBlocker(t *testing.T) {
	f := facts()
	f.Status = "To do"
	f.Blockers = []forge.Blocker{{Issue: 5, State: "OPEN"}}
	f.Comments = []Comment{trusted(`<!-- lighthouse: {"kind":"triage","version":1,"gate":"0","blockers":[5],"label":null} -->`)}
	if got := Candidate(f, testCfg, testLabels); got != SkipNone {
		t.Errorf("Candidate = %q, want %q", got, SkipNone)
	}
}

func TestLastMarkerNewestTrustedWins(t *testing.T) {
	cs := []Comment{
		trusted(`<!-- lighthouse: {"kind":"triage","version":1,"gate":"4b"} -->`),
		{ID: 2, Body: `<!-- lighthouse: {"kind":"triage","version":1,"gate":"2"} -->`},
		{ID: 3, Body: "plain", Trusted: true},
	}
	m, ok := LastMarker(cs)
	if !ok || m.Gate != "4b" {
		t.Errorf("LastMarker = %+v, %v; want gate 4b", m, ok)
	}
	cs = append(cs, trusted(`<!-- lighthouse: {"kind":"triage","version":1,"gate":"2"} -->`))
	if m, _ := LastMarker(cs); m.Gate != "2" {
		t.Errorf("newest gate = %q, want 2", m.Gate)
	}
}

// Production change that turns it red: MarkerHolds without the gate-0 early return keeps an old
// gate-0 marker alive on its open blocker (rows 1 and 2) or drops the lapsed/external label stops.
func TestMarkerHolds(t *testing.T) {
	const labelIssue, labelExternal = "3-blocked-issue", "3-blocked-external"
	withLabels := func(ls ...string) func(*Facts) { return func(f *Facts) { f.Labels = ls } }
	withBlockers := func(n int, state string, ls ...string) func(*Facts) {
		return func(f *Facts) {
			f.Blockers = []forge.Blocker{{Issue: n, State: state}}
			f.Labels = ls
		}
	}
	g0 := protocolMarker("0", []int{114}, "")
	tests := []struct {
		name string
		m    markerCase
		mod  func(*Facts)
		want bool
	}{
		{"old gate 0, blocker still open, now a fixed block", g0, withBlockers(114, "OPEN"), false},
		{"old gate 0 with blocked-issue, blocker still open", protocolMarker("0", []int{114}, labelIssue),
			withBlockers(114, "OPEN", labelIssue), false},
		{"gate 0 external label stays", protocolMarker("0", nil, labelExternal), withLabels(labelExternal), true},
		{"gate 0 lapsed: blocked-issue, blocker closed", protocolMarker("0", nil, labelIssue),
			withBlockers(114, "CLOSED", labelIssue), true},
		{"blocked 4b, blocker open", protocolMarker("4b", []int{114}, ""), withBlockers(114, "OPEN"), true},
		{"blocked 4b, blocker closed, blocked-issue stays", protocolMarker("4b", []int{114}, ""),
			withBlockers(114, "CLOSED", labelIssue), false},
		{"4c blocked, blocker closed, needs-session stays", protocolMarker("4c", []int{114}, "3-needs-session"), withBlockers(114, "CLOSED", "3-needs-session"), true},
		{"4c blocked, blocker closed, needs-session gone", protocolMarker("4c", []int{114}, "3-needs-session"), withBlockers(114, "CLOSED"), false},
		{"blocked 4a, one of two open", protocolMarker("4a", []int{114, 115}, ""),
			func(f *Facts) {
				f.Blockers = []forge.Blocker{{Issue: 114, State: "CLOSED"}, {Issue: 115, State: "OPEN"}}
			}, true},
		{"gate 0 blocker closed, no label", g0, withBlockers(114, "CLOSED"), false},
		{"gate 0 closed but label stays", protocolMarker("0", []int{114}, labelExternal),
			func(f *Facts) {
				f.Blockers = []forge.Blocker{{Issue: 114, State: "CLOSED"}}
				f.Labels = []string{labelExternal}
			}, true},
		{"invariant fixed", protocolMarker("invariant", nil, ""), func(f *Facts) { f.Labels = []string{"2-area:x"} }, false},
		{"invariant still broken", protocolMarker("invariant", nil, ""), func(f *Facts) { f.Labels = nil }, true},
		{"4c label stays", protocolMarker("4c", nil, "3-needs-session"), func(f *Facts) { f.Labels = []string{"3-needs-session"} }, true},
		{"4c label removed", protocolMarker("4c", nil, "3-needs-session"), func(f *Facts) { f.Labels = nil }, false},
		{"needs-action label stays", protocolMarker("4a", nil, "3-needs-action"), func(f *Facts) { f.Labels = []string{"3-needs-action"} }, true},
		{"needs-action label stays", protocolMarker("4a", nil, "3-needs-action"), func(f *Facts) { f.Labels = []string{"3-needs-action"} }, true},
		{"needs-action label removed", protocolMarker("4a", nil, "3-needs-action"), func(f *Facts) { f.Labels = nil }, false},
		{"needs-action label removed", protocolMarker("4a", nil, "3-needs-action"), func(f *Facts) { f.Labels = nil }, false},
		{"no stop", markerCase{Gate: "4b"}, func(f *Facts) {}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := facts()
			tt.mod(&f)
			if got := MarkerHolds(tt.m.marker(), f, areaLabels()); got != tt.want {
				t.Errorf("MarkerHolds = %v, want %v", got, tt.want)
			}
		})
	}
}

func areaLabels() repoconfig.Labels {
	l := testLabels
	l.AreaPrefix = "2-area:"
	return l
}

func TestChanged(t *testing.T) {
	base := func() Facts {
		f := facts()
		f.Status = "To do"
		f.Labels = []string{"a", "b"}
		f.Comments = []Comment{{ID: 1}}
		f.UpdatedAt = time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
		f.Work = []string{"PR #1"}
		return f
	}
	tests := []struct {
		name string
		mod  func(*Facts)
		want bool
	}{
		{"same", func(*Facts) {}, false},
		{"label order", func(f *Facts) { f.Labels = []string{"b", "a"} }, false},
		{"status", func(f *Facts) { f.Status = "Controller" }, true},
		{"label", func(f *Facts) { f.Labels = []string{"a", "c"} }, true},
		{"new comment", func(f *Facts) { f.Comments = append(f.Comments, Comment{ID: 2}) }, true},
		{"updated", func(f *Facts) { f.UpdatedAt = f.UpdatedAt.Add(time.Second) }, true},
		{"work", func(f *Facts) { f.Work = []string{"PR #2"} }, true},
		{"work added", func(f *Facts) { f.Work = append(f.Work, "run 3") }, true},
		{"state", func(f *Facts) { f.State = "closed" }, true},
		{"archived", func(f *Facts) { f.Archived = true }, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			after := base()
			tt.mod(&after)
			if got := Changed(base(), after); got != tt.want {
				t.Errorf("Changed = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestChangedDoesNotReorderInput(t *testing.T) {
	a, b := facts(), facts()
	a.Labels = []string{"b", "a"}
	Changed(a, b)
	if a.Labels[0] != "b" {
		t.Errorf("Changed sorted the caller's labels: %v", a.Labels)
	}
}

func TestSort(t *testing.T) {
	fs := []Facts{{Number: 3, Priority: "P2"}, {Number: 1}, {Number: 9, Priority: "P0"}, {Number: 4, Priority: "P0"}}
	Sort(fs)
	var got []int
	for _, f := range fs {
		got = append(got, f.Number)
	}
	// No priority sorts in the P1 band, so before P2 (#509).
	want := []int{4, 9, 1, 3}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("order = %v, want %v", got, want)
		}
	}
}

// Classification: contract. Fails when Sort drops the weight (band then number only) or sorts it
// ascending, or lets the weight beat the band.
func TestSortBandWeightNumber(t *testing.T) {
	fs := []Facts{
		{Number: 1, Priority: "P2", PrioWeight: 500},
		{Number: 2, PrioWeight: 99},
		{Number: 3, Priority: "P0", PrioWeight: 1},
		{Number: 5, PrioWeight: 7},
		{Number: 4, PrioWeight: 7},
	}
	Sort(fs)
	var got []int
	for _, f := range fs {
		got = append(got, f.Number)
	}
	want := []int{3, 2, 4, 5, 1}
	if !slices.Equal(got, want) {
		t.Fatalf("order = %v, want %v", got, want)
	}
}
