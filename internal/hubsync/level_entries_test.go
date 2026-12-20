package hubsync

import (
	"context"
	"database/sql"
	"strings"
	"testing"
	"time"
)

func seedEntry(t *testing.T, db *sql.DB, machine, repo, component string, offset int, at time.Time, line string) {
	t.Helper()
	_, err := db.Exec(`INSERT INTO hub_levellog (machine, repo, file_key, byte_offset, component, at, line)
		VALUES (?, ?, 'k', ?, ?, ?, ?)`, machine, repo, offset, component, stamp(at), line)
	if err != nil {
		t.Fatal(err)
	}
}

func TestLevelEntriesNewestPerComponent(t *testing.T) {
	db := openDB(t)
	for i := 0; i < 3; i++ {
		seedEntry(t, db, machineLaptop, repoName, componentLink, i, t0.Add(time.Duration(i)*time.Hour), "a"+string(rune('0'+i)))
	}
	seedEntry(t, db, machineLaptop, repoName, "other", 9, t0, "o0")
	got, err := LevelEntries(context.Background(), db, repoName, t0, 2)
	if err != nil {
		t.Fatal(err)
	}
	link := got[componentLink]
	if len(link) != 2 || link[0].Line != "a2" || link[1].Line != "a1" {
		t.Fatalf("entries = %+v, want a2 then a1", link)
	}
	if !link[0].At.Equal(t0.Add(2 * time.Hour)) {
		t.Errorf("at = %v", link[0].At)
	}
	if len(got["other"]) != 1 {
		t.Errorf("other = %+v, want 1", got["other"])
	}
}

func TestLevelEntriesRepoCaseInsensitive(t *testing.T) {
	db := openDB(t)
	seedEntry(t, db, machineLaptop, repoName, componentLink, 1, t0, "x")
	got, err := LevelEntries(context.Background(), db, strings.ToUpper(repoName), t0, 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(got[componentLink]) != 1 {
		t.Errorf("entries = %+v, want 1", got)
	}
}

func TestLevelEntriesSince(t *testing.T) {
	db := openDB(t)
	seedEntry(t, db, machineLaptop, repoName, componentLink, 1, t0.Add(-time.Hour), "old")
	seedEntry(t, db, machineLaptop, repoName, componentLink, 2, t0, "new")
	got, err := LevelEntries(context.Background(), db, repoName, t0, 5)
	if err != nil {
		t.Fatal(err)
	}
	if e := got[componentLink]; len(e) != 1 || e[0].Line != "new" {
		t.Errorf("entries = %+v, want only new", e)
	}
}

func TestLevelEntriesAllMachines(t *testing.T) {
	db := openDB(t)
	seedEntry(t, db, machineLaptop, repoName, componentLink, 1, t0, "l")
	seedEntry(t, db, machineDesk, repoName, componentLink, 1, t0.Add(time.Minute), "d")
	got, err := LevelEntries(context.Background(), db, repoName, t0, 5)
	if err != nil {
		t.Fatal(err)
	}
	e := got[componentLink]
	if len(e) != 2 || e[0].Machine != machineDesk || e[1].Machine != machineLaptop {
		t.Errorf("entries = %+v, want desk then laptop", e)
	}
}
