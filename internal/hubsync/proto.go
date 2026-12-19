// Package hubsync is the wire protocol between a work machine and the hub: what a record looks
// like on the line, which columns travel, and how paths and log lines are made safe to send.
package hubsync

import "time"

// ProtocolVersion is raised on every change to the shape of a record; TestShapeHashPinsProtocolVersion
// pins it to ShapeHash.
const ProtocolVersion = 1

// MaxRequestBytes is the largest JSON-encoded request the hub accepts.
const MaxRequestBytes = 1 << 20

// Request is one POST to the hub.
type Request struct {
	Protocol int       `json:"protocol"`
	Version  string    `json:"version"`
	Machine  string    `json:"machine"`
	Items    []Item    `json:"items"`
	Log      []LogLine `json:"log"`
}

// Item is one row (or tombstone) of a synced table, keyed by natural key, never by local id.
type Item struct {
	Seq      int64          `json:"seq"`
	Table    string         `json:"table"`
	Deleted  bool           `json:"deleted,omitempty"`
	Parent   bool           `json:"parent,omitempty"`
	Source   string         `json:"source,omitempty"`
	SourceID string         `json:"source_id,omitempty"`
	Fields   map[string]any `json:"fields,omitempty"`
	Refs     map[string]Ref `json:"refs,omitempty"`
}

// Ref points at a parent row by natural key: (Repo, Issue) for a trajectory, (Source, SourceID)
// for a session or review run.
type Ref struct {
	Table    string `json:"table"`
	Repo     string `json:"repo,omitempty"`
	Issue    int    `json:"issue,omitempty"`
	Source   string `json:"source,omitempty"`
	SourceID string `json:"source_id,omitempty"`
}

// LogLine is one complete line of a hook log, identified by (FileKey, Offset). FileKey names one
// generation of the logbook, "<file key>-<head>" (levellog.Head), so a logbook written again from
// the start never reuses the id of a line the hub already holds.
type LogLine struct {
	FileKey   string    `json:"file_key"`
	Offset    int64     `json:"offset"`
	Repo      string    `json:"repo"`
	Component string    `json:"component"`
	At        time.Time `json:"at"`
	Line      string    `json:"line"`
}

// Response is the hub's answer; every answer (2xx, 400, 409) carries Protocol and Version.
type Response struct {
	Protocol int        `json:"protocol"`
	Version  string     `json:"version"`
	Rejected []Rejected `json:"rejected,omitempty"`
}

// Rejected names an item of the request (by index) the hub refused, with the reason.
type Rejected struct {
	Index  int    `json:"index"`
	Reason string `json:"reason"`
}
