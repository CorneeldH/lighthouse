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
)

// fixtureNoRepo copies testdata/<name> of the otel package into the directory with the
// lighthouse.repo attribute renamed: its events name no repo.
func (r *otelRig) fixtureNoRepo(name string) {
	r.t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "telemetry", "otel", "testdata", name))
	if err != nil {
		r.t.Fatal(err)
	}
	r.write(filepath.Join(r.dir, name), strings.ReplaceAll(string(raw), `"lighthouse.repo"`, `"lighthouse.nothing"`))
}

// An interactive Codex session whose OTel events name no repo is first recorded from agentsview;
// a later --since-last pass without new events lets OTel take it over, so the session ends with
// one row and only the OTel usage.
func TestOtelTakesOverAgentsviewSessionWithoutRepoHint(t *testing.T) {
	r := newOtelRig(t)
	r.fixtureNoRepo(otelCodexFile)
	srv := r.withAgentsview(&avFake{
		sessions: []avSess{{id: "codex:conv-codex-1", agent: "codex", cwd: r.repo, active: tcBase, source: "conv-codex-1"}},
		out:      map[string][]int64{"codex:conv-codex-1": {40}},
	})
	r.write(r.hostToml, "[agentsview]\nurl = \""+srv.URL+"\"\n[telemetry]\notel_dir = "+strconv.Quote(r.dir)+"\n")
	out := r.mustRun(r.base("--since-last")...)
	if got := r.query(`SELECT u.source || ' ' || u.output_tokens FROM usage u JOIN sessions s ON s.id = u.session_id
		WHERE s.session_key = 'conv-codex-1'`); strings.Join(got, ",") != "agentsview 40" {
		t.Fatalf("usage after pass 1 = %v, want the agentsview usage\n%s", got, out)
	}
	r.now = r.now.Add(3 * time.Hour)
	out = r.mustRun(r.base("--since-last")...)
	if got := r.query(`SELECT count(*) FROM sessions WHERE session_key = 'conv-codex-1'`); strings.Join(got, ",") != "1" {
		t.Errorf("session rows = %v, want 1", got)
	}
	if got := r.query(`SELECT u.source || ' ' || u.output_tokens FROM usage u JOIN sessions s ON s.id = u.session_id
		WHERE s.session_key = 'conv-codex-1'`); strings.Join(got, ",") != "otel 90" {
		t.Errorf("usage after pass 2 = %v, want only the otel usage\n%s", got, out)
	}
	if !strings.Contains(out, "otel:conv-codex-1") {
		t.Errorf("pass 2 does not name the otel session:\n%s", out)
	}
	r.now = r.now.Add(3 * time.Hour)
	if out = r.mustRun(r.base("--since-last")...); strings.Contains(out, "otel:conv-codex-1") {
		t.Errorf("pass 3 read the session OTel owns again:\n%s", out)
	}
}

// fixtureText is testdata/<name> of the otel package with lighthouse.repo set to repo.
func (r *otelRig) fixtureText(name, repo string) string {
	r.t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "telemetry", "otel", "testdata", name))
	if err != nil {
		r.t.Fatal(err)
	}
	return strings.ReplaceAll(string(raw), otelFixtureRepo, repo)
}

// One file holds the events of two repos. The --since-last pass of repo A reads the whole file and
// skips the session of repo B; the later --since-last pass of repo B finds no new events and still
// takes that session, once.
func TestOtelSinceLastTakesSessionReadByOtherRepo(t *testing.T) {
	b := newOtelRig(t)
	a := newOtelRig(t)
	a.db, a.hostToml, a.dir = b.db, b.hostToml, b.dir
	a.write(filepath.Join(a.repo, "lighthouse.toml"), "[forge]\nrepo = \"a/x\"\n")
	b.write(filepath.Join(b.dir, "mixed.jsonl"), a.fixtureText(otelClaudeFile, "a/x")+b.fixtureText(otelCodexFile, otelRigRepo))
	a.collect("--since-last")
	if got := b.query(`SELECT repo || ' ' || session_key FROM sessions ORDER BY session_key`); strings.Join(got, ",") != "a/x sess-claude-1" {
		t.Fatalf("sessions after the pass of a/x = %v, want only the one of a/x", got)
	}
	b.now = b.now.Add(3 * time.Hour)
	out := b.collect("--since-last")
	if got := b.query(`SELECT s.repo || ' ' || u.source || ' ' || u.output_tokens FROM usage u JOIN sessions s ON s.id = u.session_id
		WHERE s.session_key = 'conv-codex-1'`); strings.Join(got, ",") != otelRigRepo+" otel 90" {
		t.Errorf("usage of the o/r session = %v, want one otel row\n%s", got, out)
	}
	b.now = b.now.Add(3 * time.Hour)
	if out = b.collect("--since-last"); strings.Contains(out, "otel:conv-codex-1") {
		t.Errorf("pass 3 read the session OTel owns again:\n%s", out)
	}
}

// A session whose run started after its last event gets nothing from Process; a --since-last pass
// without new events does not read it again.
func TestOtelSinceLastLeavesRunAfterEvents(t *testing.T) {
	r := newOtelRig(t)
	r.collect() // creates the database
	if _, err := runs.Take(context.Background(), openStore(t, r.db), runs.Claim{Repo: otelRigRepo, Issue: 7, SessionID: "sess-claude-1",
		Mode: "start", Trigger: "handoff", TriggerKey: "start:7", Now: otelEventTime.Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	r.fixture(otelClaudeFile, true)
	if out := r.collect("--since-last"); !strings.Contains(out, "otel:sess-claude-1") {
		t.Fatalf("pass 1 does not name the session:\n%s", out)
	}
	r.now = r.now.Add(3 * time.Hour)
	if out := r.collect("--since-last"); strings.Contains(out, "otel:sess-claude-1") {
		t.Errorf("pass 2 read the session again:\n%s", out)
	}
}
