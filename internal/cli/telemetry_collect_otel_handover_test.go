package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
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
	r.write(r.hostToml, "[agentsview]\nurl = \""+srv.URL+"\"\n[telemetry]\notel_dir = \""+r.dir+"\"\n")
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
