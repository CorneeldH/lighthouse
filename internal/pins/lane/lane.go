package lane

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/pins"
)

// Env is what one lane run needs.
type Env struct {
	// Root is a checkout of origin's default-branch head: lighthouse.toml and pack/ are read
	// here, and MergeSource reads its "ours" from here.
	Root     string
	Git      pins.GitSource
	Releases forge.ReleaseReader
	// Forge is the repository the lane writes its issues and draft PRs to. Run never merges.
	Forge forge.Forge
	// BotLogin is the login the lane writes as ([ci] bot_login). Only items it authored count as
	// lane items: the repository is public, so anyone can open an issue carrying a pin marker.
	// "" trusts every author.
	BotLogin string
	// Log gets one line per pin; nil discards.
	Log io.Writer
}

// Run measures every pin upstream and writes what the outcome asks: a draft PR for a skill or
// file pin whose merge is clean, a conflict issue when it is not (or when it reaches
// .github/workflows/), a draft PR that raises the version of a plugin or tool pin, and an error
// issue for a pin that cannot be measured, merged or branched. Decide keeps one open item per pin per track. A failing pin does
// not stop the others; Run returns their errors joined, each naming its pin, and an error-track
// pin counts as failed even when its issue was written.
func Run(ctx context.Context, env Env) error {
	if env.Forge == nil {
		return errors.New("lane: no forge")
	}
	if env.Log == nil {
		env.Log = io.Discard
	}
	r := &runner{env: env, sources: map[string]pins.SourcePin{}, tools: map[string]pins.Pin{}}
	// Check reports a SOURCES.toml or lighthouse.toml that does not load as an error pin of its
	// own, so these lookups only need what did load.
	if srcs, err := pins.FindSourcePins(env.Root); err == nil {
		for _, sp := range srcs {
			r.sources[sp.Key] = sp
		}
	}
	if tps, err := pins.LoadPins(filepath.Join(env.Root, "lighthouse.toml")); err == nil {
		for _, p := range tps {
			r.tools[p.Name] = p
		}
	}
	rs := pins.Check(ctx, pins.Env{Root: env.Root, Git: env.Git, Releases: env.Releases},
		pins.CheckOptions{Upstream: true})
	var errs []error
	for _, pr := range rs {
		if err := r.pin(ctx, pr); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

type runner struct {
	env     Env
	sources map[string]pins.SourcePin
	tools   map[string]pins.Pin
	base    string // origin's default branch, once asked
}

// pin handles one measured pin.
func (r *runner) pin(ctx context.Context, pr pins.PinResult) error {
	res := pr.Upstream
	if res == nil {
		return nil
	}
	key := pr.Key
	switch res.Status {
	case pins.StatusCurrent:
		return r.apply(ctx, key, Outcome{Target: res.Target, Measurable: true}, ItemContent{}, "current")
	case pins.StatusError:
		return r.fail(ctx, key, res.Detail)
	case pins.StatusBehind:
		if sp, ok := r.sources[key]; ok {
			return r.source(ctx, sp)
		}
		if p, ok := r.tools[key]; ok {
			return r.release(ctx, p, *res)
		}
		return r.fail(ctx, key, "behind upstream, but the lane knows no pin "+key)
	default:
		return r.fail(ctx, key, fmt.Sprintf("unexpected upstream status %q", res.Status))
	}
}

// fail puts the pin on the error track and returns its error, so the run ends red as well.
func (r *runner) fail(ctx context.Context, key, detail string) error {
	content := ItemContent{
		Title: "pins: " + key + " is niet te meten",
		Body:  RenderErrorBody(Marker(key, KindError, ""), key, detail),
	}
	err := fmt.Errorf("pin %s: %s", key, detail)
	return errors.Join(err, r.apply(ctx, key, Outcome{Target: detail}, content, "error"))
}

// release raises a plugin or tool pin that is behind: a draft PR on pins/<name> that sets its
// version in lighthouse.toml, pushed only when Decide asks for a new or updated PR. A branch that
// cannot be made (also one that reaches .github/workflows/) is an error issue. Decide closes a
// behind issue an earlier lane version left, naming the PR. A pin with integration_check then
// gets its check issue next to the open PR (checkTrack).
func (r *runner) release(ctx context.Context, p pins.Pin, res pins.Result) error {
	found, err := r.find(ctx, p.Name)
	if err != nil {
		return err
	}
	var checkFound []forge.Item
	if p.IntegrationCheck {
		if checkFound, err = r.findCheck(ctx, p.Name); err != nil {
			return err
		}
	}
	issueNr := openCheckIssue(p.Name, checkFound)
	step := r.releasePR(ctx, p, res, found, issueNr)
	if !p.IntegrationCheck {
		return step.err
	}
	return errors.Join(step.err, r.checkTrack(ctx, p, res, found, checkFound, issueNr, step))
}

// prStep is what the PR step of release left for the check track.
type prStep struct {
	err     error
	created *forge.Item // the PR this run created, if any
	// held is set when the open PR stays as it was although Decide asked to update it (foreign
	// commits on its branch, or a branch that could not be made): its body is not written, and
	// its check issue follows the PR's own target.
	held bool
	// body is the PR body this run wrote, "" when it wrote none.
	body string
}

// releasePR applies the PR actions of a tool pin; the PR body refers to check issue issueNr.
func (r *runner) releasePR(ctx context.Context, p pins.Pin, res pins.Result, found []forge.Item, issueNr int) prStep {
	out := Outcome{Kind: KindPR, Target: res.Target, Measurable: true}
	actions := Decide(p.Name, out, found)
	if !writesPR(actions) {
		return prStep{err: r.applyActions(ctx, p.Name, actions, ItemContent{}, "pr")}
	}
	if done, err := r.leaveForeign(ctx, p.Name, actions); done {
		return prStep{err: err, held: true}
	}
	branch, err := PrepareToolBranch(ctx, r.env.Root, p, res.Target)
	if err != nil {
		// Most causes recur every week (a lighthouse.toml the lane cannot edit, a ruleset that
		// refuses pins/*, a change that reaches the workflows): a red run alone goes unseen.
		return prStep{err: r.fail(ctx, p.Name, err.Error()), held: true}
	}
	// Only verifies that the push landed: the tool PR body carries no diffstat.
	if _, err := r.diffStat(ctx, branch); err != nil {
		return prStep{err: fmt.Errorf("pin %s: %w", p.Name, err), held: true}
	}
	base, err := r.defaultBranch(ctx)
	if err != nil {
		return prStep{err: fmt.Errorf("pin %s: %w", p.Name, err), held: true}
	}
	content := ItemContent{
		Title:  fmt.Sprintf("pins: %s %s naar %s", p.Name, p.Version, res.Target),
		Body:   r.toolPRBody(p, res, issueNr),
		Branch: branch,
		Base:   base,
	}
	_, _ = fmt.Fprintf(r.env.Log, "%s: %s, %s\n", p.Name, "pr", describe(actions))
	created, err := Applier{F: r.env.Forge}.ApplyCreated(ctx, p.Name, actions, content)
	return prStep{err: err, created: created, body: content.Body}
}

// toolPRBody renders the body of the tool PR that raises p to res.Target.
func (r *runner) toolPRBody(p pins.Pin, res pins.Result, issueNr int) string {
	compare := fmt.Sprintf("https://github.com/%s/compare/%s%s...%s%s", p.Repo, p.TagPrefix, p.Version, p.TagPrefix, res.Target)
	return RenderToolPRBody(Marker(p.Name, KindPR, res.Target), p.Name, p.Version, res.Target, res.Releases, compare, issueNr)
}

// checkTrack creates or updates the integration check issue of p next to its open PR, and makes
// the PR body refer to it. Without an open PR (none made, or one a human closed) it does nothing.
// The issue follows the target of the PR: res.Target, or the PR's own target when the PR step
// held it, in which case the PR body is never written either.
func (r *runner) checkTrack(ctx context.Context, p pins.Pin, res pins.Result, found, checkFound []forge.Item, issueNr int, step prStep) error {
	pr, ok := step.pr(found)
	if !ok {
		return nil
	}
	target := res.Target
	if step.held {
		_, _, target, _ = ParseMarker(pr.Body)
	}
	created, err := r.applyCheck(ctx, p, res, target, pr.Number, checkFound)
	if created != nil {
		issueNr = created.Number
	}
	if step.held || step.err != nil || issueNr == 0 {
		// A PR step that failed is retried next run, with the backlink in its body.
		return err
	}
	return errors.Join(err, r.backlink(ctx, p, res, pr, step.body, issueNr))
}

// pr is the open PR after the PR step: the one it created, or the open one in found.
func (s prStep) pr(found []forge.Item) (forge.Item, bool) {
	if s.created != nil && s.created.IsPR {
		return *s.created, true
	}
	return openPR(found)
}

// applyCheck decides and applies the check issue of p for target, naming PR prNumber, and returns
// the issue it created, if any.
func (r *runner) applyCheck(ctx context.Context, p pins.Pin, res pins.Result, target string, prNumber int, checkFound []forge.Item) (*forge.Item, error) {
	actions, from := DecideCheck(p.Name, target, checkFound)
	if from == "" {
		from = p.Version
	}
	compare := fmt.Sprintf("https://github.com/%s/compare/%s%s...%s%s", p.Repo, p.TagPrefix, from, p.TagPrefix, target)
	content := ItemContent{
		Title: CheckTitle(p.Name, from, target),
		Body:  RenderCheckBody(CheckMarker(p.Name, from, target), p.Name, from, target, prNumber, res.Releases, compare),
	}
	_, _ = fmt.Fprintf(r.env.Log, "%s: check, %s\n", p.Name, describe(actions))
	return Applier{F: r.env.Forge}.ApplyCreated(ctx, p.Name, actions, content)
}

// backlink makes the body of pr begin with `Refs #<issueNr>`; written is the body this run gave
// pr, "" when it wrote none. A body that already refers to the issue stays, and so does the PR of
// a branch with commits not by the lane: no new body there, also when its target did not move.
func (r *runner) backlink(ctx context.Context, p pins.Pin, res pins.Result, pr forge.Item, written string, issueNr int) error {
	body := cmp.Or(written, pr.Body)
	if strings.HasPrefix(body, fmt.Sprintf("Refs #%d ", issueNr)) {
		return nil
	}
	foreign, err := foreignCommits(ctx, r.env.Root, BranchName(p.Name))
	if err != nil {
		return fmt.Errorf("pin %s: %w", p.Name, err)
	}
	if len(foreign) > 0 {
		_, _ = fmt.Fprintf(r.env.Log, "%s: check, #%d left alone: %s holds commits not by the lane (%s)\n",
			p.Name, pr.Number, BranchName(p.Name), strings.Join(foreign, ", "))
		return nil
	}
	_, _ = fmt.Fprintf(r.env.Log, "%s: check, refer to #%d in #%d\n", p.Name, issueNr, pr.Number)
	if err := r.env.Forge.UpdatePRBody(ctx, pr.Number, r.toolPRBody(p, res, issueNr)); err != nil {
		return fmt.Errorf("pin %s: %w", p.Name, err)
	}
	return nil
}

// openCheckIssue is the number of the open check issue of key in found, 0 when there is none;
// the first one, as DecideCheck takes it.
func openCheckIssue(key string, found []forge.Item) int {
	for _, it := range found {
		if k, _, _, ok := ParseCheckMarker(it.Body); ok && k == key && it.State == "open" {
			return it.Number
		}
	}
	return 0
}

// openPR is the open pull request in found whose pin marker is of kind pr.
func openPR(found []forge.Item) (forge.Item, bool) {
	for _, it := range found {
		if _, kind, _, ok := ParseMarker(it.Body); ok && kind == KindPR && it.IsPR && it.State == "open" {
			return it, true
		}
	}
	return forge.Item{}, false
}

// source merges a skill or file pin that is behind. A clean merge becomes a draft PR on
// pins/<key>, pushed only when Decide asks for a new or updated PR; a conflict, or a result that
// reaches .github/workflows/, becomes a conflict issue; a merge or branch that cannot be made
// is an error issue.
func (r *runner) source(ctx context.Context, sp pins.SourcePin) error {
	up, err := r.mergeUpstream(ctx, sp)
	if err != nil {
		return r.fail(ctx, sp.Key, err.Error())
	}
	if !up.mr.Clean {
		return r.conflict(ctx, sp, up, "De 3-way-merge met upstream conflicteert.")
	}

	found, err := r.find(ctx, sp.Key)
	if err != nil {
		return err
	}
	out := Outcome{Kind: KindPR, Target: up.target, Measurable: true}
	actions := Decide(sp.Key, out, found)
	if !writesPR(actions) {
		return r.applyActions(ctx, sp.Key, actions, ItemContent{}, "pr")
	}
	if done, err := r.leaveForeign(ctx, sp.Key, actions); done {
		return err
	}
	branch, err := PrepareBranch(ctx, r.env.Root, sp, up.mr, up.target)
	switch {
	case errors.Is(err, ErrTouchesWorkflows): // also when mr.TouchesWorkflows
		return r.conflict(ctx, sp, up, "De wijziging raakt "+workflowsDir+" en daarheen pusht de lane niet: "+err.Error())
	case err != nil:
		// Most causes recur every week (a frontmatter or SOURCES.toml the lane cannot edit,
		// init --upgrade, a ruleset that refuses pins/*): a red run alone goes unseen.
		return r.fail(ctx, sp.Key, err.Error())
	}
	stat, err := r.diffStat(ctx, branch)
	if err != nil {
		return fmt.Errorf("pin %s: %w", sp.Key, err)
	}
	base, err := r.defaultBranch(ctx)
	if err != nil {
		return fmt.Errorf("pin %s: %w", sp.Key, err)
	}
	compare := fmt.Sprintf("https://github.com/%s/compare/%s...%s", sp.Repo, sp.Commit, up.target)
	content := ItemContent{
		Title:  "pins: " + sp.Key + " volgt upstream",
		Body:   RenderPRBody(Marker(sp.Key, KindPR, up.target), sp.Key, up.target, up.commits, stat, compare),
		Branch: branch,
		Base:   base,
	}
	return r.applyActions(ctx, sp.Key, actions, content, "pr")
}

// upstreamMerge is what a source pin merges: the upstream commits on its path, the commit it is
// raised to and the merge result.
type upstreamMerge struct {
	commits []pins.CommitInfo
	target  string
	mr      MergeResult
}

// mergeUpstream clones the upstream of sp and merges its change.
func (r *runner) mergeUpstream(ctx context.Context, sp pins.SourcePin) (upstreamMerge, error) {
	cl, err := r.env.Git.Clone(ctx, sp.Repo)
	if err != nil {
		return upstreamMerge{}, err
	}
	defer func() { _ = cl.Close() }()
	commits, err := cl.PathLog(sp.Commit, sp.Path)
	if err != nil {
		return upstreamMerge{}, err
	}
	target, err := pathTarget(cl, sp.Path, commits)
	if err != nil {
		return upstreamMerge{}, err
	}
	mr, err := MergeSource(ctx, r.env.Root, sp, cl)
	if err != nil {
		return upstreamMerge{}, err
	}
	return upstreamMerge{commits: commits, target: target, mr: mr}, nil
}

// conflict writes the conflict issue of a source pin with the given reason.
func (r *runner) conflict(ctx context.Context, sp pins.SourcePin, up upstreamMerge, reason string) error {
	compare := fmt.Sprintf("https://github.com/%s/compare/%s...%s", sp.Repo, sp.Commit, up.target)
	content := ItemContent{
		Title: "pins: " + sp.Key + " botst met upstream",
		Body:  RenderConflictBody(Marker(sp.Key, KindConflict, up.target), sp.Key, up.target, up.mr.Conflicts, reason, up.commits, compare),
	}
	return r.apply(ctx, sp.Key, Outcome{Kind: KindConflict, Target: up.target, Measurable: true}, content, "conflict")
}

// leaveForeign applies the actions without the update of a PR whose branch holds commits not by
// the lane, and reports done when the pin needs nothing more: the update was to be written and is
// not. Otherwise (no update, or a branch of the lane's own) done is false and nothing was applied.
func (r *runner) leaveForeign(ctx context.Context, key string, actions []Action) (done bool, err error) {
	pr, ok := updatedPR(actions)
	if !ok {
		return false, nil
	}
	rest, left, err := r.sparePR(ctx, key, pr, actions)
	if err != nil || !left {
		return err != nil, err
	}
	if len(rest) == 0 {
		return true, nil
	}
	return true, r.applyActions(ctx, key, rest, ItemContent{}, "pr")
}

// sparePR checks whether someone added commits to the branch of the open PR pr: a force-push
// would wipe them. When so, left is true and rest holds the actions without the update of pr
// (the rest, such as closing a stale error issue, still applies).
func (r *runner) sparePR(ctx context.Context, key string, pr forge.Item, actions []Action) (rest []Action, left bool, err error) {
	foreign, err := foreignCommits(ctx, r.env.Root, BranchName(key))
	if err != nil {
		return nil, false, fmt.Errorf("pin %s: %w", key, err)
	}
	if len(foreign) == 0 {
		return nil, false, nil
	}
	_, _ = fmt.Fprintf(r.env.Log, "%s: pr, #%d left alone: %s holds commits not by the lane (%s)\n",
		key, pr.Number, BranchName(key), strings.Join(foreign, ", "))
	for _, a := range actions {
		if a.Op != Update || a.Item.Number != pr.Number {
			rest = append(rest, a)
		}
	}
	return rest, true, nil
}

// pathTarget is the upstream commit a skill or file pin is raised to: the newest commit that
// touched its path, not the upstream HEAD, so an unrelated upstream commit changes neither the
// target nor the marker (no weekly force-push, no new item after a human closed one). The path's
// tree at that commit must equal its tree at HEAD, which MergeSource merges and the measurement
// compares; when it does not (history with merges), or no commit is listed, the target is HEAD.
func pathTarget(cl pins.Clone, path string, commits []pins.CommitInfo) (string, error) {
	head, err := cl.Head()
	if err != nil {
		return "", err
	}
	if len(commits) == 0 {
		return head, nil
	}
	newest := commits[0].SHA
	at, errAt := cl.CommitTree(newest, path)
	now, errNow := cl.HeadTree(path)
	if errAt != nil || errNow != nil || at != now {
		return head, nil
	}
	return newest, nil
}

// updatedPR returns the open pull request that actions update, if any.
func updatedPR(actions []Action) (forge.Item, bool) {
	for _, a := range actions {
		if a.Op == Update && a.Kind == KindPR && a.Item.IsPR {
			return a.Item, true
		}
	}
	return forge.Item{}, false
}

// writesPR reports whether actions create or update a PR, which needs the branch pushed first.
func writesPR(actions []Action) bool {
	for _, a := range actions {
		if (a.Op == Create || a.Op == Update) && a.Kind == KindPR {
			return true
		}
	}
	return false
}

// diffStat is the --stat of the one commit PrepareBranch pushed to branch.
func (r *runner) diffStat(ctx context.Context, branch string) (string, error) {
	out, err := laneGit(ctx, r.env.Root, "ls-remote", "origin", "refs/heads/"+branch)
	if err != nil {
		return "", err
	}
	sha, _, _ := strings.Cut(string(out), "\t")
	if !shaRe.MatchString(sha) {
		return "", fmt.Errorf("origin has no %s after the push: %q", branch, out)
	}
	stat, err := laneGit(ctx, r.env.Root, "diff", "--stat=100", sha+"^", sha)
	return string(stat), err
}

func (r *runner) defaultBranch(ctx context.Context) (string, error) {
	if r.base == "" {
		b, err := defaultBranch(ctx, r.env.Root)
		if err != nil {
			return "", err
		}
		r.base = b
	}
	return r.base, nil
}

// find lists the items of key, open and closed, that the lane itself wrote: with BotLogin set,
// an item by any other author is a forged marker and does not exist for Decide.
func (r *runner) find(ctx context.Context, key string) ([]forge.Item, error) {
	found, err := r.env.Forge.FindByMarker(ctx, markerPrefix+escape(key)+" ")
	if err != nil {
		return nil, fmt.Errorf("pin %s: find items: %w", key, err)
	}
	return r.ownItems(found), nil
}

// findCheck lists the integration check issues of key, open and closed, that the lane itself
// wrote, like find.
func (r *runner) findCheck(ctx context.Context, key string) ([]forge.Item, error) {
	found, err := r.env.Forge.FindByMarker(ctx, checkFindPrefix(key))
	if err != nil {
		return nil, fmt.Errorf("pin %s: find check issues: %w", key, err)
	}
	return r.ownItems(found), nil
}

// ownItems keeps the items BotLogin authored; with BotLogin "" it trusts every author.
func (r *runner) ownItems(found []forge.Item) []forge.Item {
	if r.env.BotLogin == "" {
		return found
	}
	own := found[:0:0]
	for _, it := range found {
		if strings.EqualFold(it.Author, r.env.BotLogin) { // GitHub logins ignore case
			own = append(own, it)
		}
	}
	return own
}

// apply finds the items of key, decides and applies with content.
func (r *runner) apply(ctx context.Context, key string, out Outcome, content ItemContent, label string) error {
	found, err := r.find(ctx, key)
	if err != nil {
		return err
	}
	return r.applyActions(ctx, key, Decide(key, out, found), content, label)
}

func (r *runner) applyActions(ctx context.Context, key string, actions []Action, content ItemContent, label string) error {
	_, _ = fmt.Fprintf(r.env.Log, "%s: %s, %s\n", key, label, describe(actions))
	return Applier{F: r.env.Forge}.Apply(ctx, key, actions, content)
}

// describe names the actions for the log, such as "create pr, close #12".
func describe(actions []Action) string {
	if len(actions) == 0 {
		return "nothing to do"
	}
	var parts []string
	for _, a := range actions {
		switch a.Op {
		case Create:
			parts = append(parts, "create "+string(a.Kind))
		case Update:
			parts = append(parts, fmt.Sprintf("update #%d", a.Item.Number))
		case CloseByLane:
			parts = append(parts, fmt.Sprintf("close #%d", a.Item.Number))
		}
	}
	return strings.Join(parts, ", ")
}
