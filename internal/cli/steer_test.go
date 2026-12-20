package cli

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/steer"
	"github.com/CorneeldH/lighthouse/internal/store"
)

var steerNow = time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)

// steerLogCount is the count of machine for component in rep, nil when it has no lines.
func steerLogCount(rep steer.SteerReport, component, machine string) *int {
	for _, r := range rep.Rows {
		if r.Name != component {
			continue
		}
		for _, c := range r.Log {
			if c.Machine == machine {
				return c.Count
			}
		}
	}
	return nil
}

func hubSteerDB(t *testing.T) *sql.DB {
	t.Helper()
	path, err := store.DefaultPath()
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.OpenShared(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st.DB
}

func hasNote(rep steer.SteerReport, part string) bool {
	for _, n := range rep.Notes {
		if strings.Contains(n, part) {
			return true
		}
	}
	return false
}

// Classification: data-selection; the surface is buildSteer without a hub. It fails when the own
// count is missing, the scope is not local, or the note does not say how to set a hub.
func TestBuildSteerLocal(t *testing.T) {
	root := hubLevelRepo(t, 2)
	rep, err := buildSteer(context.Background(), root, hubRepoSlug, hostconfig.Hub{}, nil, steerNow)
	if err != nil {
		t.Fatal(err)
	}
	if n := steerLogCount(rep, logComponent, defaultHubName); rep.Scope != steer.ScopeLocal || n == nil || *n != 2 {
		t.Errorf("scope %q, own count %v; want local and 2", rep.Scope, n)
	}
	if !hasNote(rep, "docs/install.md#send-to-a-hub") {
		t.Errorf("notes %q: want how to set a hub", rep.Notes)
	}
	if _, err := os.Stat("../../docs/install.md"); err != nil {
		t.Errorf("the docs path of the note does not exist: %v", err)
	}
}

// Classification: data-selection; the surface is buildSteer on a work machine. It fails when the
// scope is not work, the hub url is not in the report or the note does not name the url.
func TestBuildSteerWork(t *testing.T) {
	root := hubLevelRepo(t, 1)
	hub := hostconfig.Hub{URL: "https://hub.example.ts.net", Machine: "laptop"}
	rep, err := buildSteer(context.Background(), root, hubRepoSlug, hub, nil, steerNow)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Scope != steer.ScopeWork || rep.Hub != hub.URL || !hasNote(rep, hub.URL) {
		t.Errorf("scope %q hub %q notes %q; want work with the url named", rep.Scope, rep.Hub, rep.Notes)
	}
	if n := steerLogCount(rep, logComponent, "laptop"); n == nil || *n != 1 {
		t.Errorf("own count under the machine name = %v, want 1", n)
	}
}

// Classification: data-selection; the surface is buildSteer on the hub. It fails when the
// forwarded counts, last sent or entries are missing, or the own machine counts twice.
func TestBuildSteerHub(t *testing.T) {
	root := hubLevelRepo(t, 2)
	forwardLevel(t, hubRepoSlug, logComponent, 5)
	rep, err := buildSteer(context.Background(), root, hubRepoSlug, hubWithMachines(), hubSteerDB(t), steerNow)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Scope != steer.ScopeHub {
		t.Errorf("scope %q, want hub", rep.Scope)
	}
	checkSteerCount(t, rep, defaultHubName, 2)
	checkSteerCount(t, rep, laptopName, 5)
	checkSteerMachines(t, rep)
	checkSteerEntries(t, rep)
}

func checkSteerCount(t *testing.T, rep steer.SteerReport, machine string, want int) {
	t.Helper()
	if n := steerLogCount(rep, logComponent, machine); n == nil || *n != want {
		t.Errorf("count of %s = %v, want %d", machine, n, want)
	}
}

func checkSteerMachines(t *testing.T, rep steer.SteerReport) {
	t.Helper()
	if len(rep.Machines) != 2 || rep.Machines[1].Name != laptopName {
		t.Fatalf("machines %+v, want hub and laptop", rep.Machines)
	}
	if got := rep.Machines[1].LastSent; got == nil || !got.Equal(lastSent) {
		t.Errorf("last sent %v, want %v", got, lastSent)
	}
}

func checkSteerEntries(t *testing.T, rep steer.SteerReport) {
	t.Helper()
	for _, r := range rep.Rows {
		if r.Name == logComponent && (r.EntriesTotal != 7 || len(r.Entries) != 7) {
			t.Errorf("entries %d of %d, want 7 of 7", len(r.Entries), r.EntriesTotal)
		}
	}
}

// Classification: error-path; the surface is buildSteer on the hub with a database that cannot be
// read. It fails when it returns an error, drops the own count or says nothing.
func TestBuildSteerHubDBUnreadable(t *testing.T) {
	root := hubLevelRepo(t, 2)
	bad, err := sql.Open("sqlite", t.TempDir()+"/nothing.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = bad.Close() })
	rep, err := buildSteer(context.Background(), root, hubRepoSlug, hubWithMachines(), bad, steerNow)
	if err != nil {
		t.Fatal(err)
	}
	if n := steerLogCount(rep, logComponent, defaultHubName); n == nil || *n != 2 || !hasNote(rep, "hub database unreadable") {
		t.Errorf("own count %v, notes %q; want 2 and an unreadable note", n, rep.Notes)
	}
}

// Classification: parity; the surface is `lighthouse steer --json`. It fails when the command
// prints anything but the JSON of buildSteer.
func TestSteerCommandJSON(t *testing.T) {
	root := hubLevelRepo(t, 2)
	var out, errOut bytes.Buffer
	cmd := NewRoot(bytes.NewReader(nil), &out, &errOut)
	cmd.SetArgs([]string{"steer", "--json"})
	if code := execute(cmd, &errOut); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	hub, err := hostconfig.LoadHub(hostconfig.Path())
	if err != nil {
		t.Fatal(err)
	}
	rep, err := buildSteer(context.Background(), root, hubRepoSlug, hub, nil, steerNow)
	if err != nil {
		t.Fatal(err)
	}
	var want bytes.Buffer
	if err := writeJSON(&want, rep); err != nil {
		t.Fatal(err)
	}
	if out.String() != want.String() {
		t.Errorf("steer --json = %s\nwant %s", out.String(), want.String())
	}
}

// Classification: data-selection; the surface is steerReport with a broken [hub]. It fails when
// the no-hub note comes next to the note that the hub config is unusable.
func TestSteerReportBrokenHubHasNoNoHubNote(t *testing.T) {
	root := hubLevelRepo(t, 1)
	rep, err := steerReport(context.Background(), root, hubRepoSlug, hostconfig.Hub{}, errors.New("bad [hub]"), nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if hasNote(rep, "no hub set") {
		t.Errorf("notes %q: no-hub note next to a broken hub config", rep.Notes)
	}
}
