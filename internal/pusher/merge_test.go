package pusher

import (
	"context"
	"encoding/base64"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/runs"
	"github.com/CorneeldH/lighthouse/internal/stubbin"
)

const prURL = "https://github.com/o/r/pull/12"

// tokenLogin is the login the fake forge gives the lighthouse token.
const tokenLogin = "lighthouse-bot"

// fakeMerger records the merges it is asked for and the token of the client that asks. It answers
// with errs in turn, then with err.
type fakeMerger struct {
	mu     sync.Mutex
	tokens []string
	calls  []string // "<pr>@<sha>"
	errs   []error
	err    error
	// onMerge runs at each MergePR call, before it answers.
	onMerge func()
}

func (m *fakeMerger) MergePR(_ context.Context, n int, sha string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.calls = append(m.calls, strconv.Itoa(n)+"@"+sha)
	if m.onMerge != nil {
		m.onMerge()
	}
	if len(m.errs) > 0 {
		err := m.errs[0]
		m.errs = m.errs[1:]
		return err
	}
	return m.err
}

// mergeFix is a runFix whose push row pushed and closed, as on the build route, with a fake
// merger for the workflow-token client.
type mergeFix struct {
	*runFix
	merger *fakeMerger
}

func newMergeFix(t *testing.T) *mergeFix {
	t.Helper()
	m := &mergeFix{runFix: newRunFix(t, hostconfig.ReviewEnforce, nil), merger: &fakeMerger{}}
	m.deps.Merger = func(token string) Merger {
		m.merger.mu.Lock()
		defer m.merger.mu.Unlock()
		m.merger.tokens = append(m.merger.tokens, token)
		return m.merger
	}
	return m
}

// recordPush puts sha on origin's branch and records it on the open push row, which closes as a
// handoff: what the pusher leaves behind on the build route.
func (m *mergeFix) recordPush(sha string) {
	m.t.Helper()
	m.originAt(sha)
	ctx := context.Background()
	if err := runs.SetPushed(ctx, m.db, m.rowID, sha); err != nil {
		m.t.Fatal(err)
	}
	if err := runs.Release(ctx, m.db, m.rowID, runs.Handoff, "", m.t0.Add(4*time.Minute)); err != nil {
		m.t.Fatal(err)
	}
}

// originAt moves origin's branch to sha, as a run's own push does.
func (m *mergeFix) originAt(sha string) {
	m.t.Helper()
	tgit(m.t, m.wt, "push", "-q", "-f", m.remote, sha+":refs/heads/"+branch)
}

// startMerge sets PR #12 open on head and claims the merge row for it.
func (m *mergeFix) startMerge(head string) {
	m.t.Helper()
	m.forge.prs = []forge.PR{{Number: 12, State: "OPEN", HeadRef: branch, BaseRef: "main", HeadSHA: head, URL: prURL}}
	m.claim("handoff", MergeKey(12, head), time.Now())
	m.req.Worktree = ""
}

func (m *mergeFix) merge(head string) {
	m.t.Helper()
	if err := Merge(context.Background(), m.deps, m.req, 12, head); err != nil {
		m.t.Fatalf("Merge: %v", err)
	}
}

// refused checks that the merge pusher gave the issue back instead of merging: a Teruggegeven
// without a session, of reason_pusher_red, that names the step and contains want, and a row
// closed as returned.
func (m *mergeFix) refused(step, want string) string {
	m.t.Helper()
	if len(m.merger.calls) != 0 || len(m.merger.tokens) != 0 {
		m.t.Errorf("merged %v (tokens read %d), want no merge", m.merger.calls, len(m.merger.tokens))
	}
	body := m.forge.last(m.t)
	h, ok := protocol.ParseHeader(body)
	key, _ := protocol.ReasonKey(h.Fields["reason"])
	if !ok || h.Kind != protocol.KindReturned || h.Session != "" || key != "reason_pusher_red" ||
		h.Fields["branch"] != branch || h.Fields["pr"] != "12" || h.Fields["step"] != step {
		m.t.Errorf("Teruggegeven header %+v, want reason_pusher_red, branch, pr 12, step %s:\n%s", h, step, body)
	}
	if !strings.Contains(body, want) {
		m.t.Errorf("Vraag lacks %q:\n%s", want, body)
	}
	if strings.Contains(body, "git push") || strings.Contains(strings.ToLower(body), "scope") {
		m.t.Errorf("a merge Teruggegeven offers a push or names a token scope:\n%s", body)
	}
	wantClosed(m.t, m.row(), runs.Returned)
	return body
}

// A changelog fragment after the push (the write-pr run's commit on the build route) leaves the
// workflows as pushed: the PR merges with the workflow token, on exactly its head, and the row
// closes done with a Done that names the PR.
func TestMergeAllowsChangelogFragmentAfterPush(t *testing.T) {
	m := newMergeFix(t)
	pushed := m.commitWorkflow("ci.yml", preMergeWF)
	m.recordPush(pushed)
	head := m.commit("fragments/396.md", "- fragment\n")
	m.originAt(head)
	m.startMerge(head)
	m.merge(head)
	if want := []string{"12@" + head}; strings.Join(m.merger.calls, ",") != strings.Join(want, ",") {
		t.Fatalf("merges = %v, want %v", m.merger.calls, want)
	}
	if len(m.merger.tokens) != 1 || m.merger.tokens[0] != workflowTok {
		t.Errorf("merge client tokens = %q, want the workflow token once", m.merger.tokens)
	}
	body := m.forge.last(t)
	if h, ok := protocol.ParseHeader(body); !ok || h.Kind != protocol.KindDone || h.Session != "" || h.Fields["pr"] != prURL {
		t.Errorf("posted %q, want a Done for %s without a session", body, prURL)
	}
	wantClosed(t, m.row(), runs.Done)
}

// A workflow that lands in main otherwise than the pusher reviewed it gets a Vraag; a change after
// the push that leaves main's workflows as they are (a file main never had, deleted or moved
// away) merges. Fails when the merge step compares the range pushed..head instead of what the
// squash changes in main.
func TestMergeRefusesWorkflowChangeAfterPush(t *testing.T) {
	for name, tt := range map[string]struct {
		change func(m *mergeFix) string
		asks   bool
	}{
		"changed": {func(m *mergeFix) string { return m.commit(".github/workflows/ci.yml", preMergeWF+"# more\n") }, true},
		"added":   {func(m *mergeFix) string { return m.commit(".github/workflows/new.yml", preMergeWF) }, true},
		"deleted": {func(m *mergeFix) string {
			tgit(m.t, m.wt, "rm", "-q", ".github/workflows/ci.yml")
			tgit(m.t, m.wt, "commit", "-q", "-m", "rm")
			return m.head()
		}, false},
		"renamed away": {func(m *mergeFix) string {
			tgit(m.t, m.wt, "mv", ".github/workflows/ci.yml", "ci.yml")
			tgit(m.t, m.wt, "commit", "-q", "-m", "mv")
			return m.head()
		}, false},
	} {
		t.Run(name, func(t *testing.T) {
			m := newMergeFix(t)
			m.cfg.Reviewers = nil
			pushed := m.commitWorkflow("ci.yml", preMergeWF)
			m.recordPush(pushed)
			head := tt.change(m)
			m.originAt(head)
			m.startMerge(head)
			m.merge(head)
			if tt.asks {
				m.mergeQuestion(head, "")
			} else {
				m.mergedDone(head)
			}
		})
	}
}

// The pushed SHA must be an ancestor of the head: a rewritten branch drops the reviewed commit,
// and a SHA the clone does not know is no proof either.
func TestMergeRefusesNonAncestor(t *testing.T) {
	t.Run("rewritten branch", func(t *testing.T) {
		m := newMergeFix(t)
		pushed := m.commitWorkflow("ci.yml", preMergeWF)
		m.recordPush(pushed)
		// The pusher's clone holds the pushed SHA from its push.
		tgit(t, m.dir, "init", "-q", "--bare", m.req.CloneDir)
		tgit(t, m.req.CloneDir, "fetch", "-q", m.wt, pushed+":refs/heads/pushed")
		tgit(t, m.wt, "reset", "-q", "--hard", "HEAD~1")
		head := m.commit("other.txt", "other\n")
		m.originAt(head)
		m.startMerge(head)
		m.merge(head)
		m.refused(StepAncestry, "not an ancestor")
	})
	t.Run("unknown SHA", func(t *testing.T) {
		m := newMergeFix(t)
		pushed := m.commitWorkflow("ci.yml", preMergeWF)
		m.recordPush(pushed)
		tgit(t, m.wt, "reset", "-q", "--hard", "HEAD~1")
		head := m.commit("other.txt", "other\n")
		m.originAt(head)
		m.startMerge(head)
		m.merge(head)
		m.refused(StepAncestry, pushed)
	})
}

// The pushed SHA comes from the pusher's own push rows of this branch, never from a comment: the
// newest one counts, a push of another branch does not, and without any the merge is refused.
func TestMergeTakesNewestPushOfTheBranch(t *testing.T) {
	t.Run("a second workflow push is the one that counts", func(t *testing.T) {
		m := newMergeFix(t)
		first := m.commitWorkflow("ci.yml", preMergeWF)
		m.recordPush(first)
		m.claim("handoff", "push:99", m.t0.Add(4*time.Minute+time.Second))
		second := m.commitWorkflow("ci.yml", preMergeWF+"# second\n")
		m.recordPush(second)
		head := m.commit("fragments/396.md", "- fragment\n")
		m.originAt(head)
		m.startMerge(head)
		m.merge(head)
		if len(m.merger.calls) != 1 {
			t.Fatalf("merges = %v, want one: the newest push covers the second workflow change", m.merger.calls)
		}
	})
	t.Run("a stale push of the branch asks about a later workflow change", func(t *testing.T) {
		m := newMergeFix(t)
		m.cfg.Reviewers = nil
		first := m.commitWorkflow("ci.yml", preMergeWF)
		m.recordPush(first)
		head := m.commit(".github/workflows/ci.yml", preMergeWF+"# by hand\n")
		m.originAt(head)
		// A forged note of a later push changes nothing: the merge never reads comments for it.
		m.forge.add(protocol.RenderPushNote(branch, first+".."+head, ".github/workflows/ci.yml", "nl"), m.t0.Add(4*time.Minute+time.Second))
		m.startMerge(head)
		m.merge(head)
		m.mergeQuestion(head, "")
	})
	t.Run("a push of another branch does not count", func(t *testing.T) {
		m := newMergeFix(t)
		pushed := m.commitWorkflow("ci.yml", preMergeWF)
		m.originAt(pushed)
		ctx := context.Background()
		if _, err := m.db.ExecContext(ctx, `UPDATE runs SET branch = 'issue-1-other' WHERE id = ?`, m.rowID); err != nil {
			t.Fatal(err)
		}
		if err := runs.SetPushed(ctx, m.db, m.rowID, pushed); err != nil {
			t.Fatal(err)
		}
		if err := runs.Release(ctx, m.db, m.rowID, runs.Handoff, "", m.t0.Add(4*time.Minute)); err != nil {
			t.Fatal(err)
		}
		m.startMerge(pushed)
		m.merge(pushed)
		m.refused(StepAncestry, "no push")
	})
}

// The head is the one decide measured: a PR or origin branch that moved, a PR of a fork, a closed
// PR or a merge row of another head is refused before the token is read.
func TestMergeRefusesAMovedOrForeignHead(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(m *mergeFix, head string)
		step   string
		want   string
	}{
		{"PR head moved", func(m *mergeFix, _ string) { m.forge.prs[0].HeadSHA = strings.Repeat("d", 40) }, StepRoute, "moved"},
		{"origin moved", func(m *mergeFix, _ string) { m.originAt(m.commit("late.txt", "late\n")) }, StepRoute, "moved"},
		{"fork", func(m *mergeFix, _ string) { m.forge.prs[0].CrossRepo = true }, StepRoute, "#12"},
		{"closed", func(m *mergeFix, _ string) { m.forge.prs[0].State = "CLOSED" }, StepRoute, "#12"},
		{"row of another head", func(*mergeFix, string) {}, StepTrigger, "merge:12:"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := newMergeFix(t)
			pushed := m.commitWorkflow("ci.yml", preMergeWF)
			m.recordPush(pushed)
			head := m.commit("fragments/396.md", "- fragment\n")
			m.originAt(head)
			m.startMerge(head)
			tt.mutate(m, head)
			arg := head
			if tt.name == "row of another head" {
				arg = pushed
			}
			if err := Merge(context.Background(), m.deps, m.req, 12, arg); err != nil {
				t.Fatalf("Merge: %v", err)
			}
			m.refused(tt.step, tt.want)
		})
	}
}

// When GitHub refuses the merge despite the checks, the Vraag says so neutrally: GitHub's own
// advice about the token is dropped, the token never appears, and the row closes as question.
func TestMergeRefusedByForgeAsksNeutrally(t *testing.T) {
	tests := []struct {
		name  string
		err   error
		want  string
		tries int
	}{
		{"workflow refusal", &forge.MergeRefused{Message: "refusing to allow a Personal Access Token to create or update workflow `.github/workflows/ci.yml` without `workflow` scope"},
			protocol.Heading("question_push_token_refused", "nl"), 1},
		{"other refusal", &forge.MergeRefused{Message: "Required status check \"ci\" is expected. token " + workflowTok},
			"Required status check", 1},
		// The PR on the forge is still on head: one more try, then the Vraag.
		{"head moved", forge.ErrHeadMoved, "moved", 2},
		{"transport", errors.New("dial tcp: i/o timeout"), "i/o timeout", 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := newMergeFix(t)
			m.merger.err = tt.err
			pushed := m.commitWorkflow("ci.yml", preMergeWF)
			m.recordPush(pushed)
			head := m.commit("fragments/396.md", "- fragment\n")
			m.originAt(head)
			m.startMerge(head)
			m.merge(head)
			if len(m.merger.calls) != tt.tries {
				t.Fatalf("merges = %v, want %d attempts", m.merger.calls, tt.tries)
			}
			body := m.forge.last(t)
			h, _ := protocol.ParseHeader(body)
			if h.Kind != protocol.KindReturned || h.Fields["step"] != StepMerge || h.Fields["sha"] != "" {
				t.Errorf("posted %q, want a merge Teruggegeven without a SHA", body)
			}
			for _, bad := range []string{workflowTok, "refusing to allow", "scope", "git push"} {
				if strings.Contains(strings.ToLower(body), strings.ToLower(bad)) {
					t.Errorf("Vraag contains %q:\n%s", bad, body)
				}
			}
			if !strings.Contains(body, tt.want) {
				t.Errorf("Vraag lacks %q:\n%s", tt.want, body)
			}
			wantClosed(t, m.row(), runs.Returned)
		})
	}
}

// Without [dispatch.workflow_push], or on a forge the pusher does not support, the merge pusher
// asks with the reason and reads no token.
func TestMergeRouteOffAsks(t *testing.T) {
	for name, off := range map[string]func(m *mergeFix){
		"no config": func(m *mergeFix) { m.req.Config = nil },
		"off":       func(m *mergeFix) { m.req.Off = "the workflow pusher supports only github.com" },
	} {
		t.Run(name, func(t *testing.T) {
			m := newMergeFix(t)
			pushed := m.commitWorkflow("ci.yml", preMergeWF)
			m.recordPush(pushed)
			m.startMerge(pushed)
			off(m)
			m.merge(pushed)
			m.refused(StepConfig, "")
		})
	}
}

// The workflow token goes only to the merge client: no git command of the merge pusher sees it,
// in argv or env, the forge token never travels in argv, and the process environment lacks it.
func TestMergeTokenOnlyToTheMergeClient(t *testing.T) {
	m := newMergeFix(t)
	pushed := m.commitWorkflow("ci.yml", preMergeWF)
	m.recordPush(pushed)
	head := m.commit("fragments/396.md", "- fragment\n")
	m.originAt(head)
	m.startMerge(head)
	real, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	log := filepath.Join(m.dir, "git.log")
	stubScript(t, m.bin, "git", "exec of the real git after logging argv and env", "#!/bin/sh\n{ printf 'ARGV'; printf ' %s' \"$@\"; printf '\\n'; env | sed 's/^/ENV /'; } >> "+stubbin.Quote(log)+"\nexec "+stubbin.Quote(real)+" \"$@\"\n")
	t.Setenv("GH_TOKEN", forgeTok)
	m.merge(head)
	if len(m.merger.calls) != 1 {
		t.Fatalf("merges = %v, want one", m.merger.calls)
	}
	b64 := func(tok string) string { return base64.StdEncoding.EncodeToString([]byte("x-access-token:" + tok)) }
	text, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	pusherGit := regexp.MustCompile(`^ -C .+? -c core\.hooksPath=/dev/null -c core\.fsmonitor=false `)
	commands := 0
	for _, block := range strings.Split(string(text), "ARGV")[1:] {
		argv, env, _ := strings.Cut(block, "\n")
		if !pusherGit.MatchString(argv) {
			continue
		}
		commands++
		for _, secret := range []string{workflowTok, forgeTok, b64(workflowTok), b64(forgeTok)} {
			if strings.Contains(argv, secret) {
				t.Errorf("a token in argv: %s", argv)
			}
		}
		if strings.Contains(env, workflowTok) || strings.Contains(env, b64(workflowTok)) || strings.Contains(env, "ENV GH_TOKEN") {
			t.Errorf("git%s sees the workflow token or GH_TOKEN in its env", argv)
		}
	}
	if commands < 4 {
		t.Errorf("%d git commands of the merge pusher, want the fetch and the checks", commands)
	}
	if strings.Contains(strings.Join(os.Environ(), "\n"), workflowTok) {
		t.Error("the workflow token is in the pusher's own environment")
	}
	for _, body := range m.forge.posted {
		if strings.Contains(body, workflowTok) {
			t.Errorf("posted text holds the workflow token: %s", body)
		}
	}
}

// A merge row tick hands back while the merge pusher checks (here: when it reads the workflow
// token) is never merged, and gets no Question under tick's Returned. A merge pusher that starts
// after its work deadline does nothing at all.
func TestMergeHandedBackOrLateDoesNotMerge(t *testing.T) {
	setup := func(t *testing.T) (*mergeFix, string) {
		m := newMergeFix(t)
		pushed := m.commitWorkflow("ci.yml", preMergeWF)
		m.recordPush(pushed)
		head := m.commit("fragments/396.md", "- fragment\n")
		m.originAt(head)
		m.startMerge(head)
		return m, head
	}
	t.Run("handed back", func(t *testing.T) {
		m, head := setup(t)
		m.deps.ReadToken = func(path string) (string, error) {
			if err := runs.Release(context.Background(), m.db, m.rowID, runs.Returned, "reason_pusher_silent", time.Now()); err != nil {
				t.Fatal(err)
			}
			return ReadTokenFile(path)
		}
		if err := Merge(context.Background(), m.deps, m.req, 12, head); err == nil || !strings.Contains(err.Error(), "handed back") {
			t.Errorf("Merge = %v, want the handed-back row", err)
		}
		if len(m.merger.calls) != 0 || len(m.forge.posted) != 0 {
			t.Errorf("merges %v, posted %q; want neither", m.merger.calls, m.forge.posted)
		}
	})
	t.Run("late", func(t *testing.T) {
		m, head := setup(t)
		m.lateBy(m.cfg.Timeout)
		if err := Merge(context.Background(), m.deps, m.req, 12, head); err == nil || !strings.Contains(err.Error(), "work deadline") {
			t.Errorf("Merge = %v, want the passed work deadline", err)
		}
		if len(m.merger.calls) != 0 || len(m.forge.posted) != 0 || !m.row().Open {
			t.Errorf("merges %v, posted %q, row open %v; want neither and the row open", m.merger.calls, m.forge.posted, m.row().Open)
		}
	})
}

// A forge that says the head or base moved (GitHub's "Base branch was modified" when another merge
// landed first) while the PR is still on head gets one more try: the second merges. A PR whose head
// really moved gets none.
func TestMergeRetriesOnceWhileStillOnHead(t *testing.T) {
	setup := func(t *testing.T) (*mergeFix, string) {
		m := newMergeFix(t)
		pushed := m.commitWorkflow("ci.yml", preMergeWF)
		m.recordPush(pushed)
		head := m.commit("fragments/396.md", "- fragment\n")
		m.originAt(head)
		m.startMerge(head)
		return m, head
	}
	t.Run("second try merges", func(t *testing.T) {
		m, head := setup(t)
		m.merger.errs = []error{forge.ErrHeadMoved}
		m.merge(head)
		if want := "12@" + head + ",12@" + head; strings.Join(m.merger.calls, ",") != want {
			t.Fatalf("merges = %v, want two on %s", m.merger.calls, head)
		}
		wantClosed(t, m.row(), runs.Done)
	})
	t.Run("head really moved", func(t *testing.T) {
		m, head := setup(t)
		m.merger.errs = []error{forge.ErrHeadMoved}
		m.forge.prs[0].HeadSHA = strings.Repeat("d", 40) // the forge's PR moves after the check
		m.deps.Forge = movingForge{fakeForge: m.forge, head: head}
		m.merge(head)
		if len(m.merger.calls) != 1 {
			t.Fatalf("merges = %v, want one attempt", m.merger.calls)
		}
		wantClosed(t, m.row(), runs.Returned)
	})
}

// movingForge shows the PR on head at the first read and on its moved head after that.
type movingForge struct {
	*fakeForge
	head string
}

func (f movingForge) BranchPRs(ctx context.Context, b string) ([]forge.PR, error) {
	prs, err := f.fakeForge.BranchPRs(ctx, b)
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.reads++; f.reads == 1 && len(prs) > 0 {
		first := append([]forge.PR{}, prs...)
		first[0].HeadSHA = f.head
		return first, err
	}
	return prs, err
}

// readyMerge is a merge row on a head that passes every check: a pushed workflow change, then a
// changelog fragment.
func readyMerge(t *testing.T) (*mergeFix, string) {
	t.Helper()
	m := newMergeFix(t)
	pushed := m.commitWorkflow("ci.yml", preMergeWF)
	m.recordPush(pushed)
	head := m.commit("fragments/396.md", "- fragment\n")
	m.originAt(head)
	m.startMerge(head)
	return m, head
}

// mergeQuestion checks that the merge pusher asked the human about workflow-merge for head
// instead of merging: a Question of the point with pr, head and branch and without a sha or a
// session, opening with the fixed question and the answer hint, its row closed as question with
// the asking record.
func (m *mergeFix) mergeQuestion(head, advice string) string {
	m.t.Helper()
	if len(m.merger.calls) != 0 || len(m.merger.tokens) != 0 {
		m.t.Errorf("merged %v (tokens read %d), want a Question", m.merger.calls, len(m.merger.tokens))
	}
	body := m.forge.last(m.t)
	header := protocol.Robot + " " + protocol.Heading("kind_question", "nl") + " · " + Command + "\nneed: " + protocol.NeedDo +
		"\npoint: " + decision.PointWorkflowMerge + "\npr: 12\nhead: " + head + "\nbranch: " + branch + "\n\n"
	if h, ok := protocol.ParseHeader(body); !ok || h.Kind != protocol.KindQuestion || h.Session != "" || !strings.HasPrefix(body, header) {
		m.t.Errorf("Vraag %+v, want the header %q, no sha and no session:\n%s", h, header, body)
	}
	_, rest, _ := strings.Cut(body, "\n\n")
	first, rest, _ := strings.Cut(rest, "\n\n")
	if first != decision.QuestionLine(decision.PointWorkflowMerge, "nl") ||
		!strings.HasPrefix(rest, protocol.Heading("decision_answer_hint", "nl")) {
		m.t.Errorf("the Vraag does not open with the question of workflow-merge and the answer hint:\n%s", body)
	}
	row := m.row()
	wantClosed(m.t, row, runs.Question)
	d, _ := decision.ParseRecord(row.Decision)
	want := decision.Decision{Point: decision.PointWorkflowMerge, Object: decision.ObjectPR(12, head),
		Decider: decision.KindHuman, Advice: advice, Base: tgit(m.t, m.main, "rev-parse", "HEAD")}
	if d != want {
		m.t.Errorf("row decision %+v, want %+v", d, want)
	}
	return body
}

// mergedDone checks that PR #12 merged once on head and returns the Done.
func (m *mergeFix) mergedDone(head string) string {
	m.t.Helper()
	if want := "12@" + head; strings.Join(m.merger.calls, ",") != want {
		m.t.Fatalf("merges = %v, want %s:\n%s", m.merger.calls, want, m.forge.last(m.t))
	}
	wantClosed(m.t, m.row(), runs.Done)
	body := m.forge.last(m.t)
	if h, ok := protocol.ParseHeader(body); !ok || h.Kind != protocol.KindDone {
		m.t.Errorf("last comment %q, want the Done", body)
	}
	return body
}

// rejectOne makes the injection reviewer reject.
func (m *mergeFix) rejectOne() {
	m.cfg.Reviewers = []hostconfig.Reviewer{rv("supply-chain", "approve"), rv("injection", "reject")}
}

// A rule decider merges as before, without any reviewer, and its Done carries the decision; with
// no decider at all the Done is the very text of before. Fails when decideMerge runs a reviewer or
// asks for rule, when merged leaves the rule decision out of the Done, or adds it without one.
func TestMergeRuleMergesAsToday(t *testing.T) {
	t.Run("rule", func(t *testing.T) {
		m, head := readyMerge(t)
		m.req.Decider = decision.KindRule
		m.cfg.Reviewers = []hostconfig.Reviewer{rv("supply-chain", "never"), rv("injection", "never")}
		m.merge(head)
		h, _ := protocol.ParseHeader(m.mergedDone(head))
		if h.Fields["point"] != decision.PointWorkflowMerge || h.Fields["object"] != decision.ObjectPR(12, head) ||
			h.Fields["answer"] != decision.AnswerYes || h.Fields["decider"] != "rule" {
			t.Errorf("Done header %+v, want the rule decision", h.Fields)
		}
		if m.reviewerRan() {
			t.Error("a reviewer ran for a rule decider")
		}
	})
	t.Run("no decider", func(t *testing.T) {
		m, head := readyMerge(t)
		m.cfg.Reviewers = []hostconfig.Reviewer{rv("supply-chain", "never"), rv("injection", "never")}
		m.merge(head)
		want := protocol.Robot + " " + protocol.Heading("kind_done", "nl") + "\npr: " + prURL + "\n\n" + protocol.Heading("note_merged", "nl")
		if got := m.mergedDone(head); got != want {
			t.Errorf("Done = %q, want the Done of before %q", got, want)
		}
		if m.reviewerRan() || m.row().Decision != "" {
			t.Errorf("reviewer ran %v, row decision %q; want neither", m.reviewerRan(), m.row().Decision)
		}
	})
}

// An agent whose reviewers all approve posts its 🤖 Decision before the merge, then merges. Fails
// when the agent merges without a Decision, posts it after the merge, or asks.
func TestMergeAgentYes(t *testing.T) {
	m, head := readyMerge(t)
	m.req.Decider = decision.KindAgent
	var atMerge []string
	m.merger.onMerge = func() { atMerge = m.decisionComments() }
	m.merge(head)
	m.mergedDone(head)
	if len(atMerge) != 1 {
		t.Fatalf("%d Decisions at the merge, want one before it", len(atMerge))
	}
	h, _ := protocol.ParseHeader(atMerge[0])
	if d, ok := decision.ParseComment(h); !ok || d.Point != decision.PointWorkflowMerge || d.Object != decision.ObjectPR(12, head) ||
		d.Answer != decision.AnswerYes || d.Decider != decision.KindAgent || d.By != "supply-chain,injection" {
		t.Errorf("Decision %+v, want the agent's yes on pr:12@%s", d, head)
	}
}

// An agent whose reviewer rejects does not merge: the human gets the Question, with advice no.
// Fails when the agent merges on a reject, or closes the row any other way.
func TestMergeAgentNoAsks(t *testing.T) {
	m, head := readyMerge(t)
	m.req.Decider = decision.KindAgent
	m.rejectOne()
	m.merge(head)
	body := m.mergeQuestion(head, decision.AnswerNo)
	if len(m.decisionComments()) != 0 || !strings.Contains(body, "injection: reject") {
		t.Errorf("a Decision was posted, or the verdict is missing:\n%s", body)
	}
}

// A human decider is always asked: with reviewers the Question carries their advice and verdict,
// without reviewers neither. Fails when the human's merge goes ahead, or when askMerge drops the
// advice or shows a verdict that no reviewer gave.
func TestMergeHumanAsks(t *testing.T) {
	advice := "**" + protocol.Heading("decision_advice", "nl") + ":** "
	verdict := protocol.Heading("question_push_verdict", "nl")
	t.Run("with reviewers", func(t *testing.T) {
		m, head := readyMerge(t)
		m.req.Decider = decision.KindHuman
		m.merge(head)
		body := m.mergeQuestion(head, decision.AnswerYes)
		if !strings.Contains(body, advice+decision.AnswerYes) || !strings.Contains(body, verdict) ||
			!strings.Contains(body, "+++ b/.github/workflows/ci.yml") {
			t.Errorf("the Vraag lacks the advice, the verdict or the diff:\n%s", body)
		}
	})
	t.Run("diff with deletions, no deviation", func(t *testing.T) {
		// The pushed commit deletes a workflow of main: no deviation, and the Vraag still shows it.
		m := newMergeFix(t)
		m.req.Decider = decision.KindHuman
		m.mainEdit(wfDir+"other.yml", preMergeWF+"# other\n")
		m.mergeMain()
		tgit(t, m.wt, "rm", "-q", wfDir+"other.yml")
		m.recordPush(m.commitWorkflow("ci.yml", preMergeWF))
		head := m.commit("fragments/396.md", "- fragment\n")
		m.originAt(head)
		m.startMerge(head)
		m.merge(head)
		body := m.mergeQuestion(head, decision.AnswerYes)
		if !strings.Contains(body, "--- a/"+wfDir+"other.yml") || !strings.Contains(body, "+++ b/"+wfDir+"ci.yml") {
			t.Errorf("the Vraag lacks the deletion or the addition of M..T:\n%s", body)
		}
	})
	t.Run("without reviewers", func(t *testing.T) {
		m, head := readyMerge(t)
		m.req.Decider = decision.KindHuman
		m.cfg.Reviewers = nil
		m.merge(head)
		body := m.mergeQuestion(head, "")
		if strings.Contains(body, advice) || strings.Contains(body, verdict) {
			t.Errorf("a Vraag without reviewers shows advice or a verdict:\n%s", body)
		}
	})
}

// The reviewers judge the workflow diff of the PR against the default branch as it is on the
// forge now: not pushed..head, no file outside .github/workflows/, and not the workflow change of
// another PR that landed on the default branch after the clone last fetched it and that the PR
// merged in. Fails when the diff of the merge step starts at the pushed SHA, leaves out the path filter,
// or when fetchHead does not fetch the default branch (the merge-base then comes from the stale ref).
func TestMergeReviewSeesOnlyMergeBaseDiff(t *testing.T) {
	m := newMergeFix(t)
	m.req.Decider = decision.KindHuman
	stdin := filepath.Join(m.dir, "reviewer.stdin")
	stubScript(t, m.bin, "seeing", "the fake reviewer keeps its stdin",
		"#!/bin/sh\ncat > "+stubbin.Quote(stdin)+"\nprintf '%s' '"+approveJSON+"' > \"$1\"\n")
	m.cfg.Reviewers = []hostconfig.Reviewer{rv("supply-chain", "seeing"), rv("injection", "approve")}
	base := m.head()
	// The clone last fetched the default branch on the base: a push run of before.
	tgit(t, m.dir, "init", "-q", "--bare", m.req.CloneDir)
	tgit(t, m.req.CloneDir, "fetch", "-q", m.remote, "+refs/heads/main:refs/remotes/origin/main")
	m.commitWorkflow("ci.yml", preMergeWF)
	// Another PR lands a workflow and a file on the default branch.
	write(t, filepath.Join(m.main, ".github", "workflows", "other.yml"), preMergeWF+"# OTHER PR\n")
	write(t, filepath.Join(m.main, "other.txt"), "other\n")
	tgit(t, m.main, "add", ".")
	tgit(t, m.main, "commit", "-q", "-m", "other PR")
	tgit(t, m.main, "push", "-q", "origin", "main")
	tgit(t, m.wt, "merge", "-q", "--no-edit", "main")
	m.recordPush(m.head())
	head := m.commit("fragments/396.md", "- fragment\n")
	m.originAt(head)
	m.startMerge(head)
	m.merge(head)
	m.mergeQuestion(head, decision.AnswerYes)
	text, err := os.ReadFile(stdin)
	if err != nil {
		t.Fatal(err)
	}
	got := string(text)
	if !strings.Contains(got, "+++ b/.github/workflows/ci.yml") {
		t.Errorf("the reviewer did not see the PR's own workflow change (base %s):\n%s", base, got)
	}
	for _, bad := range []string{"other.yml", "OTHER PR", "other.txt", "fragments/396.md", "feature.txt"} {
		if strings.Contains(got, bad) {
			t.Errorf("the reviewer saw %q:\n%s", bad, got)
		}
	}
}

// Every machine yes is on the row before the merge. Fails when the merge pusher merges on a rule
// or agent yes without noting it first.
func TestMergeMachineYesStoresDecision(t *testing.T) {
	for _, kind := range []decision.DeciderKind{decision.KindRule, decision.KindAgent} {
		t.Run(string(kind), func(t *testing.T) {
			m, head := readyMerge(t)
			m.req.Decider = kind
			var atMerge string
			m.merger.onMerge = func() { atMerge = m.row().Decision }
			m.merge(head)
			m.mergedDone(head)
			d, ok := decision.ParseRecord(atMerge)
			if !ok || d.Point != decision.PointWorkflowMerge || d.Object != decision.ObjectPR(12, head) ||
				d.Answer != decision.AnswerYes || d.Decider != kind {
				t.Errorf("row decision at the merge %q, want the yes of %s", atMerge, kind)
			}
		})
	}
}

// The row tick claims for a human yes (decision:workflow-merge:pr:12@<head>, --approved) merges
// without a new Question or review; the same row without --approved is refused. Fails when start
// refuses the decision key, accepts it without --approved, or when decideMerge asks again.
func TestMergeApprovedRowSkipsQuestion(t *testing.T) {
	setup := func(t *testing.T) (*mergeFix, string) {
		m := newMergeFix(t)
		m.recordPush(m.commitWorkflow("ci.yml", preMergeWF))
		head := m.commit("fragments/396.md", "- fragment\n")
		m.originAt(head)
		m.forge.prs = []forge.PR{{Number: 12, State: "OPEN", HeadRef: branch, BaseRef: "main", HeadSHA: head, URL: prURL}}
		m.claim("answer", decision.Key(decision.PointWorkflowMerge, decision.ObjectPR(12, head)), time.Now())
		m.req.Worktree = ""
		m.req.Decider = decision.KindHuman
		m.cfg.Reviewers = []hostconfig.Reviewer{rv("supply-chain", "never"), rv("injection", "never")}
		return m, head
	}
	t.Run("approved", func(t *testing.T) {
		m, head := setup(t)
		m.req.Approved = true
		m.merge(head)
		m.mergedDone(head)
		if m.reviewerRan() {
			t.Error("a reviewer ran for an approved merge")
		}
	})
	t.Run("not approved", func(t *testing.T) {
		m, head := setup(t)
		m.merge(head)
		m.refused(StepTrigger, "approved")
	})
}

// A red check stays a 🤖 Returned for a human decider too: the decision is only asked on a green
// floor. Fails when decideMerge runs before the checks, or a red check becomes a Question.
func TestMergeRedStaysReturned(t *testing.T) {
	m := newMergeFix(t)
	m.req.Decider = decision.KindHuman
	pushed := m.commitWorkflow("ci.yml", preMergeWF)
	m.recordPush(pushed)
	tgit(t, m.wt, "reset", "-q", "--hard", "HEAD~1")
	head := m.commit(".github/workflows/ci.yml", preMergeWF+"# rewritten\n")
	m.originAt(head)
	m.startMerge(head)
	m.merge(head)
	m.refused(StepAncestry, pushed)
	if m.row().Decision != "" {
		t.Errorf("row decision %q on a red check, want none", m.row().Decision)
	}
}

// A Decision the forge never takes stops the merge: the merge's own 🤖 Returned for the step
// decision, the row returned with the fixed reason. Fails when the agent merges without its
// Decision, or the failure posts the push's Returned (a push command) instead of the merge's.
func TestMergeDecisionPostFailedReturns(t *testing.T) {
	old := decisionPostWaits
	decisionPostWaits = []time.Duration{0}
	t.Cleanup(func() { decisionPostWaits = old })
	m, head := readyMerge(t)
	m.req.Decider = decision.KindAgent
	m.forge.refuse = func(body string) bool {
		return strings.HasPrefix(body, protocol.Robot+" "+protocol.Heading("kind_decision", "nl"))
	}
	if err := Merge(context.Background(), m.deps, m.req, 12, head); err == nil {
		t.Error("Merge reported no error for a Decision it could not post")
	}
	body := m.refused(StepDecision, protocol.Heading("note_decision_post_failed", "nl"))
	if !strings.Contains(body, "gh pr merge 12") {
		t.Errorf("not the merge's Returned:\n%s", body)
	}
	if row := m.row(); row.Reason != ReasonDecisionPostFailed {
		t.Errorf("reason %q, want %q", row.Reason, ReasonDecisionPostFailed)
	}
}

// The merge Question stays under GitHub's limit with a huge diff, cut at a line. Fails when
// askMerge posts the diff uncut.
func TestMergeQuestionFitsComment(t *testing.T) {
	diff := strings.Repeat("+ a line of a long workflow\n", 4000)
	body, ok := fitMergeQuestion(func(d string) string {
		return renderMergeQuestion(mergeQuestionInput{PR: 12, Head: strings.Repeat("a", 40), Branch: branch, Diff: d}, "nl")
	}, diff)
	if !ok {
		t.Fatal("a Vraag with a long diff did not fit")
	}
	if n := len([]rune(body)); n >= maxComment {
		t.Errorf("Vraag of %d characters, want under %d", n, maxComment)
	}
	if !strings.Contains(body, "+ a line of a long workflow\n") {
		t.Error("the cut diff lost every line")
	}
}

// Every merge fetches the default branch together with the PR's branch, whatever the decider:
// the squash is measured against it. Red when fetchArgs leaves it out.
func TestMergeAlwaysFetchesDefault(t *testing.T) {
	defaultRef := "+refs/heads/main:refs/remotes/origin/main"
	for _, tc := range []struct {
		decider  decision.DeciderKind
		approved bool
	}{{"", false}, {decision.KindRule, false}, {decision.KindHuman, true}, {decision.KindHuman, false}, {decision.KindAgent, false}} {
		m := &merging{push: push{req: Request{URL: "https://x/r.git", Branch: "b", Default: "main", Decider: tc.decider}},
			pr: 12, head: strings.Repeat("a", 40), approved: tc.approved}
		if !slices.Contains(m.fetchArgs(), defaultRef) {
			t.Errorf("decider %q approved %v: default branch not fetched", tc.decider, tc.approved)
		}
	}
}

// A merge for a repo whose owner has its own entry in token_files reads that owner's token file.
func TestMergeReadsTheTokenOfTheRepoOwner(t *testing.T) {
	m := newMergeFix(t)
	pushed := m.commitWorkflow("ci.yml", preMergeWF)
	m.recordPush(pushed)
	head := m.commit("fragments/396.md", "- fragment\n")
	m.originAt(head)
	m.startMerge(head)
	owner := filepath.Join(m.dir, "owner.token")
	if err := os.WriteFile(owner, []byte(workflowTok+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	m.cfg.TokenFiles = map[string]string{"O": owner}
	var read []string
	m.deps.ReadToken = func(path string) (string, error) {
		read = append(read, path)
		return ReadTokenFile(path)
	}
	m.merge(head)
	if strings.Join(read, ",") != owner {
		t.Errorf("token files read = %q, want only %s", read, owner)
	}
}
