package mapreview

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/maps"
	"github.com/CorneeldH/lighthouse/internal/orderedjson"
	"github.com/CorneeldH/lighthouse/internal/runs"
	"github.com/CorneeldH/lighthouse/internal/scheduled"
	"github.com/CorneeldH/lighthouse/internal/scheduled/safefs"
)

const (
	modeReview  = "review"
	idSeparator = ","
	gitLimit    = 2 * time.Minute
	fetchLimit  = 5 * time.Minute
	// shortSHA is the length of a commit in a skip reason.
	shortSHA = 8
)

// git runs `git -C dir <args>` through env.Run, with no hook and no fsmonitor. Output is
// returned untrimmed. An error names the subcommand and the exit code, never a path of this host.
func git(ctx context.Context, env scheduled.Env, dir string, limit time.Duration, args ...string) (string, error) {
	out, code, err := env.Run(ctx, limit, "git",
		append([]string{"-C", dir, "--literal-pathspecs", "--no-optional-locks", "-c", "core.hooksPath=" + os.DevNull, "-c", "core.fsmonitor=false"}, args...)...)
	if err != nil {
		return "", fmt.Errorf("git %s: %s", args[0], strings.ReplaceAll(safefs.Cause(err).Error(), dir, "<repo>"))
	}
	if code != 0 {
		return "", fmt.Errorf("git %s: exit code %d", args[0], code)
	}
	return out, nil
}

// entry is one catalog item that has a ref: its id and the repo paths of its refs.
type entry struct {
	id    string
	paths []string
}

// parseCatalog reads the items of a catalog document: the entries with a usable ref.
func parseCatalog(b []byte, slug string) ([]entry, error) {
	root, err := orderedjson.Parse(b)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", catalogPath, err)
	}
	items, err := maps.Select(maps.Doc{Path: catalogPath, Root: root}, itemsPath)
	if err != nil {
		return nil, err
	}
	var out []entry
	for _, it := range items {
		if e, ok := entryOf(it, slug); ok {
			out = append(out, e)
		}
	}
	return out, nil
}

// entryOf is the entry of it; false when it has no id or no ref that resolves to a repo path
// (map check reports those).
func entryOf(it maps.Item, slug string) (entry, bool) {
	idv, _ := maps.Field(it, "id")
	id, _ := idv.(string)
	v, ok := maps.Field(it, "ref")
	if id == "" || !ok {
		return entry{}, false
	}
	refs, err := maps.Refs(v)
	if err != nil {
		return entry{}, false
	}
	e := entry{id: id}
	for _, r := range refs {
		if p, err := maps.RepoPath(r.Path, slug); err == nil {
			e.paths = append(e.paths, strings.TrimSuffix(p, "/"))
		}
	}
	return e, len(e.paths) > 0
}

// touches reports whether a changed path is one of the paths of e or lies under one of them.
func (e entry) touches(changed []string) bool {
	for _, c := range changed {
		for _, p := range e.paths {
			if c == p || strings.HasPrefix(c, p+"/") {
				return true
			}
		}
	}
	return false
}

// lastDone is the verdict of the last done run of the schedule in env.History, as its Record
// keeps it. A row that does not decode does not count.
func lastDone(env scheduled.Env) scheduled.Verdict {
	var last scheduled.Verdict
	for _, row := range env.History {
		if row.Open || row.Schedule != env.Schedule.Name || row.Outcome != runs.Done {
			continue
		}
		if rec, err := scheduled.DecodeRecord(row.Verdict); err == nil {
			last = rec.Verdict
		}
	}
	return last
}

// scheduleName is the name of the schedule, the job name when it has none.
func scheduleName(env scheduled.Env) string {
	if env.Schedule.Name != "" {
		return env.Schedule.Name
	}
	return Name
}

// since is the commit the changes are measured from: the head the last done run measured, when
// origin still has it, else the last marker commit of this schedule on ref (the squash commit
// of its PR), else "" (never reviewed).
func since(ctx context.Context, env scheduled.Env, ref, head string) (string, error) {
	dir := env.Repo.Dir
	if head != "" {
		if _, err := git(ctx, env, dir, gitLimit, "cat-file", "-e", head+"^{commit}"); err == nil {
			return head, nil
		}
	}
	// The name of a schedule is [a-z0-9-]: no character of it is special in a regex.
	grep := "^chore: geplande run " + scheduleName(env) + `( \(|$)`
	out, err := git(ctx, env, dir, gitLimit, "log", "-1", "--format=%H", "-E", "--grep", grep, ref)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

// changedPaths are the paths that differ between from and to.
func changedPaths(ctx context.Context, env scheduled.Env, from, to string) ([]string, error) {
	out, err := git(ctx, env, env.Repo.Dir, gitLimit, "diff", "--name-only", "-z", "--no-renames", from, to, "--")
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, p := range strings.Split(out, "\x00") {
		if p != "" {
			paths = append(paths, p)
		}
	}
	return paths, nil
}

// due is every entry touched since from (every entry when from is ""), plus each ID of rest that
// is still an entry; sorted.
func due(entries []entry, changed []string, from string, rest []string) []string {
	var ids []string
	for _, e := range entries {
		if from == "" || e.touches(changed) || slices.Contains(rest, e.id) {
			ids = append(ids, e.id)
		}
	}
	slices.Sort(ids)
	return slices.Compact(ids)
}

// split puts the first n IDs in the verdict's Args and the others in its Rest.
func split(ids []string, n int) (args, rest string) {
	if len(ids) <= n {
		return strings.Join(ids, idSeparator), ""
	}
	return strings.Join(ids[:n], idSeparator), strings.Join(ids[n:], idSeparator)
}

// skipReason is the skip of a slot with nothing due.
func skipReason(from string) string {
	if from == "" {
		return "no catalog item has a ref"
	}
	return "no ref changed since " + from[:min(shortSHA, len(from))]
}

// measure reads origin/<branch> after a fetch: its head and the catalog entries there.
func measure(ctx context.Context, env scheduled.Env, branch string) (head string, entries []entry, err error) {
	dir := env.Repo.Dir
	if _, err := git(ctx, env, dir, fetchLimit, "fetch", "--quiet", "origin", branch); err != nil {
		return "", nil, err
	}
	ref := "origin/" + branch
	out, err := git(ctx, env, dir, gitLimit, "rev-parse", "--verify", "--quiet", ref+"^{commit}")
	if err != nil {
		return "", nil, err
	}
	b, err := git(ctx, env, dir, gitLimit, "show", ref+":"+catalogPath)
	if err != nil {
		return "", nil, err
	}
	entries, err = parseCatalog([]byte(b), env.Repo.Slug)
	return strings.TrimSpace(out), entries, err
}

// gate is the verdict of the slot; see Job.Gate.
func (j *Job) gate(ctx context.Context, env scheduled.Env) (scheduled.Verdict, error) {
	branch := defaultBranch(env)
	head, entries, err := measure(ctx, env, branch)
	if err != nil {
		return scheduled.Verdict{}, err
	}
	prev := lastDone(env)
	from, err := since(ctx, env, "origin/"+branch, prev.Head)
	if err != nil {
		return scheduled.Verdict{}, err
	}
	var changed []string
	if from != "" {
		if changed, err = changedPaths(ctx, env, from, head); err != nil {
			return scheduled.Verdict{}, err
		}
	}
	var rest []string
	if prev.Rest != "" {
		rest = strings.Split(prev.Rest, idSeparator)
	}
	ids := due(entries, changed, from, rest)
	if len(ids) == 0 {
		return scheduled.Verdict{Skip: skipReason(from)}, nil
	}
	args, left := split(ids, j.cfg.maxItems)
	return scheduled.Verdict{Mode: modeReview, Args: args, Rest: left, Score: min(len(ids), j.cfg.maxItems),
		Head: head, RunID: runIDAt(env.Now)}, nil
}

// runIDLayout is the time layout of a run id after "review-".
const runIDLayout = "20060102T1504"

func runIDAt(t time.Time) string { return "review-" + t.UTC().Format(runIDLayout) }

func defaultBranch(env scheduled.Env) string {
	if env.Repo.DefaultBranch == "" {
		return "main"
	}
	return env.Repo.DefaultBranch
}
