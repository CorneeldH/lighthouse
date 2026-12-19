package reflect

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/runs"
	"github.com/CorneeldH/lighthouse/internal/scheduled"
)

// Classification: io (real git with a bare origin, the real forge client against the fake GitHub
// of forgetest, a real database). The regression surface is what Check accepts: the one changed
// path, the format, the destination, the finding ids against the database (repo, lookback, new,
// trajectories) and the decisions of the live reflect issues. Its authority is the work tree, the
// forge and the database, never the corpus. Each test names the production change that makes it
// fail.

const (
	tNew      = recent                 // since newFrom (now - 14 days)
	tKnown    = "2026-10-01T10:00:00Z" // in the lookback, not new
	tTooOld   = "2026-08-01T10:00:00Z" // before the lookback (now - 90 days)
	otherRepo = "o/other"
	destHook  = "hook"
	lessonKey = "les-a"
	goneID    = "rr:gone"
	openNr    = 7
	closedNr  = 5
)

// checkRig is a rig started through Gate and Stage, with the open run row of the round in its
// history.
type checkRig struct {
	*rig
	j      *Job
	env    scheduled.Env
	trajOf map[string]int64
	corpus []byte
}

func newCheckRig(t *testing.T) *checkRig { return seededCheckRig(t, func(*checkRig) {}) }

// seededCheckRig is a checkRig whose seed runs before Gate and Stage, so the corpus sees what it
// adds; the corpus Stage wrote is kept in corpus.
func seededCheckRig(t *testing.T, seed func(*checkRig)) *checkRig {
	t.Helper()
	r := newRig(t)
	r.headings()
	j := bind(t, three)
	c := &checkRig{rig: r, j: j, trajOf: map[string]int64{}}
	c.finding("rr:1", "o/r#1", tNew)
	c.finding("rr:2", "o/r#2", tKnown)
	c.finding("rr:3", "o/r#3", tKnown)
	seed(c)
	env, v, _ := start(t, r, j)
	b, err := os.ReadFile(filepath.Join(env.Dir, filepath.FromSlash(corpusRel)))
	if err != nil {
		t.Fatal(err)
	}
	c.corpus = b
	// Cleanup removes the corpus first, then misses the result the test writes later.
	_ = j.Cleanup(context.Background(), env, env.Dir)
	env.Repo.Language = "nl"
	env.History = append(env.History, runs.Row{ID: 1, Schedule: Name, Open: true, Verdict: scheduled.Record{Verdict: v}.Encode()})
	c.env = env
	return c
}

// finding inserts a finding of trajectory repo#issue recorded at, with a readable record.
func (c *checkRig) finding(id, traj, at string) {
	c.t.Helper()
	tid, ok := c.trajOf[traj]
	if !ok {
		repo, issue, _ := strings.Cut(traj, "#")
		n := 0
		for _, d := range issue {
			n = n*10 + int(d-'0')
		}
		tid = trajectory(c.t, c.db, repo, n)
		c.trajOf[traj] = tid
	}
	insertFinding(c.t, c.db, fRow{id: id, comp: compPR, key: "f1", recorded: at, path: roborevRecord(c.t, "problem of "+id), traj: tid})
}

func (c *checkRig) write(body string) { put(c.t, c.env.Dir, resultRel, body) }

func (c *checkRig) check() error { return c.j.Check(context.Background(), c.env, c.env.Dir) }

func (c *checkRig) fails(want string) {
	c.t.Helper()
	err := c.check()
	if err == nil || !strings.Contains(err.Error(), want) {
		c.t.Fatalf("Check = %v, want an error containing %q", err, want)
	}
}

func (c *checkRig) passes() Result {
	c.t.Helper()
	res, err := c.j.verify(context.Background(), c.env, c.env.Dir)
	if err != nil {
		c.t.Fatalf("Check = %v, want nil", err)
	}
	return res
}

// decisionIssue seeds a reflect issue by the token's login whose content follows the marker.
func (c *checkRig) decisionIssue(n int, state, content string) {
	m := scheduled.Marker{Kind: Name, Version: 1, Run: "reflect-old", Base: "b", First: "2026-08-01", Scans: 1, Until: "2026-10-01"}
	is := map[string]any{"number": n, "title": Name, "state": state, "body": m.String() + "\n\n\n" + content,
		"labels": []any{map[string]any{"name": needsLabel}}, "created_at": "2026-10-01T05:00:00Z", "user": map[string]any{"login": jobLogin}}
	if state == stateClosed {
		is["closed_at"] = "2026-10-02T05:00:00Z"
	}
	c.srv.Issues[n] = is
}

const stateClosed = "closed"

// box is the checkbox line of a block.
func box(rejected bool) string {
	if rejected {
		return "- [x] Afgewezen" // lighthouse: allow-language
	}
	return "- [ ] Afgewezen" // lighthouse: allow-language
}

// lesson is one lesson block; an empty dest leaves the destination line out.
func lesson(key, dest string, rejected bool, ids ...string) string {
	b := "### Les " + key + " (`" + key + "`)\n\n" // lighthouse: allow-language
	if dest != "" {
		b += "Bestemming: " + dest + "\n" // lighthouse: allow-language
	}
	return b + "Voor: bouwer\nPlek: AGENTS.md\nBevindingen: " + strings.Join(ids, ", ") + // lighthouse: allow-language
		"\nVoorstel: een regel.\n\n" + box(rejected) + "\n\n" // lighthouse: allow-language
}

func candidateBlock(key string, rejected bool) string {
	return "### Kandidaat " + key + " (`" + key + "`)\n\nWat terugkomt.\n\n" + box(rejected) + "\n\n" // lighthouse: allow-language
}

// doc is a result file around candidate and lesson blocks.
func doc(candidates, lessons string) string {
	return "# Reflect\n\n## Skill-kandidaten\n\n" + candidates + "## Lessen\n\n" + lessons // lighthouse: allow-language
}

func valid(key string) string { return lesson(key, destHook, false, "rr:1", "rr:2", "rr:3") }

func TestCheckAcceptsValidLesson(t *testing.T) {
	// Fails if Check refuses a lesson with one destination and three ids of this repo from three
	// trajectories, one of them new.
	c := newCheckRig(t)
	c.write(doc(candidateBlock("k", false), valid(lessonKey)))
	res := c.passes()
	if len(res.Lessons) != 1 || res.Lessons[0].Destination != destHook || len(res.Candidates) != 1 {
		t.Errorf("result = %+v, want one lesson to hook and one candidate", res)
	}
}

func TestCheckRejectsNoDestination(t *testing.T) {
	// Fails if a lesson without a destination line passes.
	c := newCheckRig(t)
	c.write(doc("", lesson(lessonKey, "", false, "rr:1", "rr:2", "rr:3")))
	c.fails("no destination")
}

func TestCheckRejectsTwoDestinations(t *testing.T) {
	// Fails if a lesson names two destinations in one line, or in two lines, and passes.
	c := newCheckRig(t)
	c.write(doc("", lesson(lessonKey, "hook, instructie", false, "rr:1", "rr:2", "rr:3"))) // lighthouse: allow-language
	c.fails("2 destinations")
	c.write(doc("", strings.Replace(valid(lessonKey), "Voor:", "Bestemming: area-doc\nVoor:", 1))) // lighthouse: allow-language
	c.fails("2 destinations")
}

func TestCheckRejectsUnknownDestination(t *testing.T) {
	// Fails if a destination outside the four passes.
	c := newCheckRig(t)
	c.write(doc("", lesson(lessonKey, "skill", false, "rr:1", "rr:2", "rr:3")))
	c.fails("not one of")
}

func TestCheckRejectsUnknownID(t *testing.T) {
	// Fails if Check does not look every id up in the database.
	c := newCheckRig(t)
	c.write(doc("", lesson(lessonKey, destHook, false, "rr:1", "rr:2", "rr:3", "rr:nope")))
	c.fails("rr:nope does not exist")
}

func TestCheckRejectsTooFewTrajectories(t *testing.T) {
	// Fails if Check counts ids instead of distinct trajectories: three ids from two trajectories
	// at min_trajectories 3.
	c := newCheckRig(t)
	c.finding("rr:2b", "o/r#2", tKnown)
	c.write(doc("", lesson(lessonKey, destHook, false, "rr:1", "rr:2", "rr:2b")))
	c.fails("2 trajectories")
}

func TestCheckRejectsOtherRepoID(t *testing.T) {
	// Fails if a finding of another repo in the same database counts (focus 8).
	c := newCheckRig(t)
	c.finding("rr:x", otherRepo+"#9", tNew)
	c.write(doc("", lesson(lessonKey, destHook, false, "rr:1", "rr:2", "rr:3", "rr:x")))
	c.fails("another repo")
}

func TestCheckRejectsOutsideLookback(t *testing.T) {
	// Fails if Check does not hold the ids to the lookback of the window the gate recorded.
	c := newCheckRig(t)
	c.finding("rr:4", "o/r#4", tTooOld)
	c.write(doc("", lesson(lessonKey, destHook, false, "rr:1", "rr:2", "rr:4")))
	c.fails("outside the lookback")
}

func TestCheckRejectsNoNewID(t *testing.T) {
	// Fails if a lesson of old findings only passes: it would have been one in an earlier round.
	c := newCheckRig(t)
	c.finding("rr:4", "o/r#4", tKnown)
	c.write(doc("", lesson(lessonKey, destHook, false, "rr:2", "rr:3", "rr:4")))
	c.fails("no new finding")
}

func TestCheckReadsTheWindowOfTheGate(t *testing.T) {
	// Fails if Check recomputes the window with a later Now instead of reading the run row: 30
	// days later rr:1 is no longer new under a recomputed window, it stays new only in the
	// recorded one. Without a window in the row Check refuses rather than recompute.
	c := newCheckRig(t)
	c.write(doc("", valid(lessonKey)))
	c.env.Now = c.env.Now.AddDate(0, 0, 30)
	c.passes()
	c.env.History = []runs.Row{{ID: 1, Schedule: Name, Open: true, Verdict: scheduled.Record{}.Encode()}}
	c.fails("no window")
}

func TestCheckRejectsOtherChangedPath(t *testing.T) {
	// Fails if Check lets a second changed path through, or a result elsewhere than the root.
	c := newCheckRig(t)
	c.write(doc("", valid(lessonKey)))
	put(t, c.env.Dir, "README.md", "changed\n")
	c.fails("want exactly one file")
}

func TestCheckRejectsSecret(t *testing.T) {
	// Fails if Check does not run the secret scan on the result, or repeats the secret.
	c := newCheckRig(t)
	key := "AKIA" + strings.Repeat("Q", 16)
	c.write(doc("", strings.Replace(valid(lessonKey), "een regel.", "sleutel "+key, 1))) // lighthouse: allow-language
	c.fails("AWS access key")
	if err := c.check(); strings.Contains(err.Error(), key) {
		t.Error("the error carries the secret")
	}
}

func TestCheckRejectsTooLongBody(t *testing.T) {
	// Fails if Check does not measure the body of the decision issue, marker included.
	c := newCheckRig(t)
	base := doc("", valid(lessonKey))
	pad := strings.Repeat("é", maxBody-len([]rune(base))-20)
	c.write(strings.Replace(base, "een regel.", pad, 1)) // lighthouse: allow-language
	c.fails("60000")
}

func TestCheckRejectsMissingResult(t *testing.T) {
	// Fails if Check passes a run that wrote nothing, or does not name the file.
	c := newCheckRig(t)
	c.fails(resultRel)
}

func TestCheckCarriedLessonOnlyChecksKeyAndTick(t *testing.T) {
	// Fails if a lesson carried from the open issue is held to the rules of a new one (its ids
	// come from the issue, they may be old), or if its tick may be lost.
	c := newCheckRig(t)
	c.finding("rr:old", "o/r#8", tTooOld)
	c.decisionIssue(openNr, "open", doc("", lesson(lessonKey, destHook, true, "rr:old")))
	c.write(doc("", lesson(lessonKey, destHook, true, "rr:unknown")))
	res := c.passes()
	if l := res.Lessons[0]; !l.Rejected || strings.Join(l.IDs, ",") != "rr:old" || l.Note != "" {
		t.Errorf("lesson = %+v, want ticked with the ids of the issue and no note", l)
	}
	if !strings.Contains(res.Body, "Bevindingen: rr:old\n") || strings.Contains(res.Body, "rr:unknown") { // lighthouse: allow-language
		t.Errorf("body = %q, want the ids of the issue on the findings line", res.Body)
	}
	c.write(doc("", lesson(lessonKey, destHook, false, "rr:old")))
	c.fails("rejected in #7")
}

func TestCheckCarriedLessonMissingIDGetsNote(t *testing.T) {
	// Focus 5: an id of a carried lesson that is no longer in findings is a note, no error, and
	// the tick stays. Fails if Check refuses it, drops the tick, or words the note otherwise.
	c := newCheckRig(t)
	c.decisionIssue(openNr, "open", doc("", lesson(lessonKey, destHook, true, "rr:1", goneID)))
	c.write(doc("", lesson(lessonKey, destHook, true, "rr:1", goneID)))
	res := c.passes()
	note := "(bevinding " + goneID + " niet meer in findings)" // lighthouse: allow-language
	if l := res.Lessons[0]; l.Note != note || !l.Rejected {
		t.Errorf("lesson = %+v, want note %q and the tick kept", l, note)
	}
	if !strings.Contains(res.Body, note) || !strings.Contains(res.Body, box(true)) {
		t.Errorf("body = %q, want the note and the tick", res.Body)
	}
}

func TestCheckCarriedLessonOtherRepoIDGetsNote(t *testing.T) {
	// Fails if a carried id that exists only in another repo's findings counts as present: this
	// repo has no such finding any more, so it gets the same note as one that is gone.
	const elsewhere = "rr:elsewhere"
	c := newCheckRig(t)
	c.finding(elsewhere, otherRepo+"#1", tKnown)
	c.decisionIssue(openNr, "open", doc("", lesson(lessonKey, destHook, false, "rr:1", elsewhere)))
	c.write(doc("", lesson(lessonKey, destHook, false, "rr:1", elsewhere)))
	if l := c.passes().Lessons[0]; l.Note != "(bevinding "+elsewhere+" niet meer in findings)" { // lighthouse: allow-language
		t.Errorf("lesson = %+v, want the note for %s", l, elsewhere)
	}
}

func TestCheckRejectedLessonNotReintroducedWithoutEvidence(t *testing.T) {
	// Fails if a lesson that was rejected or became an issue (`→ #<nr>`) in the last closed
	// reflect issue returns as a new lesson without new evidence, or if new evidence is refused.
	c := newCheckRig(t)
	moved := strings.Replace(valid("les-b"), "Voorstel:", "→ #42\nVoorstel:", 1) // lighthouse: allow-language
	c.decisionIssue(closedNr, stateClosed, doc("", lesson(lessonKey, destHook, true, "rr:2")+moved))
	c.write(doc("", valid(lessonKey)))
	c.fails("rejected in #5")
	c.write(doc("", valid("les-b")))
	c.fails("→ #42 in #5")
	again := "Eerder afgewezen, opnieuw omdat rr:1 nieuw is.\n\n" // lighthouse: allow-language
	c.write(doc("", strings.Replace(valid(lessonKey), "Voor:", again+"Voor:", 1)))
	c.passes()
}

func TestCheckKeepsTicksOfTheOpenIssue(t *testing.T) {
	// Fails if a candidate ticked in the open issue may lose its tick or disappear, or a lesson
	// may lose its `→ #<nr>`.
	c := newCheckRig(t)
	moved := strings.Replace(valid(lessonKey), "Voorstel:", "→ #42\nVoorstel:", 1) // lighthouse: allow-language
	c.decisionIssue(openNr, "open", doc(candidateBlock("k", true), moved))
	c.write(doc(candidateBlock("k", false), moved))
	c.fails("candidate `k` is rejected in #7")
	c.write(doc(candidateBlock("k", true), valid(lessonKey)))
	c.fails("→ #42 in #7")
	c.write(doc(candidateBlock("k", true), moved))
	c.passes()
}

func TestCheckRejectsUnknownFor(t *testing.T) {
	// Fails if a lesson for anyone but the builder or the reviewer passes.
	c := newCheckRig(t)
	c.write(doc("", strings.Replace(valid(lessonKey), "Voor: bouwer", "Voor: mens", 1))) // lighthouse: allow-language
	c.fails("is not one of")
}

func TestCheckRejectsMissingFor(t *testing.T) {
	// Fails if a lesson without a `Voor:` line passes.
	c := newCheckRig(t)
	c.write(doc("", strings.Replace(valid(lessonKey), "Voor: bouwer\n", "", 1))) // lighthouse: allow-language
	c.fails("no audience")
}

func TestCheckRejectsAfterUntil(t *testing.T) {
	// Fails if Check lets a finding recorded after the end of the recorded window count.
	c := newCheckRig(t)
	c.finding("rr:late", "o/r#4", "2026-11-20T10:00:00Z")
	c.write(doc("", lesson(lessonKey, destHook, false, "rr:1", "rr:2", "rr:late")))
	c.fails("rr:late is outside the lookback")
}

func TestCheckRejectsEmptyNewEvidence(t *testing.T) {
	// Fails if the evidence phrase without a reason lets a decided lesson return.
	c := newCheckRig(t)
	c.decisionIssue(closedNr, stateClosed, doc("", lesson(lessonKey, destHook, true, "rr:2")))
	c.write(doc("", strings.Replace(valid(lessonKey), "Voor:", "Eerder afgewezen, opnieuw omdat …\nVoor:", 1))) // lighthouse: allow-language
	c.fails("rejected in #5")
}

func TestStageCarriesTheLiveIssuesAndTheCitedFindings(t *testing.T) {
	// Fails if the corpus lacks the open or the last closed reflect issue with its body (the
	// skill would not see the tick it must keep), or loses a finding a lesson of the open issue
	// cites because it is older than the lookback; and if a result that keeps that tick fails.
	ticked := lesson(lessonKey, destHook, true, "rr:old")
	c := seededCheckRig(t, func(c *checkRig) {
		c.finding("rr:old", "o/r#8", tTooOld)
		c.decisionIssue(openNr, "open", doc("", ticked))
		c.decisionIssue(closedNr, stateClosed, doc("", ""))
	})
	var got corpusFile
	if err := json.Unmarshal(c.corpus, &got); err != nil {
		t.Fatalf("corpus: %v\n%s", err, c.corpus)
	}
	if got.OpenIssue == nil || got.OpenIssue.Number != openNr || !strings.Contains(got.OpenIssue.Body, ticked) {
		t.Errorf("open_issue = %+v, want #%d with the ticked lesson", got.OpenIssue, openNr)
	}
	if got.LastClosedIssue == nil || got.LastClosedIssue.Number != closedNr {
		t.Errorf("last_closed_issue = %+v, want #%d", got.LastClosedIssue, closedNr)
	}
	wantOnlyFirstOutside(t, got.Findings, "rr:old")
	c.write(doc("", ticked))
	c.passes()
}

// wantOnlyFirstOutside asserts that fs starts with id, marked outside the window and not new, and
// that no other finding carries that mark.
func wantOnlyFirstOutside(t *testing.T, fs []Finding, id string) {
	t.Helper()
	if len(fs) == 0 || fs[0].ID != id || !fs[0].OutsideWindow || fs[0].New {
		t.Fatalf("findings = %+v, want %s first, marked outside the window and not new", fs, id)
	}
	for _, f := range fs[1:] {
		if f.OutsideWindow {
			t.Errorf("finding %s is marked outside the window, want only %s", f.ID, id)
		}
	}
}

func TestStageBoundsTheFindingsByTheRecordedUntil(t *testing.T) {
	// Fails if Stage reads findings past the until the gate recorded (one indexed between Gate and
	// Stage would reach the corpus as new, and Check would fail the run that cites it), or ends the
	// corpus window at Now instead of that until.
	r := newRig(t)
	j := bind(t, three)
	for i := range 3 {
		r.session(fmt.Sprintf("s%d", i), 1, "p")
	}
	env := r.env()
	v, err := j.Gate(context.Background(), env)
	if err != nil || v.Skip != "" {
		t.Fatalf("Gate = %+v, %v", v, err)
	}
	v.Window.Until = "2026-11-10T00:00:00Z"
	c := &checkRig{rig: r, trajOf: map[string]int64{}}
	c.finding("rr:in", "o/r#1", "2026-11-09T10:00:00Z")
	c.finding("rr:late", "o/r#2", "2026-11-12T10:00:00Z")
	env.Dir = filepath.Join(r.root, "work")
	gitIn(t, r.repo, "worktree", "add", "-q", "-b", e2eBranch, env.Dir, "origin/main")
	if err := j.Stage(context.Background(), env, v); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(env.Dir, filepath.FromSlash(corpusRel)))
	if err != nil {
		t.Fatal(err)
	}
	var got corpusFile
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatalf("corpus: %v\n%s", err, b)
	}
	if len(got.Findings) != 1 || got.Findings[0].ID != "rr:in" || got.Window["to"] != "2026-11-10" {
		t.Errorf("findings = %+v, window = %v; want only rr:in and the window ending on 2026-11-10", got.Findings, got.Window)
	}
}
