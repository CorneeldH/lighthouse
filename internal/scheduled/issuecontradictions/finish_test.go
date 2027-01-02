package issuecontradictions

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/runs"
	"github.com/CorneeldH/lighthouse/internal/scheduled"
)

// Classification: io, as check_test.go. The regression surface is what Finish posts (one
// decision issue, created or updated, and nothing on the routes that must not post), which
// candidates come back after a rejection, and the fingerprint the next Gate reads.

const (
	extraLabel = "2-area:core"
	// decisionNr is the number of a seeded open decision issue.
	decisionNr = 9
	rejectedOn = "- [x] " + checkboxLabel
)

func bindLabels(t *testing.T) *Job {
	t.Helper()
	j, err := scheduled.Bind(New(), repoconfig.Schedule{Name: Name, Job: Name, Params: map[string]any{keyLabels: []any{extraLabel}}})
	if err != nil {
		t.Fatalf("Bind: %v", err)
	}
	return j.(*Job)
}

// finishRun runs Finish of run testRun with fingerprint head and fails the test on an error.
func finishRun(t *testing.T, r *rig, dir, head string) {
	t.Helper()
	if err := bindLabels(t).Finish(context.Background(), stageEnv(r, dir, testRun), dir, scheduled.Verdict{RunID: testRun, Head: head}); err != nil {
		t.Fatalf("Finish: %v", err)
	}
	if exists(t, dir+"/"+resultPath) {
		t.Error("Finish left the result file behind")
	}
}

// writes are "METHOD path" of every write the forge got.
func writes(r *rig) []string {
	var out []string
	for _, p := range r.srv.Posts {
		out = append(out, p.Method+" "+p.Path)
	}
	return out
}

// currentFingerprints are the IssueFingerprint of the issues ns as the forge has them now.
func currentFingerprints(t *testing.T, r *rig, ns ...int) map[int]string {
	t.Helper()
	out := map[int]string{}
	for _, n := range ns {
		is, err := r.env().Forge.Issue(context.Background(), n)
		if err != nil {
			t.Fatal(err)
		}
		out[n] = IssueFingerprint(is)
	}
	return out
}

// seedRejected seeds the open decision issue with c published and its box ticked.
func seedRejected(t *testing.T, r *rig, c candidate) {
	t.Helper()
	content, _ := compose(result{Candidates: []candidate{c}}, "", currentFingerprints(t, r, 1, 2))
	content = strings.Replace(content, checkboxOpen, rejectedOn, 1)
	m := scheduled.Marker{Kind: Name, Version: 1, Run: "contradictions-20261221T0700", First: "2026-12-21", Scans: 1, Fingerprint: "old"}
	r.issue(decisionNr, jobLogin, Name, m.String()+"\n\n\n"+content, decisionLabel)
}

func bodyOf(t *testing.T, r *rig, n int) string {
	t.Helper()
	return fmt.Sprint(r.srv.Issues[n][fieldBody])
}

// decisionIssues are the numbers of the issues that carry a marker of this job.
func decisionIssues(r *rig) []int {
	var out []int
	for n, it := range r.srv.Issues {
		if isDecisionIssue(forge.Issue{Body: fmt.Sprint(it[fieldBody])}) {
			out = append(out, n)
		}
	}
	slices.Sort(out)
	return out
}

// Classification: behaviour. Fails if Finish creates a decision issue for a round without
// candidates, or if the next Gate then runs again on the same issues: the fingerprint of the
// round must be in the Head of the done run.
func TestFinishNoCandidatesCreatesNothingAndNextGateSkips(t *testing.T) {
	r := newRig(t)
	dir := workRepo(t)
	v := gate(t, r, r.env())
	writeResult(t, dir)
	if err := check(t, r, dir); err != nil {
		t.Fatalf("Check: %v", err)
	}
	finishRun(t, r, dir, v.Head)
	if got := writes(r); len(got) != 0 {
		t.Fatalf("writes = %v, want none", got)
	}
	env := r.env()
	env.History = []runs.Row{doneRow(1, scheduled.Verdict{RunID: testRun, Head: v.Head})}
	if next := gate(t, r, env); next.Skip == "" {
		t.Fatalf("next Gate = %+v, want a skip", next)
	}
}

// Classification: behaviour. Fails if several candidates give more than one decision issue, drop
// the label of the repo or of the params, leave a candidate out, write another fingerprint than
// the one Gate measured, or a machine block without the fingerprints of the named issues.
func TestFinishManyCandidatesOneIssue(t *testing.T) {
	r := newRig(t)
	r.issue(3, "someone", "drie", "body drie")
	dir := workRepo(t)
	v := gate(t, r, r.env())
	a, b := cand(typeOpposite, q(1, "body een"), q(2, "twee")), cand(typeDuplicate, q(3, "drie"), q(1, "een"))
	writeResult(t, dir, a, b)
	finishRun(t, r, dir, v.Head)
	if got := writes(r); !slices.Equal(got, []string{"POST /repos/o/r/issues"}) {
		t.Fatalf("writes = %v, want one issue create", got)
	}
	n := decisionIssues(r)[0]
	assertPublished(t, r, n, v.Head)
	if next, err := bind(t).Gate(context.Background(), r.env()); err != nil || next.Skip == "" {
		t.Errorf("next Gate = %+v, %v; want a skip on the marker", next, err)
	}
}

// assertPublished checks decision issue n of TestFinishManyCandidatesOneIssue: marker, labels,
// both candidates and the machine block.
func assertPublished(t *testing.T, r *rig, n int, head string) {
	t.Helper()
	body := bodyOf(t, r, n)
	if m, _ := scheduled.ParseMarker(body); m.Fingerprint != head || m.Run != testRun {
		t.Errorf("marker = %+v, want fingerprint %s and run %s", m, head, testRun)
	}
	if got := fmt.Sprint(r.srv.Issues[n]["labels"]); !strings.Contains(got, decisionLabel) || !strings.Contains(got, extraLabel) {
		t.Errorf("labels = %s, want %s and %s", got, decisionLabel, extraLabel)
	}
	if strings.Count(body, checkboxOpen) != 2 || !strings.Contains(body, "`1,2|opposite`") || !strings.Contains(body, "`1,3|duplicate`") {
		t.Errorf("body does not hold both candidates with an open box:\n%s", body)
	}
	assertMachineBlock(t, r, body)
}

// assertMachineBlock checks that the machine block of body holds the fingerprints of the issues
// of both candidates of TestFinishManyCandidatesOneIssue.
func assertMachineBlock(t *testing.T, r *rig, body string) {
	t.Helper()
	fps := parseFingerprints(body)
	want := currentFingerprints(t, r, 1, 2, 3)
	if fps["1,2|opposite"][2] != want[2] || fps["1,3|duplicate"][3] != want[3] || len(fps) != 2 {
		t.Errorf("machine block = %v, want the fingerprints %v per candidate", fps, want)
	}
}

// rejectedRound seeds a ticked candidate 1,2|opposite, lets change alter the forge, runs Check and
// Finish on a result that reports it again (report) or not, and returns the new body.
func rejectedRound(t *testing.T, report bool, change func(r *rig)) string {
	t.Helper()
	r := newRig(t)
	c := cand(typeOpposite, q(1, "body een"), q(2, "twee"))
	seedRejected(t, r, c)
	change(r)
	dir := workRepo(t)
	if report {
		writeResult(t, dir, c)
	} else {
		writeResult(t, dir)
	}
	if err := check(t, r, dir); err != nil {
		t.Fatalf("Check: %v", err)
	}
	finishRun(t, r, dir, "new")
	want := []string{"POST /repos/o/r/issues/9/comments", "PATCH /repos/o/r/issues/9"}
	if got := writes(r); !slices.Equal(got, want) {
		t.Fatalf("writes = %v, want %v", got, want)
	}
	return bodyOf(t, r, decisionNr)
}

// Classification: behaviour. Fails if a rejected candidate whose issues did not change comes back
// with an open box, appears twice, loses its tick or its fingerprints, or makes Check fail when
// the model does not report it again (the model never sees the decision issue).
func TestRejectedUnchangedStaysRejected(t *testing.T) {
	for _, report := range []bool{true, false} {
		t.Run(fmt.Sprint("reported ", report), func(t *testing.T) {
			body := rejectedRound(t, report, func(*rig) {})
			if strings.Contains(body, checkboxOpen) || strings.Count(body, rejectedOn) != 1 || strings.Count(body, "`1,2|opposite`") != 1 {
				t.Fatalf("body = %s, want the candidate once and still rejected", body)
			}
			if len(parseFingerprints(body)["1,2|opposite"]) != 2 {
				t.Errorf("the machine block lost the fingerprints of the rejected candidate:\n%s", body)
			}
		})
	}
}

// Classification: behaviour. Fails if a rejected candidate does not come back, with an open box,
// after the title of one of its issues changed.
func TestRejectedComesBackAfterTitleChange(t *testing.T) {
	body := rejectedRound(t, true, func(r *rig) { r.srv.Issues[2]["title"] = "twee, herschreven tot twee" })
	if strings.Contains(body, rejectedOn) || strings.Count(body, checkboxOpen) != 1 {
		t.Fatalf("body = %s, want the candidate back with an open box", body)
	}
}

// Classification: behaviour. Fails if a new comment alone on an issue of a rejected candidate
// brings it back: the fingerprint of an issue leaves comments out.
func TestRejectedStaysAfterNewComment(t *testing.T) {
	body := rejectedRound(t, true, func(r *rig) {
		r.comment(2, "toch wel")
	})
	if strings.Contains(body, checkboxOpen) || strings.Count(body, rejectedOn) != 1 {
		t.Fatalf("body = %s, want the candidate still rejected", body)
	}
}

// Classification: behaviour. Fails if Finish posts again for a run the open decision issue
// already carries (a repeated Postcheck), or runs on the unconfigured job.
func TestFinishSameRunPostsNothing(t *testing.T) {
	r := newRig(t)
	m := scheduled.Marker{Kind: Name, Version: 1, Run: testRun, First: "2026-12-28", Scans: 1}
	r.issue(decisionNr, jobLogin, Name, m.String()+"\n\n\n"+noneLine, decisionLabel)
	dir := workRepo(t)
	writeResult(t, dir, cand(typeOpposite, q(1, "een"), q(2, "twee")))
	finishRun(t, r, dir, "x")
	if got := writes(r); len(got) != 0 {
		t.Fatalf("writes = %v, want none", got)
	}
	if err := New().Finish(context.Background(), r.env(), dir, scheduled.Verdict{RunID: testRun}); err == nil {
		t.Error("the unconfigured job finished; want errUnbound")
	}
}

// Classification: security boundary (read only). Fails if any step of two whole rounds writes to
// the forge anywhere but the decision issue: an edit, label, relation or status change of a
// controlled issue, or a second decision issue.
func TestWholeCycleWritesOnlyTheDecisionIssue(t *testing.T) {
	r := newRig(t)
	dir := workRepo(t)
	j := bindLabels(t)
	round := func(now time.Time, cs ...candidate) {
		t.Helper()
		env := stageEnv(r, dir, runIDAt(now))
		env.Now = now
		ctx := context.Background()
		v, err := j.Gate(ctx, env)
		if err != nil || v.Skip != "" {
			t.Fatalf("Gate = %+v, %v; want a run", v, err)
		}
		if err := j.Stage(ctx, env, v); err != nil {
			t.Fatalf("Stage: %v", err)
		}
		writeResult(t, dir, cs...)
		for _, step := range []func() error{
			func() error { return j.Cleanup(ctx, env, dir) },
			func() error { return j.Check(ctx, env, dir) },
			func() error { return j.Finish(ctx, env, dir, v) },
		} {
			if err := step(); err != nil {
				t.Fatalf("round %s: %v", v.RunID, err)
			}
		}
	}
	now := r.env().Now
	round(now, cand(typeOpposite, q(1, "body een"), q(2, "twee")))
	decisions := decisionIssues(r)
	if len(decisions) != 1 {
		t.Fatalf("decision issues = %v, want one", decisions)
	}
	r.srv.Issues[1]["title"] = "een, herzien"
	round(now.AddDate(0, 0, 7), cand(typeDuplicate, q(1, "herzien"), q(2, "twee")))
	d := decisions[0]
	allowed := []string{"POST /repos/o/r/issues", fmt.Sprintf("POST /repos/o/r/issues/%d/comments", d), fmt.Sprintf("PATCH /repos/o/r/issues/%d", d)}
	got := writes(r)
	for _, w := range got {
		if !slices.Contains(allowed, w) {
			t.Errorf("write %s is not on the decision issue #%d", w, d)
		}
	}
	if !slices.Equal(got, allowed) {
		t.Errorf("writes = %v, want one create, one comment and one body update: %v", got, allowed)
	}
}

// Classification: behaviour. Fails if a ticked block without fingerprints in the machine block (a
// human edited it, or it predates the block) is carried as rejected: it would never come back.
func TestComposeDropsRejectedWithoutFingerprints(t *testing.T) {
	c := cand(typeOpposite, q(1, "een"), q(2, "twee"))
	live := strings.Replace(renderCandidate(c), checkboxOpen, rejectedOn, 1)
	content, fresh := compose(result{Candidates: []candidate{}}, live, map[int]string{1: "a", 2: "b"})
	if strings.Contains(content, c.key()) || fresh != 0 {
		t.Fatalf("content = %s, want the block without fingerprints dropped", content)
	}
}

// Classification: behaviour. Fails if an issue named only in the machine block of a rejected row,
// now deleted (404) or gone (410), fails Check and Finish every week instead of ending that row:
// it is not carried, and the decision issue is still updated.
func TestRejectedWithDeletedIssueIsDropped(t *testing.T) {
	for name, change := range map[string]func(r *rig){
		"404": func(r *rig) { delete(r.srv.Issues, 2) },
		"410": func(r *rig) { r.srv.Fail = map[string]int{"GET /repos/o/r/issues/2": 410} },
	} {
		t.Run(name, func(t *testing.T) {
			body := rejectedRound(t, false, change)
			if strings.Contains(body, "`1,2|opposite`") || !strings.Contains(body, noneLine) {
				t.Fatalf("body = %s, want the row with the deleted issue dropped", body)
			}
		})
	}
}
