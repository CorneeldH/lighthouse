package hubsync

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// RefSpec says that Column holds a local id of Table, sent as a Ref under Name.
type RefSpec struct {
	Name   string
	Column string
	Table  string
}

// TableSpec is the one place that fixes the shape of a record on the line.
type TableSpec struct {
	Name string
	// Key holds the natural-key columns, sent in Item.Source/SourceID (or as fields for trajectories).
	Key []string
	// Columns are sent in Item.Fields.
	Columns []string
	// Refs are local-id columns sent as natural-key references.
	Refs []RefSpec
	// Paths are columns in Columns whose value goes through RelPath.
	Paths []string
	// Excluded are columns that never travel.
	Excluded []string
}

var sessionRef = RefSpec{Name: "session", Column: "session_id", Table: "sessions"}
var trajectoryRef = RefSpec{Name: "trajectory", Column: "trajectory_id", Table: "trajectories"}

var srcKey = []string{"source", "source_id"}

// Tables lists the synced tables in a fixed order.
var Tables = []TableSpec{
	{
		Name: "sessions", Key: srcKey,
		Columns:  []string{"recorded_at", "repo", "harness", "session_key", "branch", "link_basis", "unlinked_reason", "started_at", "ended_at"},
		Refs:     []RefSpec{trajectoryRef},
		Excluded: []string{"id", "transcript_path", "assignment", "sync_seq", "chain_part"},
	},
	{
		Name: "setups", Key: srcKey,
		Columns:  []string{"recorded_at", "model", "effort", "harness", "harness_version", "superpowers_version", "lighthouse_version", "pack_version", "skills_hash", "lane", "prompt_hashes", "controller_settings"},
		Refs:     []RefSpec{sessionRef},
		Excluded: []string{"id", "run_id", "sync_seq"},
	},
	{
		Name: "usage", Key: srcKey,
		Columns:  []string{"recorded_at", "model", "input_tokens", "output_tokens", "cache_read_tokens", "cache_write_tokens", "cost", "cost_kind", "chain_part"},
		Refs:     []RefSpec{sessionRef},
		Excluded: []string{"id", "run_id", "sync_seq"},
	},
	{
		Name: "trajectory_events", Key: srcKey,
		Columns:  []string{"recorded_at", "kind", "ref", "at"},
		Refs:     []RefSpec{trajectoryRef, sessionRef},
		Excluded: []string{"id", "run_id", "sync_seq"},
	},
	{
		Name: "findings", Key: srcKey,
		Columns:  []string{"recorded_at", "component", "finding_key", "severity", "decision", "record_path", "record_sum", "reviewer_source", "severity_codex", "severity_fallback", "linked_by"},
		Refs:     []RefSpec{trajectoryRef, sessionRef},
		Paths:    []string{"record_path"},
		Excluded: []string{"id", "run_id", "sync_seq"},
	},
	{
		Name: "review_runs", Key: srcKey,
		Columns:  []string{"recorded_at", "unlinked_reason", "component", "record_path", "record_sum", "ran_at", "outcome", "finding_count", "review_mode", "reviewers", "assignment_applied", "linked_by"},
		Refs:     []RefSpec{trajectoryRef},
		Paths:    []string{"record_path"},
		Excluded: []string{"id", "assignment", "sync_seq"},
	},
	{
		Name: "trajectories", Key: []string{"repo", "issue"},
		Columns:  []string{"plan_tasks", "plan_path", "route", "area"},
		Paths:    []string{"plan_path"},
		Excluded: []string{"id", "created_at", "assignment", "experiment_id", "sync_seq"},
	},
}

// ShapeHash is an 8-character sha256 hex over Tables in their fixed order.
func ShapeHash() string {
	h := sha256.New()
	for _, t := range Tables {
		h.Write([]byte(t.Name + "|" + strings.Join(t.Key, ",") + "|" + strings.Join(t.Columns, ",") + "|" + strings.Join(t.Paths, ",") + "|"))
		for _, r := range t.Refs {
			h.Write([]byte(r.Name + ":" + r.Column + ":" + r.Table + ";"))
		}
		h.Write([]byte("\n"))
	}
	return hex.EncodeToString(h.Sum(nil))[:8]
}
