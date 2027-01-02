package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/server"
	"github.com/CorneeldH/lighthouse/internal/testpath"
	"github.com/CorneeldH/lighthouse/internal/usage"
	"github.com/CorneeldH/lighthouse/internal/web"
)

// cli-output change; the regression surface is the stdout/stderr line and the exit code.
func TestUsageRefreshExitsZeroWithoutHome(t *testing.T) {
	testpath.SetHome(t, "")
	t.Setenv("XDG_CACHE_HOME", "")
	var out, errOut bytes.Buffer
	root := NewRoot(strings.NewReader(""), &out, &errOut)
	root.SetArgs([]string{"usage", "refresh"})
	if err := root.Execute(); err != nil {
		t.Fatalf("Execute = %v, want nil", err)
	}
	if !strings.HasPrefix(errOut.String(), "usage: failed: ") || strings.Count(errOut.String(), "\n") != 1 {
		t.Errorf("stderr = %q, want one line starting with %q", errOut.String(), "usage: failed: ")
	}
	if out.Len() != 0 {
		t.Errorf("stdout = %q, want empty", out.String())
	}
}

func TestUsageHelp(t *testing.T) {
	var out, errOut bytes.Buffer
	root := NewRoot(strings.NewReader(""), &out, &errOut)
	root.SetArgs([]string{"usage", "refresh", "--help"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "--force") {
		t.Errorf("help lacks --force:\n%s", out.String())
	}
}

func TestReportPrintsOutcomeOnStdout(t *testing.T) {
	var out, errOut bytes.Buffer
	report(&out, &errOut, func() (usage.Outcome, error) { return usage.Fresh, nil })
	if out.String() != "usage: fresh\n" || errOut.Len() != 0 {
		t.Errorf("stdout = %q, stderr = %q", out.String(), errOut.String())
	}
}

func TestReportPrintsFailureOnStderr(t *testing.T) {
	var out, errOut bytes.Buffer
	report(&out, &errOut, func() (usage.Outcome, error) { return usage.Failed, errors.New("boom") })
	if out.Len() != 0 || errOut.String() != "usage: failed: boom\n" {
		t.Errorf("stdout = %q, stderr = %q", out.String(), errOut.String())
	}
}

func TestReportRecoversPanic(t *testing.T) {
	var out, errOut bytes.Buffer
	report(&out, &errOut, func() (usage.Outcome, error) { panic("kaboom") })
	if out.Len() != 0 || errOut.String() != "usage: failed: kaboom\n" {
		t.Errorf("stdout = %q, stderr = %q", out.String(), errOut.String())
	}
}

// cli-output change; the regression surface is stdout JSON, the stderr line and the exit error.
func TestPrintCodex(t *testing.T) {
	t.Run("measured", func(t *testing.T) {
		state := usage.CodexState{}
		var out, errOut bytes.Buffer
		err := printCodex(context.Background(), &out, &errOut, func(context.Context) (usage.CodexState, error) {
			return state, nil
		})
		want, mErr := json.MarshalIndent(state, "", "  ")
		if mErr != nil {
			t.Fatal(mErr)
		}
		if err != nil || out.String() != string(want)+"\n" || errOut.Len() != 0 {
			t.Errorf("err = %v, stdout = %q, stderr = %q", err, out.String(), errOut.String())
		}
	})
	t.Run("not measurable", func(t *testing.T) {
		var out, errOut bytes.Buffer
		err := printCodex(context.Background(), &out, &errOut, func(context.Context) (usage.CodexState, error) {
			return usage.CodexState{}, errors.New("codex not found")
		})
		if !errors.Is(err, errSilent) || out.Len() != 0 || errOut.String() != "not measurable: codex not found\n" {
			t.Errorf("err = %v, stdout = %q, stderr = %q", err, out.String(), errOut.String())
		}
	})
}

func TestUsageAlarmCommand(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", dir)
	run := func() (string, string, error) {
		var out, errOut bytes.Buffer
		root := NewRoot(strings.NewReader(""), &out, &errOut)
		root.SetArgs([]string{"usage", "alarm"})
		err := root.Execute()
		return out.String(), errOut.String(), err
	}

	out, errOut, err := run()
	if !errors.Is(err, errSilent) || out != "" || errOut != "" {
		t.Errorf("no file: got (%v, %q, %q), want errSilent and empty output", err, out, errOut)
	}

	paths, perr := usage.DefaultPaths()
	if perr != nil {
		t.Fatal(perr)
	}
	if err := os.MkdirAll(paths.Dir, 0o700); err != nil {
		t.Fatal(err)
	}
	const line = "venster 92 Tue_14:30 2099-01-01T00:00:00Z\n"
	if err := os.WriteFile(paths.Alarm(), []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	out, errOut, err = run()
	if err != nil || out != line || errOut != "" {
		t.Errorf("valid: got (%v, %q, %q), want (nil, %q, empty)", err, out, errOut, line)
	}
}

// A controller run also prints the alarm copy next to the pause flag, so a blocking Stop gate in
// a container without the host cache steps aside like the usage gate does (#314). Any other
// session does not read the copy.
func TestUsageAlarmCommandReadsCopyInControllerRun(t *testing.T) {
	const line = "venster 92 Tue_14:30 2099-01-01T00:00:00Z\n"
	cases := []struct {
		name, run, wantOut string
		wantErr            error
	}{
		{"controller run", "0b9e2c4a-1f00-4c8e-9d7e-5a1b2c3d4e5f", line, nil},
		{"no controller run", "", "", errSilent},
		{"run not uuid", "../x", "", errSilent},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tmp := t.TempDir()
			t.Setenv("XDG_CACHE_HOME", filepath.Join(tmp, "cache"))
			t.Setenv("LIGHTHOUSE_CONTROLLER_STATE", filepath.Join(tmp, "ctl"))
			t.Setenv("LIGHTHOUSE_CONTROLLER_RUN", c.run)
			if err := os.MkdirAll(filepath.Join(tmp, "ctl"), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(tmp, "ctl", "usage-window.alarm"), []byte(line), 0o600); err != nil {
				t.Fatal(err)
			}
			var out, errOut bytes.Buffer
			root := NewRoot(strings.NewReader(""), &out, &errOut)
			root.SetArgs([]string{"usage", "alarm"})
			err := root.Execute()
			if !errors.Is(err, c.wantErr) || out.String() != c.wantOut || errOut.Len() != 0 {
				t.Errorf("got (%v, %q, %q), want (%v, %q, empty)", err, out.String(), errOut.String(), c.wantErr, c.wantOut)
			}
		})
	}
}

func TestUsageAlarmCommandWithoutHome(t *testing.T) {
	testpath.SetHome(t, "")
	t.Setenv("XDG_CACHE_HOME", "")
	var out, errOut bytes.Buffer
	root := NewRoot(strings.NewReader(""), &out, &errOut)
	root.SetArgs([]string{"usage", "alarm"})
	err := root.Execute()
	if !errors.Is(err, errSilent) || out.Len() != 0 || !strings.HasPrefix(errOut.String(), "usage: ") || strings.Count(errOut.String(), "\n") != 1 {
		t.Errorf("got (%v, %q, %q), want errSilent and one usage: line on stderr", err, out.String(), errOut.String())
	}
}

func notMeasurableWindow(reason string) usage.WindowReport {
	return usage.WindowReport{State: usage.StateNotMeasurable, Reason: reason}
}

func TestPrintReportWritesJSON(t *testing.T) {
	pct, age := 42, 30
	want := usage.Report{
		Claude: usage.SourceReport{
			Session: notMeasurableWindow("no cache"),
			Week:    notMeasurableWindow("no cache"),
		},
		Codex: usage.CodexReport{
			Session: usage.WindowReport{State: usage.StateOK, Pct: &pct, ResetAt: "2026-12-09T18:00:00Z", AgeS: &age},
			Week:    usage.WindowReport{State: usage.StateStale, Pct: &pct, AgeS: &age, LowerBound: true},
		},
	}
	var out bytes.Buffer
	err := printReport(context.Background(), &out, func(context.Context) usage.Report { return want })
	if err != nil {
		t.Fatalf("printReport: %v", err)
	}
	var got usage.Report
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("output is not a Report: %v\n%s", err, out.String())
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("decoded report differs:\n got %+v\nwant %+v", got, want)
	}
}

func TestPrintReportNotMeasurableExitsZero(t *testing.T) {
	r := usage.Report{
		Claude: usage.SourceReport{Session: notMeasurableWindow("x"), Week: notMeasurableWindow("x")},
		Codex:  usage.CodexReport{Session: notMeasurableWindow("x"), Week: notMeasurableWindow("x")},
	}
	var out bytes.Buffer
	err := printReport(context.Background(), &out, func(context.Context) usage.Report { return r })
	if err != nil {
		t.Errorf("got %v, want nil (not errSilent)", err)
	}
	if out.Len() == 0 {
		t.Error("want the report on out")
	}
}

func TestUsageReportCommandHasNoArgs(t *testing.T) {
	root := &cobra.Command{Use: "lighthouse", SilenceUsage: true, SilenceErrors: true}
	root.AddCommand(newUsageCommand())
	root.SetArgs([]string{"usage", "report", "extra"})
	root.SetOut(&bytes.Buffer{})
	root.SetErr(&bytes.Buffer{})
	var errOut bytes.Buffer
	if code := execute(root, &errOut); code != 2 {
		t.Errorf("exit code = %d, want 2; stderr %q", code, errOut.String())
	}
}

// usageParityNow is the fixed clock of the parity test.
var usageParityNow = time.Date(2026, 9, 6, 10, 0, 0, 0, time.UTC)

// writeParityCache writes a Claude cache file that ReadState accepts and returns its path.
func writeParityCache(t *testing.T) string {
	t.Helper()
	reset := time.Date(2026, 9, 6, 12, 30, 0, 0, time.UTC)
	path := filepath.Join(t.TempDir(), "usage-window.json")
	w := usage.Windows{
		Session: usage.Window{Pct: 99, Reset: reset},
		Week:    usage.Window{Pct: 48, Reset: reset.Add(96 * time.Hour)},
	}
	if err := usage.WriteState(path, usage.NewState(w, usageParityNow.Add(-time.Minute), time.UTC)); err != nil {
		t.Fatal(err)
	}
	return path
}

func parityCodex(context.Context) (usage.CodexState, error) {
	return usage.CodexState{
		Source:      "app-server",
		GeneratedAt: "2026-09-06T09:59:30Z",
		AgeS:        30,
		Session:     &usage.CodexWindow{Pct: 12, ResetAt: "2026-09-06T14:00:00Z"},
		Week:        usage.CodexWindow{Pct: 34, ResetAt: "2026-09-10T10:00:00Z"},
	}, nil
}

// decodeReport decodes JSON into a usage.Report.
func decodeReport(t *testing.T, what string, raw []byte) usage.Report {
	t.Helper()
	var r usage.Report
	if err := json.Unmarshal(raw, &r); err != nil {
		t.Fatalf("decode %s: %v", what, err)
	}
	return r
}

// getAPIUsage fetches GET /api/usage from a server built on rep.
func getAPIUsage(t *testing.T, rep *usage.Reporter) usage.Report {
	t.Helper()
	h := server.New(web.FS(), server.Deps{Report: rep.Report})
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.URL.Path = "/api/usage"
	req.Host = "127.0.0.1" // New refuses any other Host
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/usage = %d, body %q", rec.Code, rec.Body.String())
	}
	return decodeReport(t, "API body", rec.Body.Bytes())
}

// TestUsageReportEqualsAPIUsage pins the parity of `usage report` with GET /api/usage:
// both are built from one Reporter and must decode to the same usage.Report.
func TestUsageReportEqualsAPIUsage(t *testing.T) {
	cases := []struct {
		name  string
		cache func(t *testing.T) string
	}{
		{"measured", writeParityCache},
		{"not measurable", func(*testing.T) string { return "" }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rep := &usage.Reporter{
				Cache:     c.cache(t),
				ReadCodex: parityCodex,
				Now:       func() time.Time { return usageParityNow },
				Loc:       time.UTC,
			}
			viaAPI := getAPIUsage(t, rep)

			var buf bytes.Buffer
			if err := printReport(context.Background(), &buf, rep.Report); err != nil {
				t.Fatal(err)
			}
			viaCLI := decodeReport(t, "CLI output", buf.Bytes())
			if !reflect.DeepEqual(viaCLI, viaAPI) {
				t.Errorf("usage report differs from /api/usage:\ncli %+v\napi %+v", viaCLI, viaAPI)
			}
		})
	}
}
