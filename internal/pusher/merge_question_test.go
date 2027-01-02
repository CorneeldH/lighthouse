package pusher

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/runs"
	"github.com/CorneeldH/lighthouse/internal/stubbin"
	"github.com/CorneeldH/lighthouse/internal/workflowguard"
)

// protocolHeading is the Dutch text of a heading key.
func protocolHeading(key string) string { return protocol.Heading(key, "nl") }

// bigWorkflow is a valid workflow with so many comment lines that a few of them overflow a comment.
func bigWorkflow(tag string) string {
	return preMergeWF + strings.Repeat("# "+tag+" a long comment line of a long workflow\n", 1000)
}

// attachmentOf reads the file a cut Vraag names as the place of the full diff.
func attachmentOf(t *testing.T, body string) string {
	t.Helper()
	_, after, ok := strings.Cut(body, protocolHeading("question_merge_diff_cut")+" `")
	if !ok {
		t.Fatalf("the Vraag does not say the diff is cut:\n%s", body[:min(len(body), 3000)])
	}
	path, _, _ := strings.Cut(after, "`")
	full, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("attachment: %v", err)
	}
	return string(full)
}

// A squash whose diff is too long for one comment: every landing path is named above the diff,
// the attachment holds the whole diff and the text says the diff is cut and where the rest is.
// Fails when the diff is cut in silence, a path is left out, or the attachment is not the full diff.
func TestMergeQuestionNamesEveryLandingPath(t *testing.T) {
	m := newMergeFix(t)
	m.req.Decider, m.cfg.Reviewers = decision.KindHuman, nil
	m.recordPush(m.commitWorkflow("ci.yml", preMergeWF))
	names := []string{"a.yml", "b.yml", "c.yml"}
	for _, n := range names {
		m.commit(wfDir+n, bigWorkflow(n))
	}
	head := m.head()
	m.originAt(head)
	m.startMerge(head)
	m.merge(head)
	body := m.forge.last(t)
	if n := len([]rune(body)); n >= maxComment {
		t.Fatalf("Vraag of %d characters, want under %d", n, maxComment)
	}
	cut := strings.Index(body, "```diff")
	if cut < 0 {
		t.Fatalf("no diff in the Vraag:\n%s", body[:min(len(body), 3000)])
	}
	for _, n := range names {
		if i := strings.Index(body, wfDir+n); i < 0 || i > cut {
			t.Errorf("landing path %s not named above the diff (at %d, diff at %d)", n, i, cut)
		}
	}
	full := attachmentOf(t, body)
	for _, n := range names {
		if !strings.Contains(full, n+" a long comment line") {
			t.Errorf("the attachment lacks the diff of %s", n)
		}
	}
	if strings.Count(full, "a long comment line") <= strings.Count(body, "a long comment line") {
		t.Error("the attachment is not longer than the cut diff in the Vraag")
	}
	wantClosed(t, m.row(), runs.Question)
}

// A Vraag whose diff cannot be saved, or that does not fit without the diff, is a failure: the
// row closes as start_failed and nothing is posted. Fails when the Vraag goes out cut in silence.
func TestMergeQuestionAttachFails(t *testing.T) {
	t.Run("attachment", func(t *testing.T) {
		m := newMergeFix(t)
		m.req.Decider, m.cfg.Reviewers = decision.KindHuman, nil
		m.recordPush(m.commitWorkflow("ci.yml", preMergeWF))
		head := m.commit(wfDir+"big.yml", bigWorkflow("big")+strings.Repeat("# filler\n", 6000))
		m.originAt(head)
		m.startMerge(head)
		m.req.StateDir = "not-absolute"
		m.merge(head)
		m.failed("attachment")
	})
	t.Run("does not fit without the diff", func(t *testing.T) {
		m := &merging{push: push{deps: Deps{Forge: &fakeForge{}}, req: Request{Language: "nl"}}, pr: 12, head: strings.Repeat("a", 40)}
		var c checked
		for i := 0; i < 1000; i++ {
			c.res.Landing = append(c.res.Landing, wfDir+strings.Repeat("p", 100)+strconv.Itoa(i)+".yml")
		}
		c.diff, c.tree = "+ a line\n", strings.Repeat("b", 40)
		m.req.StateDir, m.req.Repo = t.TempDir(), "o/r"
		if body, err := m.mergeQuestionBody(context.Background(), c, "", nil); err == nil {
			t.Errorf("a Vraag of %d characters was made for %d landing paths", len(body), len(c.res.Landing))
		}
		if _, err := os.Stat(filepath.Join(m.req.StateDir, "push")); err == nil {
			t.Error("an attachment was written for a Vraag that cannot be posted")
		}
		render := func(diff string) string { return strings.Repeat("x", maxComment) + diff }
		if body, ok := fitMergeQuestion(render, "+ a line\n"); ok {
			t.Errorf("fitMergeQuestion fitted %d characters", len(body))
		}
	})
}

// Every Vraag of workflow-merge has the command to merge by hand and the line that an answer of the
// token's login does not count, with the name when the forge gives it. Fails when either is left
// out, or the line names nobody's login wrongly.
func TestMergeQuestionHasCommandAndLoginLine(t *testing.T) {
	for _, tt := range []struct {
		name     string
		loginErr error
		named    bool
	}{{"login known", nil, true}, {"login fails", os.ErrPermission, false}} {
		t.Run(tt.name, func(t *testing.T) {
			m, head := readyMerge(t)
			m.req.Decider, m.cfg.Reviewers = decision.KindHuman, nil
			m.forge.loginErr = tt.loginErr
			m.merge(head)
			body := m.mergeQuestion(head, "")
			if want := "gh pr merge 12 --squash --match-head-commit " + head; !strings.Contains(body, want) {
				t.Errorf("no merge command %q:\n%s", want, body)
			}
			line := protocolHeading("question_merge_token_login")
			if !strings.Contains(body, line) {
				t.Fatalf("no login line:\n%s", body)
			}
			if got := strings.Contains(body, "`"+tokenLogin+"`"); got != tt.named {
				t.Errorf("login named = %v, want %v:\n%s", got, tt.named, body)
			}
		})
	}
}

// A red floor is in the Vraag: the step, why, and the line that a yes merges nothing while it is
// red. Fails when askMerge leaves the Red out, or the renderer drops the step, the reason or the line.
func TestMergeQuestionShowsRedStep(t *testing.T) {
	blocked := protocolHeading("question_merge_red_yes_blocked")
	t.Run("end to end", func(t *testing.T) {
		m := newMergeFix(t)
		m.req.Decider, m.cfg.Review = decision.KindAgent, hostconfig.ReviewEnforce
		m.recordPush(m.commitWorkflow("ci.yml", preMergeWF))
		head := m.commit(wfDir+"ci.yml", wf("pull_request", "contents: read", "actions/checkout@v4"))
		m.originAt(head)
		m.startMerge(head)
		m.merge(head)
		body := m.mergeQuestion(head, decision.AnswerNo)
		// The red block is what sits between the step heading and the blocked line; the diff is
		// further down and cannot satisfy these.
		_, rest, _ := strings.Cut(body, "**"+protocolHeading("question_push_step")+":** "+StepPolicy)
		block, _, ok := strings.Cut(rest, blocked)
		if !ok || !strings.Contains(block, "not valid YAML") {
			t.Errorf("the red block lacks the step, its reason or the blocked line:\n%s", body)
		}
	})
	t.Run("renderer", func(t *testing.T) {
		in := mergeQuestionInput{PR: 12, Head: strings.Repeat("a", 40), Branch: branch}
		if strings.Contains(renderMergeQuestion(in, "nl"), blocked) {
			t.Error("a green floor says a yes is blocked")
		}
		in.Red = &Red{Step: "policy", Why: "rule 7 is broken"}
		body := renderMergeQuestion(in, "nl")
		for _, want := range []string{"policy", "rule 7 is broken", blocked} {
			if !strings.Contains(body, want) {
				t.Errorf("Vraag lacks %q:\n%s", want, body)
			}
		}
	})
}

// Every deviating path has its reason next to it. Fails when the reason is dropped or mixed up.
func TestMergeQuestionReasons(t *testing.T) {
	in := mergeQuestionInput{PR: 12, Head: strings.Repeat("a", 40), Branch: branch,
		Landing: []string{wfDir + "a.yml", wfDir + "b.yml", wfDir + "c.yml"},
		Deviating: []workflowguard.Deviation{{Path: wfDir + "a.yml", Reason: workflowguard.ReasonNotReviewed},
			{Path: wfDir + "b.yml", Reason: workflowguard.ReasonMainMoved}}}
	body := renderMergeQuestion(in, "nl")
	for path, key := range map[string]string{wfDir + "a.yml": "question_merge_reason_not_reviewed", wfDir + "b.yml": "question_merge_reason_main_moved"} {
		var line string
		for _, l := range strings.Split(body, "\n") {
			if strings.HasPrefix(l, path+" (") {
				line = l
			}
		}
		if !strings.Contains(line, protocolHeading(key)) {
			t.Errorf("the line of %s is %q, want the reason %q", path, line, protocolHeading(key))
		}
	}
	if strings.Contains(body, wfDir+"c.yml (") {
		t.Error("a path that does not deviate has a reason")
	}
}

// The Question records M as it measured it: a reviewer that moves main afterwards does not change
// the base of the row. Fails when askMerge reads origin/<default> again.
func TestMergeQuestionBaseIsMeasuredM(t *testing.T) {
	m, head := deviatingMerge(t)
	m.req.Decider, m.cfg.Review = decision.KindHuman, hostconfig.ReviewEnforce
	before := tgit(t, m.main, "rev-parse", "HEAD")
	stubScript(t, m.bin, "movemain", "the reviewer moves main with git, then approves",
		"#!/bin/sh\ncat >/dev/null\n"+
			"git -C "+stubbin.Quote(m.main)+" -c user.name=T -c user.email=t@x -c commit.gpgsign=false commit -q --allow-empty -m moved\n"+
			"git -C "+stubbin.Quote(m.main)+" push -q origin main\n"+
			"printf '%s' '"+approveJSON+"' > \"$1\"\n")
	m.cfg.Reviewers = []hostconfig.Reviewer{rv("supply-chain", "movemain"), rv("injection", "approve")}
	m.merge(head)
	d, _ := decision.ParseRecord(m.row().Decision)
	if d.Base != before {
		t.Errorf("row base %q, want M %q as measured", d.Base, before)
	}
	if after := tgit(t, m.main, "rev-parse", "HEAD"); after == before {
		t.Error("the reviewer did not move main")
	}
}

// A text that fits without the diff by less than one diff line still says the diff is cut and where
// the rest is. Fails when the note lives only inside the diff section, which an empty cut removes.
func TestMergeQuestionNamesAttachmentWhenNoDiffLineFits(t *testing.T) {
	in := mergeQuestionInput{PR: 12, Head: strings.Repeat("a", 40), Branch: branch, Truncated: true, Attachment: "/state/full.diff"}
	in.Landing = []string{wfDir + "a.yml"}
	room := maxComment - 1 - utf8.RuneCountInString(renderMergeQuestion(in, "nl")) - 10
	in.Landing = []string{wfDir + strings.Repeat("p", room) + ".yml"}
	diff := "+ " + strings.Repeat("d", 200) + "\n"
	body, ok := fitMergeQuestion(func(d string) string { in.Diff = d; return renderMergeQuestion(in, "nl") }, diff)
	if !ok {
		t.Fatal("the text without the diff fits, yet fitMergeQuestion said it does not")
	}
	if strings.Contains(body, "```diff") {
		t.Fatal("a diff line fits; the test does not reach the empty cut")
	}
	if !strings.Contains(body, protocolHeading("question_merge_diff_cut")+" `/state/full.diff`") {
		t.Errorf("the cut diff is silent, the note is gone")
	}
}
