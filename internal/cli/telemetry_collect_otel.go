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
}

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
		if ext := filepath.Ext(e.Name()); !e.IsDir() && (ext == ".jsonl" || ext == ".json") {
			out = append(out, filepath.Join(dir, e.Name()))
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
			return telemetry.SourceStatus{State: stateUnknown, Detail: err.Error()}
		}
	}
	if err := processOtelSessions(ctx, env, st, repo, opt, sum, &stats); err != nil {
		return telemetry.SourceStatus{State: stateUnknown, Detail: err.Error()}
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
	if err := otel.SaveFileState(ctx, st.DB, path, next, env.Now()); err != nil {
		return err
	}
	for _, ref := range touched {
		if !slices.Contains(stats.touched, ref) {
			stats.touched = append(stats.touched, ref)
		}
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
	refs := stats.touched
	if !opt.SinceLast {
		var err error
		if refs, err = otel.AllSessions(ctx, st.DB); err != nil {
			return err
		}
	}
	now := env.Now()
	for _, ref := range refs {
		mine, err := processOtelSession(ctx, st, repo, opt, sum, ref, now)
		if err != nil {
			return err
		}
		if !mine {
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
	if attrs.Issue == 0 {
		src.Unlinked = unlinkedNoIssue
	}
	out, err := collect.Process(ctx, st.DB, src, opt)
	sum.Found++
	sum.record(transcripts.Session{Path: src.TranscriptPath}, out, err, opt.DryRun)
	return true, nil
}

// otelBelongs decides that a session belongs to the repo: its events name the repo, or they
// name none and the session is already a row of the repo.
func otelBelongs(ctx context.Context, st *store.Store, slug string, ref otel.SessionRef, attrs otel.Attrs) (bool, error) {
	if attrs.Repo != "" {
		return attrs.Repo == slug, nil
	}
	var one int
	err := st.DB.QueryRowContext(ctx, `SELECT 1 FROM sessions WHERE repo = ? AND harness = ? AND session_key = ? LIMIT 1`,
		slug, ref.Harness, ref.SessionKey).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// status is the state of a pass that read the directory.
func (s otelStats) status() telemetry.SourceStatus {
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
