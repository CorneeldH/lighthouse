package cli

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/mutation"
	"github.com/CorneeldH/lighthouse/internal/store"
)

const (
	mutationPackage = "internal/pusher"
	mutationName    = "test.mutation.score"
	mutationFixture = "../mutation/testdata/gremlins-report.json"
	mutationRepo    = "o/r"
)

type mutationRig struct {
	t       *testing.T
	db      string
	repoDir string
}

func newMutationRig(t *testing.T) *mutationRig {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "lighthouse.toml"), []byte("[forge]\nrepo = \""+mutationRepo+"\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return &mutationRig{t: t, db: filepath.Join(t.TempDir(), "lighthouse.db"), repoDir: dir}
}

// report writes a gremlins report with one file holding the given statuses.
func (r *mutationRig) report(schema int, statuses ...string) string {
	r.t.Helper()
	entries := []map[string]any{}
	for i, s := range statuses {
		entries = append(entries, map[string]any{"type": "CONDITIONALS_BOUNDARY", "status": s, "line": i + 1, "column": 1})
	}
	body, err := json.Marshal(map[string]any{
		"schema_version": schema, "go_module": "m",
		"files": []any{map[string]any{"file_name": "a.go", "mutations": entries}},
	})
	if err != nil {
		r.t.Fatal(err)
	}
	p := filepath.Join(r.t.TempDir(), "report.json")
	if err := os.WriteFile(p, body, 0o644); err != nil {
		r.t.Fatal(err)
	}
	return p
}

func (r *mutationRig) run(now time.Time, args ...string) (int, string, string) {
	r.t.Helper()
	env := mutationEnv{DBPath: func() (string, error) { return r.db, nil }, Now: func() time.Time { return now }}
	var out, errOut bytes.Buffer
	root := &cobra.Command{Use: "lighthouse", SilenceUsage: true, SilenceErrors: true}
	tel := &cobra.Command{Use: "telemetry"}
	tel.AddCommand(newTelemetryMutationCommand(env))
	root.AddCommand(tel)
	root.SetOut(&out)
	root.SetErr(&errOut)
	root.SetArgs(append([]string{"telemetry", "mutation", "--repo-dir", r.repoDir}, args...))
	return execute(root, &errOut), out.String(), errOut.String()
}

func (r *mutationRig) query(q string, dest ...any) {
	r.t.Helper()
	st, err := store.OpenShared(context.Background(), r.db)
	if err != nil {
		r.t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	if err := st.DB.QueryRow(q).Scan(dest...); err != nil && err != sql.ErrNoRows {
		r.t.Fatal(err)
	}
}

func (r *mutationRig) count() int {
	var n int
	r.query(`SELECT COUNT(*) FROM scores WHERE name = '`+mutationName+`'`, &n)
	return n
}

func mutationDay(hour int) time.Time { return time.Date(2026, 12, 26, hour, 0, 0, 0, time.UTC) }

// fixtureEfficacy is the efficacy of the fixture report.
func fixtureEfficacy(t *testing.T) float64 {
	t.Helper()
	f, err := os.Open(mutationFixture)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	rep, err := mutation.ParseReport(f)
	if err != nil {
		t.Fatal(err)
	}
	score, ok := rep.Efficacy()
	if !ok {
		t.Fatal("fixture has no efficacy")
	}
	return score
}

func TestTelemetryMutation_WritesScore(t *testing.T) {
	r := newMutationRig(t)
	want := fixtureEfficacy(t)
	code, out, errOut := r.run(mutationDay(10), "--package", mutationPackage, "--report", mutationFixture)
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	var value float64
	var dim, subjectKind, annotator string
	r.query(`SELECT value, dimension, subject_kind, annotator_kind FROM scores WHERE name = '`+mutationName+`'`,
		&value, &dim, &subjectKind, &annotator)
	if value != want || dim != mutationPackage {
		t.Errorf("value %v dimension %q, want %v %q", value, dim, want, mutationPackage)
	}
	if subjectKind != "cli_run" || annotator != "CODE" {
		t.Errorf("subject_kind %q annotator %q, want cli_run CODE", subjectKind, annotator)
	}
	if !strings.Contains(out, mutationPackage) || !strings.Contains(out, "schema_version 1") {
		t.Errorf("output lacks package or schema_version: %q", out)
	}
}

func TestTelemetryMutation_SubjectAndSourceID(t *testing.T) {
	r := newMutationRig(t)
	if code, _, errOut := r.run(mutationDay(10), "--package", mutationPackage, "--report", mutationFixture); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	var subject, sourceID string
	r.query(`SELECT subject_id, source_id FROM scores WHERE name = '`+mutationName+`'`, &subject, &sourceID)
	if subject != "cli-o/r-2026-12-26T10:00:00Z" {
		t.Errorf("subject_id = %q", subject)
	}
	if sourceID != "o/r:2026-12-26:test.mutation.score:internal/pusher" {
		t.Errorf("source_id = %q", sourceID)
	}
}

func TestTelemetryMutation_JSON(t *testing.T) {
	r := newMutationRig(t)
	code, out, errOut := r.run(mutationDay(10), "--package", mutationPackage, "--report", mutationFixture, "--json")
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	var got struct {
		Package       string   `json:"package"`
		SchemaVersion int      `json:"schema_version"`
		Score         *float64 `json:"score"`
		SourceID      string   `json:"source_id"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, out)
	}
	if got.Package != mutationPackage || got.SchemaVersion != 1 || got.Score == nil || got.SourceID == "" {
		t.Errorf("json = %+v", got)
	}
}

func TestTelemetryMutation_Idempotent(t *testing.T) {
	r := newMutationRig(t)
	args := []string{"--package", mutationPackage, "--report", mutationFixture}
	if code, _, errOut := r.run(mutationDay(10), args...); code != 0 {
		t.Fatalf("first: exit %d, %q", code, errOut)
	}
	if code, _, errOut := r.run(mutationDay(12), args...); code != 0 {
		t.Fatalf("second: exit %d, %q", code, errOut)
	}
	if n := r.count(); n != 1 {
		t.Errorf("records after two runs on one day = %d, want 1", n)
	}
	if code, _, errOut := r.run(mutationDay(10).AddDate(0, 0, 1), args...); code != 0 || r.count() != 2 {
		t.Errorf("next day: exit %d (%q), records %d, want 2", code, errOut, r.count())
	}
}

func TestTelemetryMutation_NothingToMeasure(t *testing.T) {
	cases := map[string][]string{
		"empty":         {},
		"not covered":   {mutation.StatusNotCovered, mutation.StatusNotCovered},
		"only timeouts": {mutation.StatusTimedOut, mutation.StatusNotViable},
	}
	for name, statuses := range cases {
		t.Run(name, func(t *testing.T) {
			r := newMutationRig(t)
			code, out, errOut := r.run(mutationDay(10), "--package", mutationPackage, "--report", r.report(1, statuses...))
			if code != 0 {
				t.Fatalf("exit %d, stderr %q", code, errOut)
			}
			if !strings.Contains(out, "niets te meten") {
				t.Errorf("output lacks 'niets te meten': %q", out)
			}
			if n := r.count(); n != 0 {
				t.Errorf("wrote %d records", n)
			}
		})
	}
}

func TestTelemetryMutation_NamesOtherSchemaVersion(t *testing.T) {
	r := newMutationRig(t)
	code, out, errOut := r.run(mutationDay(10), "--package", mutationPackage,
		"--report", r.report(2, mutation.StatusKilled, mutation.StatusLived))
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if !strings.Contains(out, "schema_version 2") || !strings.Contains(out, "waarschuwing") {
		t.Errorf("output does not name and warn about schema_version 2: %q", out)
	}
	if n := r.count(); n != 1 {
		t.Errorf("records = %d, want 1", n)
	}
}

func TestTelemetryMutation_MissingReport(t *testing.T) {
	r := newMutationRig(t)
	missing := filepath.Join(t.TempDir(), "nope.json")
	code, _, errOut := r.run(mutationDay(10), "--package", mutationPackage, "--report", missing)
	if code != 1 || !strings.Contains(errOut, missing) {
		t.Errorf("exit %d, stderr %q; want 1 naming %s", code, errOut, missing)
	}
}

func TestTelemetryMutation_RequiresFlags(t *testing.T) {
	r := newMutationRig(t)
	if code, _, _ := r.run(mutationDay(10), "--report", mutationFixture); code != 2 {
		t.Errorf("no --package: exit %d, want 2", code)
	}
	if code, _, _ := r.run(mutationDay(10), "--package", mutationPackage); code != 2 {
		t.Errorf("no --report: exit %d, want 2", code)
	}
}

func TestTelemetryMutation_SameDayRerunKeepsStoredValue(t *testing.T) {
	r := newMutationRig(t)
	first := r.report(1, mutation.StatusKilled, mutation.StatusKilled, mutation.StatusKilled, mutation.StatusLived)
	second := r.report(1, mutation.StatusKilled, mutation.StatusLived)
	if code, out, errOut := r.run(mutationDay(10), "--package", mutationPackage, "--report", first); code != 0 || strings.Contains(out, "al gemeten") {
		t.Fatalf("first: exit %d, %q, %q", code, out, errOut)
	}
	code, out, errOut := r.run(mutationDay(12), "--package", mutationPackage, "--report", second)
	if code != 0 {
		t.Fatalf("second: exit %d, %q", code, errOut)
	}
	if !strings.Contains(out, "al gemeten") || !strings.Contains(out, "0.7500") || strings.Contains(out, "0.5000") {
		t.Errorf("text does not show the stored 0.7500 as al gemeten: %q", out)
	}
	var v float64
	r.query(`SELECT value FROM scores WHERE name = '`+mutationName+`'`, &v)
	if v != 0.75 {
		t.Errorf("stored value = %v, want 0.75", v)
	}
}

func TestTelemetryMutation_SameDayJSONShowsStoredValue(t *testing.T) {
	r := newMutationRig(t)
	first := r.report(1, mutation.StatusKilled, mutation.StatusKilled, mutation.StatusKilled, mutation.StatusLived)
	second := r.report(1, mutation.StatusKilled, mutation.StatusLived)
	r.run(mutationDay(10), "--package", mutationPackage, "--report", first)
	_, js, _ := r.run(mutationDay(13), "--package", mutationPackage, "--report", second, "--json")
	var got struct {
		Score   float64 `json:"score"`
		Written bool    `json:"written"`
	}
	if err := json.Unmarshal([]byte(js), &got); err != nil {
		t.Fatal(err)
	}
	if got.Score != 0.75 || got.Written {
		t.Errorf("json = %+v, want stored 0.75 and written false", got)
	}
}

func TestTelemetryMutation_JSONWrittenTrueOnNewRecord(t *testing.T) {
	r := newMutationRig(t)
	_, out, _ := r.run(mutationDay(10), "--package", mutationPackage, "--report", mutationFixture, "--json")
	var got struct {
		Written bool `json:"written"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil || !got.Written {
		t.Errorf("written = %v, err %v, out %s", got.Written, err, out)
	}
}

func TestTelemetryMutation_NormalizesPackage(t *testing.T) {
	r := newMutationRig(t)
	for _, pkg := range []string{"./internal/pusher", "internal/pusher/", mutationPackage} {
		if code, _, errOut := r.run(mutationDay(10), "--package", pkg, "--report", mutationFixture); code != 0 {
			t.Fatalf("%s: exit %d, %q", pkg, code, errOut)
		}
	}
	var n int
	var dim string
	r.query(`SELECT COUNT(*), MIN(dimension) FROM scores WHERE name = '`+mutationName+`'`, &n, &dim)
	if n != 1 || dim != mutationPackage {
		t.Errorf("records %d, dimension %q; want 1 series %q", n, dim, mutationPackage)
	}
}
