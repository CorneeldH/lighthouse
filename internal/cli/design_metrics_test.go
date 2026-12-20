package cli

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/designmetrics"
	"github.com/CorneeldH/lighthouse/internal/designmetrics/designmetricstest"
	"github.com/CorneeldH/lighthouse/internal/store"
	"github.com/CorneeldH/lighthouse/internal/workplace"
)

// Classification: cli-output (exit code, stdout) over git and SQLite. These tests fail if measure
// stops writing under cli_run, writes a period record, turns a failing axis into a non-zero exit,
// maps a config typo to another code than 2, or report mixes the manual round into the scheduled one.

const (
	dmSlug     = "o/r"
	dmHotspots = "hotspots"
	dmAmp      = "change_amp"
)

var dmT0 = time.Date(2026, 12, 7, 5, 0, 0, 0, time.UTC)

// dmAxis is an axis with a fixed result or error.
type dmAxis struct {
	name string
	head float64
	err  error
}

func (a dmAxis) Name() string { return a.name }

func (a dmAxis) Measure(context.Context, designmetrics.Options) (designmetrics.Result, error) {
	if a.err != nil {
		return designmetrics.Result{}, a.err
	}
	h, n := a.head, 5.0
	res := designmetrics.Result{Axis: a.name, Status: designmetrics.StatusMeasured, Head: &h,
		Detail: []string{"detail van " + a.name}}
	res.Scores = []designmetrics.Score{{Name: "design.hotspots.top10", Value: &h},
		{Name: "design.change_amp.n", Period: "2026-11", Value: &n}}
	return res, nil
}

type dmRig struct {
	*designmetricstest.Rig
	t    *testing.T
	db   string
	now  time.Time
	axes []designmetrics.Axis
}

func newDMRig(t *testing.T, extraToml string) *dmRig {
	t.Helper()
	rig := designmetricstest.NewRig(t)
	rig.Commit(dmT0.AddDate(0, -1, 0), "config", map[string]string{
		"lighthouse.toml": "[forge]\nrepo = \"" + dmSlug + "\"\n" + extraToml})
	return &dmRig{Rig: rig, t: t, db: filepath.Join(t.TempDir(), "l.db"), now: dmT0,
		axes: []designmetrics.Axis{dmAxis{name: dmAmp, head: 9}, dmAxis{name: dmHotspots, head: 1000}}}
}

func (r *dmRig) run(args ...string) (int, string, string) {
	r.t.Helper()
	env := designMetricsEnv{Run: workplace.ExecRunner(), Now: func() time.Time { return r.now },
		Axes: func() []designmetrics.Axis { return r.axes }}
	var out, errOut bytes.Buffer
	root := &cobra.Command{Use: "lighthouse", SilenceUsage: true, SilenceErrors: true}
	root.AddCommand(newDesignMetricsCommand(env))
	root.SetOut(&out)
	root.SetErr(&errOut)
	root.SetArgs(append([]string{"design-metrics"}, append(args, "--repo-dir", r.Dir, "--db", r.db)...))
	return execute(root, &errOut), out.String(), errOut.String()
}

func (r *dmRig) count(query string, args ...any) int {
	r.t.Helper()
	st, err := store.OpenShared(context.Background(), r.db)
	if err != nil {
		r.t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	var n int
	if err := st.DB.QueryRow(query, args...).Scan(&n); err != nil {
		r.t.Fatal(err)
	}
	return n
}

// scheduled writes a scheduled round of the repo, as the job does.
func (r *dmRig) scheduled(at time.Time, head float64) {
	r.t.Helper()
	st, err := store.OpenShared(context.Background(), r.db)
	if err != nil {
		r.t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	res, err := st.DB.Exec(`INSERT INTO runs (repo, schedule, session_id, mode, trigger, trigger_key, attempt,
		started_at, ended_at, outcome) VALUES (?, 'design-metrics', 'dm', 'start', 'scheduled', 'dm', 1, ?, ?, 'done')`,
		dmSlug, at.Format(time.RFC3339), at.Format(time.RFC3339))
	if err != nil {
		r.t.Fatal(err)
	}
	id, _ := res.LastInsertId()
	rr := designmetrics.RunRound(context.Background(), designmetrics.Options{}, []designmetrics.Axis{dmAxis{name: dmHotspots, head: head}})
	rr.Tree = designmetrics.Tree{SHA: "abc", Fresh: true}
	sub := designmetrics.ScheduledSubject(strconv.FormatInt(id, 10))
	if err := designmetrics.WriteRound(context.Background(), st.DB, dmSlug, sub, at, rr, false); err != nil {
		r.t.Fatal(err)
	}
	if err := designmetrics.WriteDecision(context.Background(), st.DB, dmSlug, sub, at, designmetrics.DecisionNothing); err != nil {
		r.t.Fatal(err)
	}
}

func TestDesignMetricsMeasureWritesManualRound(t *testing.T) {
	r := newDMRig(t, "")
	code, out, errOut := r.run("measure")
	if code != 0 {
		t.Fatalf(dmExitFmt, code, errOut)
	}
	for _, want := range []string{"change amp.       p90 9", "detail van hotspots", "hotspots          top10 1 000"} {
		if !strings.Contains(out, want) {
			t.Errorf(dmOutFmt, out, want)
		}
	}
	if n := r.count(`SELECT count(*) FROM scores WHERE subject_kind = 'cli_run' AND subject_id LIKE 'cli-o/r-%'`); n == 0 {
		t.Error("no cli_run records for the manual round")
	}
	if n := r.count(`SELECT count(*) FROM scores WHERE subject_kind = 'period'`); n != 0 {
		t.Errorf("period records = %d, want 0: a manual round writes no months", n)
	}
	if n := r.count(`SELECT count(*) FROM scores WHERE name = 'design.round.decision'`); n != 0 {
		t.Errorf("decision records = %d, want 0: measure decides nothing", n)
	}
}

func TestDesignMetricsMeasureOneAxis(t *testing.T) {
	r := newDMRig(t, "")
	_, out, _ := r.run("measure", "--axis", dmHotspots)
	if strings.Contains(out, "change amp.") || !strings.Contains(out, "hotspots") {
		t.Errorf("out = %q, want only hotspots", out)
	}
	if code, _, _ := r.run("measure", "--axis", "nope"); code != 2 {
		t.Errorf("unknown axis exit = %d, want 2", code)
	}
}

func TestDesignMetricsMeasureFailingAxisIsExitZero(t *testing.T) {
	r := newDMRig(t, "")
	r.axes = []designmetrics.Axis{dmAxis{name: dmAmp, err: errors.New("git stuk")}, dmAxis{name: dmHotspots, head: 1000}}
	code, out, errOut := r.run("measure")
	if code != 0 {
		t.Fatalf(dmExitFmt, code, errOut)
	}
	if !strings.Contains(out, "niet gemeten: git stuk") || !strings.Contains(out, "top10 1 000") {
		t.Errorf("out = %q, want the reason and the other axis", out)
	}
}

func TestDesignMetricsConfigTypoIsExitTwo(t *testing.T) {
	r := newDMRig(t, "[design_metrics]\nthreshhold = 0.3\n")
	for _, sub := range []string{"measure", "report"} {
		code, _, errOut := r.run(sub)
		if code != 2 || !strings.Contains(errOut, "threshhold") {
			t.Errorf("%s: exit %d, stderr %q, want 2 naming the key", sub, code, errOut)
		}
	}
}

func TestDesignMetricsReportShowsScheduledAndManualApart(t *testing.T) {
	r := newDMRig(t, "")
	r.scheduled(dmT0.AddDate(0, 0, -14), 1000)
	r.scheduled(dmT0.AddDate(0, 0, -7), 1100)
	r.axes = []designmetrics.Axis{dmAxis{name: dmHotspots, head: 4000}}
	r.now = dmT0.Add(-time.Hour)
	if code, _, errOut := r.run("measure"); code != 0 {
		t.Fatalf("measure 1: exit %d, stderr %q", code, errOut)
	}
	r.axes = []designmetrics.Axis{dmAxis{name: dmHotspots, head: 5000}}
	r.now = dmT0
	if code, _, errOut := r.run("measure"); code != 0 {
		t.Fatalf("measure 2: exit %d, stderr %q", code, errOut)
	}
	code, out, errOut := r.run("report")
	if code != 0 {
		t.Fatalf("report: exit %d, stderr %q", code, errOut)
	}
	for _, want := range []string{"top10 1 100 (vorige 1 000, +10,0 %)", "handmatig", "hotspots top10 5 000"} {
		if !strings.Contains(out, want) {
			t.Errorf("report = %q, want %q", out, want)
		}
	}
}

func TestDesignMetricsReportWithoutRounds(t *testing.T) {
	r := newDMRig(t, "")
	code, out, _ := r.run("report", "--axis", dmHotspots)
	if code != 0 || !strings.Contains(out, "hotspots          niet gemeten") {
		t.Errorf("exit %d, out %q", code, out)
	}
}

// dmDupAxis is a duplication axis with a fixed ratio.
type dmDupAxis struct{ ratio float64 }

func (dmDupAxis) Name() string { return "duplication" }

func (a dmDupAxis) Measure(context.Context, designmetrics.Options) (designmetrics.Result, error) {
	r := a.ratio
	return designmetrics.Result{Axis: "duplication", Status: designmetrics.StatusMeasured, Head: &r,
		Detail: []string{"a.go:1 en b.go:1  6 regels, 2 plekken"},
		Scores: []designmetrics.Score{{Name: "design.duplication.ratio", Value: &r}}}, nil
}

func TestDesignMetricsMeasureShowsDuplication(t *testing.T) {
	r := newDMRig(t, "")
	r.axes = []designmetrics.Axis{dmDupAxis{ratio: 0.041}, dmAxis{name: dmHotspots, head: 1000}}
	code, out, errOut := r.run("measure")
	if code != 0 {
		t.Fatalf(dmExitFmt, code, errOut)
	}
	for _, want := range []string{"duplicatie        ratio 0,041", "a.go:1 en b.go:1  6 regels, 2 plekken"} {
		if !strings.Contains(out, want) {
			t.Errorf(dmOutFmt, out, want)
		}
	}
	if n := r.count(`SELECT count(*) FROM scores WHERE name = 'design.duplication.ratio' AND subject_kind = 'cli_run' AND subject_id LIKE 'cli-o/r-%'`); n != 1 {
		t.Errorf("duplication ratio records under cli_run = %d, want 1", n)
	}
	if n := r.count(`SELECT count(*) FROM scores WHERE subject_kind = 'period'`); n != 0 {
		t.Errorf("period records = %d, want 0", n)
	}
}

func TestDesignMetricsReportOneDuplicationAxis(t *testing.T) {
	r := newDMRig(t, "")
	r.axes = []designmetrics.Axis{dmDupAxis{ratio: 0.041}, dmAxis{name: dmHotspots, head: 1000}}
	if code, _, errOut := r.run("measure"); code != 0 {
		t.Fatalf("measure: exit %d, stderr %q", code, errOut)
	}
	code, out, errOut := r.run("report", "--axis", "duplication")
	if code != 0 {
		t.Fatalf("report: exit %d, stderr %q", code, errOut)
	}
	if !strings.Contains(out, "duplicatie") || !strings.Contains(out, "0,041") || strings.Contains(out, "hotspots  ") {
		t.Errorf("report = %q, want only the duplication line with 0,041", out)
	}
}

// Classification: cli-output. Fails if --axis imports is unknown to the CLI, or a repo without
// contracts prints or stores a count of 0 instead of the status geen contracten.
func TestDesignMetricsMeasureImportsWithoutContracts(t *testing.T) {
	r := newDMRig(t, "")
	r.axes = designmetrics.DefaultAxes()
	code, out, errOut := r.run("measure", "--axis", dmImports)
	if code != 0 {
		t.Fatalf(dmExitFmt, code, errOut)
	}
	if out != "importlagen       geen contracten\n" {
		t.Errorf("out = %q, want only importlagen geen contracten", out)
	}
	if n := r.count(`SELECT count(*) FROM scores WHERE name = 'design.axis.status' AND dimension = 'imports' AND label = 'geen contracten' AND subject_kind = 'cli_run'`); n != 1 {
		t.Errorf("imports status records = %d, want 1", n)
	}
	if n := r.count(`SELECT count(*) FROM scores WHERE name = 'design.imports.violations'`); n != 0 {
		t.Errorf("violations records = %d, want 0", n)
	}
	code, out, errOut = r.run("report", "--axis", dmImports)
	if want := "importlagen       niet gemeten\nhandmatig         2026-12-07 (open)  importlagen geen contracten\n"; code != 0 || out != want {
		t.Errorf("report: exit %d, out %q, stderr %q", code, out, errOut)
	}
}

const (
	dmImports = "imports"
	dmExitFmt = "exit %d, stderr %q"
	dmOutFmt  = "out = %q, want %q"
)

// Classification: cli-output over the real imports axis. Fails if measure does not count the
// violations per contract, drops the violation lines, does not store the count under the contract
// name, or report does not show the count of the manual round.
func TestDesignMetricsMeasureImportsCountsViolations(t *testing.T) {
	r := newDMRig(t, designmetricstest.ContractToml)
	r.Commit(dmT0.AddDate(0, -1, 0), dmImports, designmetricstest.StoreImports(2, 3))
	r.axes = designmetrics.DefaultAxes()
	code, out, errOut := r.run("measure", "--axis", dmImports)
	if code != 0 {
		t.Fatalf(dmExitFmt, code, errOut)
	}
	for _, want := range []string{"importlagen       2 overtredingen\n", designmetricstest.StoreForgeContract + ": 2\n",
		"internal/store/s0.go:3 → internal/forge\n", "internal/store/s1.go:3 → internal/forge\n"} {
		if !strings.Contains(out, want) {
			t.Errorf(dmOutFmt, out, want)
		}
	}
	if n := r.count(`SELECT count(*) FROM scores WHERE name = 'design.imports.violations' AND dimension = ? AND value = 2 AND subject_kind = 'cli_run'`,
		designmetricstest.StoreForgeContract); n != 1 {
		t.Errorf("violations records under the contract name = %d, want 1", n)
	}
	code, out, errOut = r.run("report", "--axis", dmImports)
	if code != 0 || !strings.Contains(out, "importlagen 2 overtredingen   "+designmetricstest.StoreForgeContract+": 2") {
		t.Errorf("report: exit %d, out %q, stderr %q", code, out, errOut)
	}
}

// Classification: cli-output (exit code). Fails if a broken contract is not exit 2 naming the key
// in measure and report, or if measure still writes records.
func TestDesignMetricsBrokenContractIsExitTwo(t *testing.T) {
	r := newDMRig(t, "\n[[design_metrics.contracts]]\nname = \"x\"\nkind = \"layered\"\nlayers = [\"a\"]\n")
	r.axes = designmetrics.DefaultAxes()
	for _, sub := range []string{"measure", "report"} {
		code, _, errOut := r.run(sub)
		if code != 2 || !strings.Contains(errOut, "contracts[0].kind") {
			t.Errorf("%s: exit %d, stderr %q, want 2 naming contracts[0].kind", sub, code, errOut)
		}
	}
	if n := r.count(`SELECT count(*) FROM scores WHERE name = 'design.round.tree'`); n != 0 {
		t.Errorf("round records = %d, want 0", n)
	}
}
