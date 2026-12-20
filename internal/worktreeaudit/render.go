package worktreeaudit

import (
	"fmt"
	"math"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/pytext"
	"github.com/CorneeldH/lighthouse/internal/worktreeroot"
)

// View renders rows: it judges them with Policy, measuring lock pids with Alive.
type View struct {
	Policy Policy
	Alive  Alive
	Root   string
}

const (
	tableHeader = "| worktree | branch | PR state | unpushed commits | dirty tree | last session | live? | verdict |"
	tableRule   = "|---|---|---|---|---|---|---|---|"
)

type judged struct {
	row     Row
	verdict Verdict
}

func (v View) judge(rows []Row) []judged {
	out := make([]judged, len(rows))
	for i, r := range rows {
		out[i] = judged{r, v.Policy.Judge(r, v.Alive)}
	}
	return out
}

// fmtTime is an epoch in local time as `MM-DD HH:MM`, or `—`.
func fmtTime(stamp *float64) string {
	if stamp == nil {
		return "—"
	}
	sec := math.Floor(*stamp)
	return time.Unix(int64(sec), int64((*stamp-sec)*1e9)).In(time.Local).Format("01-02 15:04")
}

func orDash(s *string) string {
	if s == nil || *s == "" {
		return "—"
	}
	return pyName(*s)
}

func rowLine(r Row, v Verdict) string {
	location := r.Worktree
	if location == nil || *location == "" {
		location = r.OrphanDir
	}
	pr := "—"
	if r.PRNumber != nil && *r.PRNumber != 0 {
		state := "None"
		if r.PRState != nil {
			state = *r.PRState
		}
		pr = "#" + strconv.Itoa(*r.PRNumber) + " " + state
	}
	unpushed := "?"
	if r.Unpushed != nil {
		unpushed = strconv.Itoa(*r.Unpushed)
	}
	dirty := "?"
	if r.Dirty != nil {
		dirty = map[bool]string{true: "yes", false: "no"}[*r.Dirty]
	}
	live := "—"
	if r.Live {
		live = "LIVE"
	}
	return fmt.Sprintf("| %s | %s | %s | %s | %s | %s | %s | %s |",
		orDash(location), r.Name, pr, unpushed, dirty, fmtTime(r.LastSession), live, v.Render())
}

func nonEmpty(s *string) bool { return s != nil && *s != "" }

// safeLists is the paste lists: safe and not locked, since git refuses a locked row.
func safeLists(pairs []judged) (worktrees, local, remote []string) {
	for _, p := range pairs {
		if !p.verdict.Safe() || p.verdict.locked() {
			continue
		}
		if nonEmpty(p.row.Worktree) {
			worktrees = append(worktrees, *p.row.Worktree)
		}
		if p.row.Local {
			local = append(local, p.row.Name)
		}
		if p.row.Remote {
			remote = append(remote, p.row.Name)
		}
	}
	return worktrees, local, remote
}

// commandBlocks in paste order: a branch checked out in a worktree cannot be deleted, so
// `worktree remove` comes first. Nothing here unlocks or kills.
func commandBlocks(worktrees, local, remote []string) []string {
	lines := []string{"Commands — read the table first; this script runs nothing.", ""}
	if len(worktrees) > 0 {
		lines = append(lines, "```bash")
		for _, path := range worktrees {
			lines = append(lines, `git worktree remove "`+path+`"`)
		}
		lines = append(lines, "```")
	}
	if len(local) > 0 {
		lines = append(lines, "```bash", "git branch -D "+strings.Join(local, " "), "```")
	}
	if len(remote) > 0 {
		lines = append(lines, "```bash", "git push origin --delete "+strings.Join(remote, " "), "```")
	}
	if len(worktrees)+len(local)+len(remote) == 0 {
		lines = append(lines, "Nothing with verdict ✅ — no commands.")
	}
	return lines
}

func pyOpt(s *string) string {
	if s == nil {
		return "None"
	}
	return *s
}

func staleLockedSection(pairs []judged) []string {
	var lines []string
	for _, p := range pairs {
		if p.verdict.Safe() && p.verdict.has("stale lock") {
			lines = append(lines, fmt.Sprintf("  %s   (lock-pid %s, no longer running)", pyOpt(p.row.Worktree), pyRepr(p.row.LockPID)))
		}
	}
	if lines == nil {
		return nil
	}
	return append([]string{"", "Locked with a dead pid — release the lock by hand first, then run again:"}, lines...)
}

func serverLockedSection(pairs []judged) []string {
	var lines []string
	for _, p := range pairs {
		if p.verdict.Safe() && p.verdict.has("server-lock") {
			pid := "unknown"
			if p.row.LockPID != nil {
				pid = strconv.Itoa(*p.row.LockPID)
			}
			lines = append(lines, fmt.Sprintf("  %s   (server-pid %s, session ended)", pyOpt(p.row.Worktree), pid))
		}
	}
	if lines == nil {
		return nil
	}
	return append([]string{"", "Locked by the session server — session ended; release the lock by hand if you want it gone " +
		"(or wait for the next server start), then run again:"}, lines...)
}

// portBlocksSection shows the registrations of `.port-registry`; which process holds a port is not
// looked up.
func portBlocksSection(rows []Row) []string {
	var ported []Row
	for _, r := range rows {
		if r.PortBlock != nil {
			ported = append(ported, r)
		}
	}
	if len(ported) == 0 {
		return nil
	}
	sort.SliceStable(ported, func(i, j int) bool { return ported[i].Name < ported[j].Name })
	lines := []string{"", "Port blocks (registered in worktrees/.port-registry, read-only):"}
	for _, r := range ported {
		where := "no worktree"
		switch {
		case nonEmpty(r.Worktree):
			where = *r.Worktree
		case nonEmpty(r.OrphanDir):
			where = *r.OrphanDir
		}
		lines = append(lines, fmt.Sprintf("  %s  port %s  %s", r.Name, *r.PortBlock, where))
	}
	return append(lines, "The process that actually holds the port is not looked up here "+
		"— an empty list above does not mean that nothing runs.")
}

func joinLines(lines []string) string { return strings.Join(lines, "\n") + "\n" }

// sortedByRank judges rows and sorts them by rank and name: the order of the cleanup table.
func (v View) sortedByRank(rows []Row) []judged {
	pairs := v.judge(rows)
	sort.SliceStable(pairs, func(i, j int) bool {
		if pairs[i].verdict.Rank != pairs[j].verdict.Rank {
			return pairs[i].verdict.Rank < pairs[j].verdict.Rank
		}
		return pairs[i].row.Name < pairs[j].row.Name
	})
	return pairs
}

// Cleanup is the default view: the table sorted by rank and name, then the paste commands and
// the sections of what they leave out.
func (v View) Cleanup(rows []Row) string {
	pairs := v.sortedByRank(rows)
	lines := []string{tableHeader, tableRule}
	for _, p := range pairs {
		lines = append(lines, rowLine(p.row, p.verdict))
	}
	lines = append(lines, "")
	lines = append(lines, commandBlocks(safeLists(pairs))...)
	lines = append(lines, staleLockedSection(pairs)...)
	lines = append(lines, serverLockedSection(pairs)...)
	lines = append(lines, portBlocksSection(rows)...)
	return joinLines(lines)
}

// CleanupRows is the data of Cleanup: the rows with their verdict, in the order of the table.
func (v View) CleanupRows(rows []Row) []RowDoc { return docs(v.sortedByRank(rows)) }

// sessionPairs are the rows with a session: live first, then newest.
func (v View) sessionPairs(rows []Row) []judged {
	var pairs []judged
	for _, p := range v.judge(rows) {
		if nonEmpty(p.row.SessionID) {
			pairs = append(pairs, p)
		}
	}
	last := func(r Row) float64 {
		if r.LastSession == nil {
			return 0
		}
		return *r.LastSession
	}
	// sort(reverse=True) keeps equal keys in input order.
	sort.SliceStable(pairs, func(i, j int) bool {
		a, b := pairs[i].row, pairs[j].row
		if a.Live != b.Live {
			return a.Live
		}
		return last(a) > last(b)
	})
	return pairs
}

// Sessions is a `claude --resume` line per row with a session: live first, then newest.
func (v View) Sessions(rows []Row) string {
	pairs := v.sessionPairs(rows)
	lines := []string{"| last session | live? | worktree | resume | verdict |", "|---|---|---|---|---|"}
	for _, p := range pairs {
		live := "dead"
		if p.row.Live {
			live = "LIVE"
		}
		lines = append(lines, fmt.Sprintf("| %s | %s | %s | `claude --resume %s` | %s |",
			fmtTime(p.row.LastSession), live, orDash(p.row.Worktree), *p.row.SessionID, p.verdict.Render()))
	}
	if len(pairs) == 0 {
		lines = append(lines, "| — | — | — | no sessions found | — |")
	}
	return joinLines(lines)
}

// SessionRows is the data of Sessions: the rows with a session, in the order of the lines.
func (v View) SessionRows(rows []Row) []RowDoc { return docs(v.sessionPairs(rows)) }

func remoteRows(rows []Row) []Row {
	var remote []Row
	for _, r := range rows {
		if r.Remote {
			remote = append(remote, r)
		}
	}
	return remote
}

// Origin is Cleanup over the rows that are on origin.
func (v View) Origin(rows []Row) string { return v.Cleanup(remoteRows(rows)) }

// OriginRows is the data of Origin: CleanupRows over the rows that are on origin.
func (v View) OriginRows(rows []Row) []RowDoc { return v.CleanupRows(remoteRows(rows)) }

// KPIDoc are the numbers of the KPI view.
type KPIDoc struct {
	Worktrees      int `json:"worktrees"`
	Safe           int `json:"safe"`
	RemoteBranches int `json:"remote_branches"`
	Warn           int `json:"warn"`
}

// KPICounts is the data of KPI: worktrees under the `[worktree] root`, safe rows, remote branches,
// warnings.
func (v View) KPICounts(rows []Row) KPIDoc {
	var k KPIDoc
	for _, p := range v.judge(rows) {
		if nonEmpty(p.row.Worktree) && worktreeroot.Contains(v.Root, *p.row.Worktree) {
			k.Worktrees++
		}
		if p.verdict.Safe() {
			k.Safe++
		}
		if p.row.Remote {
			k.RemoteBranches++
		}
		if p.verdict.Rank == 4 || p.verdict.Rank == 7 {
			k.Warn++
		}
	}
	return k
}

// KPI is one line: worktrees under the `[worktree] root`, safe rows, remote branches, warnings.
func (v View) KPI(rows []Row) string {
	k := v.KPICounts(rows)
	return fmt.Sprintf("worktrees=%d safe=%d remote_branches=%d warn=%d\n", k.Worktrees, k.Safe, k.RemoteBranches, k.Warn)
}

// slashPath is str(PurePath(p)) on POSIX: no empty or `.` components, no trailing slash.
func slashPath(p string) string {
	p = filepath.ToSlash(p)
	var parts []string
	for _, part := range strings.Split(p, "/") {
		if part != "" && part != "." {
			parts = append(parts, part)
		}
	}
	joined := strings.Join(parts, "/")
	switch {
	case strings.HasPrefix(p, "/"):
		return "/" + joined
	case joined == "":
		return "."
	}
	return joined
}

func samePath(a, b string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// inside reports wt == cwd or wt among the parents of cwd.
func inside(wt, cwd string) bool {
	w, c := slashPath(wt), slashPath(cwd)
	for {
		if samePath(w, c) {
			return true
		}
		i := strings.LastIndex(c, "/")
		var parent string
		switch {
		case i > 0:
			parent = c[:i]
		case i == 0 && c != "/":
			parent = "/"
		case i < 0 && c != ".":
			parent = "."
		default:
			return false
		}
		c = parent
	}
}

// OnlyView is the verdict of `--only <branch>`: the matching rows, then whether the branch is
// cleanable, why not, and the commands that clean it.
type OnlyView struct {
	Branch    string
	Cleanable bool
	Reason    string // why not; "" when cleanable
	Commands  []string
	rows      []judged
	// noMergedPR: cleanable on its own, cut by `--issue`. Python printed the block through
	// str.splitlines, which also breaks at \x85, \u2028 and so on; Text keeps that.
	noMergedPR bool
}

// Text is the view as the command prints it: the table of the rows, then `cleanup: yes` and the
// commands, or `cleanup: no — <reason>`.
func (o OnlyView) Text() string {
	var lines []string
	if len(o.rows) > 0 {
		lines = append(lines, tableHeader, tableRule)
		for _, p := range o.rows {
			lines = append(lines, rowLine(p.row, p.verdict))
		}
		lines = append(lines, "")
	}
	if !o.Cleanable {
		return joinLines(append(lines, "cleanup: no — "+o.Reason))
	}
	return joinLines(append(append(lines, "cleanup: yes"), o.Commands...))
}

// OnlyDoc is OnlyView as data.
type OnlyDoc struct {
	Branch    string   `json:"branch"`
	Cleanable bool     `json:"cleanable"`
	Reason    string   `json:"reason"`
	Rows      []RowDoc `json:"rows"`
	Commands  []string `json:"commands"`
}

// Doc is the view as data; rows and commands are lists, never null.
func (o OnlyView) Doc() OnlyDoc {
	cmds := o.Commands
	if cmds == nil {
		cmds = []string{}
	}
	return OnlyDoc{Branch: o.Branch, Cleanable: o.Cleanable, Reason: o.Reason, Rows: docs(o.rows), Commands: cmds}
}

func rowsNamed(rows []Row, branch string) []Row {
	var match []Row
	for _, r := range rows {
		if r.Name == branch {
			match = append(match, r)
		}
	}
	return match
}

// onlyReason is why target is not cleanable, or "": it must be safe, not locked, and the own cwd
// must not be in its worktree.
func onlyReason(target Row, verdict Verdict, cwd string) string {
	hasWT := nonEmpty(target.Worktree)
	switch {
	case !verdict.Safe():
		return verdict.Render()
	case verdict.locked():
		return verdict.Render() + " (locked)"
	case hasWT && inside(*target.Worktree, cwd):
		return "own cwd is in " + slashPath(*target.Worktree)
	case !hasWT && !target.Local:
		return "nothing local to clean up"
	}
	return ""
}

// OnlyResult is the view of close-issue: one row, then whether it is cleanable, with at most two
// commands (never `push --delete`). Cleanable is safe, not locked, and the own cwd is not in the
// worktree.
func (v View) OnlyResult(rows []Row, branch, cwd string) OnlyView {
	match := rowsNamed(rows, branch)
	switch len(match) {
	case 0:
		return OnlyView{Branch: branch, Reason: "branch " + branch + " not found"}
	case 1:
	default:
		// A detached worktree or orphan dir carries its directory name, which can be the branch's.
		return OnlyView{Branch: branch, rows: v.judge(match),
			Reason: fmt.Sprintf("%d rows named %s (detached worktree or orphan dir)", len(match), branch)}
	}
	target := match[0]
	verdict := v.Policy.Judge(target, v.Alive)
	out := OnlyView{Branch: branch, rows: []judged{{target, verdict}}, Reason: onlyReason(target, verdict, cwd)}
	if out.Reason != "" {
		return out
	}
	out.Cleanable = true
	if nonEmpty(target.Worktree) {
		out.Commands = append(out.Commands, `git worktree remove "`+*target.Worktree+`"`)
	}
	if target.Local {
		out.Commands = append(out.Commands, "git branch -D "+target.Name)
	}
	return out
}

// Only is OnlyResult as the text of `--only` and whether the branch is cleanable.
func (v View) Only(rows []Row, branch, cwd string) (string, bool) {
	res := v.OnlyResult(rows, branch, cwd)
	return res.Text(), res.Cleanable
}

// IssueView is the verdict of `--issue <nr>`: a block of OnlyView per branch of the issue, or why
// there is none. LookupOK false (the PR lookup failed) is no signal, and no signal is no yes.
type IssueView struct {
	Number   int
	LookupOK bool
	Reason   string // why there are no blocks; "" when there are
	Branches []OnlyView
}

// Text is the view as the command prints it.
func (i IssueView) Text() string {
	if i.Reason != "" {
		return "cleanup: no — " + i.Reason + "\n"
	}
	blocks := make([]string, 0, len(i.Branches))
	for _, b := range i.Branches {
		text := b.Text()
		if b.noMergedPR {
			text = joinLines(pytext.SplitLines(text, false))
		}
		blocks = append(blocks, "branch: "+b.Branch+"\n"+text)
	}
	return strings.Join(blocks, "\n")
}

// IssueDoc is IssueView as data.
type IssueDoc struct {
	Number   int       `json:"number"`
	LookupOK bool      `json:"lookup_ok"`
	Reason   string    `json:"reason"`
	Branches []OnlyDoc `json:"branches"`
}

// Doc is the view as data; branches is a list, never null.
func (i IssueView) Doc() IssueDoc {
	out := IssueDoc{Number: i.Number, LookupOK: i.LookupOK, Reason: i.Reason, Branches: []OnlyDoc{}}
	for _, b := range i.Branches {
		out.Branches = append(out.Branches, b.Doc())
	}
	return out
}

// IssueResult is a `branch: <b>` block of OnlyResult per branch of issue nr. A branch without a
// merged PR is never cleanable.
func (v View) IssueResult(rows []Row, nr int, heads []string, headsOK bool, cwd string) IssueView {
	out := IssueView{Number: nr, LookupOK: headsOK}
	if !headsOK {
		out.Reason = fmt.Sprintf("PR lookup for issue #%d failed", nr)
		return out
	}
	branches := IssueBranches(rows, nr, heads)
	if len(branches) == 0 {
		out.Reason = fmt.Sprintf("no branches found for issue #%d", nr)
		return out
	}
	for _, branch := range branches {
		res := v.OnlyResult(rows, branch, cwd)
		match := rowsNamed(rows, branch)
		merged := len(match) == 1 && match[0].PRState != nil && *match[0].PRState == "merged"
		if res.Cleanable && !merged {
			res.Cleanable, res.Commands, res.Reason, res.noMergedPR = false, nil, "no merged PR", true
		}
		out.Branches = append(out.Branches, res)
	}
	return out
}

// Issue is IssueResult as the text of `--issue`.
func (v View) Issue(rows []Row, nr int, heads []string, headsOK bool, cwd string) string {
	return v.IssueResult(rows, nr, heads, headsOK, cwd).Text()
}

// VerdictDoc is a verdict as data: the rung, its parts, whether the row is safe to remove, and the
// text the table shows.
type VerdictDoc struct {
	Rank      int      `json:"rank"`
	Icon      string   `json:"icon"`
	Text      string   `json:"text"`
	Modifiers []string `json:"modifiers"`
	Safe      bool     `json:"safe"` // safe to remove and not locked: what the paste commands and --only use
	Label     string   `json:"label"`
}

// RowDoc is a judged row as data: what the tables show, plus the verdict. Times are epoch seconds.
type RowDoc struct {
	Name        string     `json:"name"`
	Local       bool       `json:"local"`
	Remote      bool       `json:"remote"`
	Worktree    *string    `json:"worktree"`
	OrphanDir   *string    `json:"orphan_dir"`
	PRNumber    *int       `json:"pr_number"`
	PRState     *string    `json:"pr_state"`
	Unpushed    *int       `json:"unpushed"`
	Dirty       *bool      `json:"dirty"`
	LastSession *float64   `json:"last_session"`
	SessionID   *string    `json:"session_id"`
	Live        bool       `json:"live"`
	Locked      bool       `json:"locked"`
	LockPID     *int       `json:"lock_pid"`
	LockReason  *string    `json:"lock_reason"`
	PortBlock   *string    `json:"port_block"`
	Verdict     VerdictDoc `json:"verdict"`
}

func (p judged) doc() RowDoc {
	r, v := p.row, p.verdict
	mods := v.Modifiers
	if mods == nil {
		mods = []string{}
	}
	return RowDoc{
		Name: r.Name, Local: r.Local, Remote: r.Remote, Worktree: r.Worktree, OrphanDir: r.OrphanDir,
		PRNumber: r.PRNumber, PRState: r.PRState, Unpushed: r.Unpushed, Dirty: r.Dirty,
		LastSession: r.LastSession, SessionID: r.SessionID, Live: r.Live,
		Locked: r.Locked, LockPID: r.LockPID, LockReason: r.LockReason, PortBlock: r.PortBlock,
		Verdict: VerdictDoc{Rank: v.Rank, Icon: v.Icon, Text: v.Text, Modifiers: mods, Safe: v.Safe() && !v.locked(), Label: v.Render()},
	}
}

// docs is the rows as data; an empty list is [], never null.
func docs(pairs []judged) []RowDoc {
	out := make([]RowDoc, len(pairs))
	for i, p := range pairs {
		out[i] = p.doc()
	}
	return out
}
