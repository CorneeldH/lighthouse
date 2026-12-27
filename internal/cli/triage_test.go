package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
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

	"github.com/CorneeldH/lighthouse/internal/dirglob"
	"github.com/CorneeldH/lighthouse/internal/flock"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/forge/forgetest"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/runs"
	"github.com/CorneeldH/lighthouse/internal/store"
	tri "github.com/CorneeldH/lighthouse/internal/triage"
)

// triageToml is a dispatchable repo with [controller.triage], the labels of lighthouse and the
// board options triage reads and sets.
const triageToml = `[project]
language = "nl"

[forge]
repo = "o/r"

[forge.board]
project_number = 3
project_id = "PVT_x"
status_field_id = "SF"
priority_field_id = "PF"

[forge.board.status_options]
"To do" = "t1"
"In progress" = "p1"
"Controller" = "c1"
"On hold" = "h1"

[forge.board.priority_options]
P0 = "q0"
P1 = "q1"

[labels]
blocked_issue = "3-blocked-issue"
blocked_external = "3-blocked-external"
needs_session = "3-needs-session"
needs_action = "3-needs-action"
area_prefix = "2-area:"

[controller]

[controller.triage]

[usage_guard]
controller = true
`

// withTriage puts lines under [controller.triage] of triageToml.
func withTriage(lines string) string {
	return strings.Replace(triageToml, "[controller.triage]\n", "[controller.triage]\n"+lines, 1)
}

type triageFix struct {
	env   triageEnv
	db    string
	srv   *forgetest.Server
	dir   string // the main checkout
	judge *fakeJudge
	brake *fakeBrake
}

// gitIn runs git in dir and returns its trimmed output.
func gitIn(dir string, args ...string) (string, error) {
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git %v: %w\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out)), nil
}

func mustGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := gitIn(dir, args...)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// isolateGit gives git a fixed identity and no user or system config for the test.
func isolateGit(t *testing.T) {
	t.Helper()
	for k, v := range map[string]string{
		"GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@t", "GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@t",
		"GIT_CONFIG_GLOBAL": "/dev/null", "GIT_CONFIG_SYSTEM": "/dev/null",
	} {
		t.Setenv(k, v)
	}
}

// triageFixture is a main checkout with toml as lighthouse.toml and the route skill, a bare origin
// with main pushed, a host.toml listing the checkout, a fake GitHub with token login lh-bot (lh-bot
// and alice are admin), a fake judge, an open brake, a superpowers plugin with one skill and a
// user settings file that does not exist.
func triageFixture(t *testing.T, toml string) *triageFix {
	t.Helper()
	isolateGit(t)
	root := t.TempDir()
	bare, dir := filepath.Join(root, "origin.git"), filepath.Join(root, "work")
	mustGit(t, root, "init", "-q", "--bare", "-b", "main", bare)
	mustGit(t, root, "init", "-q", "-b", "main", dir)
	mustGit(t, dir, "remote", "add", "origin", bare)
	if err := os.WriteFile(filepath.Join(dir, "lighthouse.toml"), []byte(toml), 0o644); err != nil {
		t.Fatal(err)
	}
	route := filepath.Join(dir, ".claude", "skills", "lighthouse-route-issue")
	if err := os.MkdirAll(route, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(route, "SKILL.md"), []byte("---\nname: lighthouse-route-issue\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustGit(t, dir, "add", "lighthouse.toml", ".claude")
	mustGit(t, dir, "commit", "-q", "-m", "init (#3)")
	mustGit(t, dir, "push", "-q", "origin", "main")

	tenv, db := tickFixture(t, dir)
	srv := fakeForge(t, &tenv)
	srv.Roles = map[string]string{"lh-bot": "admin", "alice": "admin"}
	srv.ProjectID = "PVT_x"
	srv.Issues = map[int]map[string]any{}

	plugin := t.TempDir()
	skill := filepath.Join(plugin, "skills", "writing-plans")
	if err := os.MkdirAll(skill, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skill, "SKILL.md"), []byte("---\nname: writing-plans\ndescription: Plans.\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	plugins := filepath.Join(t.TempDir(), "installed_plugins.json")
	data := fmt.Sprintf(`{"plugins": {"superpowers@x": [{"scope": "user", "installPath": %q}]}}`, plugin)
	if err := os.WriteFile(plugins, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}

	fx := &triageFix{db: db, srv: srv, dir: dir, brake: &fakeBrake{closeAfter: -1}}
	fx.judge = &fakeJudge{t: t, dir: dir, answers: map[int]string{}, prompts: map[int]string{},
		dirs: map[int]string{}, files: map[int][]string{}, cfgs: map[int]judgeConfig{}}
	fx.env = triageEnv{tickEnv: tenv, Judge: fx.judge.judge, Brake: fx.brake, PluginsFile: plugins,
		SettingsFile: filepath.Join(t.TempDir(), "settings.json")}
	return fx
}

func (fx *triageFix) run(opts triageOpts) (out, errOut string, err error) {
	var o, e bytes.Buffer
	err = triage(context.Background(), fx.env, opts, fx.db, &o, &e)
	return o.String(), e.String(), err
}

// issue adds an open issue of alice in open milestone 1 to the fake; mod may change it.
func (fx *triageFix) issue(n int, labels ...string) map[string]any {
	ls := []any{}
	for _, l := range labels {
		ls = append(ls, map[string]any{"name": l})
	}
	it := map[string]any{"number": n, "title": "Issue " + strconv.Itoa(n), "state": "open", "body": "Body.",
		"user": map[string]any{"login": "alice"}, "labels": ls, "updated_at": "2026-10-30T10:00:00Z",
		"node_id": "I_" + strconv.Itoa(n), "html_url": "https://github.com/o/r/issues/" + strconv.Itoa(n),
		"milestone": map[string]any{"number": 1, "title": "M2", "state": "open", "description": "Doel."}}
	fx.srv.Issues[n] = it
	return it
}

// onBoard puts issue n on the board as item PVTI_<n> with status option status.
func (fx *triageFix) onBoard(n int, status string, extra map[string]any) {
	fx.srv.BoardNodes = append(fx.srv.BoardNodes,
		boardNode("PVTI_"+strconv.Itoa(n), status, issueContent(n, "Issue "+strconv.Itoa(n), extra)))
}

// fakeJudge answers a fixed structured_output per issue number and records each call: the prompt,
// the directory it ran in, the files in that directory at the time, and the config.
type fakeJudge struct {
	t       *testing.T
	dir     string // the main checkout, where no judgment may run
	mu      sync.Mutex
	answers map[int]string
	errs    map[int]error // a failed judgment instead of an answer
	calls   []int
	prompts map[int]string
	dirs    map[int]string
	files   map[int][]string // the non-directories under dirs[n], relative, sorted
	cfgs    map[int]judgeConfig
}

var promptIssue = regexp.MustCompile(`(?m)^issue number: #([0-9]+)$`)

func (j *fakeJudge) judge(_ context.Context, dir, prompt string, cfg judgeConfig) ([]byte, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if !strings.HasPrefix(filepath.Base(dir), "lighthouse-triage-") || dir == j.dir {
		j.t.Errorf("judge dir = %q, want a lighthouse-triage-* export, not the main checkout %q", dir, j.dir)
	}
	m := promptIssue.FindStringSubmatch(prompt)
	if m == nil {
		j.t.Errorf("prompt names no issue number:\n%s", prompt)
		return nil, errors.New("no issue")
	}
	n, _ := strconv.Atoi(m[1])
	j.calls = append(j.calls, n)
	j.prompts[n] = prompt
	j.dirs[n], j.cfgs[n] = dir, cfg
	j.files[n] = treeFiles(j.t, dir)
	if err := j.errs[n]; err != nil {
		return nil, err
	}
	ans, ok := j.answers[n]
	if !ok {
		j.t.Errorf("unexpected judgment of #%d", n)
		return nil, errors.New("no answer")
	}
	return []byte(`{"type":"result","is_error":false,"structured_output":` + ans + `}`), nil
}

// treeFiles lists the non-directories under dir, relative and slash-separated, sorted.
func treeFiles(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		out = append(out, filepath.ToSlash(rel))
		return err
	})
	if err != nil {
		t.Errorf("walk %s: %v", dir, err)
	}
	slices.Sort(out)
	return out
}

func (j *fakeJudge) called() []int {
	j.mu.Lock()
	defer j.mu.Unlock()
	return append([]int{}, j.calls...)
}

// answer is a judgment: no redundancy, headless, without design questions.
func answer(route string, gate int, sub string) string {
	return answerWith(route, gate, sub, nil)
}

// estimateOf is a valid estimate field of the given size.
func estimateOf(size string) map[string]any { return map[string]any{"size": size, "reason": ""} }

func answerWith(route string, gate int, sub string, extra map[string]any) string {
	m := map[string]any{"route_line": route, "gate": gate, "sub": sub, "redundancy": "none",
		"redundancy_issue": 0, "redundancy_evidence": "", "headless": true, "headless_reason": "",
		"design_questions": []any{},
		"estimate_dev":     estimateOf("S"),
		"estimate_agent":   estimateOf("XS"),
		"estimate_lead":    estimateOf("M")}
	for k, v := range extra {
		m[k] = v
	}
	b, err := json.Marshal(m)
	if err != nil {
		panic(err)
	}
	return string(b)
}

func forward(n int) string {
	return answer("#"+strconv.Itoa(n)+" Poort 4b: writing-plans — plan ligt klaar", 4, "b")
}

func stopAt1(n int) string {
	return answer("#"+strconv.Itoa(n)+" Poort 1: lighthouse-write-issue — recept bestaat", 1, "")
}

// fakeBrake is open until closeAfter checks have passed; a negative closeAfter never closes.
type fakeBrake struct {
	closeAfter int
	calls      int
	reason     string
}

func (b *fakeBrake) Check() (string, bool) {
	b.calls++
	if b.closeAfter >= 0 && b.calls > b.closeAfter {
		return b.reason, false
	}
	return "", true
}

// triageWrites are the writes the round sent, in order: "comment <n>: <first line>",
// "AddToBoard <content>" and "SetStatus <item> <option>". A failed POST is in it too.
func triageWrites(srv *forgetest.Server) []string {
	var out []string
	for _, p := range srv.Posts {
		parts := strings.Split(p.Path, "/") // /repos/o/r/issues/7/comments
		switch {
		case p.Path == "/graphql": // a read
		case p.Method == "PATCH" && len(parts) == 7 && parts[3] == "projectsV2": // /users/o/projectsV2/3/items/5000
			id, _ := strconv.Atoi(parts[6])
			fields, _ := p.Body["fields"].([]any)
			field, _ := fields[0].(map[string]any)
			out = append(out, fmt.Sprintf("SetStatus %v %v", srv.BoardNodes[id-5000]["id"], field["value"]))
		case p.Method == "POST" && len(parts) == 6 && parts[3] == "projectsV2": // /users/o/projectsV2/3/items
			number := int(p.Body["number"].(float64))
			out = append(out, fmt.Sprintf("AddToBoard %v", srv.Issues[number]["node_id"]))
		case p.Method == "POST" && len(parts) == 7 && parts[6] == "labels": // /repos/o/r/issues/7/labels
			out = append(out, fmt.Sprintf("labels %s: add %v", parts[5], p.Body["labels"]))
		case len(parts) == 7 && parts[6] == "comments":
			body, _ := p.Body["body"].(string)
			first, _, _ := strings.Cut(body, "\n")
			out = append(out, "comment "+parts[5]+": "+first)
		default:
			out = append(out, "POST "+p.Path)
		}
	}
	return out
}

func exitCode(err error) int {
	if err == nil {
		return 0
	}
	var ee *exitError
	if errors.As(err, &ee) {
		return ee.code
	}
	return -1
}

func summary(c, j, f, d, o, inv, w, s, e int) string {
	return fmt.Sprintf("lighthouse: triage o/r: candidates %d, judgments %d, forwarded %d, design %d, other %d, invalid %d, running work %d, skipped %d, errors %d\n",
		c, j, f, d, o, inv, w, s, e)
}

const (
	marker4b = `<!-- lighthouse: {"kind":"triage","version":1,"gate":"4b"} -->`
	robotHO  = "🤖 Handoff"
)

func assertWrites(t *testing.T, srv *forgetest.Server, want ...string) {
	t.Helper()
	if got := triageWrites(srv); !slices.Equal(got, want) {
		t.Errorf("writes:\n got %q\nwant %q", got, want)
	}
}

func TestTriageForwardsWithNightHandoff(t *testing.T) {
	fx := triageFixture(t, triageToml)
	fx.issue(7, "2-area:cli")
	fx.onBoard(7, "t1", nil)
	fx.judge.answers[7] = forward(7)

	_, errOut, err := fx.run(triageOpts{})
	if err != nil {
		t.Fatalf("triage = %v\n%s", err, errOut)
	}
	assertWrites(t, fx.srv, "comment 7: "+marker4b, "comment 7: "+robotHO, "SetStatus PVTI_7 c1")
	posted := bodies(fx.srv, 7)
	if len(posted) == 2 {
		want := "🤖 Handoff\nissue: #7\nworktree: " + fx.dir + "\nbranch: main\nnext: /lighthouse-start-issue 7\nwhen: night"
		if posted[1] != want {
			t.Errorf("handoff = %q, want %q", posted[1], want)
		}
	}
	if errOut != summary(1, 1, 1, 0, 0, 0, 0, 0, 0) {
		t.Errorf("errOut = %q", errOut)
	}
}

func TestTriageAddsIssueToBoard(t *testing.T) {
	fx := triageFixture(t, triageToml)
	fx.issue(7, "2-area:cli")
	fx.judge.answers[7] = forward(7)

	if _, errOut, err := fx.run(triageOpts{}); err != nil {
		t.Fatalf("triage = %v\n%s", err, errOut)
	}
	assertWrites(t, fx.srv, "comment 7: "+marker4b, "comment 7: "+robotHO, "AddToBoard I_7", "SetStatus item-I_7 c1")
}

func TestTriageNoWaitForNight(t *testing.T) {
	fx := triageFixture(t, withTriage("wait_for_night = false\n"))
	fx.issue(7, "2-area:cli")
	fx.onBoard(7, "t1", nil)
	fx.judge.answers[7] = forward(7)

	if _, errOut, err := fx.run(triageOpts{}); err != nil {
		t.Fatalf("triage = %v\n%s", err, errOut)
	}
	assertWrites(t, fx.srv, "comment 7: "+marker4b, "SetStatus PVTI_7 c1")
}

func TestTriageDesignAndStops(t *testing.T) {
	fx := triageFixture(t, triageToml)
	for _, n := range []int{8, 9, 10, 11} {
		fx.issue(n, "2-area:cli")
		fx.onBoard(n, "t1", nil)
	}
	fx.srv.Issues[11]["user"] = map[string]any{"login": "mallory"} // no role: not in answer_permissions
	fx.judge.answers[11] = forward(11)
	fx.judge.answers[8] = answerWith("#8 Poort 4c: brainstorming — richting open", 4, "c", map[string]any{
		"design_questions": []any{map[string]any{"question": "Welke kant?", "options": []any{"Links", "Rechts"}, "recommended": 0}}})
	fx.judge.answers[9] = stopAt1(9)
	fx.judge.answers[10] = answerWith("#10 Poort 4b: writing-plans — x", 4, "b", map[string]any{
		"redundancy": "duplicate", "redundancy_issue": 7})

	_, errOut, err := fx.run(triageOpts{})
	if err != nil {
		t.Fatalf("triage = %v\n%s", err, errOut)
	}
	assertWrites(t, fx.srv,
		`comment 8: <!-- lighthouse: {"kind":"triage","version":1,"gate":"4c"} -->`,
		"labels 8: add [3-needs-session]",
		`comment 9: <!-- lighthouse: {"kind":"triage","version":1,"gate":"1"} -->`,
		`comment 10: <!-- lighthouse: {"kind":"triage","version":1,"gate":"4b"} -->`,
		`comment 11: <!-- lighthouse: {"kind":"triage","version":1,"gate":"4b"} -->`)
	if errOut != summary(4, 4, 0, 1, 3, 0, 0, 0, 0) {
		t.Errorf("errOut = %q", errOut)
	}
	if b := bodies(fx.srv, 8); len(b) != 1 || !strings.Contains(b[0], "Welke kant?") {
		t.Errorf("4c comment = %q, want the design question", b)
	}
}

// openBlockedBy gives issue n an open blocked_by relation to issue blocker.
func (fx *triageFix) openBlockedBy(n, blocker int) {
	fx.srv.BlockedBy = map[int][]map[string]any{n: {{"number": blocker, "state": "open", "repository_url": fx.srv.URL() + "/repos/o/r"}}}
}

// An open blocker without a label is no stop: the judge sees gates 1 to 4, and the route lands
// as a plain comment, with no status Controller and no handoff.
//
// Production change that turns it red: GateZero stopping on an open blocker makes the prompt
// say "Gate 0 is already decided by Go" and writes the gate-0 marker; judgedRow without
// RowBlocked adds SetStatus Controller and a handoff comment.
func TestTriageFixedBlockIsJudged(t *testing.T) {
	fx := triageFixture(t, triageToml)
	fx.issue(11, "2-area:cli")
	fx.openBlockedBy(11, 5)
	fx.judge.answers[11] = answer("#11 Poort 4b: writing-plans — volgorde ligt vast", 4, "b")

	if _, errOut, err := fx.run(triageOpts{}); err != nil {
		t.Fatalf("triage = %v\n%s", err, errOut)
	}
	p := fx.judge.prompts[11]
	if !strings.Contains(p, "judge gates 1 to 4") || !strings.Contains(p, "blocked_by: #5 (open)") || strings.Contains(p, "Gate 0 is already decided by Go") {
		t.Errorf("prompt does not hand the open blocker to the judge:\n%s", p)
	}
	assertWrites(t, fx.srv, `comment 11: <!-- lighthouse: {"kind":"triage","version":1,"gate":"4b","blockers":[5],"label":null} -->`)
	if b := bodies(fx.srv, 11); len(b) != 1 || !strings.Contains(strings.ReplaceAll(b[0], "\u200d", ""), "blocker #5 open") {
		t.Errorf("comment = %q, want the reason to end with blocker #5 open", b)
	}
}

// A blocked_external label stays a fixed gate-0 stop, also with an open blocker.
//
// Production change that turns it red: GateZero without the blocked_external stop, or without
// its Blockers, changes the prompt, the marker or the blockers in it.
func TestTriageExternalBlockStaysGate0(t *testing.T) {
	fx := triageFixture(t, triageToml)
	fx.issue(12, "2-area:cli", "3-blocked-external")
	fx.openBlockedBy(12, 5)
	fx.judge.answers[12] = answer("", 0, "")

	if _, errOut, err := fx.run(triageOpts{}); err != nil {
		t.Fatalf("triage = %v\n%s", err, errOut)
	}
	if p := fx.judge.prompts[12]; !strings.Contains(p, "Gate 0 is already decided by Go") {
		t.Errorf("prompt lacks the fixed gate 0:\n%s", p)
	}
	assertWrites(t, fx.srv, `comment 12: <!-- lighthouse: {"kind":"triage","version":1,"gate":"0","blockers":[5],"label":"3-blocked-external"} -->`)
}

// The judgment sees the git log of origin after the fetch, and the other issues of the milestone.
func TestTriagePromptFacts(t *testing.T) {
	fx := triageFixture(t, triageToml)
	fx.issue(7, "2-area:cli")
	fx.onBoard(7, "t1", nil)
	fx.issue(8, "2-area:cli")["title"] = "Buurman"
	fx.srv.Issues[9] = map[string]any{"number": 9, "title": "Al klaar", "state": "closed",
		"closed_at": time.Now().UTC().Format(time.RFC3339),
		"milestone": map[string]any{"number": 1, "title": "M2", "state": "open"}}
	fx.judge.answers[7] = stopAt1(7)
	fx.judge.answers[8] = stopAt1(8)
	other := filepath.Join(t.TempDir(), "other")
	mustGit(t, filepath.Dir(other), "clone", "-q", mustGit(t, fx.dir, "remote", "get-url", "origin"), other)
	mustGit(t, other, "commit", "-q", "--allow-empty", "-m", "fix: de kern (#7)")
	mustGit(t, other, "commit", "-q", "--allow-empty", "-m", "feat: iets anders (#70)")
	mustGit(t, other, "push", "-q", "origin", "main")

	if _, errOut, err := fx.run(triageOpts{}); err != nil {
		t.Fatalf("triage = %v\n%s", err, errOut)
	}
	p := fx.judge.prompts[7]
	for _, want := range []string{"fix: de kern (#7)", "#8 Buurman", "#9 Al klaar"} {
		if !strings.Contains(p, want) {
			t.Errorf("prompt lacks %q:\n%s", want, p)
		}
	}
	if strings.Contains(p, "#70") {
		t.Errorf("prompt has the commit of #70:\n%s", p)
	}
}

func TestTriageInvariantNoJudgment(t *testing.T) {
	fx := triageFixture(t, triageToml)
	fx.issue(12)
	fx.onBoard(12, "t1", nil)

	_, errOut, err := fx.run(triageOpts{})
	if err != nil {
		t.Fatalf("triage = %v\n%s", err, errOut)
	}
	assertWrites(t, fx.srv, `comment 12: <!-- lighthouse: {"kind":"triage","version":1,"gate":"invariant"} -->`)
	if c := fx.judge.called(); len(c) != 0 {
		t.Errorf("judged %v, want no judgment for a broken invariant", c)
	}
	if errOut != summary(1, 0, 0, 0, 1, 0, 0, 0, 0) {
		t.Errorf("errOut = %q", errOut)
	}
}

func TestTriageSecondRoundIdle(t *testing.T) {
	fx := triageFixture(t, triageToml)
	fx.issue(7, "2-area:cli")
	fx.onBoard(7, "t1", nil)
	fx.judge.answers[7] = forward(7)
	if _, errOut, err := fx.run(triageOpts{}); err != nil {
		t.Fatalf("first round = %v\n%s", err, errOut)
	}
	first := triageWrites(fx.srv)
	if len(first) != 3 {
		t.Fatalf("first round wrote %q, want comment, handoff and status", first)
	}

	_, errOut, err := fx.run(triageOpts{})
	if err != nil {
		t.Fatalf("second round = %v\n%s", err, errOut)
	}
	if got := triageWrites(fx.srv); len(got) != len(first) {
		t.Errorf("second round wrote %q", got[len(first):])
	}
	if c := fx.judge.called(); len(c) != 1 {
		t.Errorf("judgments = %v, want only the one of the first round", c)
	}
	if errOut != summary(0, 0, 0, 0, 0, 0, 0, 0, 0) {
		t.Errorf("second errOut = %q", errOut)
	}
}

func TestTriageSecondRoundIdleWriteToken(t *testing.T) {
	fx := triageFixture(t, withTriage("wait_for_night = false\n"))
	fx.srv.Roles["lh-bot"] = "write"
	fx.issue(7, "2-area:cli")
	fx.onBoard(7, "t1", nil)
	fx.judge.answers[7] = forward(7)
	if _, errOut, err := fx.run(triageOpts{}); err != nil {
		t.Fatalf("first round = %v\n%s", err, errOut)
	}
	assertWrites(t, fx.srv, "comment 7: "+marker4b, "SetStatus PVTI_7 c1")

	if _, errOut, err := fx.run(triageOpts{}); err != nil {
		t.Fatalf("second round = %v\n%s", err, errOut)
	}
	assertWrites(t, fx.srv, "comment 7: "+marker4b, "SetStatus PVTI_7 c1")
}

func TestTriageBoardBlocker(t *testing.T) {
	fx := triageFixture(t, triageToml)
	fx.issue(17, "2-area:cli")
	fx.onBoard(17, "t1", map[string]any{"blockedBy": map[string]any{"nodes": []any{map[string]any{
		"number": 5, "state": "OPEN", "repository": map[string]any{"nameWithOwner": "o/r"},
	}}}})
	fx.judge.answers[17] = answer("#17 Poort 4b: writing-plans — x", 4, "b")

	if _, errOut, err := fx.run(triageOpts{}); err != nil {
		t.Fatalf("triage = %v\n%s", err, errOut)
	}
	assertWrites(t, fx.srv, `comment 17: <!-- lighthouse: {"kind":"triage","version":1,"gate":"4b","blockers":[5],"label":null} -->`)
	// The one read is BoardItems' own; triage adds none for an issue on the board.
	if n := fx.srv.Count("/repos/o/r/issues/17/dependencies/blocked_by"); n != 1 {
		t.Errorf("blocked_by REST reads = %d, want 1 (the board's) for an issue on the board", n)
	}
}

func TestTriageMilestonesOnly(t *testing.T) {
	for _, tc := range []struct {
		name  string
		toml  string
		judge []int
		reads int // requests on the comments of #7: none for an issue the cheap rules reject
	}{
		{"default true", triageToml, nil, 0},
		{"false", withTriage("milestones_only = false\n"), []int{7}, 3}, // gather, recheck, post
	} {
		t.Run(tc.name, func(t *testing.T) {
			fx := triageFixture(t, tc.toml)
			delete(fx.issue(7, "2-area:cli"), "milestone")
			fx.onBoard(7, "t1", nil)
			fx.judge.answers[7] = stopAt1(7)
			if _, errOut, err := fx.run(triageOpts{}); err != nil {
				t.Fatalf("triage = %v\n%s", err, errOut)
			}
			if got := fx.judge.called(); !slices.Equal(got, tc.judge) {
				t.Errorf("judged %v, want %v", got, tc.judge)
			}
			if n := fx.srv.Count("/repos/o/r/issues/7/comments"); n != tc.reads {
				t.Errorf("requests on the comments of #7 = %d, want %d", n, tc.reads)
			}
		})
	}
}

func TestTriageRunningWork(t *testing.T) {
	fx := triageFixture(t, triageToml)
	for _, n := range []int{13, 14, 15, 16} {
		fx.issue(n, "2-area:cli")
		fx.onBoard(n, "t1", nil)
	}
	fx.srv.Pulls = []map[string]any{
		{"number": 40, "title": "Iets", "body": "Refs #13", "head": map[string]any{"ref": "feature-x"}},
		{"number": 41, "title": "Ander", "body": "Zie #130 en #150", "head": map[string]any{"ref": "other"}},
	}
	mustGit(t, fx.dir, "push", "-q", "origin", "HEAD:refs/heads/issue-14-x")
	wt := filepath.Join(t.TempDir(), "wt15")
	mustGit(t, fx.dir, "worktree", "add", "-q", "-b", "issue-15-y", wt)
	wt, err := filepath.EvalSymlinks(wt)
	if err != nil {
		t.Fatal(err)
	}
	run, err := runs.Take(context.Background(), openStore(t, fx.db), runs.Claim{Repo: "o/r", Issue: 16,
		SessionID: "aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee", Mode: "start", Trigger: "handoff", TriggerKey: "start:16",
		Command: "/lighthouse-start-issue 16", Now: time.Date(2026, 10, 31, 10, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatal(err)
	}

	_, errOut, err := fx.run(triageOpts{})
	if err != nil {
		t.Fatalf("triage = %v\n%s", err, errOut)
	}
	want := "lighthouse: triage o/r#13: running work: PR #40\n" +
		"lighthouse: triage o/r#14: running work: branch origin/issue-14-x\n" +
		"lighthouse: triage o/r#15: running work: branch issue-15-y, worktree " + wt + "\n" +
		"lighthouse: triage o/r#16: running work: run " + strconv.FormatInt(run.ID, 10) + "\n" +
		summary(0, 0, 0, 0, 0, 0, 4, 0, 0)
	if errOut != want {
		t.Errorf("errOut:\n%s\nwant:\n%s", errOut, want)
	}
	assertWrites(t, fx.srv)
	if c := fx.judge.called(); len(c) != 0 {
		t.Errorf("judged %v, want none", c)
	}
}

// onSecondRead runs f once, at the second comments read of issue n: the read of the recheck.
func onSecondRead(fx *triageFix, n int, f func()) {
	var mu sync.Mutex
	reads := 0
	fx.srv.BeforeComments = func(got int) {
		if got != n {
			return
		}
		mu.Lock()
		defer mu.Unlock()
		reads++
		if reads == 2 {
			f()
		}
	}
}

func TestTriageRecheckSkips(t *testing.T) {
	fx := triageFixture(t, triageToml)
	fx.issue(7, "2-area:cli")
	fx.onBoard(7, "t1", nil)
	fx.judge.answers[7] = forward(7)
	onSecondRead(fx, 7, func() {
		fx.srv.BoardNodes[0] = boardNode("PVTI_7", "p1", issueContent(7, "Issue 7", nil))
	})

	_, errOut, err := fx.run(triageOpts{})
	if err != nil {
		t.Fatalf("triage = %v\n%s", err, errOut)
	}
	assertWrites(t, fx.srv)
	if want := "lighthouse: triage o/r#7: changed since gather, skipped\n" + summary(1, 1, 0, 0, 0, 0, 0, 1, 0); errOut != want {
		t.Errorf("errOut = %q, want %q", errOut, want)
	}
}

// A board column that status_options does not list (Done, Review) is not "no status": the
// issue is no candidate, and a move into it before the recheck is a change.
func TestTriageUnlistedStatus(t *testing.T) {
	t.Run("gather", func(t *testing.T) {
		fx := triageFixture(t, triageToml)
		fx.issue(7, "2-area:cli")
		fx.onBoard(7, "d1", nil)

		_, errOut, err := fx.run(triageOpts{})
		if err != nil {
			t.Fatalf("triage = %v\n%s", err, errOut)
		}
		assertWrites(t, fx.srv)
		if c := fx.judge.called(); len(c) != 0 {
			t.Errorf("judged %v, want none for an issue in an unlisted column", c)
		}
		if errOut != summary(0, 0, 0, 0, 0, 0, 0, 0, 0) {
			t.Errorf("errOut = %q", errOut)
		}
	})
	t.Run("recheck", func(t *testing.T) {
		fx := triageFixture(t, triageToml)
		fx.issue(7, "2-area:cli")
		fx.onBoard(7, "", nil) // on the board without a status
		fx.judge.answers[7] = forward(7)
		onSecondRead(fx, 7, func() {
			fx.srv.BoardNodes[0] = boardNode("PVTI_7", "d1", issueContent(7, "Issue 7", nil))
		})

		_, errOut, err := fx.run(triageOpts{})
		if err != nil {
			t.Fatalf("triage = %v\n%s", err, errOut)
		}
		assertWrites(t, fx.srv)
		if want := "lighthouse: triage o/r#7: changed since gather, skipped\n" + summary(1, 1, 0, 0, 0, 0, 0, 1, 0); errOut != want {
			t.Errorf("errOut = %q, want %q", errOut, want)
		}
	})
}

// earlierBoardRead reads the board of fx's repo once, as an earlier process would, through the
// forge cache of fx.env: the item table saved there then holds every item the board lists now.
func (fx *triageFix) earlierBoardRead(t *testing.T) {
	t.Helper()
	repo, err := repoconfig.Load(fx.dir)
	if err != nil {
		t.Fatal(err)
	}
	rf, err := newForgeOpener(fx.env.Getenv, fx.env.ForgeURL).forRepo(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rf.BoardItems(context.Background()); err != nil {
		t.Fatal(err)
	}
}

// The board lists no archived item, but GitHub still has it: an issue whose item an earlier
// board read saw and that is archived since is skipped with a line, never judged and never
// written, and an item archived before the recheck is a change.
func TestTriageArchivedItem(t *testing.T) {
	t.Run("gather", func(t *testing.T) {
		fx := triageFixture(t, triageToml)
		fx.issue(7, "2-area:cli")
		fx.onBoard(7, "t1", nil)
		fx.earlierBoardRead(t)
		fx.srv.BoardNodes[0]["isArchived"] = true

		_, errOut, err := fx.run(triageOpts{})
		if err != nil {
			t.Fatalf("triage = %v\n%s", err, errOut)
		}
		assertWrites(t, fx.srv)
		if c := fx.judge.called(); len(c) != 0 {
			t.Errorf("judged %v, want none for an archived item", c)
		}
		if want := "lighthouse: triage o/r#7: archived board item, skipped\n" + summary(0, 0, 0, 0, 0, 0, 0, 1, 0); errOut != want {
			t.Errorf("errOut = %q, want %q", errOut, want)
		}
	})
	t.Run("recheck", func(t *testing.T) {
		fx := triageFixture(t, triageToml)
		fx.issue(7, "2-area:cli")
		fx.onBoard(7, "t1", nil)
		fx.judge.answers[7] = forward(7)
		onSecondRead(fx, 7, func() {
			node := boardNode("PVTI_7", "t1", issueContent(7, "Issue 7", nil))
			node["isArchived"] = true
			fx.srv.BoardNodes[0] = node
		})

		_, errOut, err := fx.run(triageOpts{})
		if err != nil {
			t.Fatalf("triage = %v\n%s", err, errOut)
		}
		assertWrites(t, fx.srv)
		if want := "lighthouse: triage o/r#7: changed since gather, skipped\n" + summary(1, 1, 0, 0, 0, 0, 0, 1, 0); errOut != want {
			t.Errorf("errOut = %q, want %q", errOut, want)
		}
	})
}

// An item the board read did not list, but the issue's own read finds, carries no blockers:
// they come from the REST read (decision 10), never from the empty list of that item.
func TestTriageItemOffBoardListReadsBlockers(t *testing.T) {
	fx := triageFixture(t, triageToml)
	fx.issue(11, "2-area:cli")
	fx.openBlockedBy(11, 5)
	fx.judge.answers[11] = answer("#11 Poort 4b: writing-plans — x", 4, "b")
	var once sync.Once
	fx.srv.BeforeComments = func(n int) {
		if n == 11 {
			once.Do(func() { fx.onBoard(11, "t1", nil) }) // after the board read, before the item read
		}
	}

	if _, errOut, err := fx.run(triageOpts{}); err != nil {
		t.Fatalf("triage = %v\n%s", err, errOut)
	}
	assertWrites(t, fx.srv, `comment 11: <!-- lighthouse: {"kind":"triage","version":1,"gate":"4b","blockers":[5],"label":null} -->`)
	if n := fx.srv.Count("/repos/o/r/issues/11/dependencies/blocked_by"); n != 1 {
		t.Errorf("blocked_by REST reads = %d, want 1", n)
	}
}

func TestTriageRecheckSeesNewWork(t *testing.T) {
	for _, tc := range []struct {
		name string
		work func(t *testing.T, fx *triageFix) func()
	}{
		{"run", func(t *testing.T, fx *triageFix) func() {
			conn := openStore(t, fx.db)
			return func() {
				_, err := runs.Take(context.Background(), conn, runs.Claim{Repo: "o/r", Issue: 7,
					SessionID: "aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee", Mode: "start", Trigger: "handoff",
					TriggerKey: "start:7", Command: "/lighthouse-start-issue 7", Now: time.Now()})
				if err != nil {
					t.Errorf("claim: %v", err)
				}
			}
		}},
		{"branch", func(t *testing.T, fx *triageFix) func() {
			return func() {
				if _, err := gitIn(fx.dir, "push", "-q", "origin", "HEAD:refs/heads/issue-7-z"); err != nil {
					t.Errorf("push: %v", err)
				}
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fx := triageFixture(t, triageToml)
			fx.issue(7, "2-area:cli")
			fx.onBoard(7, "t1", nil)
			fx.judge.answers[7] = forward(7)
			onSecondRead(fx, 7, tc.work(t, fx))

			_, errOut, err := fx.run(triageOpts{})
			if err != nil {
				t.Fatalf("triage = %v\n%s", err, errOut)
			}
			assertWrites(t, fx.srv)
			if want := "lighthouse: triage o/r#7: changed since gather, skipped\n" + summary(1, 1, 0, 0, 0, 0, 0, 1, 0); errOut != want {
				t.Errorf("errOut = %q, want %q", errOut, want)
			}
		})
	}
}

func TestTriageMaxForwarded(t *testing.T) {
	fx := triageFixture(t, withTriage("max_forwarded = 1\n"))
	for _, n := range []int{7, 8} {
		fx.issue(n, "2-area:cli")
		fx.onBoard(n, "t1", nil)
		fx.judge.answers[n] = forward(n)
	}
	_, errOut, err := fx.run(triageOpts{})
	if err != nil {
		t.Fatalf("triage = %v\n%s", err, errOut)
	}
	assertWrites(t, fx.srv, "comment 7: "+marker4b, "comment 7: "+robotHO, "SetStatus PVTI_7 c1")
	if c := fx.judge.called(); !slices.Equal(c, []int{7}) {
		t.Errorf("judged %v, want [7]", c)
	}
	if errOut != summary(2, 1, 1, 0, 0, 0, 0, 0, 0) {
		t.Errorf("errOut = %q", errOut)
	}
}

func TestTriageMaxJudgments(t *testing.T) {
	fx := triageFixture(t, withTriage("max_judgments = 2\n"))
	for _, n := range []int{7, 8, 9} {
		fx.issue(n, "2-area:cli")
		fx.onBoard(n, "t1", nil)
		fx.judge.answers[n] = stopAt1(n)
	}
	_, errOut, err := fx.run(triageOpts{})
	if err != nil {
		t.Fatalf("triage = %v\n%s", err, errOut)
	}
	if c := fx.judge.called(); !slices.Equal(c, []int{7, 8}) {
		t.Errorf("judged %v, want [7 8]", c)
	}
	if errOut != summary(3, 2, 0, 0, 2, 0, 0, 0, 0) {
		t.Errorf("errOut = %q", errOut)
	}
}

// An invariant issue costs no judgment (decision 1): after max_judgments the round judges no
// more, but an invariant issue later in the list still gets its comment.
func TestTriageMaxJudgmentsKeepsInvariant(t *testing.T) {
	fx := triageFixture(t, withTriage("max_judgments = 1\n"))
	for _, n := range []int{7, 8} {
		fx.issue(n, "2-area:cli")
		fx.onBoard(n, "t1", nil)
		fx.judge.answers[n] = stopAt1(n)
	}
	fx.issue(12) // breaks the invariant; sorted last
	fx.onBoard(12, "t1", nil)

	_, errOut, err := fx.run(triageOpts{})
	if err != nil {
		t.Fatalf("triage = %v\n%s", err, errOut)
	}
	if c := fx.judge.called(); !slices.Equal(c, []int{7}) {
		t.Errorf("judged %v, want [7]", c)
	}
	assertWrites(t, fx.srv,
		`comment 7: <!-- lighthouse: {"kind":"triage","version":1,"gate":"1"} -->`,
		`comment 12: <!-- lighthouse: {"kind":"triage","version":1,"gate":"invariant"} -->`)
	if errOut != summary(3, 1, 0, 0, 2, 0, 0, 0, 0) {
		t.Errorf("errOut = %q", errOut)
	}
}

func TestTriageInvalidJudgment(t *testing.T) {
	fx := triageFixture(t, triageToml)
	fx.issue(7, "2-area:cli")
	fx.onBoard(7, "t1", nil)
	fx.judge.answers[7] = answer("#7 Poort 4: writing-plans — plan", 4, "")

	_, errOut, err := fx.run(triageOpts{})
	if err != nil {
		t.Fatalf("triage = %v, want nil: an invalid judgment is no failed round\n%s", err, errOut)
	}
	assertWrites(t, fx.srv)
	want := "lighthouse: triage o/r#7: invalid judgment: gate 4 without sub-letter\n" + summary(1, 1, 0, 0, 0, 1, 0, 0, 0)
	if errOut != want {
		t.Errorf("errOut = %q, want %q", errOut, want)
	}
}

// A timeout counts as an invalid judgment; any other failed judgment is an error of the issue.
func TestTriageJudgeFails(t *testing.T) {
	for _, tc := range []struct {
		name    string
		err     error
		code    int
		line    string
		summary string
	}{
		{"timeout", fmt.Errorf("claude: %w", context.DeadlineExceeded), 0,
			"lighthouse: triage o/r#7: invalid judgment: claude: context deadline exceeded\n", summary(1, 1, 0, 0, 0, 1, 0, 0, 0)},
		{"failure", errors.New("claude: exit status 1: not logged in"), 2,
			"lighthouse: triage o/r#7: judge: claude: exit status 1: not logged in\n", summary(1, 1, 0, 0, 0, 0, 0, 0, 1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fx := triageFixture(t, triageToml)
			fx.issue(7, "2-area:cli")
			fx.onBoard(7, "t1", nil)
			fx.judge.errs = map[int]error{7: tc.err}
			_, errOut, err := fx.run(triageOpts{})
			if exitCode(err) != tc.code {
				t.Errorf("triage = %v, want exit code %d", err, tc.code)
			}
			if errOut != tc.line+tc.summary {
				t.Errorf("errOut = %q, want %q", errOut, tc.line+tc.summary)
			}
			assertWrites(t, fx.srv)
		})
	}
}

func TestTriageStepFailsContinues(t *testing.T) {
	fx := triageFixture(t, triageToml)
	for _, n := range []int{7, 8} {
		fx.issue(n, "2-area:cli")
		fx.onBoard(n, "t1", nil)
		fx.judge.answers[n] = forward(n)
	}
	fx.srv.Fail = map[string]int{"POST /repos/o/r/issues/7/comments": 500}

	_, errOut, err := fx.run(triageOpts{})
	if exitCode(err) != 2 {
		t.Fatalf("triage = %v, want exit code 2\n%s", err, errOut)
	}
	assertWrites(t, fx.srv, "comment 7: "+marker4b, "comment 8: "+marker4b, "comment 8: "+robotHO, "SetStatus PVTI_8 c1")
	if !strings.HasPrefix(errOut, "lighthouse: triage o/r#7: comment: ") {
		t.Errorf("errOut = %q, want a comment step line for #7 first", errOut)
	}
	if !strings.HasSuffix(errOut, summary(2, 2, 1, 0, 0, 0, 0, 0, 1)) {
		t.Errorf("errOut = %q", errOut)
	}
}

func TestTriageBlockedByFailsNoWrite(t *testing.T) {
	fx := triageFixture(t, triageToml)
	fx.issue(7, "2-area:cli") // not on the board: blocked_by comes from REST
	fx.issue(8, "2-area:cli")
	fx.onBoard(8, "t1", nil)
	fx.judge.answers[8] = forward(8)
	fx.srv.Fail = map[string]int{"GET /repos/o/r/issues/7/dependencies/blocked_by": 500}

	_, errOut, err := fx.run(triageOpts{})
	if exitCode(err) != 2 {
		t.Fatalf("triage = %v, want exit code 2\n%s", err, errOut)
	}
	assertWrites(t, fx.srv, "comment 8: "+marker4b, "comment 8: "+robotHO, "SetStatus PVTI_8 c1")
	if c := fx.judge.called(); !slices.Equal(c, []int{8}) {
		t.Errorf("judged %v, want only #8", c)
	}
	if !strings.HasPrefix(errOut, "lighthouse: triage o/r#7: gather: ") {
		t.Errorf("errOut = %q, want a gather line for #7", errOut)
	}
	if !strings.HasSuffix(errOut, summary(1, 1, 1, 0, 0, 0, 0, 0, 1)) {
		t.Errorf("errOut = %q", errOut)
	}
}

func TestTriageBrakeAtStart(t *testing.T) {
	fx := triageFixture(t, triageToml)
	fx.issue(7, "2-area:cli")
	fx.brake.closeAfter, fx.brake.reason = 0, "usage: not measured"

	_, errOut, err := fx.run(triageOpts{})
	if exitCode(err) != 1 {
		t.Fatalf("triage = %v, want exit code 1", err)
	}
	if errOut != "lighthouse: triage skipped: usage: not measured\n" {
		t.Errorf("errOut = %q", errOut)
	}
	for _, key := range []string{"/user", "/users/o/projectsV2/3/items", "/repos/o/r/issues"} {
		if n := fx.srv.Count(key); n != 0 {
			t.Errorf("%s requests = %d, want 0 after a closed brake", key, n)
		}
	}
	if _, err := os.Stat(fx.db); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("database opened before the brake: %v", err)
	}
}

func TestTriageBrakeMidRound(t *testing.T) {
	fx := triageFixture(t, triageToml)
	for _, n := range []int{7, 8} {
		fx.issue(n, "2-area:cli")
		fx.onBoard(n, "t1", nil)
		fx.judge.answers[n] = stopAt1(n)
	}
	fx.brake.closeAfter, fx.brake.reason = 2, "usage: session 87%, week 10%"

	_, errOut, err := fx.run(triageOpts{})
	if err != nil {
		t.Fatalf("triage = %v, want nil: the round ran\n%s", err, errOut)
	}
	assertWrites(t, fx.srv, `comment 7: <!-- lighthouse: {"kind":"triage","version":1,"gate":"1"} -->`)
	if want := "lighthouse: triage stopped: usage: session 87%, week 10%\n" + summary(2, 1, 0, 0, 1, 0, 0, 0, 0); errOut != want {
		t.Errorf("errOut = %q, want %q", errOut, want)
	}
	if _, err := os.Stat(fx.judge.dirs[7]); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("export %q after the brake: %v, want it removed", fx.judge.dirs[7], err)
	}
}

// writeFiles writes name-content pairs into dir.
func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// The judgment runs in an export of origin/main: only what is tracked there, without an
// export-ignore file, a local commit, an untracked or an ignored file. The export is gone after the
// round; the handoff still names the main checkout.
func TestTriageJudgesInExport(t *testing.T) {
	fx := triageFixture(t, triageToml)
	writeFiles(t, fx.dir, map[string]string{".gitattributes": "secret.txt export-ignore\n",
		"secret.txt": "secret\n", ".gitignore": ".env\n"})
	mustGit(t, fx.dir, "add", ".gitattributes", "secret.txt", ".gitignore")
	mustGit(t, fx.dir, "commit", "-q", "-m", "attributes")
	mustGit(t, fx.dir, "push", "-q", "origin", "main")
	writeFiles(t, fx.dir, map[string]string{"local.txt": "local\n"})
	mustGit(t, fx.dir, "add", "local.txt")
	mustGit(t, fx.dir, "commit", "-q", "-m", "local only")
	writeFiles(t, fx.dir, map[string]string{"u.txt": "untracked\n", ".env": "TOKEN=x\n"})
	local := filepath.Join(fx.dir, ".claude", "skills", "local-skill")
	if err := os.MkdirAll(local, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFiles(t, local, map[string]string{"SKILL.md": "---\nname: local-skill\n---\n"})
	fx.issue(7, "2-area:cli")
	fx.onBoard(7, "t1", nil)
	fx.judge.answers[7] = forward(7)

	if _, errOut, err := fx.run(triageOpts{}); err != nil {
		t.Fatalf("triage = %v\n%s", err, errOut)
	}
	want := []string{".claude/skills/lighthouse-route-issue/SKILL.md", ".gitattributes", ".gitignore", "lighthouse.toml"}
	if got := fx.judge.files[7]; !slices.Equal(got, want) {
		t.Errorf("judgment saw %q, want %q", got, want)
	}
	if p := fx.judge.prompts[7]; !strings.Contains(p, "- lighthouse-route-issue:") || strings.Contains(p, "local-skill") {
		t.Errorf("prompt catalog is not that of the export:\n%s", p)
	}
	if _, err := os.Stat(fx.judge.dirs[7]); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("export %q after the round: %v, want it removed", fx.judge.dirs[7], err)
	}
	if b := bodies(fx.srv, 7); len(b) != 2 || !strings.Contains(b[1], "\nworktree: "+fx.dir+"\n") {
		t.Errorf("comments = %q, want a handoff with worktree: %s", b, fx.dir)
	}
}

// All judgments of one repo in one round share one export.
func TestTriageOneExportPerRepo(t *testing.T) {
	fx := triageFixture(t, triageToml)
	for _, n := range []int{7, 8} {
		fx.issue(n, "2-area:cli")
		fx.onBoard(n, "t1", nil)
		fx.judge.answers[n] = stopAt1(n)
	}

	if _, errOut, err := fx.run(triageOpts{}); err != nil {
		t.Fatalf("triage = %v\n%s", err, errOut)
	}
	if d := fx.judge.dirs; d[7] == "" || d[7] != d[8] {
		t.Errorf("judgment dirs = %v, want one export for #7 and #8", d)
	}
}

// Without the route skill on origin the repo is skipped before any judgment, and its export is gone.
func TestTriageSkipsWithoutRouteSkill(t *testing.T) {
	fx := triageFixture(t, triageToml)
	mustGit(t, fx.dir, "rm", "-q", "-r", ".claude/skills/lighthouse-route-issue")
	mustGit(t, fx.dir, "commit", "-q", "-m", "no route skill")
	mustGit(t, fx.dir, "push", "-q", "origin", "main")
	fx.issue(7, "2-area:cli")
	fx.onBoard(7, "t1", nil)
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)

	_, errOut, err := fx.run(triageOpts{})
	if exitCode(err) != 2 {
		t.Fatalf("triage = %v, want exit code 2\n%s", err, errOut)
	}
	if !strings.Contains(errOut, "lighthouse: skip ") || !strings.Contains(errOut, ": origin/main: route skill missing") ||
		!strings.Contains(errOut, "lighthouse-route-issue") {
		t.Errorf("errOut = %q, want a skip for the missing route skill on origin/main", errOut)
	}
	if got := fx.judge.called(); len(got) != 0 {
		t.Errorf("judged %v, want none", got)
	}
	if left, _ := dirglob.Glob(tmp, "lighthouse-triage-*"); len(left) != 0 {
		t.Errorf("exports left after the skip: %q", left)
	}
}

// A settings file that is no JSON skips the repo before any judgment.
func TestTriageSettingsInvalid(t *testing.T) {
	fx := triageFixture(t, triageToml)
	if err := os.WriteFile(fx.env.SettingsFile, []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	fx.issue(7, "2-area:cli")
	fx.onBoard(7, "t1", nil)

	_, errOut, err := fx.run(triageOpts{})
	if exitCode(err) != 2 {
		t.Fatalf("triage = %v, want exit code 2\n%s", err, errOut)
	}
	if !strings.Contains(errOut, "lighthouse: skip ") || !strings.Contains(errOut, fx.env.SettingsFile) {
		t.Errorf("errOut = %q, want a skip naming %s", errOut, fx.env.SettingsFile)
	}
	if got := fx.judge.called(); len(got) != 0 {
		t.Errorf("judged %v, want none", got)
	}
}

// The judgment gets env and modelSettings of the user's settings, and nothing else of them.
func TestTriageSettingsPassed(t *testing.T) {
	fx := triageFixture(t, triageToml)
	settings := `{"env":{"A":"1"},"modelSettings":{"effort":"high"},"permissions":{"allow":["Read(//**)"]}}`
	if err := os.WriteFile(fx.env.SettingsFile, []byte(settings), 0o644); err != nil {
		t.Fatal(err)
	}
	fx.issue(7, "2-area:cli")
	fx.onBoard(7, "t1", nil)
	fx.judge.answers[7] = stopAt1(7)

	if _, errOut, err := fx.run(triageOpts{}); err != nil {
		t.Fatalf("triage = %v\n%s", err, errOut)
	}
	cfg := fx.judge.cfgs[7]
	if !slices.Equal(cfg.Env, []string{"A=1"}) {
		t.Errorf("Env = %q, want [A=1]", cfg.Env)
	}
	if want := `{"disableAllHooks":true,"modelSettings":{"effort":"high"}}`; cfg.Settings != want {
		t.Errorf("Settings = %s, want %s", cfg.Settings, want)
	}
}

func TestTriageNoRepoEnabled(t *testing.T) {
	fx := triageFixture(t, strings.Replace(triageToml, "[controller.triage]\n", "", 1))
	_, errOut, err := fx.run(triageOpts{})
	if exitCode(err) != 1 {
		t.Fatalf("triage = %v, want exit code 1", err)
	}
	if errOut != "lighthouse: no repo with [controller.triage]\n" {
		t.Errorf("errOut = %q", errOut)
	}
	if fx.brake.calls != 0 {
		t.Errorf("brake checked %d times, want 0", fx.brake.calls)
	}
}

func TestTriageRepoNotTriageable(t *testing.T) {
	fx := triageFixture(t, strings.Replace(triageToml, "\"To do\" = \"t1\"\n", "", 1))
	fx.issue(7, "2-area:cli")
	_, errOut, err := fx.run(triageOpts{})
	if exitCode(err) != 2 {
		t.Fatalf("triage = %v, want exit code 2\n%s", err, errOut)
	}
	if want := "lighthouse: skip " + fx.dir + ": missing forge.board.status_options.To do\n"; errOut != want {
		t.Errorf("errOut = %q, want %q", errOut, want)
	}
}

// A [controller.triage] error skips the repo with exit code 2, under --dry-run too: a typo in
// max_judgments must not fall back to 15 judgments.
func TestTriageConfigError(t *testing.T) {
	for _, tc := range []struct {
		name string
		opts triageOpts
	}{
		{"live", triageOpts{}},
		{"dry run", triageOpts{DryRun: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fx := triageFixture(t, withTriage("max_judgment = 3\n"))
			fx.issue(7, "2-area:cli")
			fx.onBoard(7, "t1", nil)
			fx.judge.answers[7] = stopAt1(7)

			out, errOut, err := fx.run(tc.opts)
			if exitCode(err) != 2 {
				t.Fatalf("triage = %v, want exit code 2\n%s", err, errOut)
			}
			if want := "lighthouse: skip " + fx.dir + ": " + fx.dir + "/lighthouse.toml: unknown key controller.triage.max_judgment\n"; errOut != want {
				t.Errorf("errOut = %q, want %q", errOut, want)
			}
			if c := fx.judge.called(); len(c) != 0 || out != "" {
				t.Errorf("judged %v, out %q; want nothing in a skipped repo", c, out)
			}
			assertWrites(t, fx.srv)
		})
	}
}

// An invalid milestone_title_exclude skips the repo with exit code 2, under --dry-run too: the
// filter must not silently fall away.
func TestTriageBadTitleExcludeSkipsRepo(t *testing.T) {
	for _, tc := range []struct {
		name string
		opts triageOpts
	}{
		{"live", triageOpts{}},
		{"dry run", triageOpts{DryRun: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fx := triageFixture(t, withTriage("milestone_title_exclude = \"(\"\n"))
			fx.issue(7, "2-area:cli")
			fx.onBoard(7, "t1", nil)
			fx.judge.answers[7] = stopAt1(7)

			out, errOut, err := fx.run(tc.opts)
			if exitCode(err) != 2 {
				t.Fatalf("triage = %v, want exit code 2\n%s", err, errOut)
			}
			if want := "lighthouse: skip " + fx.dir + ": controller.triage.milestone_title_exclude: "; !strings.HasPrefix(errOut, want) || strings.Count(errOut, "\n") != 1 {
				t.Errorf("errOut = %q, want prefix %q and one line", errOut, want)
			}
			if c := fx.judge.called(); len(c) != 0 || out != "" {
				t.Errorf("judged %v, out %q; want nothing in a skipped repo", c, out)
			}
			assertWrites(t, fx.srv)
		})
	}
}

func TestTriageTokenNotTrusted(t *testing.T) {
	t.Run("live", func(t *testing.T) {
		fx := triageFixture(t, triageToml)
		fx.srv.Roles["lh-bot"] = "write"
		fx.issue(7, "2-area:cli")
		fx.judge.answers[7] = forward(7)
		_, errOut, err := fx.run(triageOpts{})
		if exitCode(err) != 2 {
			t.Fatalf("triage = %v, want exit code 2\n%s", err, errOut)
		}
		if !strings.HasPrefix(errOut, "lighthouse: skip "+fx.dir+": ") || !strings.Contains(errOut, "answer_permissions") ||
			strings.Count(errOut, "\n") != 1 {
			t.Errorf("errOut = %q, want one skip line naming answer_permissions", errOut)
		}
		assertWrites(t, fx.srv)
		if c := fx.judge.called(); len(c) != 0 {
			t.Errorf("judged %v in a skipped repo", c)
		}
	})
	t.Run("dry run", func(t *testing.T) {
		fx := triageFixture(t, triageToml)
		fx.srv.Roles["lh-bot"] = "write"
		fx.issue(7, "2-area:cli")
		fx.judge.answers[7] = forward(7)
		out, errOut, err := fx.run(triageOpts{DryRun: true})
		if err != nil {
			t.Fatalf("triage = %v\n%s", err, errOut)
		}
		if !strings.HasPrefix(errOut, "lighthouse: warning: "+fx.dir+": ") || !strings.Contains(errOut, "answer_permissions") {
			t.Errorf("errOut = %q, want a warning naming answer_permissions", errOut)
		}
		if out != "o/r #7 Poort 4b: writing-plans — plan ligt klaar\n" {
			t.Errorf("out = %q", out)
		}
	})
}

func TestTriageLockHeld(t *testing.T) {
	fx := triageFixture(t, triageToml)
	dir := filepath.Join(fx.env.Getenv("XDG_RUNTIME_DIR"), "lighthouse")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	held, err := flock.TryLock(filepath.Join(dir, "triage.lock"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = held.Close() })

	_, errOut, err := fx.run(triageOpts{})
	if exitCode(err) != 1 {
		t.Fatalf("triage = %v, want exit code 1", err)
	}
	if errOut != "lighthouse: previous triage still running\n" {
		t.Errorf("errOut = %q", errOut)
	}
}

func TestTriageDryRun(t *testing.T) {
	fx := triageFixture(t, triageToml)
	fx.issue(7, "2-area:cli")
	fx.onBoard(7, "t1", nil)
	fx.issue(12) // breaks the invariant
	fx.judge.answers[7] = forward(7)

	out, errOut, err := fx.run(triageOpts{DryRun: true})
	if err != nil {
		t.Fatalf("triage = %v\n%s", err, errOut)
	}
	assertWrites(t, fx.srv)
	if want := "o/r #7 Poort 4b: writing-plans — plan ligt klaar\no/r #12 invariant\n"; out != want {
		t.Errorf("out = %q, want %q", out, want)
	}
}

func TestTriageDryRunIssues(t *testing.T) {
	fx := triageFixture(t, triageToml)
	fx.issue(7, "2-area:cli")
	fx.onBoard(7, "t1", nil)
	fx.issue(20, "2-area:cli")
	fx.onBoard(20, "p1", nil) // In progress: no candidate, but asked for
	fx.judge.answers[20] = stopAt1(20)

	out, errOut, err := fx.run(triageOpts{DryRun: true, Issues: []issueRef{{Repo: "o/r", Number: 20}}})
	if err != nil {
		t.Fatalf("triage = %v\n%s", err, errOut)
	}
	if c := fx.judge.called(); !slices.Equal(c, []int{20}) {
		t.Errorf("judged %v, want only #20", c)
	}
	if want := "o/r #20 Poort 1: lighthouse-write-issue — recept bestaat\n"; out != want {
		t.Errorf("out = %q, want %q", out, want)
	}
	assertWrites(t, fx.srv)
}

func TestTriageIssueWithoutDryRun(t *testing.T) {
	fx := triageFixture(t, triageToml)
	_, _, err := fx.run(triageOpts{Issues: []issueRef{{Repo: "o/r", Number: 7}}})
	if exitCode(err) != 2 || err.Error() != "--issue requires --dry-run" {
		t.Errorf("triage = %v (code %d), want code 2 with --issue requires --dry-run", err, exitCode(err))
	}
	if n := fx.srv.Count("/user"); n != 0 {
		t.Errorf("/user requests = %d, want 0", n)
	}
}

func TestParseIssueRef(t *testing.T) {
	got, err := parseIssueRef("o/r#12")
	if err != nil || got != (issueRef{Repo: "o/r", Number: 12}) {
		t.Errorf("parseIssueRef(o/r#12) = %+v, %v", got, err)
	}
	for _, bad := range []string{"o/r", "#12", "o/r#x", "r#12", "o/r#0", "o/#3"} {
		if got, err := parseIssueRef(bad); err == nil {
			t.Errorf("parseIssueRef(%q) = %+v, want an error", bad, got)
		}
	}
}

// The evidence of a "done" judgment is checked against the shas of the log of the issue.
func TestTriageEvidenceFromLog(t *testing.T) {
	for _, tc := range []struct {
		name     string
		evidence func(sha string) string
		valid    bool
	}{
		{"sha from the log", func(sha string) string { return sha[:12] }, true},
		{"sha not in the log", func(string) string { return "deadbeef" }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fx := triageFixture(t, triageToml)
			fx.issue(7, "2-area:cli")
			fx.onBoard(7, "t1", nil)
			other := filepath.Join(t.TempDir(), "other")
			mustGit(t, filepath.Dir(other), "clone", "-q", mustGit(t, fx.dir, "remote", "get-url", "origin"), other)
			mustGit(t, other, "commit", "-q", "--allow-empty", "-m", "fix: thing (#7)")
			mustGit(t, other, "push", "-q", "origin", "main")
			sha := strings.TrimSpace(mustGit(t, other, "rev-parse", "HEAD"))
			evidence := tc.evidence(sha)
			fx.judge.answers[7] = answerWith("#7 Poort 4b: writing-plans — x", 4, "b", map[string]any{
				"redundancy": "done", "redundancy_evidence": evidence})

			_, errOut, err := fx.run(triageOpts{})
			if err != nil {
				t.Fatalf("triage = %v\n%s", err, errOut)
			}
			b := bodies(fx.srv, 7)
			if tc.valid {
				if len(b) != 1 || !strings.Contains(b[0], evidence) {
					t.Errorf("comment = %q, want it to contain %q", b, evidence)
				}
				return
			}
			if len(b) != 0 || !strings.Contains(errOut, "invalid judgment") || !strings.Contains(errOut, "not in the git log") {
				t.Errorf("comments = %q errOut = %q, want an invalid judgment (not in the git log) and no comment", b, errOut)
			}
		})
	}
}

// A triage repo without its token is skipped with one line; the round goes on with the other
// repo, and ends with exit code 2.
func TestTriageSkipsRepoWithoutToken(t *testing.T) {
	fx := triageFixture(t, triageToml)
	fx.issue(7, "2-area:cli")
	fx.onBoard(7, "t1", nil)
	fx.judge.answers[7] = stopAt1(7)
	without := repoDir(t, strings.Replace(strings.Replace(triageToml, `repo = "o/r"`, `repo = "o/s"`, 1),
		"[forge.board]", "token_env = \"MISSING\"\n\n[forge.board]", 1))
	host := fmt.Sprintf("[dispatch]\nrepos = [%q, %q]\n", fx.dir, without)
	if err := os.WriteFile(fx.env.HostToml, []byte(host), 0o644); err != nil {
		t.Fatal(err)
	}

	_, errOut, err := fx.run(triageOpts{})
	if exitCode(err) != 2 {
		t.Fatalf("triage = %v, want exit code 2\n%s", err, errOut)
	}
	for _, want := range []string{"lighthouse: skip " + without + ": no GitHub token: set MISSING\n", summary(1, 1, 0, 0, 1, 0, 0, 0, 0)} {
		if !strings.Contains(errOut, want) {
			t.Errorf("errOut = %q, want it to contain %q", errOut, want)
		}
	}
	if got := fx.judge.called(); !slices.Equal(got, []int{7}) {
		t.Errorf("judged %v, want [7]", got)
	}
}

// With --issue for a repo whose forge fails to open, triage prints the skip line of that repo and
// not also "no repo ... with [controller.triage]": the repo is there, it only has no token.
func TestTriageIssueOfRepoWithoutToken(t *testing.T) {
	fx := triageFixture(t, triageToml)
	fx.issue(7, "2-area:cli")
	fx.onBoard(7, "t1", nil)
	fx.judge.answers[7] = stopAt1(7)
	without := repoDir(t, strings.Replace(strings.Replace(triageToml, `repo = "o/r"`, `repo = "o/s"`, 1),
		"[forge.board]", "token_env = \"MISSING\"\n\n[forge.board]", 1))
	host := fmt.Sprintf("[dispatch]\nrepos = [%q, %q]\n", fx.dir, without)
	if err := os.WriteFile(fx.env.HostToml, []byte(host), 0o644); err != nil {
		t.Fatal(err)
	}

	_, errOut, err := fx.run(triageOpts{DryRun: true, Issues: []issueRef{{Repo: "o/r", Number: 7}, {Repo: "o/s", Number: 7}}})
	if exitCode(err) != 2 {
		t.Fatalf("triage = %v, want exit code 2\n%s", err, errOut)
	}
	if want := "lighthouse: skip " + without + ": no GitHub token: set MISSING\n"; !strings.Contains(errOut, want) {
		t.Errorf("errOut = %q, want it to contain %q", errOut, want)
	}
	if strings.Contains(errOut, "no repo o/s") {
		t.Errorf("errOut = %q, want no \"no repo o/s\" line for a repo that is there", errOut)
	}
}

// Without a token and without a triage repo, triage still fails with exit code 2, as before
// forges were per repo, and not with the exit code 1 of "no repo".
func TestTriageNoRepoNoToken(t *testing.T) {
	fx := triageFixture(t, strings.Replace(triageToml, "[controller.triage]\n", "", 1))
	base := fx.env.Getenv
	fx.env.Getenv = func(k string) string {
		if k == "GH_TOKEN" || k == "GITHUB_TOKEN" {
			return ""
		}
		return base(k)
	}
	_, errOut, err := fx.run(triageOpts{})
	if exitCode(err) != 2 || err.Error() != "triage: no GitHub token: set GH_TOKEN or GITHUB_TOKEN" || errOut != "" {
		t.Errorf("triage = %v (exit %d), errOut %q; want exit 2 with the token error and no other output", err, exitCode(err), errOut)
	}
}

// boardReady asks a GitLab repo for its To do status only, a GitHub repo for the IDs too.
func TestBoardReadyPerKind(t *testing.T) {
	status := map[string]string{"To do": "To do"}
	rows := []struct {
		name string
		repo repoconfig.Repo
		want string
	}{
		{"gitlab", repoconfig.Repo{Kind: "gitlab", Board: &repoconfig.Board{StatusOptions: status}}, ""},
		{"gitlab without To do", repoconfig.Repo{Kind: "gitlab", Board: &repoconfig.Board{StatusOptions: map[string]string{}}}, "missing forge.board.status_options.To do"},
		{"github without project_id", repoconfig.Repo{Kind: "github", Board: &repoconfig.Board{StatusFieldID: "SF", StatusOptions: status}}, "forge.board.project_id is empty"},
		{"github without status_field_id", repoconfig.Repo{Kind: "github", Board: &repoconfig.Board{ProjectID: "P", StatusOptions: status}}, "forge.board.status_field_id is empty"},
		{"no board", repoconfig.Repo{Kind: "gitlab"}, "missing [forge.board]"},
	}
	for _, tc := range rows {
		t.Run(tc.name, func(t *testing.T) {
			err := boardReady(tc.repo)
			switch {
			case tc.want == "" && err != nil:
				t.Errorf("boardReady = %v, want nil", err)
			case tc.want != "" && (err == nil || err.Error() != tc.want):
				t.Errorf("boardReady = %v, want %q", err, tc.want)
			}
		})
	}
}

// Production change that turns it red: apply without issuestate.Apply on RowDesign writes no label.
func TestTriageDesignSetsNeedsSession(t *testing.T) {
	fx := triageFixture(t, triageToml)
	fx.issue(8, "2-area:cli")
	fx.onBoard(8, "t1", nil)
	fx.judge.answers[8] = answerWith("#8 Poort 4c: brainstorming — richting open", 4, "c", map[string]any{
		"design_questions": []any{map[string]any{"question": "Welke kant?", "options": []any{"Links", "Rechts"}, "recommended": 0}}})

	if _, errOut, err := fx.run(triageOpts{}); err != nil {
		t.Fatalf("triage = %v\n%s", err, errOut)
	}
	assertWrites(t, fx.srv,
		`comment 8: <!-- lighthouse: {"kind":"triage","version":1,"gate":"4c"} -->`,
		"labels 8: add [3-needs-session]")
}

// Production change that turns it red: judgedRow without the labels check forwards the issue.
func TestTriageNeedsLabelNotForwarded(t *testing.T) {
	for _, gate := range []struct {
		name   string
		ans    func(n int) string
		nr     int
		sub    string
		marker string
	}{
		{"4a", func(n int) string { return fmt.Sprintf("#%d Poort 4a: x — y", n) }, 4, "a", "4a"},
		{"4b", func(n int) string { return fmt.Sprintf("#%d Poort 4b: x — y", n) }, 4, "b", "4b"},
		{"2", func(n int) string { return fmt.Sprintf("#%d Poort 2: x — y", n) }, 2, "", "2"},
	} {
		t.Run(gate.name, func(t *testing.T) {
			fx := triageFixture(t, triageToml)
			fx.issue(7, "2-area:cli", "3-needs-action")
			fx.onBoard(7, "t1", nil)
			fx.judge.answers[7] = answerWith(gate.ans(7), gate.nr, gate.sub, nil)

			if _, errOut, err := fx.run(triageOpts{}); err != nil {
				t.Fatalf("triage = %v\n%s", err, errOut)
			}
			assertWrites(t, fx.srv, `comment 7: <!-- lighthouse: {"kind":"triage","version":1,"gate":"`+gate.marker+`"} -->`)
			if b := bodies(fx.srv, 7); len(b) != 1 || !strings.Contains(b[0], "3-needs-action") {
				t.Errorf("comment = %q, want one naming 3-needs-action", b)
			}
		})
	}
}

// Classification: contract. Fails when triage does not set Facts.PrioWeight from the milestone
// rank or the board blockers (the order falls back to band, then number), or counts a blocker
// of another repo. The candidates are of one band and max_forwarded = 1 shows which is judged first.
func TestTriageOrdersByPrioWeight(t *testing.T) {
	blockedBy := func(repo string, n int) map[string]any {
		return map[string]any{"blockedBy": map[string]any{"nodes": []any{map[string]any{
			"number": n, "state": "OPEN", "repository": map[string]any{"nameWithOwner": repo},
		}}}}
	}
	for _, tc := range []struct {
		name  string
		setup func(fx *triageFix)
		first int
	}{
		{"milestone rank", func(fx *triageFix) {
			fx.srv.Milestones = []map[string]any{
				{"number": 1, "title": "M1", "state": "open", "description": "Priority: 2"},
				{"number": 2, "title": "M2", "state": "open", "description": "Priority: 1"},
			}
			fx.issue(7, "2-area:cli")["milestone"] = fx.srv.Milestones[0]
			fx.issue(8, "2-area:cli")["milestone"] = fx.srv.Milestones[1]
			fx.onBoard(7, "t1", nil)
			fx.onBoard(8, "t1", nil)
		}, 8},
		{"board blocker of the same repo", func(fx *triageFix) {
			fx.srv.Milestones = []map[string]any{{"number": 1, "title": "M1", "state": "open", "description": "Priority: 1"}}
			for _, n := range []int{7, 8, 9} {
				fx.issue(n, "2-area:cli")["milestone"] = fx.srv.Milestones[0]
			}
			fx.onBoard(7, "t1", nil)
			fx.onBoard(8, "t1", nil)
			fx.onBoard(9, "c1", blockedBy("o/r", 8)) // #9 waits on #8: #8 weighs more
		}, 8},
		{"board blocker of another repo", func(fx *triageFix) {
			fx.srv.Milestones = []map[string]any{{"number": 1, "title": "M1", "state": "open", "description": "Priority: 1"}}
			for _, n := range []int{7, 8, 9} {
				fx.issue(n, "2-area:cli")["milestone"] = fx.srv.Milestones[0]
			}
			fx.onBoard(7, "t1", nil)
			fx.onBoard(8, "t1", nil)
			fx.onBoard(9, "c1", blockedBy("x/y", 8)) // counts for nothing: equal weights, lowest number first
		}, 7},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fx := triageFixture(t, withTriage("max_forwarded = 1\n"))
			tc.setup(fx)
			for _, n := range []int{7, 8} {
				fx.judge.answers[n] = forward(n)
			}
			if _, errOut, err := fx.run(triageOpts{}); err != nil {
				t.Fatalf("triage = %v\n%s", err, errOut)
			}
			if got := fx.judge.called(); !slices.Equal(got, []int{tc.first}) {
				t.Errorf("judged %v, want [%d]", got, tc.first)
			}
		})
	}
}

// Classification: contract. Fails when triage does not pass blocked_external (by the configured
// label name) to the prio weight: #9 carries it and waits on #8, so #8 gets nothing from #9 and
// ties with #7, which is judged first (lowest number). Without it #8 would weigh more and go first.
func TestTriageStuckWaiterGivesItsBlockerNothing(t *testing.T) {
	fx := triageFixture(t, withTriage("max_forwarded = 1\n"))
	ms := `{"number": 1, "title": "M1", "state": "open", "description": "Priority: 1"}`
	fx.srv.Milestones = []map[string]any{jsonObject(t, ms)}
	for n, label := range map[int]string{7: "2-area:cli", 8: "2-area:cli", 9: "3-blocked-external"} {
		maps.Copy(fx.issue(n, label), jsonObject(t, `{"milestone": `+ms+`}`))
	}
	fx.onBoard(7, "t1", nil)
	fx.onBoard(8, "t1", nil)
	stuck := jsonObject(t, `{"blockedBy": {"nodes": [{"number": 8, "state": "OPEN", "repository": {"nameWithOwner": "o/r"}}]},
		"labels": {"nodes": [{"name": "3-blocked-external"}]}}`)
	fx.onBoard(9, "c1", stuck)
	for _, n := range []int{7, 8} {
		fx.judge.answers[n] = forward(n)
	}
	if _, errOut, err := fx.run(triageOpts{}); err != nil {
		t.Fatalf("triage = %v\n%s", err, errOut)
	}
	if got := fx.judge.called(); !slices.Equal(got, []int{7}) {
		t.Errorf("judged %v, want [7]", got)
	}
}

// Classification: logic. Fails when label mode still demands a board in --dry-run.
func TestBoardReadyLabelMode(t *testing.T) {
	if err := boardReady(repoconfig.Repo{Kind: "github", StatusMode: "labels"}); err != nil {
		t.Errorf("boardReady in label mode = %v, want nil", err)
	}
}

// jsonObject decodes a JSON object literal of a test.
func jsonObject(t *testing.T, doc string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(doc), &m); err != nil {
		t.Fatalf("bad test JSON %s: %v", doc, err)
	}
	return m
}

// Classification: contract. Fails when apply writes a forward onto an issue with two active
// blockers: the guard before the first write is missing, so it touches the forge (nil here).
func TestApplyForwardRefusesActiveBlocker(t *testing.T) {
	f := tri.Facts{Number: 17, Blockers: []forge.Blocker{
		{Repo: "o/r", Issue: 5, State: "OPEN", Status: "Controller"},
		{Repo: "o/r", Issue: 6, State: "OPEN", Status: "Controller"},
	}}
	g := &repoGather{repo: repoconfig.Repo{Slug: "o/r"}}
	_, step, err := (&round{}).apply(context.Background(), g, f, tri.Outcome{Row: tri.RowForward, Comment: "c"}, tri.Target{Repo: "o/r"})
	if !errors.Is(err, errBlocked) || step != "blocked" {
		t.Errorf("apply = %q, %v; want step blocked, errBlocked", step, err)
	}
}

// estimates reads the stored estimates of issue n of o/r from the round's database.
func (fx *triageFix) estimates(t *testing.T, n int) []tri.StoredEstimate {
	t.Helper()
	st, err := store.OpenShared(context.Background(), fx.db)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	got, err := tri.LoadEstimates(context.Background(), st.DB, "o/r", n)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestTriageStoresEstimate(t *testing.T) {
	fx := triageFixture(t, triageToml)
	fx.issue(7, "2-area:cli")
	fx.onBoard(7, "t1", nil)
	fx.judge.answers[7] = forward(7)
	if _, errOut, err := fx.run(triageOpts{}); err != nil {
		t.Fatalf("first round = %v\n%s", err, errOut)
	}
	got := fx.estimates(t, 7)
	if len(got) != 1 || got[0].Version != 1 || got[0].Model != "opus" || len(got[0].Estimate) != 3 {
		t.Fatalf("estimates after round 1 = %+v, want one version 1 of three clocks with model opus", got)
	}

	// A person moved the issue back to the first column and removed the triage comments.
	delete(fx.srv.Comments, 7)
	fx.srv.BoardNodes[0] = boardNode("PVTI_7", "t1", issueContent(7, "Issue 7", nil))
	if _, errOut, err := fx.run(triageOpts{}); err != nil {
		t.Fatalf("second round = %v\n%s", err, errOut)
	}
	got = fx.estimates(t, 7)
	if len(got) != 2 || got[1].Version != 2 {
		t.Fatalf("estimates after round 2 = %+v, want versions 1 and 2", got)
	}
}

func TestTriageDryRunStoresNothing(t *testing.T) {
	fx := triageFixture(t, triageToml)
	fx.issue(7, "2-area:cli")
	fx.onBoard(7, "t1", nil)
	fx.judge.answers[7] = forward(7)
	if _, errOut, err := fx.run(triageOpts{DryRun: true}); err != nil {
		t.Fatalf("triage = %v\n%s", err, errOut)
	}
	if got := fx.estimates(t, 7); len(got) != 0 {
		t.Errorf("estimates after a dry run = %+v, want none", got)
	}
}

func TestTriageEstimateFailureDoesNotStopTriage(t *testing.T) {
	fx := triageFixture(t, triageToml)
	fx.issue(7, "2-area:cli")
	fx.onBoard(7, "t1", nil)
	fx.judge.answers[7] = forward(7)
	dropEstimates(t, fx.db)

	_, errOut, err := fx.run(triageOpts{})
	if err != nil {
		t.Fatalf("triage = %v, want success\n%s", err, errOut)
	}
	assertWrites(t, fx.srv, "comment 7: "+marker4b, "comment 7: "+robotHO, "SetStatus PVTI_7 c1")
	if !strings.Contains(errOut, "lighthouse: triage o/r#7: estimate: ") {
		t.Errorf("errOut = %q, want an estimate line for #7", errOut)
	}
	if !strings.HasSuffix(errOut, summary(1, 1, 1, 0, 0, 0, 0, 0, 0)) {
		t.Errorf("errOut = %q, want a summary without errors", errOut)
	}
}

// A later step failing after the comment was placed still stores the estimate: the comment
// shows it, so the table must hold it.
func TestTriageEstimateStoredWhenLaterStepFails(t *testing.T) {
	fx := triageFixture(t, triageToml)
	fx.issue(7, "2-area:cli")
	fx.onBoard(7, "t1", nil)
	fx.judge.answers[7] = forward(7)
	fx.srv.Fail = map[string]int{"PATCH /users/o/projectsV2/3/items/5000": 500}

	_, errOut, err := fx.run(triageOpts{})
	if exitCode(err) != 2 || !strings.Contains(errOut, "lighthouse: triage o/r#7: status: ") {
		t.Fatalf("triage = %v, want a failed status step\n%s", err, errOut)
	}
	if got := fx.estimates(t, 7); len(got) != 1 {
		t.Errorf("estimates = %+v, want the one of the placed comment", got)
	}
}

func dropEstimates(t *testing.T, db string) {
	t.Helper()
	st, err := store.OpenShared(context.Background(), db)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	if _, err := st.DB.Exec(`DROP TABLE triage_estimates`); err != nil {
		t.Fatal(err)
	}
}
