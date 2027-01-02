package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/levellog"
	"github.com/CorneeldH/lighthouse/internal/levels"
	"github.com/CorneeldH/lighthouse/internal/telemetry/collect"
)

// Classification: this is a hook/gate change; the likely regression surface is the outcome a
// pre-push scan is recorded with, and a recorder that changes the exit code of the scan.

const gateRunSession = "11111111-2222-4333-8444-555555555555"

// gateRunLog sends the run lines of this test to a run directory of its own and returns its file.
func gateRunLog(t *testing.T) string {
	t.Helper()
	state := t.TempDir()
	t.Setenv("LIGHTHOUSE_STATE_DIR", state)
	t.Setenv("LIGHTHOUSE_CONTROLLER_RUN", gateRunSession)
	return filepath.Join(collect.RunDir(state, gateRunSession), levellog.RunsFileName)
}

// wantRuns fails unless the file at path holds exactly the runs of want, as "gate outcome".
func wantRuns(t *testing.T, path string, want ...string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	var got []string
	for _, line := range strings.Fields(string(data)) {
		got = append(got, runOf(t, line))
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("run lines %q, want %q", got, want)
	}
}

// runOf is the "gate outcome" of one run line, which must be complete.
func runOf(t *testing.T, line string) string {
	t.Helper()
	var e levellog.RunEntry
	if err := json.Unmarshal([]byte(line), &e); err != nil {
		t.Fatalf("run line %q: %v", line, err)
	}
	complete := e.ID != "" && !e.At.IsZero() && e.DurationUS >= 0
	if !complete {
		t.Errorf("incomplete run line %q", line)
	}
	return e.Gate + " " + string(e.Outcome)
}

// scanGate runs fn through scanGateRun with rec and returns the exit code.
func scanGate(t *testing.T, rec *gateRecorder, fn func(errOut io.Writer) (int, error)) int {
	t.Helper()
	var errOut bytes.Buffer
	cmd := &cobra.Command{}
	cmd.SetErr(&errOut)
	err := scanGateRun(cmd, ssCouldNotCheck, rec, func(_ io.Reader, w io.Writer) (int, error) { return fn(w) })
	var exit *exitError
	if errors.As(err, &exit) {
		return exit.code
	}
	if err != nil {
		t.Fatal(err)
	}
	return 0
}

// scanResult is a scan that ends in code and err.
func scanResult(code int, err error) func(io.Writer) (int, error) {
	return func(io.Writer) (int, error) { return code, err }
}

func TestScanGateRecordsEachOutcome(t *testing.T) {
	for _, g := range []struct {
		gate  string
		block int
	}{{gateSecretScan, ssBlocked}, {gateVulnScan, ssBlocked}, {gateSensitiveRefs, srFound}} {
		for _, tc := range []struct {
			name string
			fn   func(io.Writer) (int, error)
			want levellog.Outcome
			code int
		}{
			{"passed", scanResult(0, nil), levellog.OutcomePassed, 0},
			{"blocked", scanResult(g.block, nil), levellog.OutcomeBlocked, g.block},
			{"error", scanResult(0, errors.New("broken")), levellog.OutcomeCNC, ssBlocked},
			{"panic", func(io.Writer) (int, error) { panic("broken") }, levellog.OutcomeCNC, ssBlocked},
			{"blocks unchecked", func(w io.Writer) (int, error) {
				_, _ = io.WriteString(w, "pre-push: COULD NOT CHECK — broken\n")
				return g.block, nil
			}, levellog.OutcomeCNC, g.block},
		} {
			t.Run(g.gate+" "+tc.name, func(t *testing.T) {
				path := gateRunLog(t)
				rec := &gateRecorder{root: t.TempDir(), gate: g.gate, blockCode: g.block}

				if code := scanGate(t, rec, tc.fn); code != tc.code {
					t.Errorf("code %d, want %d", code, tc.code)
				}

				wantRuns(t, path, g.gate+" "+string(tc.want))
			})
		}
	}
}

func TestScanGateRecordsDurationInMicroseconds(t *testing.T) {
	path := gateRunLog(t)
	rec := &gateRecorder{root: t.TempDir(), gate: gateSecretScan, blockCode: ssBlocked}
	scanGate(t, rec, func(io.Writer) (int, error) {
		time.Sleep(3 * time.Millisecond)
		return 0, nil
	})
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var e levellog.RunEntry
	if err := json.Unmarshal(data, &e); err != nil {
		t.Fatal(err)
	}
	if e.DurationUS < 3000 {
		t.Errorf("duration = %d us, want at least 3000", e.DurationUS)
	}
}

func TestScanGateFailingRecorderKeepsCode(t *testing.T) {
	path := gateRunLog(t)
	// A file where the run directory belongs makes every write fail.
	srWrite(t, filepath.Dir(filepath.Dir(path)), "")
	rec := &gateRecorder{root: t.TempDir(), gate: gateSecretScan, blockCode: ssBlocked}
	for _, want := range []int{0, ssBlocked} {
		if code := scanGate(t, rec, scanResult(want, nil)); code != want {
			t.Errorf("code %d, want %d", code, want)
		}
	}
}

// gateOff writes the components.toml of repo with gate off.
func gateOff(t *testing.T, repo, gate string) string {
	t.Helper()
	in := levels.Installed{Level: "light", Components: map[string]levels.Stand{gate: levels.StandOff}}
	srWrite(t, filepath.Join(repo, levels.InstalledPath), string(in.Marshal()))
	return string(in.Marshal())
}

func TestSensitiveRefsPrePushRecordsExactlyOneLine(t *testing.T) {
	e := newSREnv(t, map[string]string{srNotes: "met " + srName + "\n"})
	e.list(t, "client: "+srName+"\n")
	path := gateRunLog(t)

	code, _, errOut := runSR(t, srFakeDeps("[]"), "check", "--pre-push")

	if code != srFound {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
	wantRuns(t, path, gateSensitiveRefs+" "+string(levellog.OutcomeBlocked))
}

func TestVulnScanRangeAndManualSensitiveRefsRecordNothing(t *testing.T) {
	t.Run("manual sensitive-refs check", func(t *testing.T) {
		e := newSREnv(t, map[string]string{srNotes: "clean\n"})
		e.list(t, "client: "+srName+"\n")
		path := gateRunLog(t)
		runSR(t, srFakeDeps("[]"), "check")
		wantRuns(t, path)
	})
	t.Run("vuln-scan range", func(t *testing.T) {
		repo := vsRepo(t)
		head := ckGit(t, repo, "rev-parse", "HEAD")
		path := gateRunLog(t)
		runVuln(t, vsScanner(t), "", "range", head, head, "--accept-ref", head)
		wantRuns(t, path)
	})
}

func TestScanGateOffRecordsNothing(t *testing.T) {
	t.Run(gateSensitiveRefs, func(t *testing.T) {
		e := newSREnv(t, nil)
		gateOff(t, e.repo, gateSensitiveRefs)
		path := gateRunLog(t)
		runSR(t, srFakeDeps("[]"), "check", "--pre-push")
		wantRuns(t, path)
	})
	t.Run(gateSecretScan, func(t *testing.T) {
		repo := ckRepo(t)
		gateOff(t, repo, gateSecretScan)
		path := gateRunLog(t)
		runPrePush(t, fakePrePushDeps(t, nil), "", "ckpt", "url")
		wantRuns(t, path)
	})
	t.Run(gateVulnScan, func(t *testing.T) {
		repo := vsRepo(t)
		vsCommit(t, repo, map[string]string{levels.InstalledPath: gateOff(t, repo, gateVulnScan)})
		path := gateRunLog(t)
		prePushVuln(t, vsScanner(t), "")
		wantRuns(t, path)
	})
}

// Each pre-push command hands its own gate name to the run logbook.
func TestPrePushCommandsRecordTheirGate(t *testing.T) {
	t.Run(gateSecretScan, func(t *testing.T) {
		ckRepo(t)
		path := gateRunLog(t)
		runPrePush(t, fakePrePushDeps(t, nil), "", "ckpt", "url")
		wantRuns(t, path, gateSecretScan+" "+string(levellog.OutcomePassed))
	})
	t.Run(gateVulnScan, func(t *testing.T) {
		vsRepo(t)
		path := gateRunLog(t)
		prePushVuln(t, vsScanner(t), "")
		wantRuns(t, path, gateVulnScan+" "+string(levellog.OutcomePassed))
	})
}
