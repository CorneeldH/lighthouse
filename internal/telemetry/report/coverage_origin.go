package report

// The origin lines of coverage (#827): per month, how many sessions got their usage from OTel,
// how many from the fallback (a transcript or agentsview, no OTel), and how many OTel sessions
// started before their first OTel event. The last one is only visible when the fallback also read
// the session, since only then started_at lies before the first event. A database without
// otel_events rows (a hub: otel_events is not synced) cannot measure it: no count, never a 0.

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"time"
)

// incompleteTolerance is how far the first OTel event may lie after the session start before the
// OTel session counts as incomplete.
const incompleteTolerance = 2 * time.Minute

const noteNoOtelEvents = NoteNotMeasured + ": no OTel events in this database"

// Fragments of the origin queries; every query takes repo twice for originRepoFilter.
const (
	originHasOtel = `EXISTS (SELECT 1 FROM usage u WHERE u.session_id = s.id AND u.source = 'otel')`
	originHasAny  = `EXISTS (SELECT 1 FROM usage u WHERE u.session_id = s.id)`
	originEvents  = `EXISTS (SELECT 1 FROM otel_events e WHERE e.harness = s.harness AND e.session_key = s.session_key)`
	originFirst   = `(SELECT min(e.at) FROM otel_events e WHERE e.harness = s.harness AND e.session_key = s.session_key)`
	originFilter  = `(? = '' OR s.repo = ?)`
)

// originQuery counts the sessions per month (YYYY-MM of started_at) that match where.
func originQuery(where string) string {
	return `SELECT substr(s.started_at, 1, 7), count(*) FROM sessions s WHERE ` + where +
		` AND ` + originFilter + ` GROUP BY 1`
}

// originCoverage gives the origin lines of repo ("" is every repo) for each month with at least
// one session with usage, months ascending. It reads through q, which holds the context and the
// database; the signature matches harnessCoverage.
func originCoverage(_ context.Context, _ *sql.DB, q *querier, repo string) ([]CoverageLine, error) {
	otel := q.rows(originQuery(originHasOtel), repo, repo)
	fallback := q.rows(originQuery(originHasAny+` AND NOT `+originHasOtel), repo, repo)
	measured := q.rows(originQuery(originHasOtel+` AND `+originEvents), repo, repo)
	incomplete := q.rows(originQuery(originHasOtel+` AND julianday(`+originFirst+`) - julianday(s.started_at) > ?`),
		incompleteTolerance.Minutes()/(24*60), repo, repo)
	if q.err != nil {
		return nil, q.err
	}
	var lines []CoverageLine
	for _, p := range originMonths(otel, fallback) {
		lines = append(lines,
			CoverageLine{Key: "sessions_otel_" + p, Reason: p + ": sessions from OTel (usage from OTel)", Count: countPtr(otel[p])},
			CoverageLine{Key: "sessions_fallback_" + p,
				Reason: p + ": sessions from the fallback (usage from a transcript or agentsview, no OTel)", Count: countPtr(fallback[p])},
			incompleteLine(p, measured[p], otel[p], incomplete[p]))
	}
	return lines, nil
}

// originMonths lists the months of every map, ascending and each once.
func originMonths(ms ...map[string]int) []string {
	var months []string
	for _, m := range ms {
		for p := range m {
			if !slices.Contains(months, p) {
				months = append(months, p)
			}
		}
	}
	slices.Sort(months)
	return months
}

// incompleteLine is the incomplete-OTel line of month p: n of the m OTel sessions have events and
// incomplete of those n started before their first event.
func incompleteLine(p string, n, m, incomplete int) CoverageLine {
	l := CoverageLine{Key: "sessions_otel_incomplete_" + p,
		Reason: p + ": OTel sessions that started before the first OTel event (usage can be too low; only visible when a transcript or agentsview also read the session)"}
	if m > 0 && n == 0 {
		l.Note = noteNoOtelEvents
		return l
	}
	if n < m {
		l.Reason += fmt.Sprintf(" (measured over %d of %d OTel sessions)", n, m)
	}
	l.Count = countPtr(incomplete)
	return l
}

func countPtr(n int) *int { return &n }
