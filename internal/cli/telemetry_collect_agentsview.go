package cli

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/agentsview"
	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/store"
	"github.com/CorneeldH/lighthouse/internal/telemetry"
	"github.com/CorneeldH/lighthouse/internal/telemetry/collect"
	"github.com/CorneeldH/lighthouse/internal/telemetry/reading"
	"github.com/CorneeldH/lighthouse/internal/transcripts"
)

const (
	// agentsviewSource is the source name of a session read through agentsview, and the source of
	// its row in source_status.
	agentsviewSource = "agentsview"
	// agentsviewTimeout caps one request to agentsview; the pass never hangs on it.
	agentsviewTimeout = 30 * time.Second
	// unlinkedHarness is the unlinked_reason of every agentsview session in step 1 (#793).
	unlinkedHarness = "harness_not_linked"
	stateOK         = "ok"
	stateUnknown    = "unknown"
	// stateNoCodexSource is an agentsview that answers but reads no Codex.
	stateNoCodexSource = "no_codex_source"
)

// agentsviewHarnesses are the harnesses collect reads through agentsview in step 1 (#793);
// Claude Code stays with the transcript parser.
var agentsviewHarnesses = []string{"codex", "opencode"}

// avPass is one read of agentsview within a collect pass.
type avPass struct {
	env    collectEnv
	st     *store.Store
	client agentsview.Client
	opt    collect.Options
	sum    *collectSummary
}

// collectAgentsview reads the Codex and OpenCode sessions of the repo from agentsview, one
// session per root session (a child counts in its root), and stores the status of the source;
// a dry run stores nothing. Every agentsview failure is a status line, never a failed transcript
// and never an error: the Claude Code route does not depend on agentsview. It returns the status
// and the client of the pass, nil when agentsview is not configured or off, for the comparison.
func collectAgentsview(ctx context.Context, env collectEnv, st *store.Store, repo repoconfig.Repo, roots []string, opt collect.Options, sum *collectSummary) (telemetry.SourceStatus, *agentsview.Client) {
	checked := env.Now()
	status, client := readAgentsview(ctx, avPass{env: env, st: st, opt: opt, sum: sum}, repo, roots)
	status.Repo, status.Source, status.CheckedAt = repo.Slug, agentsviewSource, checked
	sum.addf("%s", statusLine(status))
	if sum.Scores > 0 {
		sum.addf("agentsview: %d scores", sum.Scores)
	}
	if opt.DryRun {
		return status, client
	}
	err := telemetry.InTransaction(ctx, st.DB, func(tx *telemetry.Tx) error { return tx.SetSourceStatus(ctx, status) })
	if err != nil {
		sum.addf("agentsview: status not stored: %v", err)
	}
	return status, client
}

// readAgentsview runs the pass and returns the state it ends in, without repo, source and time,
// and the client once agentsview is configured.
func readAgentsview(ctx context.Context, p avPass, repo repoconfig.Repo, roots []string) (telemetry.SourceStatus, *agentsview.Client) {
	cfg, err := hostconfig.LoadAgentsView(p.env.HostToml)
	if s, done := configStatus(cfg, err); done {
		return s, nil
	}
	p.client = agentsview.Client{BaseURL: cfg.URL, HTTP: &http.Client{Timeout: agentsviewTimeout}}
	return p.read(ctx, repo, roots), &p.client
}

// read pings agentsview, lists the sessions and processes each root session of the repo.
func (p avPass) read(ctx context.Context, repo repoconfig.Repo, roots []string) telemetry.SourceStatus {
	if state, err := p.client.Ping(ctx); state != agentsview.StateOK {
		return pingStatus(state, err)
	}
	since := agentsviewSince(ctx, p.st.DB, repo.Slug, p.opt.SinceLast)
	window, all, err := listAgentsview(ctx, p.client, since)
	if err != nil {
		return errStatus(err)
	}
	for _, root := range agentsviewRoots(window, all, roots, strings.Split(repo.Slug, "/")) {
		if err := p.session(ctx, root, collect.ChildrenOf(all, root.ID)); err != nil {
			return errStatus(err)
		}
	}
	return codexStatus(ctx, p.st.DB, window, since)
}

// configStatus is the state of an [agentsview] that is absent, off or unreadable; done is false
// when agentsview is on.
func configStatus(cfg hostconfig.AgentsView, err error) (telemetry.SourceStatus, bool) {
	switch {
	case err != nil:
		return telemetry.SourceStatus{State: stateUnknown, Detail: err.Error()}, true
	case cfg.Off:
		return telemetry.SourceStatus{State: "disabled"}, true
	case !cfg.Enabled:
		return telemetry.SourceStatus{State: "not_configured"}, true
	}
	return telemetry.SourceStatus{}, false
}

// pingStatus is the state of a Ping that did not answer ok; a server that is too old is unknown,
// with the version in the detail.
func pingStatus(state agentsview.State, err error) telemetry.SourceStatus {
	s := telemetry.SourceStatus{State: stateUnknown}
	switch state {
	case agentsview.StateUnreachable:
		s.State = "unreachable"
	case agentsview.StateAuthRequired:
		s.State = "auth_required"
	}
	if err != nil {
		s.Detail = err.Error()
	}
	return s
}

// errStatus is the state of a failed listing or message read.
func errStatus(err error) telemetry.SourceStatus {
	s := telemetry.SourceStatus{State: stateUnknown, Detail: err.Error()}
	switch {
	case errors.Is(err, agentsview.ErrAuthRequired):
		s.State = "auth_required"
	case errors.Is(err, agentsview.ErrUnavailable):
		s.State = "unreachable"
	}
	return s
}

// agentsviewSince is where --since-last starts listing: an hour (collect.CloseAfter) before the
// previous successful pass, so a session still open then is read again and closed. Without such
// a pass, or without --since-last, it is zero: everything.
func agentsviewSince(ctx context.Context, db *sql.DB, repo string, sinceLast bool) time.Time {
	if !sinceLast {
		return time.Time{}
	}
	s, found, err := telemetry.ReadSourceStatus(ctx, db, repo, agentsviewSource)
	if err != nil || !found || !agentsviewAnswers(s.State) {
		return time.Time{}
	}
	return s.CheckedAt.Add(-collect.CloseAfter)
}

// listAgentsview lists the sessions active since since (window) and, when since filters, all
// sessions too: a child that was quiet since then still belongs to the reading of its root.
func listAgentsview(ctx context.Context, c agentsview.Client, since time.Time) (window, all []agentsview.Session, err error) {
	window, err = c.Sessions(ctx, agentsviewHarnesses, since)
	if err != nil || since.IsZero() {
		return window, window, err
	}
	all, err = c.Sessions(ctx, agentsviewHarnesses, time.Time{})
	return window, all, err
}

// agentsviewRoots are the root sessions of the repo with activity in the window: the top of each
// window session's parent chain, once, whose cwd belongs to the repo (as transcripts.Find
// decides for Claude Code). A session whose parent is not listed is no root: a child never
// becomes a session of its own.
func agentsviewRoots(window, all []agentsview.Session, roots, slugSegs []string) []agentsview.Session {
	byID := map[string]agentsview.Session{}
	for _, s := range append(append([]agentsview.Session{}, all...), window...) {
		byID[s.ID] = s
	}
	var out []agentsview.Session
	seen := map[string]bool{}
	for _, s := range window {
		top := topOf(s, byID)
		if top.ParentID != "" || seen[top.ID] || !transcripts.BelongsToRepo(top.Cwd, roots, slugSegs, transcripts.Options{}) {
			continue
		}
		seen[top.ID] = true
		out = append(out, top)
	}
	return out
}

// topOf follows ParentID up as far as the listed sessions go; a cycle stops after len(byID) steps.
func topOf(s agentsview.Session, byID map[string]agentsview.Session) agentsview.Session {
	for range len(byID) {
		p, ok := byID[s.ParentID]
		if s.ParentID == "" || !ok {
			break
		}
		s = p
	}
	return s
}

// session reads the messages of one root session and its children and hands the reading to
// collect.Process. An agentsview error is returned; what Process does, a failure included, is a
// line of its own, like a transcript's.
func (p avPass) session(ctx context.Context, root agentsview.Session, children []agentsview.Session) error {
	if skip, err := p.otelOwned(ctx, root); skip || err != nil {
		// OTel owns the usage, but the signals come from the listing, not the messages: the
		// session row OTel stored is scored like one of this pass.
		if skip {
			p.score(ctx, root, nil)
		}
		return err
	}
	recorded := p.env.Now()
	rd, err := avReading(ctx, p.client, root, children)
	if err != nil {
		return err
	}
	label := agentsviewSource + ":" + root.ID
	out, err := collect.Process(ctx, p.st.DB, collect.Source{
		SessionID: cmp.Or(root.SourceSessionID, root.ID), TranscriptPath: label, Reading: &rd,
		Name: agentsviewSource, Harness: rd.Harness, Unlinked: unlinkedHarness,
		MTime: lastActivity(rd, root, recorded), Recorded: recorded,
	}, p.opt)
	p.sum.Found++
	p.sum.record(transcripts.Session{Path: label}, out, err, p.opt.DryRun)
	p.score(ctx, root, err)
	return nil
}

// otelOwned reports whether OTel already owns the usage of the session: a second source would
// add nothing, so its messages are not fetched. A session that only has OTel events, without a
// session row of OTel, is read: its events may name no repo, and then this row is the one a later
// OTel pass takes over. The key is the one session() stores.
func (p avPass) otelOwned(ctx context.Context, root agentsview.Session) (owned bool, err error) {
	harness := strings.ToLower(strings.TrimSpace(root.Agent))
	err = telemetry.InTransaction(ctx, p.st.DB, func(tx *telemetry.Tx) (err error) {
		owned, err = tx.SessionOwnedBySource(ctx, harness, cmp.Or(root.SourceSessionID, root.ID), otelSource)
		return err
	})
	return owned, err
}

// avReading reads the messages of root and its children and turns them into one reading.
func avReading(ctx context.Context, c agentsview.Client, root agentsview.Session, children []agentsview.Session) (reading.Reading, error) {
	own, err := c.Messages(ctx, root.ID)
	if err != nil {
		return reading.Reading{}, err
	}
	kids := map[string][]agentsview.Message{}
	for _, k := range children {
		if kids[k.ID], err = c.Messages(ctx, k.ID); err != nil {
			return reading.Reading{}, err
		}
	}
	return collect.ReadingFromAgentsview(root, own, kids), nil
}

// agentsviewAnswers reports whether state is one of a pass in which agentsview answered.
func agentsviewAnswers(state string) bool {
	return state == stateOK || state == stateNoCodexSource
}

// lastActivity is the mtime of an agentsview session: its last message, else its end, else its
// start, else the moment of reading. It is never zero, so --since-last can skip and close it.
func lastActivity(rd reading.Reading, root agentsview.Session, recorded time.Time) time.Time {
	for _, t := range []time.Time{rd.Ended, root.EndedAt, root.StartedAt} {
		if !t.IsZero() {
			return t
		}
	}
	return recorded
}

// codexStatus is the state of a pass that read agentsview: no_codex_source when agentsview
// listed no Codex session in the window (on the whole host) while lighthouse recorded a review
// by Codex in it; else ok. agentsview does not say which sources it reads, so this is the proof.
func codexStatus(ctx context.Context, db *sql.DB, window []agentsview.Session, since time.Time) telemetry.SourceStatus {
	for _, s := range window {
		if strings.EqualFold(s.Agent, "codex") {
			return telemetry.SourceStatus{State: stateOK}
		}
	}
	var reviewed bool
	err := db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM review_runs r,
			json_each(CASE WHEN json_valid(r.reviewers) THEN r.reviewers ELSE '[]' END) j
		WHERE j.value = 'codex' AND r.ran_at >= ?)`, since.UTC().Format(time.RFC3339)).Scan(&reviewed)
	switch {
	case err != nil:
		return telemetry.SourceStatus{State: stateOK, Detail: "codex reviews not checked: " + err.Error()}
	case reviewed:
		return telemetry.SourceStatus{State: stateNoCodexSource, Detail: "a codex review in the window, no codex session"}
	}
	return telemetry.SourceStatus{State: stateOK}
}

// statusLine is the line of the source status in the collect output.
func statusLine(s telemetry.SourceStatus) string { return sourceLine(agentsviewSource, s) }

// sourceLine is the line of the status of source in the collect output.
func sourceLine(source string, s telemetry.SourceStatus) string {
	line := source + ": " + s.State
	if r := telemetry.SourceReason(s.State); r != "" {
		line += " (" + r + ")"
	}
	if s.Detail != "" {
		line += ": " + s.Detail
	}
	return line
}
