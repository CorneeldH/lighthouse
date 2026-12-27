package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/dispatch"
	"github.com/CorneeldH/lighthouse/internal/flock"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/issuestate"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/runs"
	"github.com/CorneeldH/lighthouse/internal/store"
	tri "github.com/CorneeldH/lighthouse/internal/triage"
)

// judgeFunc runs one judgment in dir with prompt on stdin and cfg, and returns claude's stdout.
type judgeFunc func(ctx context.Context, dir, prompt string, cfg judgeConfig) ([]byte, error)

// brake reports whether the round may go on; reason says why not ("usage: not measured").
type brake interface {
	Check() (reason string, open bool)
}

// triageEnv is what a triage round reads from the machine: that of tick, the judgment, the
// brake and the plugin list the skill catalog reads.
type triageEnv struct {
	tickEnv               // Getenv, HostToml, ForgeURL, Now
	Judge       judgeFunc // nil is execJudge with triageSpec
	Brake       brake     // required
	PluginsFile string    // "" is $HOME/.claude/plugins/installed_plugins.json
	// SettingsFile is the user's settings file the judgment takes env and modelSettings from;
	// "" is judgeSettingsPath(Getenv).
	SettingsFile string
	// JudgeDesign judges point design at gate 4c; nil is the design judge of host.toml, as in tick.
	JudgeDesign func(context.Context, dispatch.DesignInput) (dispatch.DesignVerdict, error)
}

// issueRef is one --issue: an issue of a repo, by slug and number.
type issueRef struct {
	Repo   string
	Number int
}

// triageOpts are the flags of a round.
type triageOpts struct {
	DryRun bool
	Issues []issueRef // only with DryRun
	JSON   bool       // write a triageDoc to out; the dry-run route lines go into it
}

// parseIssueRef reads "<owner>/<name>#<number>".
func parseIssueRef(s string) (issueRef, error) {
	repo, num, hash := strings.Cut(s, "#")
	owner, name, slash := strings.Cut(repo, "/")
	n, err := strconv.Atoi(num)
	if !hash || !slash || owner == "" || name == "" || err != nil || n <= 0 {
		return issueRef{}, fmt.Errorf("--issue %q is not <owner>/<name>#<number>", s)
	}
	return issueRef{Repo: repo, Number: n}, nil
}

// The reasons a round stops before it starts, on errOut and in the triageDoc.
const (
	triageBusy   = "previous triage still running"
	triageNoRepo = "no repo with [controller.triage]"
)

// triage runs one round over the repos of host.toml [dispatch] that have [controller.triage]:
// per repo it gathers the candidates, judges each, rechecks it and applies the outcome. Its
// errors are *exitError: 1 when the round was skipped (no repo, the brake at the start, a held
// triage.lock), 2 for any failure. A failure on one repo or issue is a line on errOut, and the
// round goes on; it then ends with 2. With opts.JSON it writes a triageDoc to out, see
// writeTriageDoc.
func triage(ctx context.Context, env triageEnv, opts triageOpts, dbPath string, out, errOut io.Writer) error {
	doc := newTriageDoc(opts.DryRun)
	err := runTriage(ctx, env, opts, dbPath, out, errOut, doc)
	return writeTriageDoc(out, opts.JSON, doc, err)
}

// runTriage is the round of triage; doc gathers what it did.
func runTriage(ctx context.Context, env triageEnv, opts triageOpts, dbPath string, out, errOut io.Writer, doc *triageDoc) error {
	if len(opts.Issues) > 0 && !opts.DryRun {
		return &exitError{code: 2, err: errors.New("--issue requires --dry-run")}
	}
	if env.Brake == nil {
		return &exitError{code: 2, err: errors.New("triage: no brake")}
	}
	lock, err := triageLock(env.Getenv)
	if errors.Is(err, flock.ErrHeld) {
		_, _ = fmt.Fprintln(errOut, "lighthouse: "+triageBusy)
		doc.Stopped = triageBusy
		return &exitError{code: 1}
	}
	if err != nil {
		return &exitError{code: 2, err: err}
	}
	defer func() { _ = lock.Close() }()

	cfg, err := hostconfig.LoadDispatch(env.HostToml)
	if err != nil {
		return &exitError{code: 2, err: err}
	}
	loaded, err := openTriageForges(ctx, env, opts, repoconfig.LoadAll(cfg.Repos))
	if err != nil {
		return &exitError{code: 2, err: fmt.Errorf("triage: %w", err)}
	}
	repos, failed := selectTriageRepos(loaded, opts, errOut, doc)
	if len(repos) == 0 {
		if failed {
			return &exitError{code: 2}
		}
		_, _ = fmt.Fprintln(errOut, "lighthouse: "+triageNoRepo)
		doc.Stopped = triageNoRepo
		return &exitError{code: 1}
	}
	if reason, open := env.Brake.Check(); !open {
		_, _ = fmt.Fprintf(errOut, "lighthouse: triage skipped: %s\n", reason)
		doc.Stopped = reason
		return &exitError{code: 1}
	}

	if dbPath == "" {
		if dbPath, err = store.DefaultPath(); err != nil {
			return &exitError{code: 2, err: err}
		}
	}
	st, err := store.OpenShared(ctx, dbPath)
	if err != nil {
		return &exitError{code: 2, err: err}
	}
	defer func() { _ = st.Close() }()

	r := newRound(env, opts, cfg, st, out, errOut, doc)
	for _, e := range repos {
		if r.repo(ctx, e.path, e.repo, e.rf) {
			failed = true
		}
		if r.stopped {
			break
		}
	}
	if failed {
		return &exitError{code: 2}
	}
	return nil
}

// newRound makes the round; without a Judge in env it runs the judge command of triageSpec, and
// without a JudgeDesign the design judge of cfg.
func newRound(env triageEnv, opts triageOpts, cfg hostconfig.Dispatch, st *store.Store, out, errOut io.Writer, doc *triageDoc) *round {
	r := &round{env: env, opts: opts, cfg: cfg, db: st, out: out, errOut: errOut, doc: doc}
	if r.env.Judge == nil {
		r.env.Judge = func(ctx context.Context, dir, prompt string, cfg judgeConfig) ([]byte, error) {
			return execJudge(ctx, dir, prompt, cfg, triageSpec)
		}
	}
	if r.env.JudgeDesign == nil {
		r.env.JudgeDesign = r.env.lazyDesignJudge(cfg.JudgeOf(decision.PointDesign))
	}
	return r
}

// selectTriageRepos keeps the enabled repos of loaded. A repo that did not load, or whose forge
// did not open, is a skip line; so is an --issue that names no enabled repo. Both set failed,
// and each is a skipped repo in doc.
func selectTriageRepos(loaded []triageRepo, opts triageOpts, errOut io.Writer, doc *triageDoc) (repos []triageRepo, failed bool) {
	for _, l := range loaded {
		if l.err != nil {
			failed = true
			_, _ = fmt.Fprintf(errOut, "lighthouse: skip %s: %s\n", l.path, oneLine(l.err))
			doc.skip(l.repo.Slug, l.path, l.err)
			continue
		}
		if l.enabled {
			repos = append(repos, l)
		}
	}
	for _, ref := range opts.Issues {
		// An enabled repo whose forge failed to open is there: it got its skip line above.
		if !slices.ContainsFunc(loaded, func(e triageRepo) bool { return e.enabled && e.repo.Slug == ref.Repo }) {
			failed = true
			err := fmt.Errorf("no repo %s with [controller.triage] in [dispatch] repos", ref.Repo)
			_, _ = fmt.Fprintf(errOut, "lighthouse: triage %s#%d: %s\n", ref.Repo, ref.Number, err)
			doc.skip(ref.Repo, "", err)
		}
	}
	return repos, failed
}

// triageRepo is a repo of [dispatch] repos in a round: enabled when it has [controller.triage]
// and, under --issue, is named by one; err is why it is skipped.
type triageRepo struct {
	path    string
	repo    repoconfig.Repo
	enabled bool
	rf      repoForge
	err     error
}

// openTriageForges opens, without output, the forge of each enabled repo in loaded; a repo
// that did not load, or has no forge, carries its error. When no enabled repo gets a forge it
// returns the first token error, and when no repo is enabled, a GitHub token must still be
// set, as in tick.
func openTriageForges(ctx context.Context, env triageEnv, opts triageOpts, loaded []repoconfig.Loaded) ([]triageRepo, error) {
	o := newForgeOpener(env.Getenv, env.ForgeURL)
	out := make([]triageRepo, len(loaded))
	var tally openTally
	for i, l := range loaded {
		out[i] = triageRepo{path: l.Path, repo: l.Repo, err: l.Err}
		repo := l.Repo
		if l.Err != nil || repo.Triage == nil {
			continue
		}
		if len(opts.Issues) > 0 && !slices.ContainsFunc(opts.Issues, func(r issueRef) bool { return r.Repo == repo.Slug }) {
			continue
		}
		out[i].enabled = true
		out[i].rf, out[i].err = o.forRepo(ctx, repo)
		tally.add(out[i].err)
	}
	if err := tally.err(env.Getenv); err != nil {
		return nil, err
	}
	return out, nil
}

// triageLock takes triage.lock in $XDG_RUNTIME_DIR/lighthouse, beside tick.lock.
func triageLock(getenv func(string) string) (*os.File, error) {
	runtime := getenv("XDG_RUNTIME_DIR")
	if runtime == "" {
		return nil, errors.New("triage: XDG_RUNTIME_DIR is not set: cannot take triage.lock")
	}
	if !filepath.IsAbs(runtime) {
		return nil, errors.New("triage: XDG_RUNTIME_DIR is not an absolute path: cannot take triage.lock")
	}
	dir := filepath.Join(runtime, "lighthouse")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("triage: %w", err)
	}
	return flock.TryLock(filepath.Join(dir, "triage.lock"))
}

// round is one triage round over the enabled repos.
type round struct {
	env         triageEnv
	opts        triageOpts
	cfg         hostconfig.Dispatch
	db          *store.Store
	out, errOut io.Writer
	doc         *triageDoc
	stopped     bool // the brake closed: no repo goes on
}

// counts are the numbers of the summary line of one repo.
type counts struct {
	candidates, judgments, forwarded, design, other, invalid, work, skipped, errors int
}

// repo triages one repo and writes its summary line; failed reports a skipped repo or an
// issue that failed. Every judgment of the repo runs in one export of origin/<default_branch>
// with one judge config; the export is removed when repo returns, also after an error or the
// brake.
func (r *round) repo(ctx context.Context, path string, repo repoconfig.Repo, rf repoForge) (failed bool) {
	skip := func(err error) bool {
		_, _ = fmt.Fprintf(r.errOut, "lighthouse: skip %s: %s\n", path, oneLine(err))
		r.doc.skip(repo.Slug, path, err)
		return true
	}
	g, err := r.prepare(ctx, path, repo, rf)
	if err != nil {
		return skip(err)
	}
	if g.judge, err = loadJudgeConfig(r.settingsFile()); err != nil {
		return skip(err)
	}
	ref := "origin/" + repo.DefaultBranch
	export, remove, err := exportTree(ctx, repo.Dir, ref)
	if err != nil {
		return skip(err)
	}
	defer remove()
	if err := tri.CheckRouteSkill(export); err != nil {
		return skip(fmt.Errorf("%s: %w", ref, err))
	}
	catalog, warning, err := tri.Catalog(export, repo.Dir, r.pluginsFile())
	if err != nil {
		return skip(err)
	}
	g.export = export
	if warning != "" {
		_, _ = fmt.Fprintf(r.errOut, "lighthouse: warning: %s: %s\n", repo.Slug, warning)
	}
	var n counts
	cands := r.candidates(ctx, g, &n)
	if err := setPrioWeights(ctx, g, cands); err != nil {
		return skip(err)
	}
	tri.Sort(cands)
	jc := tri.Context{Language: repo.Language, Labels: repo.Labels, Catalog: catalog}
	for _, f := range cands {
		if n.forwarded >= repo.Triage.MaxForwarded || !r.issue(ctx, g, f, jc, &n) {
			break
		}
	}
	_, _ = fmt.Fprintf(r.errOut, "lighthouse: triage %s: candidates %d, judgments %d, forwarded %d, design %d, other %d, invalid %d, running work %d, skipped %d, errors %d\n",
		repo.Slug, n.candidates, n.judgments, n.forwarded, n.design, n.other, n.invalid, n.work, n.skipped, n.errors)
	r.doc.triaged(repo.Slug, path, n)
	return n.errors > 0
}

// setPrioWeights sets the PrioWeight of every candidate, the weight the tick uses. The blockers
// come from the board items the gather already read: no extra read. Without candidates it reads
// nothing; a failing PrioInputs skips the repo, never a weight of 0.
func setPrioWeights(ctx context.Context, g *repoGather, cands []tri.Facts) error {
	if len(cands) == 0 {
		return nil
	}
	in, err := g.c.PrioInputs(ctx)
	if err != nil {
		return fmt.Errorf("prio inputs: %w", err)
	}
	board := make([]forge.BoardItem, 0, len(g.board))
	for _, it := range g.board {
		board = append(board, it)
	}
	weights := dispatch.Weights(in, dispatch.BlockerGraph(board, g.repo.Slug), dispatch.ExternalIssues(board, g.repo.Slug, g.repo.Labels))
	for i := range cands {
		cands[i].PrioWeight = weights[cands[i].Number]
	}
	return nil
}

func (r *round) pluginsFile() string {
	if r.env.PluginsFile != "" {
		return r.env.PluginsFile
	}
	return filepath.Join(r.env.Getenv("HOME"), ".claude", "plugins", "installed_plugins.json")
}

func (r *round) settingsFile() string {
	if r.env.SettingsFile != "" {
		return r.env.SettingsFile
	}
	return judgeSettingsPath(r.env.Getenv)
}

// prepare checks the conditions of a repo (steps 1 and 2) and reads its lists (steps 3 and 4).
// Under --dry-run only [controller], the usage guard and answer_permissions are a warning
// line (decision 7): an error in [controller.triage], the board or its To do option still skips.
func (r *round) prepare(ctx context.Context, path string, repo repoconfig.Repo, rf repoForge) (*repoGather, error) {
	if repo.TriageErr != nil {
		return nil, repo.TriageErr
	}
	if err := repoconfig.Triageable(repo); err != nil {
		if !r.opts.DryRun {
			return nil, err
		}
		if err := boardReady(repo); err != nil {
			return nil, err
		}
		_, _ = fmt.Fprintf(r.errOut, "lighthouse: warning: %s: %s\n", path, oneLine(err))
	}
	c := rf.Forge
	login, err := rf.who()
	if err != nil {
		return nil, err
	}
	g := &repoGather{repo: repo, c: c, db: r.db.DB, login: login,
		trust: dispatch.NewTrust(c, r.cfg.AnswerPermissions), now: r.env.now()}
	if repo.Triage.WaitForNight {
		ok, err := g.trust.Trusted(ctx, login)
		if err != nil {
			return nil, err
		}
		if !ok {
			err := fmt.Errorf("wait_for_night: the token login %s has no role in [dispatch] answer_permissions, so the tick would not read the night handoff", login)
			if !r.opts.DryRun {
				return nil, err
			}
			_, _ = fmt.Fprintf(r.errOut, "lighthouse: warning: %s: %s\n", path, err)
		}
	}
	if err := readRepo(ctx, g); err != nil {
		return nil, err
	}
	return g, nil
}

// boardReady is what --dry-run still demands: a board the candidate filter can read, with the
// To do option. Label mode has no board and demands nothing.
func boardReady(repo repoconfig.Repo) error {
	if repo.LabelStatus() {
		return nil
	}
	b := repo.Board
	github := repo.Kind != "gitlab" // a GitLab board has no project or field IDs
	switch {
	case b == nil:
		return errors.New("missing [forge.board]")
	case github && b.ProjectID == "":
		return errors.New("forge.board.project_id is empty")
	case github && b.StatusFieldID == "":
		return errors.New("forge.board.status_field_id is empty")
	case b.StatusOptions["To do"] == "":
		return errors.New("missing forge.board.status_options.To do")
	}
	return nil
}

// candidates gathers the facts of the issues that pass the candidate filter, or of the
// --issue issues of the repo. An issue the cheap rules (state, milestone, status) already
// reject is not read further. Running work and gather failures get their line.
func (r *round) candidates(ctx context.Context, g *repoGather, n *counts) []tri.Facts {
	slug := g.repo.Slug
	issues := r.candidateIssues(ctx, g, n)
	var out []tri.Facts
	item := func(n int) (forge.BoardItem, bool, error) { return g.boardItem(ctx, n) }
	work := func() (workLists, error) { return g.work, nil }
	for _, is := range issues {
		f, err := g.gatherFacts(ctx, is, item, work, true)
		if err != nil {
			r.issueError(slug, is.Number, "gather", err, n)
			continue
		}
		if len(r.opts.Issues) == 0 && !r.passesFilter(g, f, n) {
			continue
		}
		n.candidates++
		out = append(out, f)
	}
	return out
}

// candidateIssues are the issues to gather: the --issue issues of the repo, or the open issues
// that the cheap rules (milestone, status) do not reject.
func (r *round) candidateIssues(ctx context.Context, g *repoGather, n *counts) []forge.Issue {
	slug := g.repo.Slug
	var issues []forge.Issue
	if len(r.opts.Issues) > 0 {
		for _, ref := range r.opts.Issues {
			if ref.Repo != slug {
				continue
			}
			is, err := g.c.Issue(ctx, ref.Number)
			if err != nil {
				r.issueError(slug, ref.Number, "gather", err, n)
				continue
			}
			issues = append(issues, is)
		}
		return issues
	}
	for _, is := range g.open {
		pre := tri.Facts{State: is.State, Milestone: is.Milestone}
		if it, ok := g.board[is.Number]; ok {
			pre.Status, _ = g.boardFields(it)
		}
		if s := tri.Candidate(pre, *g.repo.Triage, g.repo.Labels); s == tri.SkipMilestone || s == tri.SkipStatus {
			continue
		}
		issues = append(issues, is)
	}
	return issues
}

// passesFilter applies the candidate rules to the gathered facts of f; running work and an
// archived board item get their line and count.
func (r *round) passesFilter(g *repoGather, f tri.Facts, n *counts) bool {
	slug := g.repo.Slug
	switch tri.Candidate(f, *g.repo.Triage, g.repo.Labels) {
	case tri.SkipNone:
		return true
	case tri.SkipWork:
		n.work++
		_, _ = fmt.Fprintf(r.errOut, "lighthouse: triage %s#%d: running work: %s\n", slug, f.Number, strings.Join(f.Work, ", "))
	case tri.SkipArchived:
		n.skipped++
		_, _ = fmt.Fprintf(r.errOut, "lighthouse: triage %s#%d: archived board item, skipped\n", slug, f.Number)
	}
	return false
}

func (r *round) issueError(slug string, number int, step string, err error, n *counts) {
	n.errors++
	_, _ = fmt.Fprintf(r.errOut, "lighthouse: triage %s#%d: %s: %s\n", slug, number, step, oneLine(err))
}

// issue judges candidate f and applies the outcome. It returns false when the brake closed: then
// the whole round stops. Once max_judgments is spent it judges no more, but returns true, so an
// invariant issue later in the list still gets its comment.
func (r *round) issue(ctx context.Context, g *repoGather, f tri.Facts, jc tri.Context, n *counts) bool {
	repo, slug := g.repo, g.repo.Slug
	l := repo.Labels
	devs := tri.Invariant(f.Labels, l)
	var g0 *tri.Gate0
	if fixed, ok := tri.FixedGate0(f, l); ok {
		g0 = &fixed
	}
	var j *tri.Judgment
	if len(devs) == 0 {
		// Decision 1: a broken invariant costs no judgment, so only a judgment meets the limit and the brake.
		if n.judgments >= repo.Triage.MaxJudgments {
			return true
		}
		if reason, open := r.env.Brake.Check(); !open {
			_, _ = fmt.Fprintf(r.errOut, "lighthouse: triage stopped: %s\n", reason)
			r.stopped, r.doc.Stopped = true, reason
			return false
		}
		jc.Gate0 = g0
		n.judgments++
		envelope, err := r.env.Judge(ctx, g.export, tri.Prompt(f, jc), g.judge)
		if errors.Is(err, context.DeadlineExceeded) && ctx.Err() == nil {
			// The spec counts a timeout as an invalid judgment.
			n.invalid++
			_, _ = fmt.Fprintf(r.errOut, "lighthouse: triage %s#%d: invalid judgment: %s\n", slug, f.Number, oneLine(err))
			return true
		}
		if err != nil {
			r.issueError(slug, f.Number, "judge", err, n)
			return true
		}
		valid, err := tri.Validate(envelope, f, jc)
		if err != nil {
			n.invalid++
			_, _ = fmt.Fprintf(r.errOut, "lighthouse: triage %s#%d: invalid judgment: %s\n", slug, f.Number,
				strings.TrimPrefix(oneLine(err), "invalid judgment: "))
			return true
		}
		for _, note := range valid.Notes {
			_, _ = fmt.Fprintf(r.errOut, "lighthouse: triage %s#%d: %s\n", slug, f.Number, note)
		}
		j = &valid
	}
	target, err := r.target(ctx, g, f, devs, g0, j)
	if err != nil {
		r.issueError(slug, f.Number, "runs", err, n)
		return true
	}
	o := tri.Choose(f, devs, g0, j, l, target)
	if r.opts.DryRun {
		r.route(slug, f.Number, j)
		n.count(o)
		return true
	}
	commented, step, err := r.apply(ctx, g, f, o, target)
	if commented {
		r.storeEstimate(ctx, slug, f.Number, j)
	}
	if err != nil {
		if step == "" {
			n.skipped++
			_, _ = fmt.Fprintf(r.errOut, "lighthouse: triage %s#%d: changed since gather, skipped\n", slug, f.Number)
		} else {
			r.issueError(slug, f.Number, step, err, n)
		}
		return true
	}
	n.count(o)
	return true
}

// storeEstimate keeps the estimate of judgment j, whose comment was placed, as the next
// version of the issue. A failure is a line on errOut and nothing more: the issue stays a
// success.
func (r *round) storeEstimate(ctx context.Context, slug string, number int, j *tri.Judgment) {
	if j == nil {
		return
	}
	if _, err := tri.RecordEstimate(ctx, r.db.DB, slug, number, j.Estimate, r.env.now()); err != nil {
		_, _ = fmt.Fprintf(r.errOut, "lighthouse: triage %s#%d: estimate: %s\n", slug, number, oneLine(err))
	}
}

// route writes the dry-run route line of issue number of slug, judged j (nil for a broken
// invariant): to out, or with --json into the document.
func (r *round) route(slug string, number int, j *tri.Judgment) {
	switch {
	case r.opts.JSON:
		d := triageIssueDoc{Repo: slug, Issue: number, Invariant: j == nil}
		if j != nil {
			d.Route = j.RouteLine
		}
		r.doc.Issues = append(r.doc.Issues, d)
	case j == nil:
		_, _ = fmt.Fprintf(r.out, "%s #%d invariant\n", slug, number)
	default:
		_, _ = fmt.Fprintf(r.out, "%s %s\n", slug, j.RouteLine)
	}
}

// openRunIssues are the issues of the repo with an open run, read fresh for the forwarding of
// a blocked issue whose blocker is at work.
func openRunIssues(ctx context.Context, g *repoGather) (map[int]bool, error) {
	open, err := runs.Open(ctx, g.db, g.repo.Slug)
	if err != nil {
		return nil, err
	}
	ids := make(map[int]bool, len(open))
	for _, o := range open {
		ids[o.Issue] = true
	}
	return ids, nil
}

// parkedIssues are the issues of the repo on Controller that carry the blocked_issue label of l,
// from the board read of the round: a tick parked them, so no run works on them.
func parkedIssues(g *repoGather, l repoconfig.Labels) map[int]bool {
	parked := map[int]bool{}
	for n, it := range g.board {
		if it.EffectiveStatus() == config.ControllerStatusOption && slices.Contains(it.Labels, l.BlockedIssue) {
			parked[n] = true
		}
	}
	return parked
}

// errChanged is the recheck finding a change: apply then writes nothing.
var errChanged = errors.New("changed since gather")

// errBlocked is the status gate refusing a forward: the issue has an active blocker, so apply
// writes nothing.
var errBlocked = errors.New("active blocker")

// apply rechecks issue f and writes outcome o: the 🤖 Decision of a headless gate 4c, the comment,
// the handoff, the label of o (when it has one), and for an issue that goes to Controller (a
// forward or a headless gate 4c) the board item and the Controller status, in that order (spec "Volgorde per issue").
// commented reports that the comment was placed, also when a later step failed; step names the
// step that failed, and is "" for errChanged.
func (r *round) apply(ctx context.Context, g *repoGather, f tri.Facts, o tri.Outcome, t tri.Target) (commented bool, step string, err error) {
	// The gate comes first: a forward past an active blocker writes neither comment nor handoff.
	if err := forwardGate(f, o, t); err != nil {
		return false, "blocked", err
	}
	after, err := g.recheck(ctx, f.Number)
	if err != nil {
		return false, "gather", err
	}
	if tri.Changed(f, after) {
		return false, "", errChanged
	}
	if step, err := postOutcome(ctx, g, f.Number, o); err != nil {
		return step == "handoff", step, err
	}
	if o.Label != "" {
		if _, err := issuestate.Apply(ctx, g.c, f.Number, o.Label, g.repo.Labels); err != nil {
			return true, "label", err
		}
	}
	if !tri.ToController(o) {
		return true, "", nil
	}
	item := forge.BoardItem{ItemID: after.ItemID, Repo: g.repo.Slug, Issue: f.Number}
	if item.ItemID == "" {
		if item, err = g.c.AddToBoard(ctx, f.Number); err != nil {
			return true, "board", err
		}
	}
	if err := g.c.SetStatus(ctx, item, "Controller"); err != nil {
		return true, "status", err
	}
	return true, "", nil
}

// forwardGate is the status gate for outcome o of issue f: nil unless o moves the issue to
// Controller (tri.ToController) past an active blocker the exception of #1004 does not cover.
func forwardGate(f tri.Facts, o tri.Outcome, t tri.Target) error {
	if !tri.ToController(o) {
		return nil
	}
	if ok, active := issuestate.MayActivate(f.Blockers, t.SoleActive); !ok {
		return fmt.Errorf("%w: %s", errBlocked, blockerRefs(active))
	}
	return nil
}

// postOutcome posts the comments of o on issue n in their order: the 🤖 Decision (when there is
// one) before everything it allows, the triage comment, the handoff (when there is one). step
// names the comment that failed.
func postOutcome(ctx context.Context, g *repoGather, n int, o tri.Outcome) (step string, err error) {
	for _, c := range []struct{ step, body string }{{"decision", o.Decision}, {"comment", o.Comment}, {"handoff", o.Handoff}} {
		if c.body == "" {
			continue
		}
		if _, err := g.c.CreateComment(ctx, n, c.body); err != nil {
			return c.step, err
		}
	}
	return "", nil
}

// blockerRefs lists the blockers as "#5, #6" for a refusal message.
func blockerRefs(bs []forge.Blocker) string {
	refs := make([]string, len(bs))
	for i, b := range bs {
		refs[i] = "#" + strconv.Itoa(b.Issue)
	}
	return strings.Join(refs, ", ")
}

// count adds an applied outcome to the summary. Every outcome that goes to Controller counts as
// forwarded, a headless gate 4c among them, so max_forwarded caps it too.
func (n *counts) count(o tri.Outcome) {
	switch {
	case tri.ToController(o):
		n.forwarded++
	case o.Row == tri.RowDesign:
		n.design++
	default:
		n.other++
	}
}

// newTriageCommand is `lighthouse triage`. env builds the environment at the start of the run;
// its error is exit code 2. A panic in the round is exit code 2 too, with a line naming it, and
// so is a flag or argument error: the host unit counts 1 as success, so a typo must not pass.
func newTriageCommand(env func() (triageEnv, error)) *cobra.Command {
	var (
		opts   triageOpts
		issues []string
		dbPath string
	)
	cmd := &cobra.Command{
		Use:   "triage",
		Short: "Judge the open issues of the repos with [controller.triage]",
		Long: "Judge the open issues of the repos in host.toml [dispatch] repos that have\n" +
			"[controller.triage]: per candidate one claude judgment, then the comment, the marker and,\n" +
			"for a clear recommendation, the move to Controller. The pause flag and the usage window\n" +
			"close the round like they close a tick.\n\n" +
			"Exit: 0 the round ran | 1 skipped (no repo, the brake, a round still running) | 2 wrong usage, a failure or a panic.",
		Example: "  lighthouse triage --dry-run --issue CorneeldH/lighthouse#114",
		Args: func(cmd *cobra.Command, args []string) error {
			if err := cobra.NoArgs(cmd, args); err != nil {
				return &exitError{code: 2, err: err}
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, _ []string) (err error) {
			defer func() {
				if r := recover(); r != nil {
					err = &exitError{code: 2, err: fmt.Errorf("triage panicked: %v", r)}
				}
			}()
			for _, s := range issues {
				ref, perr := parseIssueRef(s)
				if perr != nil {
					return &exitError{code: 2, err: perr}
				}
				opts.Issues = append(opts.Issues, ref)
			}
			e, eerr := env()
			if eerr != nil {
				return &exitError{code: 2, err: eerr}
			}
			return triage(cmd.Context(), e, opts, dbPath, cmd.OutOrStdout(), cmd.ErrOrStderr())
		},
	}
	cmd.SetFlagErrorFunc(func(_ *cobra.Command, err error) error {
		return &exitError{code: 2, err: err}
	})
	cmd.Flags().BoolVar(&opts.DryRun, "dry-run", false, "judge, but write nothing; the route lines go to stdout")
	cmd.Flags().BoolVar(&opts.JSON, "json", false, "write the result as one JSON document on stdout; with --dry-run it holds the route lines")
	cmd.Flags().StringArrayVar(&issues, "issue", nil, "judge only this issue, <owner>/<name>#<number> (repeatable, needs --dry-run)")
	cmd.Flags().StringVar(&dbPath, "db", "", "path of the SQLite database (default: the lighthouse data directory)")
	return cmd
}
