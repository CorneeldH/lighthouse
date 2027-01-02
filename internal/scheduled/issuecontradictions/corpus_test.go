package issuecontradictions

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/CorneeldH/lighthouse/internal/runs"
	"github.com/CorneeldH/lighthouse/internal/scheduled"
	"github.com/CorneeldH/lighthouse/internal/workplace"
)

// The regression surface of these tests is what the agent gets to read (the corpus: which issues,
// how much of each, the exclusion list, the byte limit) and what the run may leave (Allowed,
// Cleanup). Each test names the production change that makes it fail.

// decodeCorpus is the corpus b as the skill reads it.
func decodeCorpus(t *testing.T, b []byte) corpusDoc {
	t.Helper()
	var c corpusDoc
	if err := json.Unmarshal(b, &c); err != nil {
		t.Fatalf("corpus is no JSON: %v", err)
	}
	return c
}

func build(t *testing.T, r *rig) ([]byte, corpusDoc) {
	t.Helper()
	env := r.env()
	b, _, err := buildCorpus(context.Background(), env.Forge, env.Repo.Labels)
	if err != nil {
		t.Fatalf("buildCorpus: %v", err)
	}
	if len(r.srv.Posts) != 0 {
		t.Errorf("buildCorpus wrote to the forge: %+v", r.srv.Posts)
	}
	return b, decodeCorpus(t, b)
}

func numbers(c corpusDoc) []int {
	var out []int
	for _, is := range c.Issues {
		out = append(out, is.Number)
	}
	return out
}

// Classification: behaviour. Fails if the corpus drops the title, labels, milestone or the last
// comments of an open issue, keeps more than maxComments comments, or does not cut a long body to
// maxIssueBody characters without breaking a multi-byte character.
func TestCorpusHasTitleCutBodyAndLastComments(t *testing.T) {
	r := newRig(t)
	long := strings.Repeat("é", maxIssueBody+50)
	r.issue(3, "someone", "drie", long, "2-area:web")
	r.srv.Issues[3]["milestone"] = map[string]any{"number": 4, "title": "v2", "state": "open"}
	r.srv.Issues[3]["comments"] = maxComments + 1
	r.srv.Comments = map[int][]map[string]any{}
	for i := range maxComments + 1 {
		r.srv.Comments[3] = append(r.srv.Comments[3], map[string]any{"id": 100 + i, "body": fmt.Sprintf("comment %d", i),
			"created_at": fmt.Sprintf("2026-12-0%dT05:00:00Z", i+1), "user": map[string]any{"login": "someone"}})
	}
	_, c := build(t, r)
	i := slices.IndexFunc(c.Issues, func(is corpusIssue) bool { return is.Number == 3 })
	if i < 0 {
		t.Fatalf("issue 3 is not in the corpus: %v", numbers(c))
	}
	got := c.Issues[i]
	if got.Title != "drie" || !slices.Equal(got.Labels, []string{"2-area:web"}) || got.Milestone != "v2" {
		t.Errorf("issue 3 = %+v, want title drie, label 2-area:web, milestone v2", got)
	}
	if n := utf8.RuneCountInString(got.Body); n != maxIssueBody || !utf8.ValidString(got.Body) {
		t.Errorf("body is %d characters (valid UTF-8 %v), want %d", n, utf8.ValidString(got.Body), maxIssueBody)
	}
	want := []string{"comment 1", "comment 2", "comment 3"}
	if !slices.Equal(got.Comments, want) {
		t.Errorf("comments = %q, want the last %d: %q", got.Comments, maxComments, want)
	}
}

// Classification: behaviour. Fails if a closed issue or the open decision issue of this job gets
// into the corpus: the model would report on its own report.
func TestCorpusLeavesOutClosedAndDecisionIssue(t *testing.T) {
	r := newRig(t)
	r.issue(5, "someone", "dicht", "closed body")
	r.srv.Issues[5]["state"] = "closed"
	r.decision(9, "fp")
	_, c := build(t, r)
	if got := numbers(c); !slices.Equal(got, []int{1, 2}) {
		t.Fatalf("corpus issues = %v, want [1 2]", got)
	}
}

// Classification: behaviour. Fails if the corpus can grow over maxCorpus bytes, or drops issues
// without the line that says how many: 500 issues of maxIssueBody characters do not fit.
func TestCorpusFitsLimitAndSaysWhatItDropped(t *testing.T) {
	r := newRig(t)
	for n := 10; n < 510; n++ {
		r.issue(n, "someone", fmt.Sprintf("issue %d", n), strings.Repeat("x", maxIssueBody))
	}
	b, c := build(t, r)
	if len(b) > maxCorpus {
		t.Fatalf("corpus is %d bytes, the limit is %d", len(b), maxCorpus)
	}
	dropped := 502 - len(c.Issues)
	if dropped <= 0 {
		t.Fatalf("corpus kept all %d issues in %d bytes", len(c.Issues), len(b))
	}
	if want := fmt.Sprintf("afgekapt: %d issues", dropped); c.Truncated != want { // lighthouse: allow-language
		t.Errorf("truncated = %q, want %q", c.Truncated, want)
	}
	last := c.Issues[len(c.Issues)-1].Number
	if last != 509-dropped {
		t.Errorf("last kept issue is #%d, want #%d: the last issues drop first", last, 509-dropped)
	}
	// Tight: with the next issue the corpus would be over the limit, so none dropped too many.
	next := corpusIssue{Number: last + 1, Title: fmt.Sprintf("issue %d", last+1), Labels: []string{},
		Body: strings.Repeat("x", maxIssueBody), Comments: []string{}}
	c.Issues = append(c.Issues, next)
	c.Truncated = ""
	if dropped > 1 {
		c.Truncated = fmt.Sprintf("afgekapt: %d issues", dropped-1) // lighthouse: allow-language
	}
	more, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if len(more)+1 <= maxCorpus {
		t.Errorf("issue #%d would still fit (%d bytes), but was dropped", next.Number, len(more)+1)
	}
}

// Classification: behaviour. Fails if cut cuts a text of exactly n characters, keeps one of
// n+1, counts bytes instead of characters, or splits a multi-byte character.
func TestCorpusCutBoundary(t *testing.T) {
	for _, r := range []string{"x", "é", "€", "𝄞"} { // 1, 2, 3 and 4 bytes
		exact := strings.Repeat(r, maxIssueBody)
		if got := cut(exact, maxIssueBody); got != exact {
			t.Errorf("%q: %d characters were cut", r, maxIssueBody)
		}
		got := cut(exact+r, maxIssueBody)
		if n := utf8.RuneCountInString(got); n != maxIssueBody || !utf8.ValidString(got) || !strings.HasSuffix(got, "…") {
			t.Errorf("%q: %d+1 characters give %d characters (valid %v), want %d ending in …",
				r, maxIssueBody, n, utf8.ValidString(got), maxIssueBody)
		}
	}
}

// Classification: behaviour. Fails if the exclusion list at the top of the corpus misses a rule
// key of the fixed rules, or names one that is not a rule: the model would report again what
// `lighthouse contradictions` already reports.
func TestCorpusExcludesEveryFixedRule(t *testing.T) {
	r := newRig(t)
	b, c := build(t, r)
	// A literal list, not contradiction.RuleKeys: a Stage that listed nothing, or something else,
	// fails here; TestRuleKeysAreEveryRuleKeyConstant keeps RuleKeys complete.
	want := []string{"blocked-without-relation", "blocked-lapsed", "relation-without-label", "two-wait-labels",
		"action-with-block", "active-status-with-block", "closed-milestone", "wait-cycle"}
	if !slices.Equal(c.Excluded, want) {
		t.Fatalf("excluded = %q, want %q", c.Excluded, want)
	}
	if i, j := strings.Index(string(b), `"excluded_rules"`), strings.Index(string(b), `"issues"`); i < 0 || i > j {
		t.Errorf("the exclusion list is not above the issues")
	}
}

// Classification: behaviour. Fails if Allowed lets any path but the result file through.
func TestCorpusAllowedOnlyResultFile(t *testing.T) {
	j := bind(t)
	if !j.Allowed(resultPath) {
		t.Fatalf("Allowed(%s) = false", resultPath)
	}
	for _, p := range []string{corpusPath, "x/" + resultPath, "README.md", resultPath + ".bak"} {
		if j.Allowed(p) {
			t.Errorf("Allowed(%s) = true, want false", p)
		}
	}
}

// gitRepo is a fresh git repository with one commit, for Stage and Cleanup.
func gitRepo(t *testing.T) string {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init", "-q", "-b", "main"},
		{"-c", "user.name=t", "-c", "user.email=t@e", "commit", "-q", "--allow-empty", "-m", "c"}} {
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	return dir
}

// stageEnv is the env of a run in a git work tree, with the open run row of runID.
func stageEnv(r *rig, dir, runID string) scheduled.Env {
	env := r.env()
	env.Dir, env.Repo.Dir, env.Run = dir, dir, workplace.ExecRunner()
	env.History = []runs.Row{{ID: 1, Schedule: Name, Open: true,
		Verdict: scheduled.Record{Verdict: scheduled.Verdict{RunID: runID}}.Encode()}}
	return env
}

func exists(t *testing.T, path string) bool {
	t.Helper()
	_, err := os.Lstat(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	return err == nil
}

// Classification: behaviour. Fails if Stage does not write the corpus where the launch command
// points, or Cleanup leaves it or its directories behind.
func TestCorpusStageWritesAndCleanupRemoves(t *testing.T) {
	r := newRig(t)
	dir := gitRepo(t)
	env := stageEnv(r, dir, "contradictions-x")
	j := bind(t)
	if err := j.Stage(context.Background(), env, scheduled.Verdict{}); err != nil {
		t.Fatalf("Stage: %v", err)
	}
	b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(corpusPath)))
	if err != nil {
		t.Fatalf("corpus not staged: %v", err)
	}
	if got := numbers(decodeCorpus(t, b)); !slices.Equal(got, []int{1, 2}) {
		t.Errorf("staged issues = %v, want [1 2]", got)
	}
	if err := os.WriteFile(filepath.Join(dir, resultPath), []byte(`{"candidates":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := j.Cleanup(context.Background(), env, dir); err != nil {
		t.Fatalf("Cleanup: %v", err)
	}
	if exists(t, filepath.Join(dir, ".lighthouse")) {
		t.Errorf("Cleanup left .lighthouse behind")
	}
	if len(r.srv.Posts) != 0 {
		t.Errorf("Stage or Cleanup wrote to the forge: %+v", r.srv.Posts)
	}
}

// Classification: behaviour. Fails if Cleanup accepts a run without a result file or with a
// blank one: Postcheck would then end the run done, and the Gate would skip the same issues the
// next week without a scan.
func TestCorpusCleanupWithoutResultFails(t *testing.T) {
	for name, body := range map[string]string{"missing": "", "blank": " \n"} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			dir := gitRepo(t)
			if body != "" {
				if err := os.WriteFile(filepath.Join(dir, resultPath), []byte(body), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if err := bind(t).Cleanup(context.Background(), stageEnv(r, dir, "contradictions-x"), dir); err == nil {
				t.Fatal("Cleanup = nil without a result")
			}
		})
	}
}

// Classification: behaviour. Fails if Cleanup fails a repeated Postcheck after Finish published
// this run (the open decision issue carries its run id), or accepts a missing result when the
// decision issue carries another run.
func TestCorpusCleanupAfterPublish(t *testing.T) {
	for name, tc := range map[string]struct {
		run  string
		want bool
	}{"this run": {"contradictions-old", true}, "other run": {"contradictions-x", false}} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			r.decision(9, "fp")
			dir := gitRepo(t)
			err := bind(t).Cleanup(context.Background(), stageEnv(r, dir, tc.run), dir)
			if (err == nil) != tc.want {
				t.Fatalf("Cleanup = %v, want ok %v", err, tc.want)
			}
		})
	}
}

// Classification: wiring. Fails if Stage or Cleanup run on the unconfigured registry instance.
func TestCorpusUnboundStageAndCleanup(t *testing.T) {
	j := New()
	if err := j.Stage(context.Background(), scheduled.Env{}, scheduled.Verdict{}); !errors.Is(err, errUnbound) {
		t.Errorf("Stage = %v, want errUnbound", err)
	}
	if err := j.Cleanup(context.Background(), scheduled.Env{}, t.TempDir()); !errors.Is(err, errUnbound) {
		t.Errorf("Cleanup = %v, want errUnbound", err)
	}
}
