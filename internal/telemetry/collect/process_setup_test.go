package collect

import (
	"testing"
	"time"
)

// transcriptNoSkill is session otelSID before its skill load: one known-model message only.
func transcriptNoSkill() Source {
	return source(otelSID, base.Add(4*time.Hour),
		tline{min: 0, branch: "main"},
		tline{min: 1, branch: "main", id: "m1", model: known, out: 50})
}

func TestTranscriptRefreshesOwnSetupOnOtelOwnedSession(t *testing.T) {
	db := openDB(t)
	opt := otelOpts(t)
	process(t, db, transcriptNoSkill(), opt)
	process(t, db, otelSess(otelSID, "claude-code", otelModel, 0), opt)
	process(t, db, transcriptS("main"), opt)
	if got := setupOf(t, db, otelSID); got[:10] != "transcript" || got == "transcript -" {
		t.Errorf("setup = %q, want the transcript setup refreshed with the skills hash", got)
	}
	if got, want := usageOf(t, db, otelSID), []string{"otel " + otelModel + " reported"}; !equalStrings(got, want...) {
		t.Errorf("usage = %v, want %v", got, want)
	}
}

func TestOtelRefreshesOwnSetup(t *testing.T) {
	db := openDB(t)
	opt := otelOpts(t)
	process(t, db, otelSess(otelSID, "claude-code", otelModel, 0), opt)
	later := otelSess(otelSID, "claude-code", otelModel, 0)
	later.Reading.Entries[1].Version = "2.2.0"
	process(t, db, later, opt)
	var src, version string
	if err := db.QueryRow(`SELECT source, harness_version FROM setups`).Scan(&src, &version); err != nil {
		t.Fatal(err)
	}
	if src != "otel" || version != "2.2.0" {
		t.Errorf("setup = %s %s, want otel 2.2.0", src, version)
	}
}

func TestTranscriptLeavesOtelSetup(t *testing.T) {
	db := openDB(t)
	opt := otelOpts(t)
	process(t, db, otelSess(otelSID, "claude-code", otelModel, 0), opt)
	process(t, db, transcriptS("main"), opt)
	if got := setupOf(t, db, otelSID); got != "otel -" {
		t.Errorf("setup = %q, want the otel setup untouched", got)
	}
}

func TestTranscriptOnOtelOwnedRun(t *testing.T) {
	db := openDB(t)
	opt := otelOpts(t)
	takeRun(t, db, 7, otelSID, "k1", 0, 60)
	process(t, db, transcriptNoSkill(), opt)
	process(t, db, otelSess(otelSID, "claude-code", otelModel, 7), opt)
	out := process(t, db, transcriptS("main"), opt)
	if out.Kind != outcomeRun {
		t.Fatalf("outcome %+v, want a run", out)
	}
	var usage string
	if err := db.QueryRow(`SELECT group_concat(source || ' ' || model) FROM usage WHERE run_id IS NOT NULL`).Scan(&usage); err != nil {
		t.Fatal(err)
	}
	if usage != "otel "+otelModel {
		t.Errorf("run usage = %q, want only otel", usage)
	}
	var setup string
	if err := db.QueryRow(`SELECT source || ' ' || ifnull(skills_hash, '-') FROM setups WHERE run_id IS NOT NULL`).Scan(&setup); err != nil {
		t.Fatal(err)
	}
	if setup[:10] != "transcript" || setup == "transcript -" {
		t.Errorf("run setup = %q, want the transcript setup refreshed with the skills hash", setup)
	}
}
