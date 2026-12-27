package cli

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/store"
	"github.com/CorneeldH/lighthouse/internal/telemetry"
	"github.com/CorneeldH/lighthouse/internal/telemetry/collect"
	"github.com/CorneeldH/lighthouse/internal/telemetry/otel"
	"github.com/CorneeldH/lighthouse/internal/transcripts"
)

const (
	// otelSource is the source name of a session read from OTLP files, and the source of its row
	// in source_status.
	otelSource = "otel"
	// stateUntranslated is a pass that found lines it could not translate.
	stateUntranslated = "untranslated"
	// unlinkedNoIssue is the unlinked_reason of an OTel session that carries no lighthouse.issue.
	unlinkedNoIssue = "no_issue_number"
)

// otelStats is what one read of the OTLP directory found.
type otelStats struct {
	events, files, otherRepo, ignored int
	untranslated                      int64
	touched                           []otel.SessionRef
	// errs are the failures of single files and sessions. A failure never stops the pass: the
	// other files and sessions are still read, and the status ends in unknown (see status).
	errs []error
}

// fail notes a failure that leaves the rest of the pass alone.
func (s *otelStats) fail(err error) { s.errs = append(s.errs, err) }

// collectOtel reads the OTLP files of [telemetry] otel_dir, stores their events and hands the
// sessions with new events to collect.Process. Without otel_dir it does nothing at all. Every
// failure is a status line, never an error: the transcript route does not depend on OTel.
func collectOtel(ctx context.Context, env collectEnv, st *store.Store, repo repoconfig.Repo, opt collect.Options, sum *collectSummary) {
	tel, err := hostconfig.LoadTelemetry(env.HostToml)
	if (err == nil && tel.OtelDir == "") || (err != nil && !errors.Is(err, hostconfig.ErrOtelDir)) {
		return // not configured; a host.toml that does not parse is reported where it is read
	}
	var status telemetry.SourceStatus
	switch {
	case err != nil:
		status = telemetry.SourceStatus{State: stateUnknown, Detail: err.Error()}
	case opt.DryRun:
		status = otelDryRun(tel.OtelDir, sum)
	default:
		status = readOtel(ctx, env, st, repo, tel.OtelDir, opt, sum)
	}
	if status.State == "" {
		return
	}
	status.Repo, status.Source, status.CheckedAt = repo.Slug, otelSource, env.Now()
	sum.addf("%s", sourceLine(otelSource, status))
	if opt.DryRun {
		return
	}
	err = telemetry.InTransaction(ctx, st.DB, func(tx *telemetry.Tx) error { return tx.SetSourceStatus(ctx, status) })
	if err != nil {
		sum.addf("otel: status not stored: %v", err)
	}
}

// otelDryRun says how many files a real pass would read; it returns a status only when the
// directory is unreadable. It reads and writes nothing else.
func otelDryRun(dir string, sum *collectSummary) telemetry.SourceStatus {
	files, err := otelFiles(dir)
	if err != nil {
		return telemetry.SourceStatus{State: stateUnknown, Detail: err.Error()}
	}
	sum.addf("otel: dry run, %d files would be read", len(files))
	return telemetry.SourceStatus{}
}

// otelFiles lists the *.jsonl and *.json files of dir, not recursive, sorted by name.
func otelFiles(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		path := filepath.Join(dir, e.Name())
		if ext := filepath.Ext(path); ext != ".jsonl" && ext != ".json" {
			continue
		}
		// Stat follows a symlink: a link to a directory is no file.
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			out = append(out, path)
		}
	}
	return out, nil
}

// readOtel runs the pass and returns the state it ends in, without repo, source and time.
func readOtel(ctx context.Context, env collectEnv, st *store.Store, repo repoconfig.Repo, dir string, opt collect.Options, sum *collectSummary) telemetry.SourceStatus {
	files, err := otelFiles(dir)
	if err != nil {
		return telemetry.SourceStatus{State: stateUnknown, Detail: err.Error()}
	}
	var stats otelStats
	for _, f := range files {
		if err := ingestOtelFile(ctx, env, st, f, &stats); err != nil {
			stats.fail(err)
		}
	}
	if err := processOtelSessions(ctx, env, st, repo, opt, sum, &stats); err != nil {
		stats.fail(err)
	}
	return stats.status()
}

// ingestOtelFile reads the new lines of one file, stores their events and only then the new
// state of the file, so a failed store reads the same lines again.
func ingestOtelFile(ctx context.Context, env collectEnv, st *store.Store, path string, stats *otelStats) error {
	state, known, err := otel.LoadFileState(ctx, st.DB, path)
	if err != nil {
		return err
	}
	lines, next, err := otel.ReadNew(path, state, known)
	if err != nil {
		return err
	}
	events, bad, ignored, err := translateOtelLines(lines)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	next.Untranslated += bad
	next.Ignored += ignored
	stats.ignored += int(ignored)
	touched, err := otel.Save(ctx, st.DB, events)
	if err != nil {
		return err
	}
	// Noted before the file state is stored: the events are saved, so a failing state write must
	// not strand their sessions.
	for _, ref := range touched {
		if !slices.Contains(stats.touched, ref) {
			stats.touched = append(stats.touched, ref)
		}
	}
	if err := otel.SaveFileState(ctx, st.DB, path, next, env.Now()); err != nil {
		return err
	}
	stats.events += len(events)
	stats.files++
	stats.untranslated += next.Untranslated
	return nil
}

// translateOtelLines translates every line and sums the lines it could not translate and the
// ones of other signals.
func translateOtelLines(lines [][]byte) (events []otel.Event, bad, ignored int64, err error) {
	for _, line := range lines {
		ev, b, i, err := otel.Translate(line)
		if err != nil {
			return nil, 0, 0, err
		}
		events = append(events, ev...)
		bad += int64(b)
		ignored += int64(i)
	}
	return events, bad, ignored, nil
}

// processOtelSessions hands the sessions of the repo that got new events (all sessions without
// --since-last) to collect.Process. The moment of the call is the mtime of every session: the
// transcript pass of this collect has written its rows before it, and a session that comes here
// has new events, so --since-last must not skip it.
func processOtelSessions(ctx context.Context, env collectEnv, st *store.Store, repo repoconfig.Repo, opt collect.Options, sum *collectSummary, stats *otelStats) error {
	refs, err := otelSessionsToProcess(ctx, st, repo.Slug, opt.SinceLast, stats.touched)
	if err != nil {
		return err
	}
	now := env.Now()
	for _, ref := range refs {
		mine, err := processOtelSession(ctx, st, repo, opt, sum, ref, now)
		switch {
		case err != nil:
			stats.fail(fmt.Errorf("session %s: %w", ref.SessionKey, err))
		case !mine:
			stats.otherRepo++
		}
	}
	return nil
}

// processOtelSession reads one session from its events and hands it to collect.Process; mine is
// false for a session of another repo, which is left alone.
func processOtelSession(ctx context.Context, st *store.Store, repo repoconfig.Repo, opt collect.Options, sum *collectSummary, ref otel.SessionRef, now time.Time) (mine bool, err error) {
	rd, attrs, err := otel.Reading(ctx, st.DB, ref)
	if err != nil {
		return false, err
	}
	if mine, err = otelBelongs(ctx, st, repo.Slug, ref, attrs); !mine || err != nil {
		return false, err
	}
	src := collect.Source{
		SessionID: ref.SessionKey, TranscriptPath: otelSource + ":" + ref.SessionKey, Reading: &rd,
		Name: otelSource, Harness: ref.Harness, KeepLink: true, ChainPart: attrs.ChainPart,
		MTime: now, Recorded: now,
	}
	applyWindows(opt, ref, attrs, &src)
	out, err := collect.Process(ctx, st.DB, src, opt)
	if err != nil {
		return true, err // a status line of the otel pass, never a failed transcript
	}
	sum.Found++
	sum.record(transcripts.Session{Path: src.TranscriptPath}, out, nil, opt.DryRun)
	return true, nil
}

// applyWindows reads the windows the session-chain hook wrote for the session and fills from
// them what the events lack: the chain part of each message, and, without lighthouse.issue, the
// issue the branch of the first window names. Without both the session stays unlinked. Windows
// that cannot be read (a corrupt file, a session key that is no file name, as with Codex and
// OpenCode) count as no windows: the session is still processed, only without chain parts.
func applyWindows(opt collect.Options, ref otel.SessionRef, attrs otel.Attrs, src *collect.Source) {
	ws, err := collect.ReadWindows(opt.StateDir, ref.SessionKey)
	if err != nil {
		ws = nil
	}
	collect.AssignChainParts(src.Reading, ws, attrs.ChainPart)
	if attrs.Issue == 0 && !collect.LinkByFirstWindow(src.Reading, ws, opt.DefaultBranch) {
		src.Unlinked = unlinkedNoIssue
	}
}

// otelSessionsToProcess lists every session with events without --since-last. With it, the
// sessions with new events, plus the unclaimed ones of the repo (otelUnclaimed): the files are
// read for every repo at once, so a session can have been read, and skipped, in the pass of
// another repo, and it has no new events to bring it back.
func otelSessionsToProcess(ctx context.Context, st *store.Store, slug string, sinceLast bool, touched []otel.SessionRef) ([]otel.SessionRef, error) {
	if !sinceLast {
		return otel.AllSessions(ctx, st.DB)
	}
	unclaimed, err := otelUnclaimed(ctx, st, slug)
	if err != nil {
		return nil, err
	}
	refs := slices.Clone(touched)
	for _, ref := range unclaimed {
		if !slices.Contains(refs, ref) {
			refs = append(refs, ref)
		}
	}
	return refs, nil
}

// otelUnclaimedQuery selects the sessions of otel_events that belong to the repo as otelBelongs
// decides (their last repo hint is the repo, or they have none and a session row or run of the
// repo knows them) and whose usage OTel does not own yet, on a session row or on a run. A session
// whose runs all started after its last event is left out: Process would only skip it again.
const otelUnclaimedQuery = `WITH s AS (
	SELECT e.harness, e.session_key AS skey, max(e.at) AS last,
		ifnull((SELECT x.repo_hint FROM otel_events x WHERE x.harness = e.harness AND x.session_key = e.session_key
			AND x.repo_hint <> '' ORDER BY x.at DESC LIMIT 1), '') AS hint
	FROM otel_events e GROUP BY e.harness, e.session_key)
SELECT s.harness, s.skey FROM s
WHERE NOT EXISTS (SELECT 1 FROM usage u WHERE u.source = :otel AND (
		u.session_id IN (SELECT id FROM sessions WHERE harness = s.harness AND session_key = s.skey)
		OR u.run_id IN (SELECT id FROM runs WHERE session_id = s.skey)))
	AND NOT (EXISTS (SELECT 1 FROM runs WHERE session_id = s.skey)
		AND NOT EXISTS (SELECT 1 FROM runs WHERE session_id = s.skey AND julianday(started_at) <= julianday(s.last)))
	AND (s.hint = :repo OR (s.hint = '' AND (
		EXISTS (SELECT 1 FROM sessions WHERE repo = :repo AND harness = s.harness AND session_key = s.skey)
		OR EXISTS (SELECT 1 FROM runs WHERE repo = :repo AND session_id = s.skey))))
ORDER BY s.harness, s.skey`

// otelUnclaimed lists the sessions of the repo that OTel does not own yet (otelUnclaimedQuery). A
// session OTel owns is not in it, so a pass without new events reads none of those again.
func otelUnclaimed(ctx context.Context, st *store.Store, slug string) ([]otel.SessionRef, error) {
	rows, err := st.DB.QueryContext(ctx, otelUnclaimedQuery, sql.Named("otel", otelSource), sql.Named("repo", slug))
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []otel.SessionRef
	for rows.Next() {
		var ref otel.SessionRef
		if err := rows.Scan(&ref.Harness, &ref.SessionKey); err != nil {
			return nil, err
		}
		out = append(out, ref)
	}
	return out, rows.Err()
}

// otelBelongs decides that a session belongs to the repo: its events name the repo, or they
// name none and the session is already a session row or the session of a run of the repo.
func otelBelongs(ctx context.Context, st *store.Store, slug string, ref otel.SessionRef, attrs otel.Attrs) (bool, error) {
	if attrs.Repo != "" {
		return attrs.Repo == slug, nil
	}
	var found bool
	err := st.DB.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM sessions WHERE repo = ? AND harness = ? AND session_key = ?)
		OR EXISTS (SELECT 1 FROM runs WHERE repo = ? AND session_id = ?)`,
		slug, ref.Harness, ref.SessionKey, slug, ref.SessionKey).Scan(&found)
	return found, err
}

// status is the state of a pass that read the directory.
// A failed file or session makes the state unknown, with the first error and the count: the
// source is not read completely, and collect still succeeds.
func (s otelStats) status() telemetry.SourceStatus {
	if len(s.errs) > 0 {
		return telemetry.SourceStatus{State: stateUnknown, Detail: fmt.Sprintf("%d errors, first: %v", len(s.errs), s.errs[0])}
	}
	if s.untranslated > 0 {
		return telemetry.SourceStatus{State: stateUntranslated, Detail: fmt.Sprintf("%d lines not translated", s.untranslated)}
	}
	parts := []string{fmt.Sprintf("%d events, %d files", s.events, s.files)}
	if s.otherRepo > 0 {
		parts = append(parts, fmt.Sprintf("%d sessions of other repos skipped", s.otherRepo))
	}
	if s.ignored > 0 {
		parts = append(parts, fmt.Sprintf("%d lines of other signals ignored", s.ignored))
	}
	return telemetry.SourceStatus{State: stateOK, Detail: strings.Join(parts, ", ")}
}
