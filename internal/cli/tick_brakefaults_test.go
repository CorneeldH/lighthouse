package cli

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
)

// Classification: io (SQLite, fake forge, fake serve nodes) through the whole tick. These tests
// fail if the tick stops recording a failed measurement, keeps a recovered period open, records a
// real limit, lets a write error pass silently or stop the rest of the tick, or if
// `lighthouse run` records.

type faultRow struct {
	Brake, Node, Reason string
	Ended               bool
}

func faultRows(t *testing.T, db *sql.DB) []faultRow {
	t.Helper()
	rows, err := db.Query(`SELECT brake, node, reason, ended_at IS NOT NULL FROM brake_faults ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var out []faultRow
	for rows.Next() {
		var r faultRow
		if err := rows.Scan(&r.Brake, &r.Node, &r.Reason, &r.Ended); err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	return out
}

// breakMeter removes the usage cache and makes the refresh fail, so the usage is not measured.
func breakMeter(t *testing.T, env tickEnv) {
	t.Helper()
	if err := os.Remove(env.Meter.Paths.Cache()); err != nil {
		t.Fatal(err)
	}
	env.Meter.RunUsage = func(context.Context, string) ([]byte, error) { return nil, errors.New("not logged in") }
	env.Meter.ClaudeRunning = func() bool { return false }
}

func TestTickRecordsUsageFault(t *testing.T) {
	env, dbPath := tickFixture(t)
	breakMeter(t, env)
	var errOut bytes.Buffer
	if err := tick(context.Background(), env, dbPath, &errOut); err != nil {
		t.Fatalf("tick = %v\n%s", err, errOut.String())
	}
	rows := faultRows(t, openStore(t, dbPath))
	if len(rows) != 1 || rows[0].Brake != "usage" || !strings.HasPrefix(rows[0].Reason, "usage: not measured") || !strings.Contains(rows[0].Reason, "not logged in") || rows[0].Ended {
		t.Errorf("brake_faults = %+v, want one open usage row", rows)
	}
}

func TestTickRecoveryClosesRow(t *testing.T) {
	env, dbPath := tickFixture(t)
	breakMeter(t, env)
	if err := tick(context.Background(), env, dbPath, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	setUsage(t, env, 10, 10)
	if err := tick(context.Background(), env, dbPath, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	rows := faultRows(t, openStore(t, dbPath))
	if len(rows) != 1 || !rows[0].Ended {
		t.Errorf("brake_faults = %+v, want the usage row closed", rows)
	}
}

func TestTickRecordsNothingForOpenBrake(t *testing.T) {
	env, dbPath := tickFixture(t)
	if err := tick(context.Background(), env, dbPath, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if rows := faultRows(t, openStore(t, dbPath)); len(rows) != 0 {
		t.Errorf("brake_faults = %+v, want none", rows)
	}
}

func TestTickRecordsMarkersReason(t *testing.T) {
	env, db, hub, _ := nodeTick(t)
	one := hub.ids[0]
	hub.nodes[one].set(func(n *hubNode) { n.markersStatus = http.StatusBadGateway })
	var errOut bytes.Buffer
	if err := tick(context.Background(), env, db, &errOut); err != nil {
		t.Fatalf("tick = %v\n%s", err, errOut.String())
	}
	rows := faultRows(t, openStore(t, db))
	if len(rows) != 1 || rows[0].Brake != "markers" || rows[0].Node != one ||
		!strings.HasPrefix(rows[0].Reason, "markers not readable: ") || len(rows[0].Reason) <= len("markers not readable: ") {
		t.Errorf("brake_faults = %+v, want one markers row for %s with the error", rows, one)
	}
}

// A failed write is one line and a red tick, and the rest of the tick still runs: the start goes.
func TestTickRecordErrorIsRed(t *testing.T) {
	env, db := tickFixture(t, repoDir(t, completeRepo))
	_, w := startable(t, &env)
	conn := openStore(t, db)
	if _, err := conn.Exec(`DROP TABLE brake_faults`); err != nil {
		t.Fatal(err)
	}
	var errOut bytes.Buffer
	if err := tick(context.Background(), env, db, &errOut); !errors.Is(err, errSilent) {
		t.Fatalf("tick = %v, want errSilent\n%s", err, errOut.String())
	}
	if n := strings.Count(errOut.String(), "brake faults"); n != 1 {
		t.Errorf("errOut = %q, want one brake faults line", errOut.String())
	}
	if len(w.spawned()) != 1 {
		t.Errorf("spawns = %+v, want the start to go on despite the write error", w.spawned())
	}
}

func TestRunDoesNotRecord(t *testing.T) {
	env, db := tickFixture(t, repoDir(t, completeRepo))
	startable(t, &env)
	breakMeter(t, env)
	var errOut bytes.Buffer
	if err := runIssue(context.Background(), env, "o/r#7", db, io.Discard, &errOut, false); err != nil {
		t.Fatalf("run = %v\n%s", err, errOut.String())
	}
	if rows := faultRows(t, openStore(t, db)); len(rows) != 0 {
		t.Errorf("brake_faults = %+v, want none from lighthouse run", rows)
	}
}
