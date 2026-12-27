package cli

// The comparison pass of collect (#1086): every Claude Code session the parser read is compared
// field by field with the same session in agentsview, and the differences are stored. It never
// writes sessions, usage or source_status, and an agentsview failure is a line, never an error.

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/CorneeldH/lighthouse/internal/agentsview"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/store"
	"github.com/CorneeldH/lighthouse/internal/telemetry"
	"github.com/CorneeldH/lighthouse/internal/telemetry/collect"
	"github.com/CorneeldH/lighthouse/internal/telemetry/compare"
	"github.com/CorneeldH/lighthouse/internal/telemetry/reading"
	"github.com/CorneeldH/lighthouse/internal/telemetry/transcript"
	"github.com/CorneeldH/lighthouse/internal/transcripts"
)

// claudeAgent is the agent name of Claude Code in agentsview.
const claudeAgent = "claude"

// comparedSession is the outcome of one comparison: the differences of the session.
type comparedSession struct {
	key   string
	diffs []telemetry.SourceDiff
}

// compareClaude compares the Claude Code sessions in found with agentsview and stores the
// differences per session. It runs only when the collect pass found agentsview answering; a
// session agentsview has not indexed yet, or whose transcript changed within collect.CloseAfter,
// waits for the next pass. Under --since-last it compares only a session never compared or whose
// transcript changed after its last comparison, which is the start of the pass: a write during the
// pass is compared again. A dry run compares and reports but writes nothing.
func compareClaude(ctx context.Context, env collectEnv, client *agentsview.Client, status telemetry.SourceStatus, st *store.Store, repo repoconfig.Repo, found []transcripts.Session, opt collect.Options, sum *collectSummary) {
	if !compareRuns(status, client, sum) {
		return
	}
	at := env.Now()
	todo, err := compareCandidates(ctx, st.DB, repo.Slug, found, opt.SinceLast, at, sum)
	if err != nil {
		sum.addf("compare: skipped: %v", err)
		return
	}
	if len(todo) == 0 {
		return
	}
	done, err := compareAll(ctx, *client, todo, sum)
	reportCompared(done, sum)
	if !opt.DryRun && len(done) > 0 {
		if serr := storeCompared(ctx, st.DB, repo.Slug, done, at); serr != nil {
			sum.addf("compare: not stored: %v", serr)
		}
	}
	if err != nil {
		sum.addf("compare: skipped (%s): %v", errStatus(err).State, err)
	}
}

// compareRuns reports whether agentsview answered in the collect pass. Not configured or off is
// silent; any other state is one skipped line.
func compareRuns(status telemetry.SourceStatus, client *agentsview.Client, sum *collectSummary) bool {
	switch {
	case agentsviewAnswers(status.State) && client != nil:
		return true
	case status.State == "not_configured" || status.State == "disabled":
		return false
	}
	sum.addf("compare: skipped (%s)", status.State)
	return false
}

// compareCandidates are the settled sessions of found to compare: all of them, or under
// --since-last only those without a comparison or with a transcript newer than their last
// comparison. A transcript written within collect.CloseAfter before now may still grow and is no
// candidate yet. A transcript that cannot be measured is a line and no candidate.
func compareCandidates(ctx context.Context, db *sql.DB, repo string, found []transcripts.Session, sinceLast bool, now time.Time, sum *collectSummary) ([]transcripts.Session, error) {
	last := map[string]time.Time{}
	if sinceLast {
		var err error
		if last, err = lastCompared(ctx, db, repo); err != nil {
			return nil, err
		}
	}
	var out []transcripts.Session
	for _, s := range found {
		mtime, err := transcriptMTime(s)
		if err != nil {
			sum.addf("compare: %s: %v", s.Path, err)
			continue
		}
		if now.Sub(mtime) < collect.CloseAfter {
			continue
		}
		if at, ok := last[s.ID]; ok && !mtime.After(at) {
			continue
		}
		out = append(out, s)
	}
	return out, nil
}

// lastCompared maps each compared session of repo to its last comparison.
func lastCompared(ctx context.Context, db *sql.DB, repo string) (map[string]time.Time, error) {
	rows, err := db.QueryContext(ctx, `SELECT session_key, last_compared FROM source_compare WHERE repo = ?`, repo)
	if err != nil {
		return nil, fmt.Errorf("read source_compare: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := map[string]time.Time{}
	for rows.Next() {
		var key, at string
		if err = rows.Scan(&key, &at); err != nil {
			return nil, fmt.Errorf("read source_compare: %w", err)
		}
		var t time.Time
		if t, err = time.Parse(time.RFC3339, at); err != nil {
			return nil, fmt.Errorf("source_compare time %q: %w", at, err)
		}
		out[key] = t
	}
	return out, rows.Err()
}

// transcriptMTime is the latest mtime of the main transcript and its subagent files.
func transcriptMTime(s transcripts.Session) (time.Time, error) {
	var latest time.Time
	for _, p := range append([]string{s.Path}, s.Subs...) {
		fi, err := os.Stat(p)
		if err != nil {
			return time.Time{}, err
		}
		if fi.ModTime().After(latest) {
			latest = fi.ModTime()
		}
	}
	return latest, nil
}

// compareAll lists the Claude sessions of agentsview and compares each candidate with its root
// session there. A candidate agentsview does not list waits; a transcript that does not parse,
// or whose Messages read fails, is a line. agentsview unreachable or asking for authentication
// ends the pass: the sessions compared before it are returned with the error.
func compareAll(ctx context.Context, c agentsview.Client, todo []transcripts.Session, sum *collectSummary) ([]comparedSession, error) {
	all, err := c.Sessions(ctx, []string{claudeAgent}, time.Time{})
	if err != nil {
		return nil, err
	}
	roots := claudeRoots(all)
	var done []comparedSession
	waiting := 0
	for _, cand := range todo {
		root, listed := roots[cand.ID]
		if !listed {
			waiting++
			continue
		}
		var d *comparedSession
		if d, err = compareOne(ctx, c, cand, root, all, sum); err != nil {
			return done, err
		}
		if d != nil {
			done = append(done, *d)
		}
	}
	if waiting > 0 {
		sum.addf("compare: waiting for agentsview: %d", waiting)
	}
	return done, nil
}

// compareOne compares one candidate with its root session in agentsview: nil and a line when
// the transcript does not parse or a Messages read fails, an error only when agentsview is
// unreachable or asks for authentication.
func compareOne(ctx context.Context, c agentsview.Client, cand transcripts.Session, root agentsview.Session, all []agentsview.Session, sum *collectSummary) (*comparedSession, error) {
	parser, err := parseTranscript(cand)
	if err != nil {
		sum.addf("compare: %s: %v", cand.Path, err)
		return nil, nil
	}
	av, err := avReading(ctx, c, root, collect.ChildrenOf(all, root.ID))
	if errors.Is(err, agentsview.ErrUnavailable) || errors.Is(err, agentsview.ErrAuthRequired) {
		return nil, err
	}
	if err != nil {
		sum.addf("compare: skipped session %s (%v)", cand.ID, err)
		return nil, nil
	}
	return &comparedSession{key: cand.ID, diffs: sourceDiffs(compare.Compare(parser, av))}, nil
}

// claudeRoots maps the transcript session id of each listed root session to that session; a
// child (whose parent is listed) counts in its root and is no entry of its own.
func claudeRoots(all []agentsview.Session) map[string]agentsview.Session {
	byID := map[string]agentsview.Session{}
	for _, s := range all {
		byID[s.ID] = s
	}
	out := map[string]agentsview.Session{}
	for _, s := range all {
		if topOf(s, byID).ID == s.ID {
			out[cmp.Or(s.SourceSessionID, s.ID)] = s
		}
	}
	return out
}

// parseTranscript reads the main transcript and its subagent files as collectOne names them.
func parseTranscript(s transcripts.Session) (reading.Reading, error) {
	var files []transcript.File
	var opened []*os.File
	defer func() {
		for _, fh := range opened {
			_ = fh.Close()
		}
	}()
	names := map[string]string{s.Path: s.ID + ".jsonl"}
	for _, sub := range s.Subs {
		names[sub] = s.ID + "/subagents/" + filepath.Base(sub)
	}
	for _, p := range append([]string{s.Path}, s.Subs...) {
		fh, err := os.Open(p)
		if err != nil {
			return reading.Reading{}, err
		}
		opened = append(opened, fh)
		files = append(files, transcript.File{Name: names[p], R: fh})
	}
	return transcript.Parse(files)
}

// sourceDiffs turns the differences of compare into rows; the explanation is Explain's.
func sourceDiffs(diffs []compare.Diff) []telemetry.SourceDiff {
	out := make([]telemetry.SourceDiff, 0, len(diffs))
	for _, d := range diffs {
		out = append(out, telemetry.SourceDiff{Field: d.Field, Parser: d.Parser, Agentsview: d.Agentsview, Explanation: d.Explanation})
	}
	return out
}

// reportCompared adds the line of the sessions compared and their differences.
func reportCompared(done []comparedSession, sum *collectSummary) {
	if len(done) == 0 {
		return
	}
	n := 0
	for _, d := range done {
		n += len(d.diffs)
	}
	sum.addf("compare: %s, %s", plural(len(done), "session"), plural(n, "difference"))
}

// plural is n with word, plural with an s unless n is 1.
func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}

// storeCompared stores the differences of every compared session in one transaction.
func storeCompared(ctx context.Context, db *sql.DB, repo string, done []comparedSession, at time.Time) error {
	return telemetry.InTransaction(ctx, db, func(tx *telemetry.Tx) error {
		for _, d := range done {
			if err := tx.SetSourceDiffs(ctx, repo, d.key, d.diffs, at); err != nil {
				return err
			}
		}
		return nil
	})
}
