package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/server"
	"github.com/CorneeldH/lighthouse/internal/store"
	"github.com/CorneeldH/lighthouse/internal/telemetry"
	telreport "github.com/CorneeldH/lighthouse/internal/telemetry/report"
	"github.com/CorneeldH/lighthouse/internal/web"
)

type tgRig struct {
	t  *testing.T
	db string
}

func newTGRig(t *testing.T) *tgRig {
	t.Helper()
	return &tgRig{t: t, db: filepath.Join(t.TempDir(), "lighthouse.db")}
}

// seed writes trajectories (repo, issue) through its own connection and closes it.
func (r *tgRig) seed(rows ...[2]any) {
	r.t.Helper()
	st, err := store.OpenShared(context.Background(), r.db)
	if err != nil {
		r.t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	for _, row := range rows {
		if _, err := st.DB.Exec(`INSERT INTO trajectories (repo, issue, created_at) VALUES (?, ?, '2026-03-02T09:00:00Z')`, row[0], row[1]); err != nil {
			r.t.Fatal(err)
		}
	}
}

// root builds the command tree once; a test that wants a fresh command builds another.
func (r *tgRig) root(out, errOut *bytes.Buffer) *cobra.Command {
	root := &cobra.Command{Use: "lighthouse", SilenceUsage: true, SilenceErrors: true}
	tel := &cobra.Command{Use: "telemetry"}
	tel.AddCommand(newTelemetryReadCommands(telemetryReadEnv{
		DBPath: func() (string, error) { return r.db, nil },
		Now:    tgNow,
	})...)
	root.AddCommand(tel)
	root.SetOut(out)
	root.SetErr(errOut)
	return root
}

func (r *tgRig) run(args ...string) (int, string, string) {
	r.t.Helper()
	var out, errOut bytes.Buffer
	root := r.root(&out, &errOut)
	root.SetArgs(append([]string{"telemetry"}, args...))
	return execute(root, &errOut), out.String(), errOut.String()
}

// nullList finds a list field printed as null; a measure that is not measured is null on purpose.
var nullList = regexp.MustCompile(`"(trajectories|blocks|weeks|markers|lines|components|runs|sessions|reviews|findings|recoveries|events|repos|routes|sizes|pr_sizes|areas|models|harnesses)": null`)

func TestTelemetryReadEmptyDBGivesEmptyLists(t *testing.T) {
	r := newTGRig(t)
	r.seed()
	for _, cmd := range []string{"components", "coverage", "timeline", "trajectories"} {
		code, out, errOut := r.run(cmd, "--db", r.db)
		if code != 0 {
			t.Fatalf("%s: exit %d, stderr %q", cmd, code, errOut)
		}
		if m := nullList.FindString(out); m != "" {
			t.Errorf("%s: a list is null (%s):\n%s", cmd, m, out)
		}
		if !json.Valid([]byte(out)) {
			t.Errorf("%s: not JSON:\n%s", cmd, out)
		}
	}
	_, out, _ := r.run("trajectories")
	var got struct {
		Trajectories []any `json:"trajectories"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil || got.Trajectories == nil || len(got.Trajectories) != 0 {
		t.Errorf("want {\"trajectories\": []}, got %s (%v)", out, err)
	}
}

func TestTelemetryReadMissingDB(t *testing.T) {
	r := newTGRig(t)
	for _, cmd := range []string{"components", "coverage", "timeline", "trajectories", "trajectories 1"} {
		code, out, errOut := r.run(strings.Fields(cmd)...)
		if code != 1 || out != "" || !strings.Contains(errOut, "lighthouse telemetry collect") {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", cmd, code, out, errOut)
		}
	}
}

func TestTelemetryTrajectoryUnknownID(t *testing.T) {
	r := newTGRig(t)
	r.seed()
	code, out, errOut := r.run("trajectories", "42")
	if code != 1 || out != "" || !strings.Contains(errOut, "lighthouse telemetry trajectories") || !strings.Contains(errOut, "42") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
}

func TestTelemetryTrajectoryKnownID(t *testing.T) {
	r := newTGRig(t)
	r.seed([2]any{"o/a", 1})
	code, out, errOut := r.run("trajectories", "1")
	if code != 0 || !strings.Contains(out, `"id": 1`) || nullList.MatchString(out) {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
}

func TestTelemetryTrajectoryBadArgs(t *testing.T) {
	r := newTGRig(t)
	r.seed()
	for _, args := range [][]string{{"trajectories", "abc"}, {"trajectories", "1", "2"}, {"components", "x"}} {
		if code, _, errOut := r.run(args...); code != 2 {
			t.Errorf("%v: exit %d, want 2 (stderr %q)", args, code, errOut)
		}
	}
}

func TestTelemetryUnknownFlag(t *testing.T) {
	r := newTGRig(t)
	r.seed()
	cases := [][]string{
		{"components", "--period", "x"},
		{"trajectories", "--period", "x"},
		{"timeline", "--route", "x"},     // timeline takes only --repo
		{"coverage", "--component", "x"}, // coverage takes only --repo
		{"components", "--component", "x"},
	}
	for _, args := range cases {
		if code, _, _ := r.run(args...); code != 2 {
			t.Errorf("%v: exit %d, want 2", args, code)
		}
	}
}

func TestTelemetryReadFiltersApply(t *testing.T) {
	r := newTGRig(t)
	r.seed([2]any{"o/a", 1}, [2]any{"o/b", 2})
	count := func(args ...string) int {
		t.Helper()
		code, out, errOut := r.run(append([]string{"trajectories"}, args...)...)
		if code != 0 {
			t.Fatalf("%v: exit %d, stderr %q", args, code, errOut)
		}
		var got struct {
			Trajectories []any `json:"trajectories"`
		}
		if err := json.Unmarshal([]byte(out), &got); err != nil {
			t.Fatal(err)
		}
		return len(got.Trajectories)
	}
	if n := count(); n != 2 {
		t.Fatalf("unfiltered: %d, want 2", n)
	}
	if n := count("--repo", "o/a"); n != 1 {
		t.Errorf("--repo: %d, want 1", n)
	}
	if n := count("--component", "lane"); n != 0 {
		t.Errorf("--component: %d, want 0", n)
	}
}

func TestTelemetryReadIsFresh(t *testing.T) {
	r := newTGRig(t)
	r.seed([2]any{"o/a", 1})
	var out, errOut bytes.Buffer
	root := r.root(&out, &errOut)
	read := func() string {
		out.Reset()
		root.SetArgs([]string{"telemetry", "trajectories"})
		if code := execute(root, &errOut); code != 0 {
			t.Fatalf("exit %d, stderr %q", code, errOut.String())
		}
		return out.String()
	}
	if first := read(); !strings.Contains(first, `"issue": 1`) || strings.Contains(first, `"issue": 2`) {
		t.Fatalf("first read:\n%s", first)
	}
	r.seed([2]any{"o/a", 2})
	if second := read(); !strings.Contains(second, `"issue": 2`) {
		t.Errorf("second read misses the new row:\n%s", second)
	}
}

// tgNow is the one clock of the endpoint reader and the command, so open trajectories get equal by_cause.
func tgNow() time.Time { return time.Date(2026, 3, 10, 0, 0, 0, 0, time.UTC) }

// seedFilled writes two trajectories in two repos and a review run of component plan_review on the first.
func (r *tgRig) seedFilled() {
	r.t.Helper()
	r.seed([2]any{"o/a", 1}, [2]any{"o/b", 2})
	st, err := store.OpenShared(context.Background(), r.db)
	if err != nil {
		r.t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	if _, err := st.DB.Exec(`INSERT INTO review_runs (source, source_id, recorded_at, trajectory_id, component,
		record_path, record_sum, ran_at, outcome, finding_count)
		VALUES ('review-index', 'r1', '2026-03-02T09:00:00Z', 1, 'plan_review', '/r/r1/record.json', 'sum', '2026-03-03T09:00:00Z', 'converged', 2)`); err != nil {
		r.t.Fatal(err)
	}
}

// endpointJSON is the decoded body of GET path on a server over the same database.
func (r *tgRig) endpointJSON(path string) any {
	r.t.Helper()
	st, err := store.OpenReadOnlyLive(context.Background(), r.db)
	if err != nil {
		r.t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	h := server.New(web.FS(), server.Deps{Telemetry: telreport.NewReader(st.DB, tgNow)})
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.URL.Path, req.URL.RawQuery, _ = strings.Cut(path, "?")
	req.Host = "127.0.0.1" // New refuses any other Host
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		r.t.Fatalf("GET %s = %d, body %q", path, rec.Code, rec.Body.String())
	}
	return decodeAny(r.t, path, rec.Body.Bytes())
}

func decodeAny(t *testing.T, what string, raw []byte) any {
	t.Helper()
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("decode %s: %v\n%s", what, err, raw)
	}
	return v
}

// TestTelemetryCommandMatchesEndpoint pins that each read command prints what its endpoint answers,
// on an empty and a filled database, each with and without a filter.
func TestTelemetryCommandMatchesEndpoint(t *testing.T) {
	pairs := []struct {
		name     string
		args     []string
		endpoint string
		filled   bool // only on the filled database: an empty one has no such trajectory
	}{
		{"components", []string{"components"}, "/api/telemetry/components", false},
		{"components filtered", []string{"components", "--repo", "o/a"}, "/api/telemetry/components?repo=o%2Fa", false},
		{"coverage", []string{"coverage"}, "/api/telemetry/coverage", false},
		{"coverage filtered", []string{"coverage", "--repo", "o/a"}, "/api/telemetry/coverage?repo=o%2Fa", false},
		{"timeline", []string{"timeline"}, "/api/telemetry/timeline", false},
		{"timeline filtered", []string{"timeline", "--repo", "o/a"}, "/api/telemetry/timeline?repo=o%2Fa", false},
		{"trajectories", []string{"trajectories"}, "/api/telemetry/trajectories", false},
		{"trajectories filtered", []string{"trajectories", "--repo", "o/a", "--component", "plan_review"},
			"/api/telemetry/trajectories?repo=o%2Fa&component=plan_review", false},
		{"trajectory 1", []string{"trajectories", "1"}, "/api/telemetry/trajectories/1", true},
		{"trajectory 2", []string{"trajectories", "2"}, "/api/telemetry/trajectories/2", true},
	}
	for _, filled := range []bool{false, true} {
		for _, p := range pairs {
			if p.filled && !filled {
				continue // no trajectory in an empty database
			}
			name := "empty/" + p.name
			if filled {
				name = "filled/" + p.name
			}
			t.Run(name, func(t *testing.T) { assertCommandMatchesEndpoint(t, filled, p.args, p.endpoint) })
		}
	}
}

func assertCommandMatchesEndpoint(t *testing.T, filled bool, args []string, endpoint string) {
	t.Helper()
	r := newTGRig(t)
	if filled {
		r.seedFilled()
	} else {
		r.seed()
	}
	code, out, errOut := r.run(args...)
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	got, want := decodeAny(t, "command", []byte(out)), r.endpointJSON(endpoint)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("command and endpoint differ\ncommand:  %s\nendpoint: %v", out, want)
	}
}

func TestTelemetryReadDoesNotEscapeHTML(t *testing.T) {
	r := newTGRig(t)
	r.seed([2]any{"o/a<b&c", 1})
	code, out, errOut := r.run("trajectories")
	if code != 0 || !strings.Contains(out, `"o/a<b&c"`) || strings.Contains(out, `\u003c`) {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
}

func TestTelemetryReadDBPathErrorNamesNextStep(t *testing.T) {
	var out, errOut bytes.Buffer
	root := &cobra.Command{Use: "lighthouse", SilenceUsage: true, SilenceErrors: true}
	tel := &cobra.Command{Use: "telemetry"}
	tel.AddCommand(newTelemetryReadCommands(telemetryReadEnv{
		DBPath: func() (string, error) { return "", errors.New("no state dir") },
		Now:    time.Now,
	})...)
	root.AddCommand(tel)
	root.SetOut(&out)
	root.SetErr(&errOut)
	root.SetArgs([]string{"telemetry", "components"})
	if code := execute(root, &errOut); code != 1 || !strings.Contains(errOut.String(), "lighthouse telemetry collect") {
		t.Errorf("exit %d, stderr %q", code, errOut.String())
	}
}

func TestTelemetryTrajectoryIDRefusesFilters(t *testing.T) {
	r := newTGRig(t)
	r.seed([2]any{"o/a", 1})
	for _, flag := range [][]string{{"--repo", "x"}, {"--route", "x"}, {"--component", "lane"}} {
		code, out, errOut := r.run(append([]string{"trajectories", "1"}, flag...)...)
		if code != 2 || out != "" || !strings.Contains(errOut, "list only") {
			t.Errorf("%v: exit %d, stdout %q, stderr %q", flag, code, out, errOut)
		}
	}
	if code, _, errOut := r.run("trajectories", "1", "--db", r.db); code != 0 {
		t.Errorf("--db with an id: exit %d, stderr %q", code, errOut)
	}
}

// TestTelemetryComponentsWithoutScoresTable pins that a database at version 26, without the
// optional score tables, still shows its telemetry: the read commands do not migrate.
func TestTelemetryComponentsWithoutScoresTable(t *testing.T) {
	r := newTGRig(t)
	r.seedFilled()
	st, err := store.OpenShared(context.Background(), r.db)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{`DROP TABLE scores`, `DROP TABLE score_config_subjects`,
		`DROP TABLE score_config_labels`, `DROP TABLE score_configs`, `PRAGMA user_version = 26`} {
		if _, err := st.DB.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	_ = st.Close()

	code, out, errOut := r.run("components")
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	var got telreport.ComponentsReport
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("decode: %v\n%s", err, out)
	}
	if len(got.Blocks) == 0 {
		t.Fatalf("no blocks on a version-26 database:\n%s", out)
	}
	_, out, _ = r.run("trajectories")
	var list struct {
		Trajectories []any `json:"trajectories"`
	}
	if err := json.Unmarshal([]byte(out), &list); err != nil || len(list.Trajectories) != 2 {
		t.Errorf("want the two trajectories on a version-26 database, got %s (%v)", out, err)
	}
}

const cmpTestRepo = "o/a"

// seedCompare compares one session 20 days before tgNow with one unexplained and one explained difference.
func (r *tgRig) seedCompare() {
	r.t.Helper()
	ctx := context.Background()
	st, err := store.OpenShared(ctx, r.db)
	if err != nil {
		r.t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	diffs := []telemetry.SourceDiff{
		{Field: "model_tokens", Parser: "10", Agentsview: "12"},
		{Field: "branch", Parser: "main", Agentsview: "", Explanation: "agentsview keeps no branch"},
	}
	err = telemetry.InTransaction(ctx, st.DB, func(tx *telemetry.Tx) error {
		return tx.SetSourceDiffs(ctx, cmpTestRepo, "s1", diffs, tgNow().AddDate(0, 0, -20))
	})
	if err != nil {
		r.t.Fatal(err)
	}
}

func TestTelemetryCompareJSONIsTheReport(t *testing.T) {
	r := newTGRig(t)
	r.seedCompare()
	code, out, errOut := r.run("compare", "--repo", cmpTestRepo, "--json")
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	var got telreport.CompareReport
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, out)
	}
	if got.Sessions != 1 || got.Open != 2 || got.Unexplained != 1 || got.DaysCovered != 20 || got.ReadyToSwitch || len(got.Diffs) != 2 {
		t.Errorf("report %+v", got)
	}
	if !strings.Contains(out, `"ready_to_switch": false`) {
		t.Errorf("no ready_to_switch key:\n%s", out)
	}
}

func TestTelemetryCompareTableByDefault(t *testing.T) {
	r := newTGRig(t)
	r.seedCompare()
	code, out, errOut := r.run("compare", "--repo", cmpTestRepo)
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	for _, want := range []string{"FIELD", "PARSER", "AGENTSVIEW", "EXPLANATION", "model_tokens", "agentsview keeps no branch", "1 unexplained", "not ready"} {
		if !strings.Contains(out, want) {
			t.Errorf("table lacks %q:\n%s", want, out)
		}
	}
	if json.Valid([]byte(out)) {
		t.Errorf("default output is JSON:\n%s", out)
	}
}

// A resolved unexplained difference within the window still blocks: the table lists it, marked
// with the day it went away; one resolved before the window is left out.
func TestTelemetryCompareTableListsBlockingResolved(t *testing.T) {
	r := newTGRig(t)
	ctx := context.Background()
	st, err := store.OpenShared(ctx, r.db)
	if err != nil {
		t.Fatal(err)
	}
	err = telemetry.InTransaction(ctx, st.DB, func(tx *telemetry.Tx) error {
		for key, days := range map[string]int{"recent": -3, "old": -16} {
			diff := []telemetry.SourceDiff{{Field: key + "_field", Parser: "1", Agentsview: "2"}}
			if serr := tx.SetSourceDiffs(ctx, cmpTestRepo, key, diff, tgNow().AddDate(0, 0, -20)); serr != nil {
				return serr
			}
			if serr := tx.SetSourceDiffs(ctx, cmpTestRepo, key, nil, tgNow().AddDate(0, 0, days)); serr != nil {
				return serr
			}
		}
		return nil
	})
	_ = st.Close()
	if err != nil {
		t.Fatal(err)
	}
	_, out, _ := r.run("compare", "--repo", cmpTestRepo)
	if !strings.Contains(out, "RESOLVED") || !strings.Contains(out, "recent_field") || !strings.Contains(out, "2026-03-07") || strings.Contains(out, "old_field") {
		t.Errorf("want the recent resolved row with its day and not the old one:\n%s", out)
	}
}

func TestTelemetryCompareNeedsRepo(t *testing.T) {
	r := newTGRig(t)
	r.seedCompare()
	if code, _, errOut := r.run("compare"); code != 2 || !strings.Contains(errOut, "--repo") {
		t.Errorf("exit %d, stderr %q, want 2 naming --repo", code, errOut)
	}
}

func TestTelemetryCompareMissingDB(t *testing.T) {
	r := newTGRig(t)
	code, out, errOut := r.run("compare", "--repo", cmpTestRepo)
	if code != 1 || out != "" || !strings.Contains(errOut, "lighthouse telemetry collect") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
}
