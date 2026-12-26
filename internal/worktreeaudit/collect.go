package worktreeaudit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/procrun"
	"github.com/CorneeldH/lighthouse/internal/pytext"
	"github.com/CorneeldH/lighthouse/internal/worktreeroot"
)

// Git verbs and arguments the allowlist and its callers share.
const (
	verbSymbolicRef = "symbolic-ref"
	verbRemote      = "remote"
	verbDiff        = "diff"
	verbRevList     = "rev-list"
	flagCount       = "--count"
	argGetURL       = "get-url"
)

// Timeouts: one git call 60 s, one forge lookup 300 s.
const (
	GitTimeout   = 60 * time.Second
	ForgeTimeout = 300 * time.Second
)

// Env is what Collect reaches outside itself. Run starts git (a test hands in a replay); a git
// call gets GitTimeout on top of whatever Run enforces. Forge opens the forge of the repo for the
// PR lookups; nil, or an error, makes every PR state unknown.
type Env struct {
	Run    procrun.Func
	Forge  func() (forge.Forge, error)
	Config func() (*config.Config, error)
	Alive  Alive
	Home   string    // the home directory; `.claude/sessions` and `.claude/projects` hang below it
	Stderr io.Writer // the notice that the PR lookup is skipped
}

// Failure stops the command: Message goes to stderr, Code is the exit code.
type Failure struct {
	Code    int
	Message string
}

func (f *Failure) Error() string { return f.Message }

// Audit is what Collect found: the rows, the policy the ladder judges them with, and the repo of
// the PR lookups ("" when `[forge] repo` is not set).
type Audit struct {
	Rows   []Row
	Policy Policy
	Repo   string
	Root   string // the resolved `[worktree] root`
}

// The read-only git allowlist: exactly the verbs this command issues. A verb outside it is a
// refusal, never an execution.
var (
	readonlyVerbs       = set([]string{"worktree", "branch", "status", verbRevList, verbDiff, verbSymbolicRef, verbRemote})
	readonlyBranchFlags = set([]string{"-a", "--all", "-r", "--remotes", "-v", "-vv", "--verbose", "--show-current"})
)

// assertReadonly is the gate of _assert_readonly. `branch --merged` is refused on purpose:
// squash-merge makes it lie; merge detection runs over the PR head branch.
func assertReadonly(args []string) error {
	verb := ""
	if len(args) > 0 {
		verb = args[0]
	}
	if !readonlyVerbs[verb] {
		return fmt.Errorf("git %s: read-only commands only", verb)
	}
	if check, ok := verbChecks[verb]; ok && !check(args[1:]) {
		return fmt.Errorf("git %s: read-only commands only", subOf(verb, args))
	}
	return nil
}

// subOf names the part of the refused call: the subcommand of `worktree` and `remote`, else the verb.
func subOf(verb string, args []string) string {
	if verb != "worktree" {
		return verb
	}
	if len(args) > 1 {
		return verb + " " + args[1]
	}
	return verb + " <none>"
}

// verbChecks holds, per verb, what its arguments may be; a verb without an entry takes any.
var verbChecks = map[string]func(rest []string) bool{
	"worktree": func(rest []string) bool { return len(rest) >= 1 && rest[0] == "list" },
	"branch": func(rest []string) bool {
		for _, a := range rest {
			if !strings.HasPrefix(a, "-") || (!readonlyBranchFlags[a] && !strings.HasPrefix(a, "--format=") && !strings.HasPrefix(a, "--sort=")) {
				return false
			}
		}
		return true
	},
	verbSymbolicRef: func(rest []string) bool {
		return len(rest) == 3 && rest[0] == "--short" && rest[1] == "-q" && rest[2] == "HEAD"
	},
	verbRemote: func(rest []string) bool { return len(rest) >= 1 && (rest[0] == argGetURL || rest[0] == "-v") },
}

// collector carries one run of Collect.
type collector struct {
	ctx     context.Context
	env     Env
	policy  Policy
	refused error // the first git call the allowlist refused
}

// git runs a read-only git command in dir ("" is the current directory) and returns its stdout,
// or nil when it failed: an unknown that the ladder never reads as clean. A verb outside the
// allowlist never reaches Run; Collect then fails with the refusal.
func (c *collector) git(dir string, args ...string) *string {
	if err := assertReadonly(args); err != nil {
		if c.refused == nil {
			c.refused = err
		}
		return nil
	}
	ctx, cancel := context.WithTimeout(c.ctx, GitTimeout)
	defer cancel()
	res, err := c.env.Run(ctx, dir, nil, "git", args...)
	if err != nil || res.Code != 0 {
		return nil
	}
	return ptr(pytext.UniversalNewlines(res.Stdout))
}

func repoUnreadable(command string) error {
	return &Failure{Code: 1, Message: command + " failed — cannot read the repo."}
}

// policyFrom reads the default branch, the protected refs and paths and the repo of the PR lookup
// ("" when not set) from cfg.
func policyFrom(cfg *config.Config) (Policy, string, error) {
	var p Policy
	branch, err := config.Lookup(cfg, "forge.default_branch")
	if err != nil {
		return p, "", err
	}
	p.DefaultBranch = pyStr(branch)
	for key, dst := range map[string]*[]string{
		"worktree_audit.protected_refs":  &p.ProtectedRefs,
		"worktree_audit.protected_paths": &p.ProtectedPaths,
	} {
		v, err := config.Lookup(cfg, key)
		if err != nil {
			return p, "", err
		}
		list, _ := v.([]any)
		for _, item := range list {
			*dst = append(*dst, pyStr(item))
		}
	}
	repo, err := config.Lookup(cfg, "forge.repo")
	switch {
	case errors.Is(err, config.ErrNotSet):
		return p, "", nil
	case err != nil:
		return p, "", err
	}
	return p, pyStr(repo), nil
}

// PolicyFromConfig is the policy of a parsed lighthouse.toml.
func PolicyFromConfig(cfg *config.Config) (Policy, error) {
	p, _, err := policyFrom(cfg)
	return p, err
}

// repoRootOf is repoRoot, or else the main checkout of the worktrees (the first block), or else
// the working directory.
func repoRootOf(repoRoot string, worktrees []WorktreeInfo) (string, error) {
	switch {
	case repoRoot != "":
		return repoRoot, nil
	case len(worktrees) > 0:
		return worktrees[0].Path, nil // the main checkout is always the first block
	}
	return os.Getwd()
}

// auditSettings reads the policy into c, the repo of the PR lookup and the root of the
// worktrees. A broken config is a *Failure, exit 2, not 1: under --only, 1 already means "not
// cleanable".
func (c *collector) auditSettings(root string) (repo, wtRoot string, err error) {
	cfg, err := c.env.Config()
	if err == nil {
		c.policy, repo, err = policyFrom(cfg)
	}
	if err == nil {
		var v any
		if v, err = config.Lookup(cfg, "worktree.root"); err == nil {
			wtRoot = worktreeroot.Resolve(root, pyStr(v))
			// git lists a worktree by its symlink-resolved path: so must the root be, or a live
			// worktree behind a symlinked root shows as an orphan. A root that does not exist yet
			// keeps its value.
			if real, rerr := filepath.EvalSymlinks(wtRoot); rerr == nil {
				wtRoot = real
			}
		}
	}
	if err != nil {
		return "", "", &Failure{Code: 2, Message: "worktree-audit: " + err.Error()}
	}
	return repo, wtRoot, nil
}

// lookupPulls reads the PRs of repo; false when there is no repo, the lookup failed or its
// payload is unreadable: an unreadable PR is no signal, and no signal is no cleanup yes.
func (c *collector) lookupPulls(repo string) (map[string]PullInfo, bool) {
	if repo == "" {
		_, _ = fmt.Fprintln(c.env.Stderr, "worktree-audit: PR lookup skipped — [forge] repo is not set, so every PR state is unknown")
	}
	raw, ok := c.pulls(repo)
	if !ok {
		return map[string]PullInfo{}, false
	}
	pulls, err := ParsePulls(raw)
	if err != nil {
		_, _ = fmt.Fprintln(c.env.Stderr, "worktree-audit: PR lookup failed — "+err.Error())
		return map[string]PullInfo{}, false
	}
	return pulls, true
}

// branchesByWorktree maps each branch that a worktree has checked out to that worktree.
func branchesByWorktree(worktrees []WorktreeInfo) map[string]WorktreeInfo {
	byBranch := map[string]WorktreeInfo{}
	for _, w := range worktrees {
		if w.Branch != nil && *w.Branch != "" {
			byBranch[*w.Branch] = w
		}
	}
	return byBranch
}

// portsOf reads the port registry of the orphans that hold one; the last one wins.
func portsOf(orphans []OrphanDir) map[string]string {
	ports := map[string]string{}
	for _, o := range orphans {
		for _, entry := range o.DirEntries {
			if entry != ".port-registry" {
				continue
			}
			ports = map[string]string{}
			if text, err := os.ReadFile(filepath.Join(o.Path, ".port-registry")); err == nil {
				ports = ParsePortRegistry(pytext.UniversalNewlines(string(text)))
			}
		}
	}
	return ports
}

// addWorktreeFacts fills the transcript of each worktree, and the dirty state of a detached one.
func (c *collector) addWorktreeFacts(in *Inputs) {
	projects := filepath.Join(c.env.Home, ".claude", "projects")
	for _, w := range in.Worktrees {
		if t, ok := latestTranscript(projects, w.Path); ok {
			in.Transcripts[w.Path] = t
		}
		if w.Branch == nil {
			in.DetachedDirty[w.Path] = dirtyOf(c.git(w.Path, "status", "--porcelain"))
		}
	}
}

// Collect gathers the rows of the repo whose main checkout is repoRoot ("" for the first worktree
// git lists). A git listing that fails, or a broken config, is a *Failure.
func Collect(ctx context.Context, env Env, repoRoot string) (*Audit, error) {
	c := &collector{ctx: ctx, env: env}
	porcelain := c.git("", "worktree", "list", "--porcelain")
	if porcelain == nil {
		return nil, repoUnreadable("git worktree list --porcelain")
	}
	worktrees := ParseWorktrees(*porcelain)
	root, err := repoRootOf(repoRoot, worktrees)
	if err != nil {
		return nil, err
	}
	localRaw := c.git(root, "branch", "--format=%(refname:short)")
	if localRaw == nil {
		return nil, repoUnreadable("git branch --format=%(refname:short)")
	}
	remoteRaw := c.git(root, "branch", "-r", "--format=%(refname:short)")
	if remoteRaw == nil {
		return nil, repoUnreadable("git branch -r --format=%(refname:short)")
	}
	local, remote := ParseBranches(*localRaw, false), ParseBranches(*remoteRaw, true)

	repo, wtRoot, err := c.auditSettings(root)
	if err != nil {
		return nil, err
	}
	pulls, lookupOK := c.lookupPulls(repo)
	sessions, sessionsOK := loadSessions(filepath.Join(env.Home, ".claude", "sessions"))
	if !sessionsOK {
		_, _ = fmt.Fprintln(c.env.Stderr, "worktree-audit: a session file could not be read — a branch may have a session that this audit does not see, so no row is safe")
	}
	in := Inputs{
		Sessions:           sessions,
		SessionsUnreadable: !sessionsOK,
		Worktrees:          worktrees,
		LocalBranches:      local,
		RemoteBranches:     remote,
		Pulls:              pulls,
		Probes:             c.probeAll(local, remote, branchesByWorktree(worktrees), pulls, root),
		Transcripts:        map[string]Transcript{},
		DetachedDirty:      map[string]*bool{},
		Orphans:            findOrphans(wtRoot, worktrees),
		PRLookupOK:         lookupOK,
	}
	c.addWorktreeFacts(&in)
	in.BranchSessions = c.branchSessions(root, worktrees, sessions)
	in.Ports = portsOf(in.Orphans)
	if c.refused != nil {
		return nil, &Failure{Code: 1, Message: "worktree-audit: " + c.refused.Error()}
	}
	return &Audit{Rows: BuildRows(in, env.Alive), Policy: c.policy, Repo: repo, Root: wtRoot}, nil
}

func dirtyOf(status *string) *bool {
	if status == nil {
		return nil
	}
	return ptr(pytext.Strip(*status) != "")
}

// openForge opens the forge of env; false when there is none or it cannot be opened.
func (e Env) openForge() (forge.Forge, bool) {
	if e.Forge == nil {
		return nil, false
	}
	f, err := e.Forge()
	return f, err == nil && f != nil
}

// pulls reads every PR of the repo through the forge, as the REST payload ParsePulls reads. false:
// the lookup failed or there is no repo — then every PR state is unknown, never "no PR".
func (c *collector) pulls(repo string) ([]any, bool) {
	if repo == "" {
		return nil, false
	}
	f, ok := c.env.openForge()
	if !ok {
		return nil, false
	}
	ctx, cancel := context.WithTimeout(c.ctx, ForgeTimeout)
	defer cancel()
	heads, err := f.PullHeads(ctx)
	if err != nil {
		return nil, false
	}
	payload := make([]any, 0, len(heads))
	for _, h := range heads {
		// REST knows open and closed; a merged PR is a closed one with a merge time.
		state := strings.ToLower(h.State)
		var mergedAt any
		if h.MergedAt != "" {
			state, mergedAt = "closed", h.MergedAt
		}
		payload = append(payload, map[string]any{
			"number": float64(h.Number), "state": state, "merged_at": mergedAt,
			"head": map[string]any{"ref": h.HeadRef, "sha": h.HeadSHA},
		})
	}
	return payload, true
}

// IssuePRHeads asks the forge for the merged PR heads of issue nr in repo; false when the lookup
// failed, for whatever reason, or there is no repo.
func IssuePRHeads(ctx context.Context, env Env, repo string, nr int) ([]string, bool) {
	if repo == "" {
		return nil, false
	}
	f, ok := env.openForge()
	if !ok {
		return nil, false
	}
	ctx, cancel := context.WithTimeout(ctx, ForgeTimeout)
	defer cancel()
	closing, err := f.IssueClosingHeads(ctx, nr)
	if err != nil {
		return nil, false
	}
	return ParseIssuePRHeads(closing, repo, nr), true
}

// probeAll measures every branch that no protected ref covers; the ref of a remote-only branch is
// `origin/<name>`, and a merged PR skips the content check.
func (c *collector) probeAll(local, remote []string, byBranch map[string]WorktreeInfo, pulls map[string]PullInfo, root string) map[string]BranchProbe {
	localSet, remoteSet := set(local), set(remote)
	names := map[string]bool{}
	for _, n := range append(append([]string(nil), local...), remote...) {
		names[n] = true
	}
	out := map[string]BranchProbe{}
	for name := range names {
		if c.policy.protectsRef(name) {
			continue
		}
		ref := "origin/" + name
		if localSet[name] {
			ref = name
		}
		var wt *WorktreeInfo
		if w, ok := byBranch[name]; ok {
			wt = &w
		}
		var merged *PullInfo
		if pull, ok := pulls[name]; ok && pull.State == "merged" {
			merged = &pull
		}
		// A local branch and its origin twin can differ: the work after a merge sits on either.
		var others []string
		if localSet[name] && remoteSet[name] {
			others = []string{"origin/" + name}
		}
		out[name] = c.probe(wt, root, ref, merged, others...)
	}
	return out
}

func countOf(out *string) *int {
	if out == nil {
		return nil
	}
	s := pytext.Strip(*out)
	if !allDigits(s) {
		return nil
	}
	n, ok := pyDigits(s)
	if !ok {
		return nil
	}
	return &n
}

// probe measures what prune does not catch: a dirty tree, commits on no remote, the tip's shape
// and the commits and files the default branch lacks. A branch whose PR is merged (merged is not
// nil) skips that content check: a squash merge leaves its commits out of the default branch for
// good. It is measured against the head of that PR instead: the commits on ref and on otherRefs
// that the head does not hold are work pushed after the merge. nil stays "not measured";
// skipping never turns into an empty list.
func (c *collector) probe(wt *WorktreeInfo, root, ref string, merged *PullInfo, otherRefs ...string) BranchProbe {
	var p BranchProbe
	if wt != nil {
		p.Dirty = dirtyOf(c.git(wt.Path, "status", "--porcelain"))
	}
	p.Unpushed = countOf(c.git(root, verbRevList, flagCount, ref, "--not", "--remotes"))
	p.TipCommittedAt, p.RootCommit = parseTipShape(c.git(root, verbRevList, "-1", "--timestamp", "--parents", ref))
	if merged != nil {
		p.AfterMerge, p.AfterMergeUnknown = c.afterMerge(root, merged.HeadSHA, append([]string{ref}, otherRefs...))
		return p
	}
	base := c.policy.DefaultBranch
	p.OwnCommits = countOf(c.git(root, verbRevList, flagCount, base+".."+ref))
	if changed := c.git(root, verbDiff, "--name-only", "--no-renames", base+"..."+ref); changed != nil {
		p.UniqueFiles = c.differing(root, base, ref, pytext.SplitLines(*changed, false))
	}
	return p
}

// afterMerge counts the commits on refs that the head of the merged PR does not hold, the most of
// any ref. A head the forge did not name, or one git cannot count against, is unknown.
func (c *collector) afterMerge(root, head string, refs []string) (*int, bool) {
	if head == "" {
		return nil, true
	}
	most := 0
	for _, ref := range refs {
		n := countOf(c.git(root, verbRevList, flagCount, head+".."+ref))
		if n == nil {
			return nil, true
		}
		most = max(most, *n)
	}
	return &most, false
}

// differingChunk is how many paths one `git diff` call names.
const differingChunk = 100

// differing is the paths, of those the branch changed since it left base, whose content on ref
// is not what base holds now: a changed, added or deleted file. A change that base already holds
// is no unique work, but an existing file that only the branch changed is, which a plain "does
// the file exist" check missed. nil when git could not say; never an empty list by failure.
func (c *collector) differing(root, base, ref string, changed []string) []string {
	var paths []string
	for _, path := range changed {
		if path = pytext.Strip(path); path != "" {
			paths = append(paths, path)
		}
	}
	unique := []string{}
	for start := 0; start < len(paths); start += differingChunk {
		chunk := paths[start:min(start+differingChunk, len(paths))]
		args := []string{verbDiff, "--name-only", "--no-renames", base, ref, "--"}
		for _, path := range chunk {
			args = append(args, ":(literal)"+path)
		}
		out := c.git(root, args...)
		if out == nil {
			return nil
		}
		for _, path := range pytext.SplitLines(*out, false) {
			if path = pytext.Strip(path); path != "" {
				unique = append(unique, path)
			}
		}
	}
	return unique
}

// findOrphans is every directory under root (the resolved `[worktree] root`) that git does not
// list, with its sorted entries. A directory that cannot be read has no entries; no base, no
// orphans.
func findOrphans(base string, worktrees []WorktreeInfo) []OrphanDir {
	known := map[string]bool{}
	for _, w := range worktrees {
		known[filepath.Clean(w.Path)] = true
	}
	entries, err := os.ReadDir(base)
	if err != nil {
		return nil
	}
	var out []OrphanDir
	for _, e := range entries { // os.ReadDir sorts by name
		path := filepath.Join(base, e.Name())
		if info, err := os.Stat(path); err != nil || !info.IsDir() || known[filepath.Clean(path)] {
			continue
		}
		names := []string{}
		if children, err := os.ReadDir(path); err == nil {
			for _, child := range children {
				names = append(names, child.Name())
			}
		}
		out = append(out, OrphanDir{Name: e.Name(), Path: path, DirEntries: names})
	}
	return out
}

// jsonFiles is every entry of dir with the suffix, sorted by name (pathlib's glob, also dotfiles).
func jsonFiles(dir, suffix string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), suffix) {
			out = append(out, e.Name())
		}
	}
	sort.Strings(out)
	return out
}

// loadSessions reads `~/.claude/sessions/*.json`: only running sessions are there. A missing
// directory is no sessions; a file that cannot be read or parsed is skipped.
func loadSessions(dir string) (map[string]SessionInfo, bool) {
	var records []any
	ok := true
	if _, err := os.ReadDir(dir); err != nil && !errors.Is(err, os.ErrNotExist) {
		ok = false // an unreadable directory hides every session in it
	}
	for _, name := range jsonFiles(dir, ".json") {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			ok = false
			continue
		}
		var v any
		if json.Unmarshal(data, &v) != nil {
			ok = false
			continue
		}
		records = append(records, v)
	}
	return ParseSessions(records), ok
}

// branchSessions finds the running sessions that work outside every listed worktree, in another
// clone of this repo (a kenn-forge workspace has its own clone), and keys them on the branch they
// have out there. A session counts only when its directory is a checkout whose `origin` is the
// origin of root; an origin that cannot be read on either side counts, since a session missed
// would let its branch read as unused. A detached HEAD has no branch to protect.
func (c *collector) branchSessions(root string, worktrees []WorktreeInfo, sessions map[string]SessionInfo) map[string][]SessionInfo {
	out := map[string][]SessionInfo{}
	_, outside := assignSessions(worktrees, sessions)
	if len(outside) == 0 {
		return out
	}
	own := c.git(root, verbRemote, argGetURL, "origin")
	for _, s := range outside {
		if c.env.Alive != nil {
			if state := c.env.Alive(s.PID); state != nil && !*state {
				continue
			}
		}
		there := c.git(s.Cwd, verbRemote, argGetURL, "origin")
		if there == nil || (own != nil && pytext.Strip(*own) != pytext.Strip(*there)) {
			continue
		}
		branch := c.git(s.Cwd, verbSymbolicRef, "--short", "-q", "HEAD")
		if branch == nil || pytext.Strip(*branch) == "" {
			continue
		}
		name := pytext.Strip(*branch)
		out[name] = append(out[name], s)
	}
	return out
}

// pyStem is Path(name).stem: the name without its last suffix; a leading dot is no suffix.
func pyStem(name string) string {
	if i := strings.LastIndex(name, "."); i > 0 && i < len(name)-1 {
		return name[:i]
	}
	return name
}

// latestTranscript is the mtime and session id of the newest `*.jsonl` of a worktree under
// projectsRoot; closed sessions show up here, not in `~/.claude/sessions`.
func latestTranscript(projectsRoot, worktreePath string) (Transcript, bool) {
	dir := filepath.Join(projectsRoot, EncodeProjectDir(worktreePath))
	var newest Transcript
	found := false
	for _, name := range jsonFiles(dir, ".jsonl") {
		info, err := os.Stat(filepath.Join(dir, name))
		if err != nil {
			continue
		}
		mtime := float64(info.ModTime().UnixNano()) / 1e9
		if !found || mtime > newest.MTime {
			newest, found = Transcript{MTime: mtime, SessionID: pyStem(name)}, true
		}
	}
	return newest, found
}
