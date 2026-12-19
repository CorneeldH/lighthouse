package reflect

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/runs"
	"github.com/CorneeldH/lighthouse/internal/scheduled"
)

// Classification: io, as check_test.go, with the real Postcheck. The regression surface is what
// Finish posts (a new reflect issue with until in its marker, or one comment and one body update
// of the open one, and nothing on the routes that must not post), that the result file never
// reaches a commit, and what Cleanup lets through. Each test names the production change that
// makes it fail.

const (
	extraLabel = "2-area:core"
	issuePath  = "POST /repos/o/r/issues"
	reflectNL  = "reflect: Lessen en kandidaten" // lighthouse: allow-language
	bodyField  = "body"
)

// newFinishRig is a check rig whose job also carries params.labels.
func newFinishRig(t *testing.T) *checkRig {
	t.Helper()
	c := newCheckRig(t)
	c.j = bind(t, map[string]any{"min_sessions": int64(3), "labels": []any{extraLabel}})
	return c
}

// verdict is the verdict the gate recorded in the open run row.
func (c *checkRig) verdict() scheduled.Verdict {
	v, ok := openRecord(c.env)
	if !ok {
		c.t.Fatal("no open run row")
	}
	return v
}

func (c *checkRig) finish() error {
	return c.j.Finish(context.Background(), c.env, c.env.Dir, c.verdict())
}

// postcheck runs the real Postcheck on the work tree of the rig.
func (c *checkRig) postcheck() scheduled.PostcheckResult {
	c.t.Helper()
	start := gitIn(c.t, c.env.Dir, "rev-parse", "HEAD")
	res, err := scheduled.Postcheck(context.Background(), c.env.Run, c.j, c.env, c.verdict(), start, e2eBranch, bareRemote{c.origin})
	if err != nil {
		c.t.Fatalf("Postcheck: %v", err)
	}
	return res
}

func (c *checkRig) writes() []string {
	var out []string
	for _, p := range c.srv.Posts {
		out = append(out, p.Method+" "+p.Path)
	}
	return out
}

func (c *checkRig) liveBody(n int) string {
	c.t.Helper()
	is, err := c.env.Forge.Issue(context.Background(), n)
	if err != nil {
		c.t.Fatal(err)
	}
	return is.Body
}

func (c *checkRig) resultGone() {
	c.t.Helper()
	if _, err := os.Lstat(filepath.Join(c.env.Dir, resultRel)); !errors.Is(err, os.ErrNotExist) {
		c.t.Errorf("%s after Finish: %v, want gone", resultRel, err)
	}
}

// created is the one issue the forge holds that the rig did not seed.
func (c *checkRig) created() map[string]any {
	c.t.Helper()
	for n, is := range c.srv.Issues {
		if n != openNr && n != closedNr {
			return is
		}
	}
	c.t.Fatal("no issue created")
	return nil
}

func labelNames(is map[string]any) []string {
	var out []string
	ls, _ := is["labels"].([]any)
	for _, l := range ls {
		if m, ok := l.(map[string]any); ok {
			out = append(out, fmt.Sprint(m["name"]))
		} else {
			out = append(out, fmt.Sprint(l))
		}
	}
	return out
}

func TestFinishCreatesIssueWithMarkerUntil(t *testing.T) {
	// Fails if Finish without an open reflect issue creates none, takes another title than
	// reflect_title, another label than labels.needs_session or drops params.labels, or writes
	// another marker than scans 1 with the run, HEAD, today and the until of the window.
	c := newFinishRig(t)
	head := gitIn(t, c.env.Dir, "rev-parse", "HEAD")
	c.write(doc(candidateBlock("k", false), valid(lessonKey)))
	must(t, c.finish())
	if got := c.writes(); !slices.Equal(got, []string{issuePath}) {
		t.Fatalf("writes = %v, want one issue create", got)
	}
	is := c.created()
	if got := labelNames(is); !slices.Equal(got, []string{needsLabel, extraLabel}) {
		t.Errorf("labels = %v, want [%s %s]", got, needsLabel, extraLabel)
	}
	if title := fmt.Sprint(is["title"]); title != reflectNL {
		t.Errorf("title = %q, want %q", title, reflectNL)
	}
	body := fmt.Sprint(is[bodyField])
	m, ok := scheduled.ParseMarker(body)
	want := scheduled.Marker{Kind: Name, Version: 1, Run: runIDAt(now), Base: head, First: now.Format(time.DateOnly), Scans: 1,
		Until: now.Format(time.DateOnly)}
	if !ok || m != want {
		t.Errorf("marker = %+v (%v), want %+v", m, ok, want)
	}
	if !strings.Contains(body, "## Skill-kandidaten") || !strings.Contains(body, "## Lessen") || !strings.Contains(body, "(`"+lessonKey+"`)") { // lighthouse: allow-language
		t.Errorf("body = %q, want both sections and the lesson", body)
	}
	c.resultGone()
}

func TestFinishUpdatesOpenIssueAndKeepsPreviousAsComment(t *testing.T) {
	// Fails if Finish on an open reflect issue opens a second one, posts no comment with the old
	// body and the date of the old round, writes the body before the comment, or does not raise
	// scans, keep first and write the new until.
	c := newFinishRig(t)
	c.decisionIssue(openNr, "open", doc(candidateBlock("k", false), ""))
	old := c.liveBody(openNr)
	c.write(doc(candidateBlock("k", false)+candidateBlock("n", false), ""))
	must(t, c.finish())
	if got := c.writes(); !slices.Equal(got, []string{issuePath + "/7/comments", "PATCH /repos/o/r/issues/7"}) {
		t.Fatalf("writes = %v, want the comment, then the body", got)
	}
	if got := c.srv.IssueComments(openNr); len(got) != 1 || got[0][bodyField] != reflectNL+" (2026-10-01)\n\n"+old {
		t.Errorf("comments = %v, want one with the until of the old round and its body", got)
	}
	body := c.liveBody(openNr)
	m, _ := scheduled.ParseMarker(body)
	if m.Scans != 2 || m.First != "2026-08-01" || m.Run != runIDAt(now) || m.Until != now.Format(time.DateOnly) {
		t.Errorf("marker = %+v, want scans 2, first 2026-08-01, this run and its until", m)
	}
	if !strings.Contains(body, "(`n`)") {
		t.Errorf("body = %q, want the new result", body)
	}
	if len(c.srv.Issues) != 1 {
		t.Errorf("%d issues, want 1", len(c.srv.Issues))
	}
	c.resultGone()
}

func TestFinishKeepsTicks(t *testing.T) {
	// Fails if Finish loses a tick of the live issue: one Check saw, or one a human set after
	// Check (Finish must neither drop it nor fail on it).
	c := newFinishRig(t)
	c.decisionIssue(openNr, "open", doc(candidateBlock("k", true)+candidateBlock("n", false), valid(lessonKey)))
	c.write(doc(candidateBlock("k", false)+candidateBlock("n", false), valid(lessonKey)))
	c.fails("candidate `k` is rejected in #7")
	c.write(doc(candidateBlock("k", true)+candidateBlock("n", false), valid(lessonKey)))
	c.passes()
	live := c.liveBody(openNr)
	ticked := strings.Replace(live, "(`n`)\n\nWat terugkomt.\n\n"+box(false), "(`n`)\n\nWat terugkomt.\n\n"+box(true), 1) // lighthouse: allow-language
	ticked = strings.Replace(ticked, "Voorstel: een regel.\n\n"+box(false), "Voorstel: een regel.\n\n"+box(true), 1)      // lighthouse: allow-language
	if ticked == live {
		t.Fatal("test setup: no box to tick")
	}
	must(t, c.env.Forge.UpdateIssueBody(context.Background(), openNr, ticked))
	must(t, c.finish())
	body := c.liveBody(openNr)
	if m, _ := scheduled.ParseMarker(body); m.Run != runIDAt(now) {
		t.Fatalf("body not updated: %q", body)
	}
	if n := strings.Count(body, box(true)); n != 3 || strings.Contains(body, box(false)) {
		t.Errorf("body = %q, want all three boxes ticked", body)
	}
}

func TestFinishEmptyResultNoIssueButWindowAdvances(t *testing.T) {
	// Focus 6: a round without candidates or lessons and without an open issue posts nothing and
	// commits nothing, yet the next window starts at its until: the window the gate recorded in
	// the run row survives the close as done ("nothing changed"), and windows reads it. Fails if
	// Finish opens an issue, the result reaches a commit, or the window does not move on.
	c := newFinishRig(t)
	c.write(doc("", ""))
	res := c.postcheck()
	if res.Failure != "" || res.Changed {
		t.Fatalf("Postcheck = %+v, want nothing changed", res)
	}
	if len(c.srv.Posts) != 0 || len(c.srv.Issues) != 0 {
		t.Fatalf("writes %v, %d issues; want none", c.writes(), len(c.srv.Issues))
	}
	c.resultGone()
	v := c.verdict()
	env := c.env
	env.History = []runs.Row{{ID: 1, Schedule: Name, Outcome: runs.Done, Reason: "nothing changed", Verdict: scheduled.Record{Verdict: v}.Encode()}}
	env.Now = now.AddDate(0, 0, 30)
	newFrom, _, err := c.j.windows(context.Background(), env)
	must(t, err)
	if want := at(t, v.Window.Until); !newFrom.Equal(want) {
		t.Errorf("newFrom = %s, want the until of the empty round, %s", newFrom, want)
	}
}

func TestARoundPublishesItsIssueAndCommitsNothing(t *testing.T) {
	// Fails if the result or the corpus reaches a commit or the branch, or a published round
	// does not end as nothing changed (done, without a PR).
	c := newFinishRig(t)
	c.write(doc(candidateBlock("k", false), valid(lessonKey)))
	if res := c.postcheck(); res.Failure != "" || res.Changed {
		t.Fatalf("Postcheck = %+v, want the issue published and nothing to commit", res)
	}
	if got := c.writes(); !slices.Equal(got, []string{issuePath}) {
		t.Errorf("writes = %v, want one issue create", got)
	}
	if head, _ := (bareRemote{c.origin}).Head(context.Background(), "", e2eBranch); head != "" {
		t.Errorf("branch on origin at %s, want nothing pushed", head)
	}
	if out := gitIn(t, c.env.Dir, "status", "--porcelain", "-uall"); out != "" {
		t.Errorf("work tree after Postcheck = %q, want clean", out)
	}
}

func TestARepeatedPostcheckAfterPublishingPostsNothing(t *testing.T) {
	// A Postcheck again after Finish published (its outcome was not recorded): the result is gone
	// and the open issue carries the run. Fails if Cleanup then fails the run, or the round posts
	// a second time.
	c := newFinishRig(t)
	c.write(doc(candidateBlock("k", false), valid(lessonKey)))
	for range 2 {
		if res := c.postcheck(); res.Failure != "" || res.Changed {
			t.Fatalf("Postcheck = %+v, want nothing changed", res)
		}
	}
	if got := c.writes(); !slices.Equal(got, []string{issuePath}) || len(c.srv.Issues) != 1 {
		t.Errorf("writes = %v, %d issues; want one issue create", got, len(c.srv.Issues))
	}
}

func TestCleanupRemovesCorpusKeepsResult(t *testing.T) {
	// Fails if Cleanup leaves the corpus, removes the result, or passes a run without a result
	// unless the open reflect issue carries this run.
	c := newFinishRig(t)
	ctx := context.Background()
	put(t, c.env.Dir, corpusRel, "{}")
	c.write(doc("", ""))
	must(t, c.j.Cleanup(ctx, c.env, c.env.Dir))
	if _, err := os.Lstat(filepath.Join(c.env.Dir, corpusRel)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("corpus after Cleanup: %v, want gone", err)
	}
	if _, err := os.Stat(filepath.Join(c.env.Dir, resultRel)); err != nil {
		t.Errorf("result after Cleanup: %v, want kept", err)
	}
	must(t, removeResult(c.env.Dir))
	if err := c.j.Cleanup(ctx, c.env, c.env.Dir); err == nil || !strings.Contains(err.Error(), resultRel) {
		t.Errorf("Cleanup without a result = %v, want an error naming %s", err, resultRel)
	}
	c.decisionIssue(openNr, "open", doc("", ""))
	if err := c.j.Cleanup(ctx, c.env, c.env.Dir); err == nil {
		t.Error("Cleanup passed a missing result while the open issue carries another run")
	}
	m := scheduled.Marker{Kind: Name, Version: 1, Run: c.verdict().RunID, Base: "b", First: "2026-08-01", Scans: 1}
	c.srv.Issues[openNr][bodyField] = m.String() + "\n\n\n" + doc("", "")
	must(t, c.j.Cleanup(ctx, c.env, c.env.Dir))
}

func TestFinishPublishesALessonOrACandidateAlone(t *testing.T) {
	// Fails if either section alone, without an open issue, counts as nothing to decide.
	for name, body := range map[string]string{
		"lesson":    doc("", valid(lessonKey)),
		"candidate": doc(candidateBlock("k", false), ""),
	} {
		t.Run(name, func(t *testing.T) {
			c := newFinishRig(t)
			c.write(body)
			must(t, c.finish())
			if got := c.writes(); !slices.Equal(got, []string{issuePath}) {
				t.Errorf("writes = %v, want one issue create", got)
			}
		})
	}
}

func TestMergeKeepsTheTicksOfTheLiveBody(t *testing.T) {
	// Classification: pure function. Fails if the content of an update loses a box ticked in the
	// live issue after Finish read it, in either section.
	h := packHeadings(t)
	res, err := parseResult([]byte(doc(candidateBlock("k", false), valid(lessonKey))), h)
	must(t, err)
	got := res.merge(doc(candidateBlock("k", true), lesson(lessonKey, destHook, true, "rr:1")))
	if n := strings.Count(got, box(true)); n != 2 {
		t.Errorf("merged = %q, want both boxes ticked", got)
	}
}
