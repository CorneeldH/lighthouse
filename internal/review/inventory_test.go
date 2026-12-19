package review

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func inventoryFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeChain(t, root, "plan", "c1", "a2", map[string]any{
		"schema_version": 4, "chain_key": "issue-12-x", "reviewed_sha": "abc",
		"written_at": "2026-11-20T10:00:00+00:00",
	})
	writeChain(t, root, "plan", "c1", "a1", map[string]any{"schema_version": 3})
	writeChain(t, root, "plan", "c2", "a1", rec(7))
	writeChain(t, root, "spec", "c3", "a1", map[string]any{"schema_version": 5, "spec": "docs/s.md"})
	writeChain(t, root, "spec", "c4", "a1", nil) // staged only: no record.json
	return root
}

func fixtureDerive(in deriveInput, _ []ServedRepo) Derivation {
	if in.Kind == "plan" {
		return Derivation{Trajectory: Trajectory{Repo: "CorneeldH/x", Issue: 12}, LinkedBy: "chain_key+reviewed_sha"}
	}
	return Derivation{Reason: "no_issue"}
}

func TestInventoryLines(t *testing.T) {
	fakeDerive(t, fixtureDerive)
	var buf bytes.Buffer
	if err := Inventory(inventoryFixture(t), servedA, &buf); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, want := range []string{
		"plan/c1/a2 schema=4 → CorneeldH/x#12 (chain_key+reviewed_sha)\n",
		"plan/c2/a1 schema=6 → CorneeldH/lighthouse#7 (record)\n",
		"spec/c3/a1 schema=5 → ongekoppeld: no_issue\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "plan/c1/a1") {
		t.Errorf("an older attempt must not get a line:\n%s", out)
	}
}

func TestInventoryTable(t *testing.T) {
	fakeDerive(t, fixtureDerive)
	var buf bytes.Buffer
	if err := Inventory(inventoryFixture(t), servedA, &buf); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, want := range []string{
		"plan schema=4 chain_key+reviewed_sha: 1\n",
		"plan schema=6 record: 1\n",
		"spec schema=5 no_issue: 1\n",
		"older attempts (not read): 1\n",
		"attempts without record.json: 1\n",
		"SDD-ledgers: 0 (niet bewaard)\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
}

func TestInventoryWritesNothing(t *testing.T) {
	fakeDerive(t, fixtureDerive)
	root := inventoryFixture(t)
	snap := func() string {
		var names []string
		_ = filepath.Walk(root, func(p string, info os.FileInfo, _ error) error {
			names = append(names, p+"|"+info.ModTime().String()+"|"+string(rune(info.Size())))
			return nil
		})
		return strings.Join(names, "\n")
	}
	before := snap()
	if err := Inventory(root, servedA, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if after := snap(); after != before {
		t.Errorf("data root changed:\nbefore %s\nafter  %s", before, after)
	}
}

// Fails if the dry-run listing leaves out the roborev records the indexer walks, or lists a record
// the indexer would skip as linked.
func TestInventoryRoborev(t *testing.T) {
	fakeDerive(t, fixtureDerive)
	const linked, unlinked = "o-r--issue-723--abc", "o-r--issue-2--def"
	root := t.TempDir()
	writeChain(t, root, rbKind, linked, attemptA1, rec(723, rbFinding(rbF1, rbAdopted)))
	noTrajectory := rec(2)
	delete(noTrajectory, "trajectory")
	writeChain(t, root, rbKind, unlinked, attemptA1, noTrajectory)
	var buf bytes.Buffer
	if err := Inventory(root, servedA, &buf); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, want := range []string{
		"roborev/" + linked + "/" + attemptA1 + " schema=6 → CorneeldH/lighthouse#723 (record)\n",
		"roborev/" + unlinked + "/" + attemptA1 + " schema=6 → ongekoppeld: no trajectory in the record (schema 6)\n",
		"roborev schema=6 record: 1\n",
		"roborev schema=6 skipped: 1\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
}
