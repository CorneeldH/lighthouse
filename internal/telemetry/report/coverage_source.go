package report

// The coverage lines of Codex and OpenCode (#793): a count when the stored state of the
// agentsview source is ok, otherwise no count and the reason of that state. The report opens no
// network connection; it reads only what the last collect pass stored in source_status.

import (
	"context"
	"database/sql"
	"fmt"
	"slices"

	"github.com/CorneeldH/lighthouse/internal/telemetry"
)

const (
	agentsviewSource = "agentsview"
	reasonUnknown    = "onbekend"
	sessionsOK       = "sessions read through agentsview"
)

// stateSeverity orders the states other than ok, worst first; a state not listed is last.
var stateSeverity = []string{"unreachable", "auth_required", "no_codex_source", "disabled", "not_configured"}

// harnessLines are the fixed lines of the harnesses read through agentsview.
var harnessLines = []struct{ key, harness, label string }{
	{"harness_codex", "codex", "Codex"},
	{"harness_opencode", "opencode", "OpenCode"},
}

// sourceStates reads the stored agentsview state per repo of repo ("" is every repo with a
// session or a status row). A repo without a row is absent from the map; a database without the
// source_status table gives no rows and no error.
func sourceStates(ctx context.Context, db *sql.DB, repo string) (repos []string, states map[string]string, err error) {
	states = map[string]string{}
	var have bool
	if err = db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM sqlite_master
		WHERE type = 'table' AND name = 'source_status')`).Scan(&have); err != nil {
		return nil, nil, fmt.Errorf("report: coverage: %w", err)
	}
	if repo != "" {
		repos = []string{repo}
	} else if repos, err = distinctRepos(ctx, db, have); err != nil {
		return nil, nil, err
	}
	if !have {
		return repos, states, nil
	}
	for _, r := range repos {
		s, ok, rerr := telemetry.ReadSourceStatus(ctx, db, r, agentsviewSource)
		if rerr != nil {
			return nil, nil, rerr
		}
		if ok {
			states[r] = s.State
		}
	}
	return repos, states, nil
}

// distinctRepos lists the repos with a session and, when the table exists, with a status row.
func distinctRepos(ctx context.Context, db *sql.DB, withStatus bool) ([]string, error) {
	query := `SELECT repo FROM sessions`
	if withStatus {
		query += ` UNION SELECT repo FROM source_status WHERE source = 'agentsview'`
	}
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("report: coverage: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var repos []string
	for rows.Next() {
		var r string
		if err := rows.Scan(&r); err != nil {
			return nil, fmt.Errorf("report: coverage: %w", err)
		}
		repos = append(repos, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("report: coverage: %w", err)
	}
	return repos, nil
}

// harnessReason is "" when every repo reads fine for harness, else the worst reason. A repo
// without a row is unknown. no_codex_source concerns Codex only: agentsview answered.
func harnessReason(harness string, repos []string, states map[string]string) string {
	worst, rank := "", -1
	for _, r := range repos {
		state := states[r] // "" for a repo without a row: unknown
		if state == "ok" || (state == "no_codex_source" && harness != "codex") {
			continue
		}
		reason := telemetry.SourceReason(state)
		// A state that is not listed ranks 0, below every listed one.
		rk := 0
		if i := slices.Index(stateSeverity, state); i >= 0 {
			rk = len(stateSeverity) - i
		}
		if rk > rank {
			worst, rank = reason, rk
		}
	}
	if len(repos) == 0 {
		return reasonUnknown
	}
	return worst
}

// harnessCoverage derives the Codex and OpenCode lines of repo ("" is every repo).
func harnessCoverage(ctx context.Context, db *sql.DB, q *querier, repo string) ([]CoverageLine, error) {
	repos, states, err := sourceStates(ctx, db, repo)
	if err != nil {
		return nil, err
	}
	var lines []CoverageLine
	for _, h := range harnessLines {
		if reason := harnessReason(h.harness, repos, states); reason != "" {
			lines = append(lines, CoverageLine{Key: h.key, Reason: h.label + ": " + reason, Note: NoteNotMeasured})
			continue
		}
		n := q.count(`SELECT count(*) FROM sessions WHERE source = 'agentsview' AND harness = ?
			AND (? = '' OR repo = ?)`, h.harness, repo, repo)
		lines = append(lines, CoverageLine{Key: h.key, Reason: h.label + ": " + sessionsOK, Count: &n})
	}
	return lines, nil
}
