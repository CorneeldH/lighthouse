package telemetry

// The durable state of one telemetry source per repo (#793): what the last collect pass found
// out about agentsview, so a report can say why Codex or OpenCode show no numbers.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"time"
)

// SourceStatus is the state of one source in one repo. State is one of sourceStates.
type SourceStatus struct {
	Repo, Source, State, Detail string
	CheckedAt                   time.Time
}

var sourceStates = []string{"ok", "not_configured", "disabled", "unreachable", "auth_required", "no_codex_source", "untranslated", "unknown"}

// SetSourceStatus stores the status of a source, replacing the one stored for the same repo and
// source. An unknown state is an error.
func (t *Tx) SetSourceStatus(ctx context.Context, s SourceStatus) error {
	if s.Repo == "" || s.Source == "" || s.CheckedAt.IsZero() {
		return fmt.Errorf("telemetry: source status needs a repo, source and time; got %q, %q", s.Repo, s.Source)
	}
	if !slices.Contains(sourceStates, s.State) {
		return fmt.Errorf("telemetry: unknown source state %q", s.State)
	}
	if _, err := t.tx.ExecContext(ctx, `INSERT INTO source_status (repo, source, state, checked_at, detail)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (repo, source) DO UPDATE SET state = excluded.state, checked_at = excluded.checked_at,
			detail = excluded.detail`, s.Repo, s.Source, s.State, stamp(s.CheckedAt), s.Detail); err != nil {
		return fmt.Errorf("telemetry: set source status: %w", err)
	}
	return nil
}

// ReadSourceStatus reads the stored status of a source; false when none was stored yet.
func ReadSourceStatus(ctx context.Context, db *sql.DB, repo, source string) (SourceStatus, bool, error) {
	s := SourceStatus{Repo: repo, Source: source}
	var checked string
	err := db.QueryRowContext(ctx, `SELECT state, checked_at, detail FROM source_status WHERE repo = ? AND source = ?`,
		repo, source).Scan(&s.State, &checked, &s.Detail)
	if errors.Is(err, sql.ErrNoRows) {
		return SourceStatus{}, false, nil
	}
	if err != nil {
		return SourceStatus{}, false, fmt.Errorf("telemetry: read source status: %w", err)
	}
	if s.CheckedAt, err = time.Parse(time.RFC3339, checked); err != nil {
		return SourceStatus{}, false, fmt.Errorf("telemetry: source status time %q: %w", checked, err)
	}
	return s, true, nil
}

// sourceReasons are the reasons a report shows for a state other than ok (#793).
var sourceReasons = map[string]string{
	"not_configured":  "agentsview niet ingesteld",
	"disabled":        "agentsview staat uit",
	"unreachable":     "agentsview niet bereikbaar",
	"auth_required":   "agentsview vraagt authenticatie",
	"no_codex_source": "agentsview leest geen Codex",
	"untranslated":    "regels niet vertaald",
}

// SourceReason is the reason text of a source state: "" for ok, "onbekend" for a state without
// its own reason.
func SourceReason(state string) string {
	if state == "ok" {
		return ""
	}
	if r, ok := sourceReasons[state]; ok {
		return r
	}
	return "onbekend"
}
