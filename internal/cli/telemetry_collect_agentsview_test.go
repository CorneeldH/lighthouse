package cli

import (
	"cmp"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/store"
)

// The agentsview ids of the sessions the tests list.
const (
	avRoot = "codex:root"
	avKid  = "codex:kid"
	avRaw  = "codex:raw1"
)

// avSess is one session the fake agentsview lists; active is its last activity, which the
// active_since filter compares. version is its source_version and source its source_session_id
// ("" is the id without the agent prefix); tok, when set, is the model and the token usage of
// each of its messages, else gpt-5 with 10 input tokens. branch is its git_branch ("" is main);
// noBranch lists it without one.
type avSess struct {
	id, agent, cwd, parent, version, source, branch string
	active                                          time.Time
	tok                                             *avTok
	noBranch                                        bool
}

// gitBranch is the git_branch the fake lists for s.
func (s avSess) gitBranch() string {
	if s.noBranch {
		return ""
	}
	return cmp.Or(s.branch, "main")
}

// avTok is the model and the token usage of a message besides its output tokens.
type avTok struct {
	model                           string
	input, cacheRead, cacheCreation int64
}

// avDefaultTok is the usage of a message of a session without tok.
var avDefaultTok = &avTok{model: "gpt-5", input: 10}

// avFake is agentsview: out holds per session id an assistant message per entry (its output
// tokens), each at the session's active time.
type avFake struct {
	mu        sync.Mutex
	sessions  []avSess
	out       map[string][]int64
	status    int      // when set, every request answers it
	failAgent string   // when set, a sessions request for this agent answers 500
	queries   []string // the query of every sessions request
	requests  int      // every request, whatever its path
	// failMessages maps a session id to the status its messages request answers.
	failMessages map[string]int
	// fetched lists the session id of every messages request, in order.
	fetched []string
	// onMessages, when set, runs at every messages request, before the answer.
	onMessages func()
}

func (f *avFake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests++
	if f.status != 0 {
		http.Error(w, http.StatusText(f.status), f.status)
		return
	}
	switch p := r.URL.Path; {
	case p == "/api/ping":
		_, _ = w.Write([]byte(`{"service":"agentsview","version":"v0.51.0"}`))
	case p == "/api/v1/version":
		_, _ = w.Write([]byte(`{"api_version":57}`))
	case p == "/api/v1/sessions":
		f.queries = append(f.queries, r.URL.RawQuery)
		if f.failAgent != "" && r.URL.Query().Get("agent") == f.failAgent {
			http.Error(w, "down", http.StatusInternalServerError)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"sessions": f.list(r)})
	case strings.HasSuffix(p, "/messages"):
		id := strings.TrimSuffix(strings.TrimPrefix(p, "/api/v1/sessions/"), "/messages")
		f.fetched = append(f.fetched, id)
		if f.messagesFail(w, id) {
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"messages": f.messages(r, id)})
	default:
		http.NotFound(w, r)
	}
}

// messagesFail runs onMessages and answers the failing status of id, if it has one.
func (f *avFake) messagesFail(w http.ResponseWriter, id string) bool {
	if f.onMessages != nil {
		f.onMessages()
	}
	code := f.failMessages[id]
	if code != 0 {
		http.Error(w, http.StatusText(code), code)
	}
	return code != 0
}

func (f *avFake) list(r *http.Request) []map[string]any {
	var since time.Time
	if v := r.URL.Query().Get("active_since"); v != "" {
		since, _ = time.Parse(time.RFC3339, v)
	}
	out := []map[string]any{}
	for _, s := range f.sessions {
		if s.agent != r.URL.Query().Get("agent") || s.active.Before(since) {
			continue
		}
		raw := cmp.Or(s.source, strings.TrimPrefix(s.id, s.agent+":"))
		out = append(out, map[string]any{"id": s.id, "source_session_id": raw, "agent": s.agent,
			"cwd": s.cwd, "git_branch": s.gitBranch(), "source_version": s.version, "started_at": s.active.Add(-time.Minute).Format(time.RFC3339),
			"ended_at": s.active.Format(time.RFC3339), "parent_session_id": s.parent})
	}
	return out
}

func (f *avFake) messages(r *http.Request, id string) []map[string]any {
	from, _ := strconv.Atoi(r.URL.Query().Get("from"))
	var at time.Time
	tok := avDefaultTok
	for _, s := range f.sessions {
		if s.id == id {
			at, tok = s.active, cmp.Or(s.tok, avDefaultTok)
		}
	}
	out := []map[string]any{}
	for i, n := range f.out[id] {
		if i < from {
			continue
		}
		out = append(out, map[string]any{"id": len(id)*1000 + i, "ordinal": i, "role": "assistant",
			"model": tok.model, "timestamp": at.Format(time.RFC3339), "output_tokens": n,
			"token_usage": map[string]any{"input_tokens": tok.input, "cache_read_input_tokens": tok.cacheRead,
				"cache_creation_input_tokens": tok.cacheCreation}})
	}
	return out
}

// withAgentsview starts the fake and points the rig's host.toml at it.
func (r *tcRig) withAgentsview(f *avFake) *httptest.Server {
	srv := httptest.NewServer(f)
	r.t.Cleanup(srv.Close)
	r.hostToml = filepath.Join(filepath.Dir(r.repo), "host.toml")
	r.write(r.hostToml, "[agentsview]\nurl = \""+srv.URL+"\"\n")
	return srv
}

func (r *tcRig) mustRun(args ...string) string {
	r.t.Helper()
	code, out, errOut := r.run(args...)
	if code != 0 {
		r.t.Fatalf("exit %d, stderr %q, stdout %q", code, errOut, out)
	}
	return out
}

// empty reports whether the count query q gives 0.
func (r *tcRig) empty(q string) bool {
	r.t.Helper()
	return slices.Equal(r.query(q), []string{"0"})
}

func (r *tcRig) status() string {
	r.t.Helper()
	return strings.Join(r.query(`SELECT state FROM source_status WHERE repo = 'o/r' AND source = 'agentsview'`), ",")
}

func TestCollectAgentsviewCodexSession(t *testing.T) {
	r := newTCRig(t)
	r.withAgentsview(&avFake{
		sessions: []avSess{{id: avRaw, agent: "codex", cwd: r.repo, active: tcBase}},
		out:      map[string][]int64{avRaw: {40}},
	})
	out := r.mustRun(r.base()...)
	got := r.query(`SELECT source || ' ' || harness || ' ' || session_key || ' ' || unlinked_reason || ' ' || ifnull(trajectory_id, '-') FROM sessions`)
	if want := "agentsview codex raw1 main_only -"; strings.Join(got, ",") != want {
		t.Errorf("sessions = %v, want %q\n%s", got, want, out)
	}
	if got := r.query(`SELECT output_tokens FROM usage WHERE source = 'agentsview'`); strings.Join(got, ",") != "40" {
		t.Errorf("usage = %v, want 40", got)
	}
	if s := r.status(); s != "ok" {
		t.Errorf("status %q, want ok", s)
	}
	if !strings.Contains(out, "session agentsview:codex:raw1") || !strings.Contains(out, "agentsview: ok") {
		t.Errorf("output lacks the session or the status:\n%s", out)
	}
}

func TestCollectNoAgentsviewClaudeStillCollected(t *testing.T) {
	r := newTCRig(t)
	r.project("-repo", "s1", r.repo, tcLine("s1", r.repo, 0, ""), tcLine("s1", r.repo, 1, "m1"))
	out := r.mustRun(r.base()...)
	if got := r.query(`SELECT session_key FROM sessions WHERE harness = 'claude-code'`); strings.Join(got, ",") != "s1" {
		t.Errorf("claude sessions = %v, want s1", got)
	}
	if s := r.status(); s != "not_configured" {
		t.Errorf("status %q, want not_configured", s)
	}
	if !strings.Contains(out, "agentsview niet ingesteld") {
		t.Errorf("output lacks the reason:\n%s", out)
	}
}

// agentsviewFailure is a pass with a Claude transcript against an agentsview that fails: the
// Claude session is collected, the exit is 0 and the status is want.
func agentsviewFailure(t *testing.T, f *avFake, closeIt bool, want string) {
	t.Helper()
	r := newTCRig(t)
	srv := r.withAgentsview(f)
	if closeIt {
		srv.Close()
	}
	r.project("-repo", "s1", r.repo, tcLine("s1", r.repo, 0, ""), tcLine("s1", r.repo, 1, "m1"))
	out := r.mustRun(r.base()...)
	if got := r.query(`SELECT session_key FROM sessions`); strings.Join(got, ",") != "s1" {
		t.Errorf("sessions = %v, want the Claude session s1", got)
	}
	if s := r.status(); s != want {
		t.Errorf("status %q, want %q\n%s", s, want, out)
	}
	if strings.Contains(out, "fail ") {
		t.Errorf("an agentsview failure counted as a failed transcript:\n%s", out)
	}
}

func TestCollectAgentsviewDown(t *testing.T) {
	agentsviewFailure(t, &avFake{}, true, "unreachable")
}

func TestCollectAgentsview401(t *testing.T) {
	agentsviewFailure(t, &avFake{status: http.StatusUnauthorized}, false, "auth_required")
}

// Claude Code is never collected through agentsview: its session comes from the transcript
// alone. The collect pass lists Codex and OpenCode only; the one Claude listing is the
// comparison (#1086), which writes no session.
func TestCollectAgentsviewIgnoresClaude(t *testing.T) {
	r := newTCRig(t)
	f := &avFake{
		sessions: []avSess{{id: "claude:c1", agent: "claude", cwd: r.repo, active: tcBase}},
		out:      map[string][]int64{"claude:c1": {40}},
	}
	r.withAgentsview(f)
	touch(t, r.project("-repo", "c1", r.repo, tcLine("c1", r.repo, 0, ""), tcLine("c1", r.repo, 1, "m1")), tcBase) // settled, so compared
	r.mustRun(r.base()...)
	if got := r.query(`SELECT source || ' ' || harness FROM sessions`); strings.Join(got, ",") != "transcript claude-code" {
		t.Errorf("sessions = %v, want only the transcript session: Claude Code is not read through agentsview", got)
	}
	if !r.empty(`SELECT count(*) FROM usage WHERE source = 'agentsview'`) {
		t.Errorf("usage from agentsview = %v, want none", r.query(`SELECT count(*) FROM usage WHERE source = 'agentsview'`))
	}
	claude := 0
	for _, q := range f.queries {
		switch {
		case strings.Contains(q, "agent=claude"):
			claude++
		case !strings.Contains(q, "agent=codex") && !strings.Contains(q, "agent=opencode"):
			t.Errorf("sessions request %q asks for another harness", q)
		}
	}
	if claude != 1 {
		t.Errorf("%d Claude listings, want 1 (the comparison only): %v", claude, f.queries)
	}
}

// A child session that is also listed on its own counts once, in its root.
func TestCollectAgentsviewChildNotOwnSession(t *testing.T) {
	r := newTCRig(t)
	r.withAgentsview(&avFake{
		sessions: []avSess{
			{id: avRoot, agent: "codex", cwd: r.repo, active: tcBase},
			{id: avKid, agent: "codex", cwd: r.repo, parent: avRoot, active: tcBase.Add(time.Minute)},
		},
		out: map[string][]int64{avRoot: {40}, avKid: {7}},
	})
	r.mustRun(r.base()...)
	if got := r.query(`SELECT session_key FROM sessions`); strings.Join(got, ",") != "root" {
		t.Errorf("sessions = %v, want only root", got)
	}
	if got := r.query(`SELECT sum(output_tokens) FROM usage`); strings.Join(got, ",") != "47" {
		t.Errorf("output tokens = %v, want 47 (root and child)", got)
	}
}

func TestCollectDryRunAgentsviewWritesNoStatus(t *testing.T) {
	r := newTCRig(t)
	s, err := store.OpenShared(context.Background(), r.db)
	if err != nil {
		t.Fatal(err)
	}
	_ = s.Close()
	r.withAgentsview(&avFake{
		sessions: []avSess{{id: avRaw, agent: "codex", cwd: r.repo, active: tcBase}},
		out:      map[string][]int64{avRaw: {40}},
	})
	out := r.mustRun(r.base("--dry-run")...)
	if !strings.Contains(out, "would collect agentsview:codex:raw1 as session") {
		t.Errorf("dry run does not report the codex session:\n%s", out)
	}
	for _, q := range []string{`SELECT count(*) FROM source_status`, `SELECT count(*) FROM sessions`} {
		if !r.empty(q) {
			t.Errorf("%s = %v after a dry run, want 0", q, r.query(q))
		}
	}
	if strings.Contains(out, "not stored") {
		t.Errorf("a dry run tried to store the status:\n%s", out)
	}
}

// A child whose root is not listed (an orphan) is never a session of its own.
func TestCollectAgentsviewOrphanChildNoSession(t *testing.T) {
	r := newTCRig(t)
	r.withAgentsview(&avFake{
		sessions: []avSess{{id: avKid, agent: "codex", cwd: r.repo, parent: "codex:gone", active: tcBase}},
		out:      map[string][]int64{avKid: {7}},
	})
	r.mustRun(r.base()...)
	if !r.empty(`SELECT count(*) FROM sessions`) {
		t.Errorf("sessions = %v, want none for an orphan child", r.query(`SELECT count(*) FROM sessions`))
	}
}

// With --since-last a child active in the window brings its quiet root back: the root's reading
// is rewritten with the child's new message.
func TestCollectAgentsviewSinceLastChildActive(t *testing.T) {
	r := newTCRig(t)
	f := &avFake{
		sessions: []avSess{
			{id: avRoot, agent: "codex", cwd: r.repo, active: tcBase},
			{id: avKid, agent: "codex", cwd: r.repo, parent: avRoot, active: tcBase},
		},
		out: map[string][]int64{avRoot: {40}, avKid: {7}},
	}
	r.withAgentsview(f)
	r.mustRun(r.base("--since-last")...)
	r.now = r.now.Add(3 * time.Hour)
	f.mu.Lock()
	f.sessions[1].active = r.now.Add(-time.Minute)
	f.out[avKid] = []int64{7, 2}
	f.mu.Unlock()
	r.mustRun(r.base("--since-last")...)
	if got := r.query(`SELECT sum(output_tokens) FROM usage`); strings.Join(got, ",") != "49" {
		t.Errorf("output tokens = %v, want 49 (the child's new message in the root)", got)
	}
	if got := r.query(`SELECT session_key FROM sessions`); strings.Join(got, ",") != "root" {
		t.Errorf("sessions = %v, want only root", got)
	}
}

func TestCollectAgentsviewCwdInRemovedWorktree(t *testing.T) {
	r := newTCRig(t)
	removed := filepath.Join(filepath.Dir(r.repo), "worktrees", "github", "github.com", "O", "R", "work-issue-9-x")
	other := filepath.Join(filepath.Dir(r.repo), "elsewhere", "other-project")
	r.withAgentsview(&avFake{
		sessions: []avSess{
			{id: "codex:gone", agent: "codex", cwd: removed, active: tcBase},
			{id: "opencode:other", agent: "opencode", cwd: other, active: tcBase},
		},
		out: map[string][]int64{"codex:gone": {40}, "opencode:other": {9}},
	})
	r.mustRun(r.base()...)
	if got := r.query(`SELECT session_key FROM sessions`); strings.Join(got, ",") != "gone" {
		t.Errorf("sessions = %v, want only the session of the removed worktree", got)
	}
}

// With --since-last the listing asks for the sessions active since the previous ok pass minus an
// hour, and a child that was not active since then still counts in its root.
func TestCollectAgentsviewSinceLast(t *testing.T) {
	r := newTCRig(t)
	f := &avFake{
		sessions: []avSess{
			{id: avRoot, agent: "codex", cwd: r.repo, active: tcBase},
			{id: avKid, agent: "codex", cwd: r.repo, parent: avRoot, active: tcBase},
		},
		out: map[string][]int64{avRoot: {40}, avKid: {7}},
	}
	r.withAgentsview(f)
	r.mustRun(r.base("--since-last")...)
	if slices.ContainsFunc(f.queries, func(q string) bool { return strings.Contains(q, "active_since") }) {
		t.Errorf("first pass filtered without an earlier status: %v", f.queries)
	}
	first := r.now
	r.now = first.Add(3 * time.Hour)
	f.mu.Lock()
	f.queries = nil
	f.sessions[0].active = r.now.Add(-time.Minute) // the root grew; the child did not
	f.out[avRoot] = []int64{40, 3}
	f.mu.Unlock()
	r.mustRun(r.base("--since-last")...)
	want := "active_since=" + strings.ReplaceAll(first.Add(-time.Hour).Format(time.RFC3339), ":", "%3A")
	if !slices.ContainsFunc(f.queries, func(q string) bool { return strings.Contains(q, want) }) {
		t.Errorf("no sessions request with %s: %v", want, f.queries)
	}
	if got := r.query(`SELECT sum(output_tokens) FROM usage`); strings.Join(got, ",") != "50" {
		t.Errorf("output tokens = %v, want 50 (root grown, child kept)", got)
	}
}

// agentsview lists no Codex session while lighthouse recorded a Codex review in the window: the
// status says agentsview reads no Codex.
func TestCollectAgentsviewNoCodexSource(t *testing.T) {
	r := newTCRig(t)
	s, err := store.OpenShared(context.Background(), r.db)
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.DB.Exec(`INSERT INTO review_runs (source, source_id, recorded_at, unlinked_reason, component,
		record_path, record_sum, ran_at, finding_count, reviewers)
		VALUES ('review', 'r1', ?, 'no_trajectory', 'plan_review', '/r.json', 'x', ?, 0, '["codex","opus"]')`,
		tcBase.Format(time.RFC3339), tcBase.Format(time.RFC3339))
	_ = s.Close()
	if err != nil {
		t.Fatal(err)
	}
	r.withAgentsview(&avFake{
		sessions: []avSess{{id: "opencode:o1", agent: "opencode", cwd: r.repo, active: tcBase}},
		out:      map[string][]int64{"opencode:o1": {5}},
	})
	out := r.mustRun(r.base()...)
	if st := r.status(); st != "no_codex_source" {
		t.Errorf("status %q, want no_codex_source\n%s", st, out)
	}
	if !strings.Contains(out, "agentsview leest geen Codex") {
		t.Errorf("output lacks the reason:\n%s", out)
	}
}

// `[agentsview] enabled = false` is its own state: the Claude session is still collected, no
// request goes to the server and the status is disabled, not not_configured.
func TestCollectAgentsviewDisabled(t *testing.T) {
	const claudeKey = "s1"
	r := newTCRig(t)
	f := &avFake{
		sessions: []avSess{{id: avRaw, agent: strings.SplitN(avRaw, ":", 2)[0], cwd: r.repo, active: tcBase}},
		out:      map[string][]int64{avRaw: {40}},
	}
	srv := r.withAgentsview(f)
	r.write(r.hostToml, "[agentsview]\nurl = \""+srv.URL+"\"\nenabled = false\n")
	r.project("-repo", claudeKey, r.repo, tcLine(claudeKey, r.repo, 0, ""), tcLine(claudeKey, r.repo, 1, "m1"))
	out := r.mustRun(r.base()...)
	if s := r.status(); s != "disabled" {
		t.Errorf("status %q, want disabled\n%s", s, out)
	}
	if got := r.query(`SELECT session_key FROM sessions`); len(got) != 1 || got[0] != claudeKey {
		t.Errorf("sessions = %v, want only the Claude session s1", got)
	}
	if !r.empty(`SELECT count(*) FROM sessions WHERE harness = 'codex'`) {
		t.Errorf("a Codex session was read while agentsview is off:\n%s", out)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.requests != 0 {
		t.Errorf("%d requests reached agentsview, want none while it is off", f.requests)
	}
}

const (
	avOtelRaw = "codex:conv-codex-1" // agentsview id of the Codex session of the OTel fixture
	avOtelKey = "conv-codex-1"       // its conversation.id

	avOtelBranch = "issue-389-foo"
	avOtelModel  = "gpt-5.6-sol"
)

// avOtelHostToml is the host config with agentsview at url and the OTel directory dir.
func avOtelHostToml(url, dir string) string {
	return "[agentsview]\nurl = \"" + url + "\"\n[telemetry]\notel_dir = " + strconv.Quote(dir) + "\n"
}

// A Codex session that the OTel pass already holds events of, and that has a trajectory (the
// fixture names issue 7), is not read from agentsview: its key is the conversation.id of the OTel events, and OTel owns its
// usage. Its messages are not even fetched; the session next to it, unknown to OTel, is.
func TestAgentsviewSkipsOtelSession(t *testing.T) {
	r := newOtelRig(t)
	r.fixture(otelCodexFile, true)
	f := &avFake{
		sessions: []avSess{
			{id: avOtelRaw, agent: "codex", cwd: r.repo, active: tcBase, source: avOtelKey},
			{id: avRaw, agent: "codex", cwd: r.repo, active: tcBase},
		},
		out: map[string][]int64{avOtelRaw: {40}, avRaw: {40}},
	}
	srv := r.withAgentsview(f)
	r.write(r.hostToml, avOtelHostToml(srv.URL, r.dir))
	r.mustRun(r.base()...)
	if !slices.Contains(f.fetched, avRaw) || slices.Contains(f.fetched, avOtelRaw) {
		t.Errorf("messages fetched for %v, want %s and not the linked session OTel owns", f.fetched, avRaw)
	}
	got := r.query(`SELECT source || ' ' || session_key FROM sessions ORDER BY session_key`)
	if want := "agentsview raw1,otel conv-codex-1"; strings.Join(got, ",") != want {
		t.Errorf("sessions = %v, want %q", got, want)
	}
}

// A Codex session that OTel owns the usage of but that has no issue yet gets its trajectory from
// the branch agentsview lists, and keeps the OTel usage: the source of the usage stays otel.
func TestAgentsviewLinksOtelOwnedSessionWithoutIssue(t *testing.T) {
	r := newOtelRig(t)
	r.fixture(otelCodexFile, true)
	file := filepath.Join(r.dir, otelCodexFile)
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	// no lighthouse.issue and no run: the OTel session has no trajectory of its own
	r.write(file, strings.NewReplacer(`"lighthouse.issue"`, `"x.issue"`, `"lighthouse.run_id"`, `"x.run_id"`).Replace(string(raw)))
	srv := r.withAgentsview(&avFake{
		sessions: []avSess{{id: avOtelRaw, agent: "codex", cwd: r.repo, branch: avOtelBranch, active: tcBase,
			source: avOtelKey, tok: &avTok{model: avOtelModel, input: 100}}},
		out: map[string][]int64{avOtelRaw: {40}},
	})
	r.write(r.hostToml, avOtelHostToml(srv.URL, r.dir))
	r.mustRun(r.base()...)
	got := r.query(`SELECT s.session_key || ' ' || ifnull(t.issue, '-') || ' ' || ifnull(s.link_basis, '-')
		FROM sessions s LEFT JOIN trajectories t ON t.id = s.trajectory_id`)
	if want := avOtelKey + " 389 branch"; strings.Join(got, ",") != want {
		t.Errorf("sessions = %v, want %q", got, want)
	}
	if got := r.query(`SELECT DISTINCT source FROM usage`); strings.Join(got, ",") != "otel" {
		t.Errorf("usage sources = %v, want only otel", got)
	}
}

// A Codex or OpenCode session links to the trajectory of its issue branch, as a Claude Code
// session does: the branch agentsview lists (Codex's session_meta git.branch) is the basis. A
// session on main is main_only, one on another branch no_issue_branch and one without a branch
// no_issue_number; none is harness_not_linked. An agentsview session never links by
// transcript text (the collector sets no issue number on its messages), so the branch is the
// only link basis.
func TestAgentsviewCodexLinksIssueBranch(t *testing.T) {
	r := newTCRig(t)
	tok := &avTok{model: "gpt-5.6-sol", input: 100, cacheRead: 20}
	r.withAgentsview(&avFake{
		sessions: []avSess{
			{id: "codex:onissue", agent: "codex", cwd: r.repo, branch: "issue-389-foo", active: tcBase, tok: tok},
			{id: "codex:onmain", agent: "codex", cwd: r.repo, active: tcBase},
			{id: "opencode:other", agent: "opencode", cwd: r.repo, branch: "feature-x", active: tcBase},
			{id: "codex:nobranch", agent: "codex", cwd: r.repo, noBranch: true, active: tcBase},
		},
		out: map[string][]int64{"codex:onissue": {40, 2}, "codex:onmain": {5}, "opencode:other": {6}, "codex:nobranch": {7}},
	})
	out := r.mustRun(r.base()...)
	got := r.query(`SELECT s.session_key || ' ' || s.harness || ' ' || ifnull(t.issue, '-') || ' ' ||
			ifnull(s.link_basis, '-') || ' ' || ifnull(s.unlinked_reason, '-')
		FROM sessions s LEFT JOIN trajectories t ON t.id = s.trajectory_id ORDER BY s.session_key`)
	want := "nobranch codex - - no_issue_number,onissue codex 389 branch -," +
		"onmain codex - - main_only,other opencode - - no_issue_branch"
	if strings.Join(got, ",") != want {
		t.Errorf("sessions = %v, want %q\n%s", got, want, out)
	}
	got = r.query(`SELECT x.model || ' ' || x.input_tokens || ' ' || x.output_tokens || ' ' || x.cache_read_tokens
		FROM usage x JOIN sessions s ON s.id = x.session_id WHERE s.session_key = 'onissue'`)
	if want := "gpt-5.6-sol 200 42 40"; strings.Join(got, ",") != want {
		t.Errorf("usage of the issue session = %v, want %q", got, want)
	}
}

// A Codex model without a row in prices.toml (none has an official price in the repo) keeps its
// tokens and gets no cost: the pass does not fail and the report shows it as unpriced.
func TestCodexModelUnpriced(t *testing.T) {
	r := newTCRig(t)
	r.withAgentsview(&avFake{
		sessions: []avSess{{id: avRaw, agent: "codex", cwd: r.repo, branch: "issue-389-foo", active: tcBase,
			tok: &avTok{model: "gpt-5.6-sol", input: 100}}},
		out: map[string][]int64{avRaw: {40}},
	})
	out := r.mustRun(r.base()...)
	got := r.query(`SELECT model || ' ' || input_tokens || ' ' || output_tokens || ' ' ||
		ifnull(cost, '-') || ' ' || ifnull(cost_kind, '-') FROM usage WHERE source = 'agentsview'`)
	if want := "gpt-5.6-sol 100 40 - -"; strings.Join(got, ",") != want {
		t.Errorf("usage = %v, want %q\n%s", got, want, out)
	}
	if strings.Contains(out, "fail ") {
		t.Errorf("an unpriced model failed the session:\n%s", out)
	}
}
