package history

import (
	"sort"
	"time"
)

// SessionFiles is one session: the main transcript and its subagent transcripts.
type SessionFiles struct {
	ID    string
	Paths []string
}

type AnalyzeOptions struct {
	Since   time.Time
	Sources bool
}

// detectors lists the detectors of a run; tasks add theirs here.
func detectors(env Env) []Detector {
	return []Detector{newTrunk(env), newWorkTracking(), newMemory(env), newShell(), newHooks(env), newWorktrees(env)}
}

// newDetectors is a variable so tests can plug in their own.
var newDetectors = detectors

type keyed struct {
	rec Record
	key time.Time
}

// spanTracker keeps the first and last timestamp seen over all records.
type spanTracker struct{ first, last time.Time }

func (t *spanTracker) note(ts time.Time) {
	if t.first.IsZero() || ts.Before(t.first) {
		t.first = ts
	}
	if ts.After(t.last) {
		t.last = ts
	}
}

// readSession reads every file of one session into records keyed by the running maximum
// timestamp, in file order; it adds the skipped lines to rep and notes timestamps in span.
func readSession(s SessionFiles, o AnalyzeOptions, rep *Report, span *spanTracker) []keyed {
	var recs []keyed
	for _, p := range s.Paths {
		var run time.Time
		n, err := ReadFile(p, o.Since, func(r Record) {
			if ts, ok := parseTime(r.Timestamp); ok {
				if ts.After(run) {
					run = ts
				}
				span.note(ts)
			}
			recs = append(recs, keyed{r, run})
		})
		rep.SkippedLines += n
		if err != nil {
			rep.SkippedLines++
		}
	}
	sort.SliceStable(recs, func(i, j int) bool { return recs[i].key.Before(recs[j].key) })
	return recs
}

// finishDetectors collects the finding of every detector into rep.
func finishDetectors(dets []Detector, env Env, o AnalyzeOptions, rep *Report) {
	for _, d := range dets {
		f := d.Finish(env)
		if rep.Sessions == 0 {
			f.Status = "no_data"
		}
		if !o.Sources {
			f.Sources = nil
		}
		rep.Findings = append(rep.Findings, f)
	}
}

// levelCounts gathers the counts the level rule needs from the chain and the detectors.
func levelCounts(chain *chainTracker, dets []Detector, sessions int) Counts {
	c := Counts{Chain: chain.chainCounts, Sessions: sessions}
	for _, d := range dets {
		switch v := d.(type) {
		case *trunk:
			c.TrunkPushes, c.KnownPushes = v.Counts()
		case *workTracking:
			c.PRs = v.PRs()
		}
	}
	return c
}

// Analyze feeds every record of every session, in timestamp order per session, to the
// detectors and builds the report.
func Analyze(files []SessionFiles, env Env, o AnalyzeOptions) Report {
	rep := Report{Schema: 1, Sessions: len(files), Findings: []Finding{}}
	dets := newDetectors(env)
	chain := newChainTracker()
	var span spanTracker
	for _, s := range files {
		for _, k := range readSession(s, o, &rep, &span) {
			chain.add(k.rec, s.ID)
			for _, d := range dets {
				d.Add(k.rec)
			}
		}
	}
	if !span.first.IsZero() {
		rep.Span = Span{First: span.first.UTC().Format("2006-01-02"), Last: span.last.UTC().Format("2006-01-02")}
	}
	finishDetectors(dets, env, o, &rep)
	rep.Level = decideLevel(levelCounts(chain, dets, rep.Sessions))
	return rep
}
