package reflect

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Finding is one review finding as the corpus shows it to the skill. ID is findings.source_id and
// Trajectory is repo#issue; New marks a finding recorded since the last round. OutsideWindow marks
// a finding the open issue cites that was recorded outside the window: it may carry an existing
// lesson, never back a new one (Check holds a new lesson to the window).
type Finding struct {
	ID             string `json:"id"`
	Trajectory     string `json:"trajectory"`
	Component      string `json:"component"`
	ReviewerSource string `json:"reviewer_source"`
	Severity       string `json:"severity"`
	Decision       string `json:"decision"`
	Text           string `json:"text"`
	New            bool   `json:"new"`
	OutsideWindow  bool   `json:"outside_window,omitempty"`
}

// findingWindow is the window of the round as the corpus reads it: findings recorded from
// lookback through until, those since newSince new.
type findingWindow struct{ lookback, newSince, until time.Time }

const componentPR = "pr_review"

// roundKey is the positional finding_key of a plan or spec finding: r<round>-f<index>, one-based
// (findingID in internal/review/record.go).
var roundKey = regexp.MustCompile(`^r(\d+)-f(\d+)$`)

// loadFindings reads the pr_review, plan_review and spec_review findings of repo recorded inside w
// (lookback through until), plus those whose id is in extra whatever their age; an extra one
// outside w is marked OutsideWindow. A finding whose text cannot be
// read from its record file is counted in skipped, never an error. The result is ordered extra ids
// first, then new findings, then older ones, each group newest first, so fillBudget only has to
// cut at the end. Text is cut to maxChars runes.
func loadFindings(ctx context.Context, db *sql.DB, repo string, w findingWindow, extra []string, maxChars int) (fs []Finding, skipped int, err error) {
	rows, err := queryFindings(ctx, db, repo, w, extra)
	if err != nil {
		return nil, 0, err
	}
	extraSet := map[string]bool{}
	for _, id := range extra {
		extraSet[id] = true
	}
	from, until, newSince := rfc3339(w.lookback), rfc3339(w.until), rfc3339(w.newSince)
	rd := &recordReader{cache: map[string]recordDoc{}}
	var groups [3][]Finding
	for _, r := range rows {
		text, ok := rd.text(r, maxChars)
		if !ok {
			skipped++
			continue
		}
		r.Text = text
		r.OutsideWindow = r.recorded < from || r.recorded > until
		r.New = !r.OutsideWindow && r.recorded >= newSince
		g := 2
		switch {
		case extraSet[r.ID]:
			g = 0
		case r.New:
			g = 1
		}
		groups[g] = append(groups[g], r.Finding)
	}
	for _, g := range groups {
		fs = append(fs, g...)
	}
	return fs, skipped, nil
}

type findingRow struct {
	Finding
	key, recordPath, recorded string
}

// rfc3339 is t as findings.recorded_at stores it, so a string comparison orders it.
func rfc3339(t time.Time) string { return t.UTC().Format(time.RFC3339) }

func queryFindings(ctx context.Context, db *sql.DB, repo string, w findingWindow, extra []string) ([]findingRow, error) {
	q := `SELECT f.source_id, t.repo, t.issue, f.component, COALESCE(f.reviewer_source, ''), f.severity,
		COALESCE(f.decision, ''), f.finding_key, f.record_path, f.recorded_at
		FROM findings f JOIN trajectories t ON t.id = f.trajectory_id
		WHERE t.repo = ? AND f.component IN ('pr_review', 'plan_review', 'spec_review')
		AND ((f.recorded_at >= ? AND f.recorded_at <= ?)` + strings.Repeat(" OR f.source_id = ?", len(extra)) + `)
		ORDER BY f.recorded_at DESC, f.id DESC`
	args := []any{repo, rfc3339(w.lookback), rfc3339(w.until)}
	for _, id := range extra {
		args = append(args, id)
	}
	rs, err := db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("findings: %w", err)
	}
	defer func() { _ = rs.Close() }()
	var out []findingRow
	for rs.Next() {
		var r findingRow
		var repo string
		var issue int
		if err := rs.Scan(&r.ID, &repo, &issue, &r.Component, &r.ReviewerSource, &r.Severity,
			&r.Decision, &r.key, &r.recordPath, &r.recorded); err != nil {
			return nil, fmt.Errorf("findings: %w", err)
		}
		r.Trajectory = repo + "#" + strconv.Itoa(issue)
		out = append(out, r)
	}
	return out, rs.Err()
}

// recordDoc is the findings of one file as problem texts, by finding_id (roborev record) or by
// position (round file).
type recordDoc struct {
	byID  map[string]string
	byPos []string
	ok    bool
}

type recordReader struct{ cache map[string]recordDoc }

func (rd *recordReader) load(path string, roborev bool) recordDoc {
	if d, hit := rd.cache[path]; hit {
		return d
	}
	d := readDoc(path, roborev)
	rd.cache[path] = d
	return d
}

func readDoc(path string, roborev bool) recordDoc {
	b, err := os.ReadFile(path)
	if err != nil {
		return recordDoc{}
	}
	var doc struct {
		Findings []struct {
			ID      string `json:"finding_id"`
			Problem string `json:"problem"`
		} `json:"findings"`
	}
	if json.Unmarshal(b, &doc) != nil {
		return recordDoc{}
	}
	d := recordDoc{ok: true, byID: map[string]string{}}
	for _, f := range doc.Findings {
		d.byPos = append(d.byPos, f.Problem)
		if roborev {
			d.byID[f.ID] = f.Problem
		}
	}
	return d
}

// text is the problem text of a finding, cut to maxChars runes; false when the file or the
// finding in it cannot be read.
func (rd *recordReader) text(r findingRow, maxChars int) (string, bool) {
	var problem string
	var ok bool
	if r.Component == componentPR {
		d := rd.load(r.recordPath, true)
		problem, ok = d.byID[r.key]
	} else {
		problem, ok = rd.roundText(r)
	}
	if !ok {
		return "", false
	}
	if rs := []rune(problem); len(rs) > maxChars {
		problem = string(rs[:maxChars])
	}
	return problem, true
}

func (rd *recordReader) roundText(r findingRow) (string, bool) {
	m := roundKey.FindStringSubmatch(r.key)
	if m == nil {
		return "", false
	}
	idx, _ := strconv.Atoi(m[2])
	d := rd.load(filepath.Join(filepath.Dir(r.recordPath), "round-"+m[1]+".json"), false)
	if !d.ok || idx < 1 || idx > len(d.byPos) {
		return "", false
	}
	return d.byPos[idx-1], true
}

// fillBudget keeps the findings, in order, whose JSON fits in budget bytes; a finding that no
// longer fits is dropped and a smaller one after it may still fit.
func fillBudget(fs []Finding, budget int) (kept []Finding, dropped int) {
	for _, f := range fs {
		b, _ := json.Marshal(f)
		n := len(b) + 1
		if n > budget {
			dropped++
			continue
		}
		budget -= n
		kept = append(kept, f)
	}
	return kept, dropped
}
