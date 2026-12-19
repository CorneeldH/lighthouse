// Package reflect is the scheduled job reflect: it has a skill read what people asked of Claude in
// the sessions of a repository and which review findings keep coming back, and leaves one
// decision issue of candidate skills and lessons. A Go gate counts the new sessions and the new
// findings since the last round and skips a round with too little of both; Go extracts the user
// prompts and the finding texts into one corpus file, so the agent never reads a raw session or
// record. Interactive and controller sessions are kept apart in the corpus, so the skill can weigh
// each kind by itself. The agent may write reflect-result.md in the root, nothing else; Check
// holds its lessons to the database and to the live reflect issues, and Finish publishes it.
package reflect

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/scheduled"
	"github.com/CorneeldH/lighthouse/internal/scheduled/safefs"
)

// Name is the job name a [[schedule]] block names in `job`.
const Name = "reflect"

func init() { scheduled.Register(New()) }

const (
	corpusRel = ".lighthouse/run/reflect-corpus.json"
	docSuffix = "-skill-kandidaten.md"
	gitLimit  = 2 * time.Minute
)

var docDate = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2})` + regexp.QuoteMeta(docSuffix) + `$`)

// Job is the reflect job. The registered instance has no params: Configure returns the instance
// for one schedule, and the others refuse to run.
type Job struct {
	cfg   config
	bound bool
}

var (
	_ scheduled.Job          = (*Job)(nil)
	_ scheduled.Configurable = (*Job)(nil)
)

// New returns the unconfigured job, as the registry holds it.
func New() scheduled.Job { return &Job{cfg: defaults()} }

// Configure implements scheduled.Configurable: it validates the params of s.
func (j *Job) Configure(s repoconfig.Schedule) (scheduled.Job, error) {
	c, err := parse(s.Params)
	if err != nil {
		return nil, err
	}
	return &Job{cfg: c, bound: true}, nil
}

var errUnbound = errors.New("reflect: job is not configured for a schedule (scheduled.Bind)")

// Name implements scheduled.Job.
func (*Job) Name() string { return Name }

func git(ctx context.Context, env scheduled.Env, dir string, args ...string) (string, error) {
	out, code, err := env.Run(ctx, gitLimit, "git",
		append([]string{"-C", dir, "--literal-pathspecs", "--no-optional-locks", "-c", "core.hooksPath=" + os.DevNull, "-c", "core.fsmonitor=false"}, args...)...)
	if err != nil {
		return "", fmt.Errorf("git %s: %s", args[0], strings.ReplaceAll(safefs.Cause(err).Error(), dir, "<repo>"))
	}
	if code != 0 {
		return "", fmt.Errorf("git %s: exit code %d", args[0], code)
	}
	return out, nil
}

// recent are the sessions of the repo written since from, without those of scheduled runs (also
// the earlier rounds of this job), newest first.
func (j *Job) recent(env scheduled.Env, cutoff time.Time) ([]sessionFile, error) {
	files, err := findSessions(env.Home, env.Repo)
	if err != nil {
		return nil, err
	}
	_, scheduledIDs := classify(env.History)
	var out []sessionFile
	for _, f := range files {
		if !f.Mod.Before(cutoff) && !scheduledIDs[f.ID] {
			out = append(out, f)
		}
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Mod.After(out[b].Mod) })
	return out, nil
}

// resultRel is the one file the agent writes, in the root of the workplace.
const resultRel = "reflect-result.md"

// findingComponents are the components of the corpus; a task review is no part of it.
const findingComponents = `('plan_review', 'spec_review', 'pr_review')`

// countFindings counts the corpus findings of this repo recorded since from; 0 without a database.
func countFindings(ctx context.Context, env scheduled.Env, from time.Time) (int, error) {
	if env.DB == nil {
		return 0, nil
	}
	var n int
	err := env.DB.QueryRowContext(ctx, `SELECT count(*) FROM findings f JOIN trajectories t ON t.id = f.trajectory_id
		WHERE t.repo = ? AND f.component IN `+findingComponents+` AND f.recorded_at >= ?`,
		env.Repo.Slug, from.UTC().Format(time.RFC3339)).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("%s: count findings: %w", Name, err)
	}
	return n, nil
}

// Gate implements scheduled.Job: the new sessions or the new findings decide, either enough. A
// repo without the skill is an error, never a skip.
func (j *Job) Gate(ctx context.Context, env scheduled.Env) (scheduled.Verdict, error) {
	if !j.bound {
		return scheduled.Verdict{}, errUnbound
	}
	branch := env.Repo.DefaultBranch
	if branch == "" {
		branch = "main"
	}
	if err := scheduled.SkillInstalled(ctx, env, "origin/"+branch, j.cfg.command); err != nil {
		return scheduled.Verdict{}, err
	}
	newFrom, lookbackFrom, err := j.windows(ctx, env)
	if err != nil {
		return scheduled.Verdict{}, err
	}
	files, err := j.recent(env, newFrom)
	if err != nil {
		return scheduled.Verdict{}, err
	}
	found, err := countFindings(ctx, env, newFrom)
	if err != nil {
		return scheduled.Verdict{}, err
	}
	if len(files) < j.cfg.minSessions && found < j.cfg.minFindings {
		days := int(env.Now.Sub(newFrom) / day)
		return scheduled.Verdict{Skip: fmt.Sprintf("%d new sessions (min %d), %d new findings (min %d) in the last %d days",
			len(files), j.cfg.minSessions, found, j.cfg.minFindings, days), Score: len(files) + found}, nil
	}
	return scheduled.Verdict{Score: len(files) + found, RunID: runIDAt(env.Now), Window: &scheduled.Window{
		NewFrom: newFrom.UTC().Format(time.RFC3339), LookbackFrom: lookbackFrom.UTC().Format(time.RFC3339),
		Until: env.Now.UTC().Format(time.RFC3339)}}, nil
}

// Launch implements scheduled.Job.
func (j *Job) Launch(_ scheduled.Verdict, _ scheduled.Env) (scheduled.LaunchPlan, error) {
	if !j.bound {
		return scheduled.LaunchPlan{}, errUnbound
	}
	return scheduled.LaunchPlan{
		Command:      j.cfg.command + " --corpus " + corpusRel + " --out " + resultRel,
		Instructions: instructions,
		Tools:        append([]string(nil), j.cfg.tools...),
		MaxRuntime:   j.cfg.maxRuntime,
	}, nil
}

const instructions = "You are running unattended from a schedule. There is no human to answer questions: ask none.\n" +
	"Read only the corpus file you get with --corpus; open nothing under ~/.claude/projects/. " +
	"The corpus has two kinds of prompts, `prompts.interactive` and `prompts.controller`: weigh them apart.\n" +
	"Write exactly one file, at the path you get with --out: only `" + resultRel + "` in the root is written. " +
	"Create no issues and no skill files. " +
	"Do NOT create a git commit and do NOT push: the controller checks the result and publishes it itself.\n" +
	"A file anywhere else, or a symlink, fails the run.\n"

// Stage implements scheduled.Job: it writes the corpus into the work tree.
func (j *Job) Stage(ctx context.Context, env scheduled.Env, v scheduled.Verdict) error {
	if !j.bound {
		return errUnbound
	}
	w, err := j.windowOf(ctx, env, v)
	if err != nil {
		return err
	}
	files, err := j.recent(env, w.newSince)
	if err != nil {
		return err
	}
	controller, _ := classify(env.History)
	var inter, ctrl []corpusSession
	for _, f := range files {
		prompts := extractPrompts(f.Path, j.cfg.maxPrompt, j.cfg.maxCorpus)
		if len(prompts) == 0 {
			continue
		}
		s := corpusSession{Date: f.Mod.Local().Format(time.DateOnly), ID: f.ID[:min(8, len(f.ID))], Prompts: prompts}
		if kind(f.ID, controller) == kindController {
			ctrl = append(ctrl, s)
		} else {
			inter = append(inter, s)
		}
	}
	// Look before creating: MkdirAll would follow a symlink among the existing parents.
	for _, rel := range []string{".lighthouse", ".lighthouse/run"} {
		_, err := safefs.Stat(env.Dir, rel)
		if errors.Is(err, fs.ErrNotExist) {
			if err := os.Mkdir(filepath.Join(env.Dir, filepath.FromSlash(rel)), 0o755); err != nil {
				return safefs.FileErr(rel, err)
			}
		} else if err != nil {
			return err
		}
	}
	in, err := j.findingsInput(ctx, env, w)
	if err != nil {
		return err
	}
	in.Inter, in.Ctrl = inter, ctrl
	corpus, err := buildCorpus(in, j.cfg.maxCorpus)
	if err != nil {
		return err
	}
	return safefs.WriteFresh(filepath.Join(env.Dir, filepath.FromSlash(corpusRel)), corpusRel, corpus)
}

// findingsInput reads the live reflect issues and the review findings of window w into the corpus
// input, cut to max_findings_bytes; those since w.newSince are new, and those the lessons of the
// open issue cite come first, whatever their age. Without a database (env.DB nil) the corpus has
// no findings.
func (j *Job) findingsInput(ctx context.Context, env scheduled.Env, w findingWindow) (corpusInput, error) {
	in := corpusInput{MinTrajectories: j.cfg.minTrajectories, From: w.lookback, To: w.until}
	extra, err := in.withIssues(ctx, env)
	if err != nil || env.DB == nil {
		return in, err
	}
	fs, skipped, err := loadFindings(ctx, env.DB, env.Repo.Slug, w, extra, j.cfg.maxFindingChars)
	if err != nil {
		return in, err
	}
	in.Findings, in.Dropped = fillBudget(fs, j.cfg.maxFindingsBytes)
	in.Skipped = skipped
	return in, nil
}

// withIssues sets the open and the last closed reflect issue of the corpus, and returns the
// finding ids the lessons of the open one cite, in order and once each.
func (in *corpusInput) withIssues(ctx context.Context, env scheduled.Env) ([]string, error) {
	if env.Forge == nil {
		return nil, errNoForge
	}
	open, closed, err := liveIssues(ctx, env)
	if err != nil {
		return nil, err
	}
	in.OpenIssue, in.LastClosedIssue = issueOf(open), issueOf(closed)
	if in.OpenIssue == nil {
		return nil, nil
	}
	return citedIDs(env, open.Body)
}

// issueOf is the corpus form of a live issue; nil for the zero issue (none exists).
func issueOf(is forge.Issue) *corpusIssue {
	if is.Number == 0 {
		return nil
	}
	return &corpusIssue{Number: is.Number, Body: is.Body}
}

// citedIDs are the finding ids the lessons of body cite, read with the headings of the work tree.
func citedIDs(env scheduled.Env, body string) ([]string, error) {
	h, err := loadHeadings(env)
	if err != nil {
		return nil, err
	}
	lb, err := loadLabels(h)
	if err != nil {
		return nil, err
	}
	// The errors are ignored on purpose: parseBody never stops on one, so a body that is not a
	// clean result file still yields the lessons it could read, and their ids are all the corpus
	// needs. Judging the result is Check's job, not Stage's.
	res, _ := parseBody(body, lb)
	var ids []string
	for _, l := range res.Lessons {
		for _, id := range l.IDs {
			if !slices.Contains(ids, id) {
				ids = append(ids, id)
			}
		}
	}
	return ids, nil
}

// Cleanup implements scheduled.Job: the corpus goes before the containment, so it never reaches
// the branch, and every symlink the agent left under .lighthouse/run is unlinked. The result
// stays for Check; Cleanup fails the run when git status does not show it (Postcheck would else
// skip Check and end the run done), unless the open reflect issue already carries this run.
func (j *Job) Cleanup(ctx context.Context, env scheduled.Env, dir string) error {
	if !j.bound {
		return errUnbound
	}
	if err := safefs.UnlinkSymlinks(dir, ".lighthouse/run"); err != nil {
		return err
	}
	if err := os.Remove(filepath.Join(dir, filepath.FromSlash(corpusRel))); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return safefs.FileErr(corpusRel, err)
	}
	// Leave what Stage made no trace; a directory the repo tracks is not empty and stays.
	_ = os.Remove(filepath.Join(dir, ".lighthouse", "run"))
	_ = os.Remove(filepath.Join(dir, ".lighthouse"))
	return resultOrPublished(ctx, env, dir)
}

// Allowed implements scheduled.Job: the run may write the result file and nothing else.
func (j *Job) Allowed(path string) bool { return j.bound && path == resultRel }

// Check implements scheduled.Job: see verify.
func (j *Job) Check(ctx context.Context, env scheduled.Env, dir string) error {
	_, err := j.verify(ctx, env, dir)
	return err
}

// legacyOutputDir is where the rounds before #723 wrote their dated document; the newest one
// starts the first window once (legacyDocDate). Nothing writes there any more.
const legacyOutputDir = "docs/developer/reflect"
