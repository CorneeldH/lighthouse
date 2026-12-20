package hubsync

import (
	"context"
	"database/sql"
	"maps"
	"reflect"
	"strings"
	"testing"
	"time"
)

const (
	componentLink = "md-link-check"
	ownMachine    = "hub"
	otherRepo     = "o/other"
)

func seedLevelLine(t *testing.T, db *sql.DB, machine, repo string, offset int, at time.Time) {
	t.Helper()
	_, err := db.Exec(`INSERT INTO hub_levellog (machine, repo, file_key, byte_offset, component, at, line)
		VALUES (?, ?, 'k', ?, ?, ?, 'x')`, machine, repo, offset, componentLink, stamp(at))
	if err != nil {
		t.Fatal(err)
	}
}

func TestLevelCountsPerMachine(t *testing.T) {
	db := openDB(t)
	seedLevelLine(t, db, machineLaptop, repoName, 1, t0)
	seedLevelLine(t, db, machineLaptop, repoName, 2, t0.Add(time.Hour))
	seedLevelLine(t, db, machineDesk, repoName, 1, t0)
	seedLevelLine(t, db, machineDesk, repoName, 3, t0.Add(-time.Hour)) // before since
	if _, err := db.Exec(`INSERT INTO hub_machines (machine, last_sent) VALUES (?, ?)`, machineLaptop, stamp(t0)); err != nil {
		t.Fatal(err)
	}
	rep, err := Level(context.Background(), db, strings.ToUpper(repoName), t0, map[string]int{componentLink: 4}, ownMachine)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{machineLaptop: 2, machineDesk: 1, ownMachine: 4}
	if !maps.Equal(rep.Counts[componentLink], want) {
		t.Errorf("counts = %v, want %v", rep.Counts[componentLink], want)
	}
	wantSeen := []MachineSeen{{Machine: machineLaptop, LastSent: &t0}}
	if !reflect.DeepEqual(rep.Machines, wantSeen) {
		t.Errorf("machines = %+v, want %+v", rep.Machines, wantSeen)
	}
}

func TestLevelEmptyWithoutRows(t *testing.T) {
	rep, err := Level(context.Background(), openDB(t), repoName, t0, nil, ownMachine)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(rep, HubLevelReport{Machines: []MachineSeen{}, Counts: map[string]map[string]int{}}) {
		t.Errorf("report = %+v, want empty non-nil collections", rep)
	}
}

func TestLevelFiltersPerRepo(t *testing.T) {
	db := openDB(t)
	seedLevelLine(t, db, machineLaptop, repoName, 1, t0)
	seedLevelLine(t, db, machineLaptop, otherRepo, 2, t0)
	rep, err := Level(context.Background(), db, otherRepo, t0, nil, ownMachine)
	if err != nil {
		t.Fatal(err)
	}
	if got := rep.Counts[componentLink][machineLaptop]; got != 1 {
		t.Errorf("count = %d, want 1 (only %s)", got, otherRepo)
	}
}
