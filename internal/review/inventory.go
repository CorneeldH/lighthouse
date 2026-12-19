package review

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// The line formats of the listing: label, schema, then the reason or the trajectory.
const (
	lineUnlinked = "%s %s → ongekoppeld: %s\n"
	lineRecord   = "%s %s → %s#%d (record)\n"
)

// schemaOf is the schema column of the listing.
func schemaOf(v int) string { return fmt.Sprintf("schema=%d", v) }

// Inventory prints, without writing anything and without a database, what the indexer would make
// of every review record in dataRoot: one line per newest attempt, then a table of counts per
// kind, schema_version and outcome, then what the indexer does not read. It walks plan, spec and
// roborev records, as the indexer does. It calls derive exactly as the indexer does for a plan or
// spec record without trajectory, but applies no cost rules and no stored links; a roborev record
// is read with the indexer's own parser, since it always carries its trajectory.
func Inventory(dataRoot string, repos []ServedRepo, w io.Writer) error {
	counts := map[string]int{}
	older, noRecord := 0, 0
	for _, kind := range []string{"plan", "spec", roborevKind} {
		chains, err := os.ReadDir(filepath.Join(dataRoot, kind+"-review"))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		for _, c := range chains {
			if !c.IsDir() {
				continue
			}
			chainDir := filepath.Join(dataRoot, kind+"-review", c.Name())
			o, n, err := inventoryChain(w, kind, chainDir, repos, counts)
			if err != nil {
				return err
			}
			older += o
			noRecord += n
		}
	}
	keys := make([]string, 0, len(counts))
	for k := range counts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	_, _ = fmt.Fprintln(w, "\ncounts per kind, schema_version and outcome:")
	for _, k := range keys {
		_, _ = fmt.Fprintf(w, "%s: %d\n", k, counts[k])
	}
	_, _ = fmt.Fprintf(w, "older attempts (not read): %d\n", older)
	_, _ = fmt.Fprintf(w, "attempts without record.json: %d\n", noRecord)
	_, _ = fmt.Fprintln(w, "SDD-ledgers: 0 (niet bewaard)")
	return nil
}

// inventoryChain prints the line of the newest attempt of one chain and adds it to counts. It
// returns the number of older attempts and of attempts without record.json in the chain.
func inventoryChain(w io.Writer, kind, chainDir string, repos []ServedRepo, counts map[string]int) (older, noRecord int, err error) {
	entries, err := os.ReadDir(chainDir)
	if err != nil {
		return 0, 0, err
	}
	attempts := 0
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		attempts++
		if strings.HasPrefix(e.Name(), ".") && strings.HasSuffix(e.Name(), ".tmp") {
			noRecord++
		} else if _, serr := os.Stat(filepath.Join(chainDir, e.Name(), "record.json")); serr != nil {
			noRecord++
		}
	}
	recordPath, ok, err := NewestRecordPath(chainDir)
	if err != nil {
		return 0, 0, err
	}
	if attempts > 0 {
		older = attempts - 1
	}
	if !ok {
		return older, noRecord, nil
	}
	data, err := os.ReadFile(recordPath)
	if err != nil {
		return older, noRecord, nil // no record.json: counted above
	}
	label := kind + "/" + filepath.Base(chainDir) + "/" + filepath.Base(filepath.Dir(recordPath))
	if kind == roborevKind {
		inventoryRoborev(w, label, data, counts)
	} else {
		inventoryRecord(w, kind, label, data, repos, counts)
	}
	return older, noRecord, nil
}

// inventoryRoborev prints the line of one roborev record and adds it to counts: its trajectory, or
// why the indexer would skip it (parseRoborevRecord).
func inventoryRoborev(w io.Writer, label string, data []byte, counts map[string]int) {
	doc, _, reason := parseRoborevRecord(data)
	schema := schemaOf(doc.SchemaVersion)
	if reason != "" {
		_, _ = fmt.Fprintf(w, lineUnlinked, label, schema, reason)
		counts[roborevKind+" "+schema+" skipped"]++
		return
	}
	_, _ = fmt.Fprintf(w, lineRecord, label, schema, doc.Trajectory.Repo, doc.Trajectory.Issue)
	counts[roborevKind+" "+schema+" record"]++
}

// inventoryRecord prints the line of one plan or spec record and adds it to counts.
func inventoryRecord(w io.Writer, kind, label string, data []byte, repos []ServedRepo, counts map[string]int) {
	var doc struct {
		SchemaVersion int    `json:"schema_version"`
		ChainKey      string `json:"chain_key"`
		ReviewedSHA   string `json:"reviewed_sha"`
		Plan          string `json:"plan"`
		Spec          string `json:"spec"`
		IssueSpec     *struct {
			Issue int `json:"issue"`
		} `json:"issue_spec"`
		Trajectory *Trajectory `json:"trajectory"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		_, _ = fmt.Fprintf(w, "%s → ongekoppeld: unreadable record\n", label)
		counts[kind+" schema=? unreadable record"]++
		return
	}
	schema := schemaOf(doc.SchemaVersion)
	if doc.Trajectory != nil && doc.Trajectory.Repo != "" && doc.Trajectory.Issue >= 1 {
		_, _ = fmt.Fprintf(w, lineRecord, label, schema, doc.Trajectory.Repo, doc.Trajectory.Issue)
		counts[kind+" "+schema+" record"]++
		return
	}
	in := deriveInput{Kind: kind, ChainKey: doc.ChainKey, ReviewedSHA: doc.ReviewedSHA, DocPath: doc.Plan}
	if kind == "spec" {
		in.DocPath = doc.Spec
	}
	if doc.IssueSpec != nil {
		in.IssueSpec = &doc.IssueSpec.Issue
	}
	d := derive(in, repos)
	if d.Reason != "" {
		_, _ = fmt.Fprintf(w, lineUnlinked, label, schema, d.Reason)
		counts[kind+" "+schema+" "+d.Reason]++
	} else {
		_, _ = fmt.Fprintf(w, "%s %s → %s#%d (%s)\n", label, schema, d.Trajectory.Repo, d.Trajectory.Issue, d.LinkedBy)
		counts[kind+" "+schema+" "+d.LinkedBy]++
	}
}
