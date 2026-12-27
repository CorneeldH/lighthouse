package cli

import (
	"errors"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/designmetrics"
)

// Classification: cli-output (exact stdout) over git and SQLite. These tests fail if --json is
// missing on a subcommand, prints more than one line, leaves the text on stdout, drops a field of
// the golden, or stops storing the manual round when measure prints JSON.

func TestDesignMetricsMeasureJSON(t *testing.T) {
	r := newDMRig(t, "")
	r.axes = []designmetrics.Axis{dmAxis{name: dmAmp, err: errors.New("git stuk")}, dmAxis{name: dmHotspots, head: 1000}}
	code, out, errOut := r.run("measure", "--json")
	if code != 0 {
		t.Fatalf(dmExitFmt, code, errOut)
	}
	want := `{"axes":[{"axis":"change_amp","status":"niet gemeten","reason":"git stuk","head":null,"detail":[]},` +
		`{"axis":"hotspots","status":"gemeten","reason":"","head":1000,"detail":["detail van hotspots"]}]}` + "\n"
	if out != want {
		t.Errorf(dmOutFmt, out, want)
	}
	if n := r.count(`SELECT count(*) FROM scores WHERE subject_kind = 'cli_run'`); n == 0 {
		t.Error("no cli_run records: measure --json must store the round as measure does")
	}
}

func TestDesignMetricsReportJSON(t *testing.T) {
	r := newDMRig(t, "")
	r.scheduled(dmT0.AddDate(0, 0, -14), 1000)
	r.scheduled(dmT0.AddDate(0, 0, -7), 1100)
	r.axes = []designmetrics.Axis{dmAxis{name: dmHotspots, head: 5000}}
	if code, _, errOut := r.run("measure"); code != 0 {
		t.Fatalf("measure: exit %d, stderr %q", code, errOut)
	}
	code, out, errOut := r.run("report", "--json", "--axis", dmHotspots)
	if code != 0 {
		t.Fatalf(dmExitFmt, code, errOut)
	}
	want := `{"latest":{"date":"2026-11-30","fresh":true,"open":false},` +
		`"axes":[{"axis":"hotspots","status":"gemeten","head":1100,"previous":1000,"diff":10,"diff_unit":"percent"}],` +
		`"manual":{"date":"2026-12-07","fresh":true,"open":true,"axes":[{"axis":"hotspots","status":"gemeten","head":5000}]}}` + "\n"
	if out != want {
		t.Errorf(dmOutFmt, out, want)
	}
}

func TestDesignMetricsReportJSONWithoutRounds(t *testing.T) {
	r := newDMRig(t, "")
	code, out, errOut := r.run("report", "--json", "--axis", dmAmp)
	if code != 0 {
		t.Fatalf(dmExitFmt, code, errOut)
	}
	if want := `{"latest":null,"axes":[{"axis":"change_amp","status":"niet gemeten","head":null}],"manual":null}` + "\n"; out != want {
		t.Errorf(dmOutFmt, out, want)
	}
}
