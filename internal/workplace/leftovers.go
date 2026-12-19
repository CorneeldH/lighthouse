package workplace

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
)

const leftoverKind = "cleanup"

// Leftover is a workspace that cleanup could not remove. It lives in
// tick_state as kind 'cleanup', keyed by (repo, node, workspace id): the key is the workspace id
// on self (node ""), else node + "/" + workspace id.
type Leftover struct {
	Repo        string `json:"repo"`
	Issue       int    `json:"issue"`              // 0 for the workspace of a scheduled run
	Schedule    string `json:"schedule,omitempty"` // "" for the workspace of an issue run
	Node        string `json:"node,omitempty"`
	WorkspaceID string `json:"workspace_id"`
	Path        string `json:"path"`
	Reason      string `json:"reason"`
	// Recovery is the command or step that resolves the leftover by hand; "" when there is none.
	Recovery string `json:"recovery,omitempty"`
}

type leftoverValue struct {
	Issue    int    `json:"issue"`
	Schedule string `json:"schedule,omitempty"`
	Path     string `json:"path"`
	Reason   string `json:"reason"`
	Recovery string `json:"recovery,omitempty"`
}

// leftoverKey is the tick_state key of a workspace on node.
func leftoverKey(node, workspaceID string) string {
	if node == "" {
		return workspaceID
	}
	return node + "/" + workspaceID
}

// splitLeftoverKey is the inverse of leftoverKey. A workspace id holds no "/".
func splitLeftoverKey(key string) (node, workspaceID string) {
	if i := strings.LastIndex(key, "/"); i >= 0 {
		return key[:i], key[i+1:]
	}
	return "", key
}

// RecordLeftover stores l, replacing an earlier record of the same workspace.
func RecordLeftover(ctx context.Context, db *sql.DB, l Leftover, now time.Time) error {
	value, err := json.Marshal(leftoverValue{Issue: l.Issue, Schedule: l.Schedule, Path: l.Path, Reason: l.Reason, Recovery: l.Recovery})
	if err != nil {
		return fmt.Errorf("encode leftover %s: %w", l.WorkspaceID, err)
	}
	_, err = db.ExecContext(ctx, `
INSERT INTO tick_state (repo, kind, key, value, updated_at) VALUES (?, ?, ?, ?, ?)
ON CONFLICT (repo, kind, key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`,
		l.Repo, leftoverKind, leftoverKey(l.Node, l.WorkspaceID), string(value), now.UTC().Format(time.RFC3339))
	if err != nil {
		return fmt.Errorf("record leftover %s: %w", l.WorkspaceID, err)
	}
	return nil
}

// ClearLeftover removes the record of a workspace; an absent record is not an error.
func ClearLeftover(ctx context.Context, db *sql.DB, repo, node, workspaceID string) error {
	_, err := db.ExecContext(ctx, `DELETE FROM tick_state WHERE repo = ? AND kind = ? AND key = ?`,
		repo, leftoverKind, leftoverKey(node, workspaceID))
	if err != nil {
		return fmt.Errorf("clear leftover %s: %w", workspaceID, err)
	}
	return nil
}

// Leftovers lists the records of all repos, sorted by repo, issue, schedule and
// workspace id. The slice is never nil.
func Leftovers(ctx context.Context, db *sql.DB) ([]Leftover, error) {
	rows, err := db.QueryContext(ctx, `SELECT repo, key, value FROM tick_state WHERE kind = ?`, leftoverKind)
	if err != nil {
		return nil, fmt.Errorf("list leftovers: %w", err)
	}
	defer func() { _ = rows.Close() }()
	list := []Leftover{}
	for rows.Next() {
		var l Leftover
		var raw string
		var key string
		if err := rows.Scan(&l.Repo, &key, &raw); err != nil {
			return nil, fmt.Errorf("scan leftover: %w", err)
		}
		l.Node, l.WorkspaceID = splitLeftoverKey(key)
		var v leftoverValue
		if err := json.Unmarshal([]byte(raw), &v); err != nil {
			return nil, fmt.Errorf("decode leftover %s: %w", l.WorkspaceID, err)
		}
		l.Issue, l.Schedule, l.Path, l.Reason, l.Recovery = v.Issue, v.Schedule, v.Path, v.Reason, v.Recovery
		list = append(list, l)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list leftovers: %w", err)
	}
	sort.Slice(list, func(i, j int) bool {
		a, b := list[i], list[j]
		if a.Repo != b.Repo {
			return a.Repo < b.Repo
		}
		if a.Issue != b.Issue {
			return a.Issue < b.Issue
		}
		if a.Schedule != b.Schedule {
			return a.Schedule < b.Schedule
		}
		if a.WorkspaceID != b.WorkspaceID {
			return a.WorkspaceID < b.WorkspaceID
		}
		return a.Node < b.Node
	})
	return list, nil
}

// CleanupDoc is the document of leftover workspaces that GET /api/cleanup and the cleanup command
// share; the list is never nil, so it marshals to [] and not null.
type CleanupDoc struct {
	Cleanup []Leftover `json:"cleanup"`
}

// NewCleanupDoc builds a CleanupDoc, replacing a nil list by an empty slice.
func NewCleanupDoc(list []Leftover) CleanupDoc {
	if list == nil {
		list = []Leftover{}
	}
	return CleanupDoc{Cleanup: list}
}

// LoadCleanupDoc is Leftovers wrapped in a CleanupDoc; a Leftovers error is returned unchanged.
func LoadCleanupDoc(ctx context.Context, db *sql.DB) (CleanupDoc, error) {
	list, err := Leftovers(ctx, db)
	if err != nil {
		return CleanupDoc{}, err
	}
	return NewCleanupDoc(list), nil
}
