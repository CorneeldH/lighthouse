package cli

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/runs"
	"github.com/CorneeldH/lighthouse/internal/telemetry"
	"github.com/CorneeldH/lighthouse/internal/telemetry/collect"
	"github.com/CorneeldH/lighthouse/internal/telemetry/otel"
	"github.com/CorneeldH/lighthouse/internal/telemetry/reading"
)

// otelEventTime is the first event of the Claude fixture.
var otelEventTime = time.Unix(1766700000, 0).UTC()

const (
	otelFixtureRepo = "example/repo" // the lighthouse.repo of the fixtures
	otelRigRepo     = "o/r"          // the repo of the rig
	otelClaudeFile  = "claude-code.logs.jsonl"
	otelCodexFile   = "codex.logs.jsonl"
	otelStatusQuery = `SELECT state || '|' || detail FROM source_status WHERE source = 'otel'`
)

// otelRig is a collect rig with an OTLP directory set as [telemetry] otel_dir.
type otelRig struct {
	*tcRig
	dir string
}

func newOtelRig(t *testing.T) *otelRig {
	t.Helper()
	r := &otelRig{tcRig: newTCRig(t), dir: t.TempDir()}
	r.hostToml = filepath.Join(t.TempDir(), "host.toml")
	r.write(r.hostToml, "[telemetry]\notel_dir = "+strconv.Quote(r.dir)+"\n")
	return r
}

// fixture copies testdata/<name> of the otel package into the directory, as the rig's repo
// when asRigRepo is set.
func (r *otelRig) fixture(name string, asRigRepo bool) {
	r.t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "telemetry", "otel", "testdata", name))
	if err != nil {
		r.t.Fatal(err)
	}
	text := string(raw)
	if asRigRepo {
		text = strings.ReplaceAll(text, otelFixtureRepo, otelRigRepo)
	}
	r.write(filepath.Join(r.dir, name), text)
}

func (r *otelRig) collect(args ...string) string {
	r.t.Helper()
	code, out, errOut := r.run(r.base(args...)...)
	if code != 0 {
		r.t.Fatalf("collect exit %d, stderr %q, out %q", code, errOut, out)
	}
	return out
}

func (r *otelRig) count(table string) string {
	r.t.Helper()
	return r.query("SELECT count(*) FROM " + table)[0]
}

func TestCollectOtelIngests(t *testing.T) {
	// the fixture model of Codex is not in the price table: a fixed price makes it an estimate
	orig := reading.Estimate
	reading.Estimate = func(string, time.Time, telemetry.Tokens) (float64, bool) { return 0.5, true }
	t.Cleanup(func() { reading.Estimate = orig })
	r := newOtelRig(t)
	r.fixture(otelClaudeFile, true)
	r.fixture(otelCodexFile, true)
	out := r.collect()
	if got := r.query(`SELECT session_key FROM sessions ORDER BY session_key`); len(got) != 2 || got[0] != "conv-codex-1" || got[1] != "sess-claude-1" {
		t.Errorf("sessions = %v, want [conv-codex-1 sess-claude-1]", got)
	}
	if got := r.query(`SELECT s.harness || ' ' || u.cost_kind FROM usage u JOIN sessions s ON s.id = u.session_id`); len(got) != 2 ||
		got[0] != "claude-code reported" || got[1] != "codex estimate" {
		t.Errorf("usage cost kinds = %v, want [claude-code reported codex estimate]", got)
	}
	if got := r.query(otelStatusQuery); len(got) != 1 || got[0] != "ok|3 events, 2 files" {
		t.Errorf("otel status = %v, want [ok|3 events, 2 files]", got)
	}
	if !strings.Contains(out, "otel: ok: 3 events, 2 files\n") {
		t.Errorf("output lacks the otel line:\n%s", out)
	}
}

func TestCollectOtelIdempotent(t *testing.T) {
	r := newOtelRig(t)
	r.fixture(otelClaudeFile, true)
	r.fixture(otelCodexFile, true)
	r.collect()
	before := []string{r.count("usage"), r.count("sessions"), r.count("otel_events")}
	r.collect()
	after := []string{r.count("usage"), r.count("sessions"), r.count("otel_events")}
	if strings.Join(before, ",") != strings.Join(after, ",") || strings.Join(before, ",") != "2,2,3" {
		t.Errorf("usage,sessions,otel_events before %v, after %v; want 2,2,3 both", before, after)
	}
}

func TestCollectOtelSinceLastAfterTranscript(t *testing.T) {
	r := newOtelRig(t)
	tick := 0
	r.clock = func() time.Time { tick++; return tcBase.Add(5*time.Hour + time.Duration(tick)*time.Minute) }
	r.collect() // creates the database
	conn := openStore(t, r.db)
	run, err := runs.Take(context.Background(), conn, runs.Claim{Repo: otelRigRepo, Issue: 7, SessionID: "sess-claude-1",
		Mode: "start", Trigger: "handoff", TriggerKey: "start:7", Now: otelEventTime.Add(-time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	if err := runs.Release(context.Background(), conn, run.ID, runs.Done, "", otelEventTime.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	r.project("-repo", "sess-claude-1", r.repo, tcLine("sess-claude-1", r.repo, 0, ""), tcLine("sess-claude-1", r.repo, 1, "m1"))
	r.collect("--since-last")
	r.fixture(otelClaudeFile, true)
	out := r.collect("--since-last")
	if got := r.query(`SELECT cost_kind FROM usage WHERE cost_kind = 'reported'`); len(got) != 1 {
		t.Errorf("reported usage rows = %v, want one; output:\n%s", got, out)
	}
	if strings.Contains(out, "unchanged since the last pass") {
		t.Errorf("the otel session was skipped:\n%s", out)
	}
}

func TestCollectOtelOtherRepoSkipped(t *testing.T) {
	r := newOtelRig(t)
	r.fixture(otelClaudeFile, false) // lighthouse.repo is another repo
	r.fixtureNoRepo(otelCodexFile)   // no repo attribute, and no stored session to take it from
	r.collect()
	if got := r.count("sessions"); got != "0" {
		t.Errorf("sessions = %s, want 0", got)
	}
	if got := r.query(otelStatusQuery); len(got) != 1 || got[0] != "ok|3 events, 2 files, 2 sessions of other repos skipped" {
		t.Errorf("otel status = %v", got)
	}
}

func TestCollectOtelUntranslatedPersists(t *testing.T) {
	r := newOtelRig(t)
	r.fixture(otelClaudeFile, true)
	r.fixture("opencode.logs.jsonl", true)
	r.collect()
	r.collect()
	if got := r.query(otelStatusQuery); len(got) != 1 || got[0] != "untranslated|1 lines not translated" {
		t.Errorf("otel status after the second pass = %v, want [untranslated|1 lines not translated]", got)
	}
}

func TestCollectOtelNotConfigured(t *testing.T) {
	r := newOtelRig(t)
	r.hostToml = ""
	r.fixture(otelClaudeFile, true)
	out := r.collect()
	if got := r.query(otelStatusQuery); len(got) != 0 {
		t.Errorf("otel status rows = %v, want none", got)
	}
	if strings.Contains(out, "otel") {
		t.Errorf("output mentions otel:\n%s", out)
	}
}

func TestCollectOtelUntranslated(t *testing.T) {
	r := newOtelRig(t)
	r.fixture(otelClaudeFile, true)
	r.fixture("opencode.logs.jsonl", true)
	out := r.collect()
	if !strings.Contains(out, "otel: untranslated (") || !strings.Contains(out, ": 1 lines not translated\n") {
		t.Errorf("output lacks the untranslated line:\n%s", out)
	}
	if got := r.query(otelStatusQuery); len(got) != 1 || got[0] != "untranslated|1 lines not translated" {
		t.Errorf("otel status = %v", got)
	}
}

func TestCollectOtelMissingDir(t *testing.T) {
	r := newOtelRig(t)
	missing := filepath.Join(r.dir, "nope")
	r.write(r.hostToml, "[telemetry]\notel_dir = "+strconv.Quote(missing)+"\n")
	out := r.collect()
	if got := r.query(otelStatusQuery); len(got) != 1 || !strings.HasPrefix(got[0], "unknown|") {
		t.Errorf("otel status = %v, want unknown", got)
	}
	if !strings.Contains(out, "otel: unknown") {
		t.Errorf("output lacks the unknown line:\n%s", out)
	}
}

func TestCollectOtelDryRun(t *testing.T) {
	r := newOtelRig(t)
	r.collect() // creates the database
	r.fixture(otelClaudeFile, true)
	r.fixture(otelCodexFile, true)
	out := r.collect("--dry-run")
	if !strings.Contains(out, "otel: dry run, 2 files would be read\n") {
		t.Errorf("output lacks the dry-run line:\n%s", out)
	}
	if got := r.count("otel_events"); got != "0" {
		t.Errorf("otel_events = %s, want 0", got)
	}
}

func TestCollectOtelRelativeDirIsStatus(t *testing.T) {
	r := newOtelRig(t)
	r.write(r.hostToml, "[telemetry]\notel_dir = \"rel/dir\"\n")
	out := r.collect()
	if got := r.query(otelStatusQuery); len(got) != 1 || got[0] != `unknown|telemetry.otel_dir: "rel/dir" is not an absolute path` {
		t.Errorf("otel status = %v, out %q", got, out)
	}
}

func TestCollectOtelRunSessionBelongsWithoutRepoHint(t *testing.T) {
	r := newOtelRig(t)
	r.collect() // creates the database
	conn := openStore(t, r.db)
	if _, err := runs.Take(context.Background(), conn, runs.Claim{Repo: otelRigRepo, Issue: 7, SessionID: "sess-claude-1",
		Mode: "start", Trigger: "handoff", TriggerKey: "start:7", Now: otelEventTime.Add(-time.Hour)}); err != nil {
		t.Fatal(err)
	}
	r.fixtureNoRepo(otelClaudeFile)
	r.collect()
	if got := r.query(otelStatusQuery); len(got) != 1 || got[0] != "ok|2 events, 1 files" {
		t.Errorf("otel status = %v, want [ok|2 events, 1 files]", got)
	}
	if got := r.query(`SELECT cost_kind FROM usage`); len(got) != 1 || got[0] != "reported" {
		t.Errorf("usage cost kinds = %v, want [reported]", got)
	}
}

// storeOtelEvent writes one event of the rig's repo straight into the database.
func (r *otelRig) storeOtelEvent(e otel.Event) {
	r.t.Helper()
	e.Repo, e.At = otelRigRepo, otelEventTime
	if _, err := otel.Save(context.Background(), openStore(r.t, r.db), []otel.Event{e}); err != nil {
		r.t.Fatal(err)
	}
}

func TestCollectOtelProcessFailureIsStatusOnly(t *testing.T) {
	r := newOtelRig(t)
	r.collect()
	// a session without a key makes collect.Process fail
	r.storeOtelEvent(otel.Event{SourceID: "x:1", Harness: "claude-code", SessionKey: "", Model: "claude-sonnet-5-5"})
	r.fixture(otelClaudeFile, true)
	out := r.collect() // exit 0 asserted by collect
	if got := r.query(otelStatusQuery); len(got) != 1 || !strings.HasPrefix(got[0], "unknown|1 errors, first: session : ") {
		t.Errorf("otel status = %v, want unknown with one error", got)
	}
	if strings.Contains(out, "transcripts failed") || strings.Contains(out, "fail ") {
		t.Errorf("a transcript failure was reported:\n%s", out)
	}
	if got := r.query(`SELECT session_key FROM sessions`); len(got) != 1 || got[0] != "sess-claude-1" {
		t.Errorf("sessions = %v, want the other session still written", got)
	}
}

func TestCollectOtelFailingFileDoesNotStrandOthers(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads a file without permission")
	}
	r := newOtelRig(t)
	r.fixture(otelClaudeFile, true)
	r.fixture(otelCodexFile, true)
	if err := os.Chmod(filepath.Join(r.dir, otelClaudeFile), 0); err != nil {
		t.Fatal(err)
	}
	r.collect()
	if got := r.query(otelStatusQuery); len(got) != 1 || !strings.HasPrefix(got[0], "unknown|1 errors, first: ") {
		t.Errorf("otel status = %v, want unknown with one error", got)
	}
	if got := r.query(`SELECT session_key FROM sessions`); len(got) != 1 || got[0] != "conv-codex-1" {
		t.Errorf("sessions = %v, want [conv-codex-1]", got)
	}
}

func TestCollectOtelSkipsDirectoryLink(t *testing.T) {
	r := newOtelRig(t)
	r.fixture(otelClaudeFile, true)
	if err := os.Mkdir(filepath.Join(t.TempDir(), "d"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(t.TempDir(), filepath.Join(r.dir, "linked.jsonl")); err != nil {
		t.Skip("no symlinks: ", err)
	}
	r.collect()
	if got := r.query(otelStatusQuery); len(got) != 1 || got[0] != "ok|2 events, 1 files" {
		t.Errorf("otel status = %v, want [ok|2 events, 1 files]", got)
	}
}

// An interactive OTel session without lighthouse.issue takes its issue from the branch of its
// first window, and stays without chain part when it ran no chain skill.
func TestCollectOtelLinksByWindowBranch(t *testing.T) {
	r := newOtelRig(t)
	r.collect() // creates the database
	r.storeOtelEvent(otel.Event{SourceID: "w:1", Harness: "claude-code", SessionKey: "sess-w", Model: "claude-sonnet-5-5"})
	if err := collect.AppendWindow(r.state, "sess-w", collect.Window{At: otelEventTime.Add(-time.Minute), Event: "session_start", Branch: "issue-9-x"}); err != nil {
		t.Fatal(err)
	}
	r.collect()
	got := r.query(`SELECT t.issue || '|' || s.link_basis || '|' || ifnull(s.chain_part, '') || '|' || ifnull(s.unlinked_reason, '-') FROM sessions s
		JOIN trajectories t ON t.id = s.trajectory_id WHERE s.session_key = 'sess-w'`)
	if len(got) != 1 || got[0] != "9|branch||-" {
		t.Errorf("session = %v, want [9|branch||-]", got)
	}
}

// A corrupt windows file counts as no windows: the session is still processed and its usage kept.
// (A session key with a slash still fails in collect.Process, on the observations sidecar: that
// is older than the windows and not this test's subject.)
func TestCollectOtelCorruptWindowsDoNotLoseSession(t *testing.T) {
	r := newOtelRig(t)
	r.collect() // creates the database
	r.storeOtelEvent(otel.Event{SourceID: "c:1", Harness: "claude-code", SessionKey: "sess-corrupt", Model: "claude-sonnet-5-5"})
	if err := os.MkdirAll(r.state, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(r.state, "sess-corrupt.windows.json"), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	r.collect()
	if got := r.query(`SELECT session_key FROM sessions WHERE session_key = 'sess-corrupt'`); len(got) != 1 {
		t.Errorf("sessions = %v, want sess-corrupt written", got)
	}
	if st := r.query(otelStatusQuery); len(st) != 1 || strings.Contains(st[0], "errors") {
		t.Errorf("otel status = %v, want no errors", st)
	}
}

// codexReviewLine is one Codex review session as review-run starts it, in the log shape of Codex
// 0.180.0: service.name codex_exec, token counts as strings and ints, only an observed time, and
// a second response.completed without tokens. The lighthouse attributes are only those
// review-run sets itself (repo omitted when repo is "").
func codexReviewLine(repo string) string {
	attr := func(k, v string) string {
		return `{"key":"` + k + `","value":{"stringValue":"` + v + `"}}`
	}
	res := []string{attr("service.name", "codex_exec"), attr("service.version", "0.180.0"), attr("lighthouse.chain_part", "plan_review"),
		attr("lighthouse.issue", "824"), attr("lighthouse.review_id", "rev-1")}
	if repo != "" {
		res = append(res, attr("lighthouse.repo", repo))
	}
	record := func(observed, own string) string {
		return `{"observedTimeUnixNano":"` + observed + `","attributes":[` + attr("event.name", "codex.sse_event") + `,` +
			attr("event.kind", "response.completed") + `,` + own + `,` +
			attr("conversation.id", "conv-review-1") + `,` + attr("model", "gpt-6.3-astra") + `]}`
	}
	return `{"resourceLogs":[{"resource":{"attributes":[` + strings.Join(res, ",") + `]},"scopeLogs":[{"scope":{},"logRecords":[` +
		record("1798900002999000000", attr("duration_ms", "12")) + `,` +
		record("1798900003000000000", attr("input_token_count", "1000")+`,`+attr("output_token_count", "200")+`,`+
			`{"key":"cached_token_count","value":{"intValue":"400"}},{"key":"cache_write_token_count","value":{"intValue":"100"}},`+
			`{"key":"reasoning_token_count","value":{"intValue":"50"}}`) + `]}]}]}` + "\n"
}

// A Codex review session carrying only what review-run sets gives a priced plan_review usage row:
// 500 input, 200 output, 400 cache read and 100 cache write at the gpt-6.3-astra rates.
func TestCollectOtelCodexReviewSessionIsPricedPlanReview(t *testing.T) {
	r := newOtelRig(t)
	r.write(filepath.Join(r.dir, otelCodexFile), codexReviewLine(otelRigRepo))
	r.collect()
	got := r.query(`SELECT s.harness || '|' || u.chain_part || '|' || u.model || '|' || u.input_tokens || '|' || u.output_tokens
		|| '|' || u.cache_read_tokens || '|' || u.cache_write_tokens || '|' || printf('%.5f', u.cost)
		FROM usage u JOIN sessions s ON s.id = u.session_id WHERE s.session_key = 'conv-review-1'`)
	if want := "codex|plan_review|gpt-6.3-astra|500|200|400|100|0.01316"; len(got) != 1 || got[0] != want {
		t.Errorf("usage = %v, want [%s]", got, want)
	}
	if n := r.count("otel_events"); n != "1" {
		t.Errorf("otel_events = %s, want 1: the record without tokens is no usage", n)
	}
}

// Without lighthouse.repo (and no stored session to take it from) otelBelongs skips the session:
// review-run must set lighthouse.repo for the review cost to be collected.
func TestCollectOtelCodexReviewSessionWithoutRepoIsSkipped(t *testing.T) {
	r := newOtelRig(t)
	r.write(filepath.Join(r.dir, otelCodexFile), codexReviewLine(""))
	r.collect()
	if rows := r.query("SELECT 1 FROM usage"); len(rows) != 0 {
		t.Errorf("usage rows = %d, want none", len(rows))
	}
}
